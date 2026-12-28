package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
)

const adminArtistDetailPlayRecordLimit = 200

// AdminArtistDetailStats 描述艺术家工作台顶部汇总统计。
type AdminArtistDetailStats struct {
	AlbumCount         int64 `json:"album_count"`
	TrackCount         int64 `json:"track_count"`
	PlayCount          int64 `json:"play_count"`
	PlayRecordCount    int64 `json:"play_record_count"`
	AliasCount         int64 `json:"alias_count"`
	ConfirmedAliases   int64 `json:"confirmed_aliases"`
	PendingWorkCount   int64 `json:"pending_work_count"`
	FavoriteTrackCount int64 `json:"favorite_track_count"`
}

// AdminArtistProfileDetail 聚合艺术家档案及其全部关联表数据，供后台工作台一次性渲染。
type AdminArtistProfileDetail struct {
	Profile          *ArtistProfile          `json:"profile"`
	Stats            AdminArtistDetailStats  `json:"stats"`
	Aliases          []ArtistAlias           `json:"aliases"`
	Albums           []*Album                `json:"albums"`
	Tracks           []*Track                `json:"tracks"`
	PlayRecords      []*TrackPlayRecord      `json:"play_records"`
	PendingWorkItems []*PendingAlbumWorkItem `json:"pending_work_items"`
}

// AdminFindArtistProfileByName 按艺术家名称或已确认别名查找对应的档案记录。
func AdminFindArtistProfileByName(ctx context.Context, rawName string) (*ArtistProfile, error) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return nil, gorm.ErrRecordNotFound
	}
	normKey := NormalizeArtistProfileKey(name)
	profile, err := GetArtistProfileByNormalizedKey(ctx, normKey)
	if err == nil {
		return profile, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// 未直接命中时，尝试通过已确认别名反查规范名再定位档案。
	var alias ArtistAlias
	aliasErr := GetDB().WithContext(ctx).
		Where("normalized_alias_key = ? AND status = ?", normKey, ArtistAliasStatusConfirmed).
		First(&alias).Error
	if aliasErr != nil {
		return nil, aliasErr
	}
	if strings.TrimSpace(alias.ArtistMBID) != "" {
		var byMBID ArtistProfile
		if mbErr := GetDB().WithContext(ctx).
			Where("artist_mbid = ?", strings.TrimSpace(alias.ArtistMBID)).
			First(&byMBID).Error; mbErr == nil {
			return &byMBID, nil
		}
	}
	return GetArtistProfileByNormalizedKey(ctx, NormalizeArtistProfileKey(alias.CanonicalName))
}

// AdminGetArtistProfileDetail 按档案 ID 聚合并返回全部艺术家主表字段与关联表数据（含播放流水与待归因工单）。
func AdminGetArtistProfileDetail(ctx context.Context, id int64) (*AdminArtistProfileDetail, error) {
	return getArtistProfileDetail(ctx, id, true)
}

// GetArtistCoreDetailByID 仅返回艺术家档案、生效/全部别名、关联专辑与曲目（供 C 端使用，跳过流水与后台工单查询）。
func GetArtistCoreDetailByID(ctx context.Context, id int64) (*AdminArtistProfileDetail, error) {
	return getArtistProfileDetail(ctx, id, false)
}

