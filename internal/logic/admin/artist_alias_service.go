package admin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.uploadedlobster.com/mbtypes"
	"go.uploadedlobster.com/musicbrainzws2"

	"github.com/vincentchyu/sonic-lens/core/musicbrainz"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/internal/cache"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// ArtistAliasListResult 描述艺术家别名分页列表结果（附带待确认候选计数）。
type ArtistAliasListResult struct {
	Items        []model.ArtistAlias `json:"items"`
	Total        int64               `json:"total"`
	PendingCount int64               `json:"pending_count"`
}

// MBArtistCandidate 描述 MusicBrainz 艺术家搜索候选。
type MBArtistCandidate struct {
	MBID           string `json:"mbid"`
	Name           string `json:"name"`
	SortName       string `json:"sort_name"`
	Country        string `json:"country"`
	Type           string `json:"type"`
	Disambiguation string `json:"disambiguation"`
	Score          int    `json:"score"`
}

// MBArtistAliasOption 描述从 MusicBrainz 拉取的单条多语言别名选项。
type MBArtistAliasOption struct {
	Name           string `json:"name"`
	SortName       string `json:"sort_name"`
	Locale         string `json:"locale"`
	Type           string `json:"type"`
	IsPrimary      bool   `json:"is_primary"`
	Ended          bool   `json:"ended"`
	Recommended    bool   `json:"recommended"`
	Exists         bool   `json:"exists"`
	ExistingStatus string `json:"existing_status,omitempty"`
}

// MBArtistAliasesResponse 描述拉取指定艺术家 MB 别名的完整响应。
type MBArtistAliasesResponse struct {
	ArtistMBID    string                `json:"artist_mbid"`
	CanonicalName string                `json:"canonical_name"`
	Aliases       []MBArtistAliasOption `json:"aliases"`
	FromCache     bool                  `json:"from_cache,omitempty"`
}

// ImportArtistAliasItem 描述批量导入的别名条目。
type ImportArtistAliasItem struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

// ListArtistAliases 分页检索艺术家别名规则，并返回当前 pending 总数供徽标展示。
func (s *Service) ListArtistAliases(
	ctx context.Context, status, keyword string, limit, offset int,
) (ArtistAliasListResult, error) {
	items, total, err := model.ListArtistAliases(ctx, status, keyword, limit, offset)
	if err != nil {
		return ArtistAliasListResult{}, err
	}
	pendingCount, err := model.CountPendingArtistAliases(ctx)
	if err != nil {
		return ArtistAliasListResult{}, err
	}
	return ArtistAliasListResult{
		Items:        items,
		Total:        total,
		PendingCount: pendingCount,
	}, nil
}

// CreateArtistAlias 新增或覆盖艺术家别名规则，并立即热刷新内存缓存。
func (s *Service) CreateArtistAlias(ctx context.Context, item *model.ArtistAlias) (*model.ArtistAlias, error) {
	if item == nil {
		return nil, errors.New("请求参数不能为空")
	}
	if item.Source == "" {
		item.Source = model.ArtistAliasSourceManual
	}
	if item.Status == "" {
		item.Status = model.ArtistAliasStatusConfirmed
	}
	saved, err := model.UpsertArtistAlias(ctx, item)
	if err != nil {
		return nil, fmt.Errorf("保存艺术家别名失败: %w", err)
	}
	_ = cache.GetArtistAliasCache().RefreshFromDB(ctx)
	return saved, nil
}

var allowedArtistAliasUpdateFields = []string{
	"alias_name", "canonical_name", "scope", "status", "artist_mbid", "sample_album",
}