func getArtistProfileDetail(ctx context.Context, id int64, includeAdminTables bool) (*AdminArtistProfileDetail, error) {
	if id <= 0 {
		return nil, errors.New("艺术家档案 ID 必须大于 0")
	}
	profile, err := GetArtistProfileByID(ctx, id)
	if err != nil {
		return nil, err
	}

	db := GetDB().WithContext(ctx)
	detail := &AdminArtistProfileDetail{
		Profile:          profile,
		Aliases:          make([]ArtistAlias, 0),
		Albums:           make([]*Album, 0),
		Tracks:           make([]*Track, 0),
		PlayRecords:      make([]*TrackPlayRecord, 0),
		PendingWorkItems: make([]*PendingAlbumWorkItem, 0),
	}

	// 1. 查询所有关联别名（拆分为 canonical_name / artist_mbid 单列查询后内存去重，避免 OR 依赖 index_merge）。
	aliasByID := make(map[int64]ArtistAlias)
	canonicalName := strings.TrimSpace(profile.ArtistName)
	mbid := strings.TrimSpace(profile.ArtistMBID)
	var byCanonical []ArtistAlias
	if err := db.Model(&ArtistAlias{}).Where("canonical_name = ?", canonicalName).Find(&byCanonical).Error; err != nil {
		return nil, fmt.Errorf("查询艺术家别名失败: %w", err)
	}
	for _, a := range byCanonical {
		aliasByID[a.ID] = a
	}
	if mbid != "" {
		var byMBID []ArtistAlias
		if err := db.Model(&ArtistAlias{}).Where("artist_mbid = ?", mbid).Find(&byMBID).Error; err != nil {
			return nil, fmt.Errorf("按 MBID 查询艺术家别名失败: %w", err)
		}
		for _, a := range byMBID {
			aliasByID[a.ID] = a
		}
	}
	for _, a := range aliasByID {
		detail.Aliases = append(detail.Aliases, a)
	}
	slices.SortFunc(detail.Aliases, func(a, b ArtistAlias) int {
		rank := func(status string) int {
			switch status {
			case ArtistAliasStatusConfirmed:
				return 0
			case ArtistAliasStatusPending:
				return 1
			default:
				return 2
			}
		}
		if diff := cmp.Compare(rank(a.Status), rank(b.Status)); diff != 0 {
			return diff
		}
		if diff := cmp.Compare(b.ID, a.ID); diff != 0 {
			return diff
		}
		return strings.Compare(a.AliasName, b.AliasName)
	})

	// 汇总查询名称集合：规范名 + 所有已确认别名（去重）。
	names := []string{canonicalName}
	seen := map[string]struct{}{strings.ToLower(canonicalName): {}}
	for _, a := range detail.Aliases {
		if a.Status == ArtistAliasStatusConfirmed {
			detail.Stats.ConfirmedAliases++
			aliasName := strings.TrimSpace(a.AliasName)
			lower := strings.ToLower(aliasName)
			if aliasName != "" {
				if _, ok := seen[lower]; !ok {
					seen[lower] = struct{}{}
					names = append(names, aliasName)
				}
			}
		}
	}
	detail.Stats.AliasCount = int64(len(detail.Aliases))

	// 2. 关联专辑（含 NeoDB 绑定与已听摘要）。
	if err := db.Model(&Album{}).
		Where("artist IN ?", names).
		Order("play_count DESC, release_date DESC, id DESC").
		Find(&detail.Albums).Error; err != nil {
		return nil, fmt.Errorf("查询艺术家关联专辑失败: %w", err)
	}
	attachAlbumNeoDBSummary(ctx, detail.Albums)
	detail.Stats.AlbumCount = int64(len(detail.Albums))

	// 3. 关联曲目（过滤已软合并曲目）。
	if err := db.Model(&Track{}).
		Where("artist IN ? AND merged_into_track_id = 0", names).
		Order("play_count DESC, album ASC, disc_number ASC, track_number ASC, id DESC").
		Find(&detail.Tracks).Error; err != nil {
		return nil, fmt.Errorf("查询艺术家关联曲目失败: %w", err)
	}
	detail.Stats.TrackCount = int64(len(detail.Tracks))
	for _, t := range detail.Tracks {
		if t == nil {
			continue
		}
		detail.Stats.PlayCount += int64(t.PlayCount)
		if t.IsAppleMusicFav || t.IsLastFmFav || t.IsListenBrainzFav {
			detail.Stats.FavoriteTrackCount++
		}
	}

	if !includeAdminTables {
		return detail, nil
	}

	// 4. 关联播放流水（按 artist 与 album_artist 拆分为单列查询，稳定命中复合索引，内存按 ID 去重）。
	var idsByArtist, idsByAlbumArtist []int64
	if err := db.Model(&TrackPlayRecord{}).Where("artist IN ?", names).Pluck("id", &idsByArtist).Error; err != nil {
		return nil, fmt.Errorf("统计艺术家播放流水失败: %w", err)
	}
	if err := db.Model(&TrackPlayRecord{}).Where("album_artist IN ?", names).Pluck("id", &idsByAlbumArtist).Error; err != nil {
		return nil, fmt.Errorf("统计专辑艺人播放流水失败: %w", err)
	}
	idSet := make(map[int64]struct{}, len(idsByArtist)+len(idsByAlbumArtist))
	for _, recID := range idsByArtist {
		idSet[recID] = struct{}{}
	}
	for _, recID := range idsByAlbumArtist {
		idSet[recID] = struct{}{}
	}
	detail.Stats.PlayRecordCount = int64(len(idSet))

	var recByArtist, recByAlbumArtist []*TrackPlayRecord
	if err := db.Model(&TrackPlayRecord{}).
		Where("artist IN ?", names).
		Order("play_time DESC, id DESC").
		Limit(adminArtistDetailPlayRecordLimit).
		Find(&recByArtist).Error; err != nil {
		return nil, fmt.Errorf("查询艺术家播放流水失败: %w", err)
	}
	if err := db.Model(&TrackPlayRecord{}).
		Where("album_artist IN ?", names).
		Order("play_time DESC, id DESC").
		Limit(adminArtistDetailPlayRecordLimit).
		Find(&recByAlbumArtist).Error; err != nil {
		return nil, fmt.Errorf("查询专辑艺人播放流水失败: %w", err)
	}
	recordMap := make(map[int64]*TrackPlayRecord, len(recByArtist)+len(recByAlbumArtist))
	for _, r := range recByArtist {
		if r != nil {
			recordMap[r.ID] = r
		}
	}
	for _, r := range recByAlbumArtist {
		if r != nil {
			recordMap[r.ID] = r
		}
	}
	mergedRecords := make([]*TrackPlayRecord, 0, len(recordMap))
	for _, r := range recordMap {
		mergedRecords = append(mergedRecords, r)
	}
	slices.SortFunc(mergedRecords, func(a, b *TrackPlayRecord) int {
		if !a.PlayTime.Equal(b.PlayTime) {
			if a.PlayTime.After(b.PlayTime) {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.ID, a.ID)
	})
	if len(mergedRecords) > adminArtistDetailPlayRecordLimit {
		mergedRecords = mergedRecords[:adminArtistDetailPlayRecordLimit]
	}
	detail.PlayRecords = mergedRecords

	// 5. 关联待归因工单（同样按单列拆分去重，兼容旧测试库无表）。
	pendingMap := make(map[int64]*PendingAlbumWorkItem)
	var pwByArtist, pwByAlbumArtist []*PendingAlbumWorkItem
	if err := db.Model(&PendingAlbumWorkItem{}).Where("artist IN ?", names).Find(&pwByArtist).Error; err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return nil, fmt.Errorf("查询艺术家待归因工单失败: %w", err)
		}
	} else {
		for _, w := range pwByArtist {
			if w != nil {
				pendingMap[w.ID] = w
			}
		}
		if err := db.Model(&PendingAlbumWorkItem{}).Where("album_artist IN ?", names).Find(&pwByAlbumArtist).Error; err != nil {
			return nil, fmt.Errorf("查询专辑艺人待归因工单失败: %w", err)
		}
		for _, w := range pwByAlbumArtist {
			if w != nil {
				pendingMap[w.ID] = w
			}
		}
	}
	for _, w := range pendingMap {
		detail.PendingWorkItems = append(detail.PendingWorkItems, w)
	}
	slices.SortFunc(detail.PendingWorkItems, func(a, b *PendingAlbumWorkItem) int {
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			if a.UpdatedAt.After(b.UpdatedAt) {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.ID, a.ID)
	})
	detail.Stats.PendingWorkCount = int64(len(detail.PendingWorkItems))

	return detail, nil
}

// ListArtistCatalogByName 按精确艺术家名称查询其曲库专辑与有效曲目（供未建档艺人的公开详情降级展示）。
func ListArtistCatalogByName(ctx context.Context, rawName string, _ int) ([]*Album, []*Track, error) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return nil, nil, nil
	}
	db := GetDB().WithContext(ctx)
	albums := make([]*Album, 0)
	if err := db.Model(&Album{}).
		Where("artist = ?", name).
		Order("play_count DESC, release_date DESC, id DESC").
		Find(&albums).Error; err != nil {
		return nil, nil, fmt.Errorf("查询艺术家专辑失败: %w", err)
	}
	tracks := make([]*Track, 0)
	if err := db.Model(&Track{}).
		Where("artist = ? AND merged_into_track_id = 0", name).
		Order("play_count DESC, album ASC, disc_number ASC, track_number ASC, id DESC").
		Find(&tracks).Error; err != nil {
		return nil, nil, fmt.Errorf("查询艺术家曲目失败: %w", err)
	}
	return albums, tracks, nil
}