// UpdateArtistAlias 更新艺术家别名规则或审批状态，并立即热刷新内存缓存。
func (s *Service) UpdateArtistAlias(ctx context.Context, id int64, fields map[string]any) (*model.ArtistAlias, error) {
	filtered := filterAllowedFields(fields, allowedArtistAliasUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的别名字段")
	}
	updated, err := model.UpdateArtistAlias(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	_ = cache.GetArtistAliasCache().RefreshFromDB(ctx)
	return updated, nil
}

// DeleteArtistAlias 删除指定艺术家别名规则并热刷新内存缓存。
func (s *Service) DeleteArtistAlias(ctx context.Context, id int64) error {
	if err := model.DeleteArtistAlias(ctx, id); err != nil {
		return fmt.Errorf("删除艺术家别名失败: %w", err)
	}
	_ = cache.GetArtistAliasCache().RefreshFromDB(ctx)
	return nil
}

// buildMBArtistSearchQuery 构造同时覆盖主名、多语言别名与排序名的 MusicBrainz Lucene 查询，
// 避免仅限定 artist 字段导致罗马字（如 Yorushika）或中文译名无法命中原语种主名（如 ヨルシカ）。
func buildMBArtistSearchQuery(keyword string) string {
	escaped := strings.ReplaceAll(strings.TrimSpace(keyword), `"`, `\"`)
	return fmt.Sprintf(`artist:"%s" OR alias:"%s" OR sortname:"%s"`, escaped, escaped, escaped)
}

// SearchMusicBrainzArtists 按关键字搜索 MusicBrainz 艺术家候选列表。
func (s *Service) SearchMusicBrainzArtists(ctx context.Context, keyword string) ([]MBArtistCandidate, error) {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return nil, errors.New("搜索关键字不能为空")
	}
	result, err := musicbrainz.SearchArtists(
		ctx,
		musicbrainzws2.SearchFilter{Query: buildMBArtistSearchQuery(kw)},
		musicbrainzws2.Paginator{Limit: 8, Offset: 0},
	)
	if err != nil {
		return nil, fmt.Errorf("搜索 MusicBrainz 艺术家失败: %w", err)
	}
	candidates := make([]MBArtistCandidate, 0, len(result.Artists))
	for _, a := range result.Artists {
		country := string(a.CountryCode)
		if country == "" && a.Area != nil {
			country = a.Area.Name
		}
		candidates = append(
			candidates, MBArtistCandidate{
				MBID:           string(a.ID),
				Name:           a.Name,
				SortName:       a.SortName,
				Country:        country,
				Type:           a.Type,
				Disambiguation: a.Disambiguation,
				Score:          a.Score,
			},
		)
	}
	return candidates, nil
}

var recommendedAliasLocales = []string{"zh", "zh-hans", "zh-hant", "zh-cn", "zh-tw", "zh-hk", "en", "ja", ""}
var recommendedAliasTypes = []string{"artist name", "legal name", "search hint", ""}

// isRecommendedMBArtistAlias 判断某条 MB 别名是否符合“欧美 + 华语”主场景的默认预选策略。
func isRecommendedMBArtistAlias(alias musicbrainzws2.Alias, canonicalKey string) bool {
	name := strings.TrimSpace(alias.Name)
	aliasKey := model.NormalizeArtistAliasKey(name)
	if aliasKey == "" || aliasKey == canonicalKey || len([]rune(name)) < 2 {
		return false
	}
	locale := strings.ToLower(strings.TrimSpace(alias.Locale))
	aliasType := strings.ToLower(strings.TrimSpace(alias.Type))
	return slices.Contains(recommendedAliasLocales, locale) && slices.Contains(recommendedAliasTypes, aliasType)
}

// FetchArtistMBAliases 优先命中 core/musicbrainz 统一 7 天缓存拉取指定艺术家多语言别名。
func (s *Service) FetchArtistMBAliases(
	ctx context.Context, profileID int64, mbidOverride string,
) (MBArtistAliasesResponse, error) {
	return s.FetchArtistMBAliasesWithOptions(ctx, profileID, mbidOverride, false)
}

// FetchArtistMBAliasesWithOptions 通过 core/musicbrainz 统一缓存网关拉取多语言别名；
// forceRefresh=true 时跳过缓存重新向 MusicBrainz 拉取并刷新 TTL。
func (s *Service) FetchArtistMBAliasesWithOptions(
	ctx context.Context, profileID int64, mbidOverride string, forceRefresh bool,
) (MBArtistAliasesResponse, error) {
	profile, err := model.GetArtistProfileByID(ctx, profileID)
	if err != nil {
		return MBArtistAliasesResponse{}, fmt.Errorf("查询艺术家资料失败: %w", err)
	}
	mbid := cmp.Or(strings.TrimSpace(mbidOverride), strings.TrimSpace(profile.ArtistMBID))
	if mbid == "" {
		return MBArtistAliasesResponse{}, errors.New("请先搜索并选择 MusicBrainz Artist MBID")
	}

	var fromCache bool
	lookupCtx := musicbrainz.WithCacheObserver(ctx, &fromCache)
	if forceRefresh {
		lookupCtx = musicbrainz.WithForceRefresh(lookupCtx)
	}
	artist, err := musicbrainz.LookupArtistWithAliases(lookupCtx, mbtypes.MBID(mbid))
	if err != nil {
		return MBArtistAliasesResponse{}, fmt.Errorf("拉取 MusicBrainz 艺术家别名失败: %w", err)
	}

	canonicalName := cmp.Or(strings.TrimSpace(profile.ArtistName), strings.TrimSpace(artist.Name))
	canonicalKey := model.NormalizeArtistAliasKey(canonicalName)

	// 收集全部归一化键，批量查询本地已存在状态，避免 N+1。
	keys := make([]string, 0, len(artist.Aliases)+1)
	seenKey := make(map[string]struct{}, len(artist.Aliases)+1)
	rawCandidates := make([]musicbrainzws2.Alias, 0, len(artist.Aliases)+1)

	// 若 MB 主名与本地规范名不同，也作为候选方便一键反向映射。
	if mbName := strings.TrimSpace(artist.Name); mbName != "" {
		mbKey := model.NormalizeArtistAliasKey(mbName)
		if mbKey != "" && mbKey != canonicalKey {
			seenKey[mbKey] = struct{}{}
			keys = append(keys, mbKey)
			rawCandidates = append(
				rawCandidates, musicbrainzws2.Alias{
					Name:      mbName,
					SortName:  artist.SortName,
					Type:      "Artist name",
					IsPrimary: true,
				},
			)
		}
	}

	for _, a := range artist.Aliases {
		k := model.NormalizeArtistAliasKey(a.Name)
		if k == "" || k == canonicalKey {
			continue
		}
		if _, dup := seenKey[k]; dup {
			continue
		}
		seenKey[k] = struct{}{}
		keys = append(keys, k)
		rawCandidates = append(rawCandidates, a)
	}

	existingMap, err := model.ListArtistAliasesByKeys(ctx, keys)
	if err != nil {
		return MBArtistAliasesResponse{}, err
	}

	options := make([]MBArtistAliasOption, 0, len(rawCandidates))
	for _, a := range rawCandidates {
		k := model.NormalizeArtistAliasKey(a.Name)
		existing, exists := existingMap[k]
		rec := !exists && !a.HasEnded && isRecommendedMBArtistAlias(a, canonicalKey)
		opt := MBArtistAliasOption{
			Name:        strings.TrimSpace(a.Name),
			SortName:    strings.TrimSpace(a.SortName),
			Locale:      strings.TrimSpace(a.Locale),
			Type:        strings.TrimSpace(a.Type),
			IsPrimary:   a.IsPrimary,
			Ended:       a.HasEnded,
			Recommended: rec,
			Exists:      exists,
		}
		if exists {
			opt.ExistingStatus = existing.Status
		}
		options = append(options, opt)
	}

	return MBArtistAliasesResponse{
		ArtistMBID:    mbid,
		CanonicalName: canonicalName,
		Aliases:       options,
		FromCache:     fromCache,
	}, nil
}

// ImportArtistMBAliases 绑定 artist_profile.artist_mbid，并批量导入所选别名后热刷新内存缓存。
func (s *Service) ImportArtistMBAliases(
	ctx context.Context, profileID int64, artistMBID, canonicalName string, items []ImportArtistAliasItem,
) (int, error) {
	profile, err := model.GetArtistProfileByID(ctx, profileID)
	if err != nil {
		return 0, fmt.Errorf("查询艺术家资料失败: %w", err)
	}
	mbid := cmp.Or(strings.TrimSpace(artistMBID), strings.TrimSpace(profile.ArtistMBID))
	canonical := cmp.Or(strings.TrimSpace(canonicalName), strings.TrimSpace(profile.ArtistName))
	if mbid != "" && mbid != profile.ArtistMBID {
		if _, err := model.AdminUpdateArtistProfile(ctx, profileID, map[string]any{"artist_mbid": mbid}); err != nil {
			return 0, fmt.Errorf("更新艺术家 MBID 失败: %w", err)
		}
	}

	imported := 0
	for _, item := range items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		if model.NormalizeArtistAliasKey(name) == model.NormalizeArtistAliasKey(canonical) {
			continue
		}
		_, err := model.UpsertArtistAlias(
			ctx, &model.ArtistAlias{
				AliasName:     name,
				CanonicalName: canonical,
				Scope:         cmp.Or(strings.TrimSpace(item.Scope), model.ArtistAliasScopeBoth),
				ArtistMBID:    mbid,
				Source:        model.ArtistAliasSourceMusicBrainz,
				Status:        model.ArtistAliasStatusConfirmed,
			},
		)
		if err != nil {
			if errors.Is(err, model.ErrArtistAliasCycle) {
				continue
			}
			return imported, fmt.Errorf("导入别名 %q 失败: %w", name, err)
		}
		imported++
	}

	_ = cache.GetArtistAliasCache().RefreshFromDB(ctx)
	s.invalidateCache(ctx, "api:/api/dashboard/top-artists*")
	return imported, nil
}

// BackfillArtistHistory 执行艺术家历史名称 Dry-Run 预览或事务级纠偏，
// 可选同时写入 artist_alias 永久映射、热刷新缓存并后台触发全量统计对账。
func (s *Service) BackfillArtistHistory(
	ctx context.Context, req model.ArtistBackfillRequest,
) (*model.ArtistBackfillReport, error) {
	report, err := model.BackfillArtistName(ctx, req)
	if err != nil {
		return nil, err
	}
	if req.DryRun {
		return report, nil
	}

	if req.SaveAlias {
		// 纠偏明确以 TargetArtist 为权威规范名，先收敛反向别名并重定向链式别名，避免写入时触发环路冲突。
		if _, _, err := model.ReconcileReverseAndChainedAliases(ctx, req.SourceArtist, req.TargetArtist); err != nil {
			return report, fmt.Errorf("历史数据已纠偏，但收敛反向/链式别名失败: %w", err)
		}
		_, err := model.UpsertArtistAlias(
			ctx, &model.ArtistAlias{
				AliasName:     strings.TrimSpace(req.SourceArtist),
				CanonicalName: strings.TrimSpace(req.TargetArtist),
				Scope:         model.ArtistAliasScopeBoth,
				ArtistMBID:    strings.TrimSpace(req.TargetArtistMBID),
				Source:        model.ArtistAliasSourceManual,
				Status:        model.ArtistAliasStatusConfirmed,
			},
		)
		if err != nil {
			return report, fmt.Errorf("历史数据已纠偏，但写入别名映射失败: %w", err)
		}
		_ = cache.GetArtistAliasCache().RefreshFromDB(ctx)
		report.AliasSaved = true
	}

	s.clearOverviewCache()
	s.invalidateCache(ctx, "api:/api/dashboard/*", "api:/api/albums*", "api:/api/track*")

	if req.RunReconcile {
		telemetry.GoSafeDetached(
			ctx, "artist_backfill_reconcile", func(asyncCtx context.Context) {
				_ = s.RunFullStatsReconcile(asyncCtx)
			},
		)
	}
	return report, nil
}
