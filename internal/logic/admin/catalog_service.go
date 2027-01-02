package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/internal/cache"
	"github.com/vincentchyu/sonic-lens/internal/logic/track"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func normalizeText(raw string, skipNormalize bool) string {
	val := strings.TrimSpace(raw)
	if skipNormalize || val == "" {
		return val
	}
	return common.ConversionSimplifiedFx(common.UnityFixAll(val))
}

func filterAllowedFields(input map[string]any, allowed []string) map[string]any {
	out := make(map[string]any, len(input))
	for k, v := range input {
		if slices.Contains(allowed, k) {
			out[k] = v
		}
	}
	return out
}

func normalizeTextFields(fields map[string]any, keys []string, skipNormalize bool) {
	if skipNormalize {
		return
	}
	for _, k := range keys {
		if raw, ok := fields[k].(string); ok {
			fields[k] = normalizeText(raw, false)
		}
	}
}

// ListAlbums 分页多维查询专辑列表。
func (s *Service) ListAlbums(ctx context.Context, filter model.AdminAlbumFilter) ([]*model.Album, int64, error) {
	albums, total, err := model.AdminListAlbums(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	NormalizeAlbumPublicCoverArtURLs(albums...)
	return albums, total, nil
}

// GetAlbum 读取单张专辑详情。
func (s *Service) GetAlbum(ctx context.Context, id int64) (*model.Album, error) {
	album, err := model.GetAlbum(ctx, id)
	if err != nil {
		return nil, err
	}
	NormalizeAlbumPublicCoverArtURLs(album)
	return album, nil
}

// NormalizeAlbumPublicCoverArtURLs 统一通过对象存储公开 URL 规则规范化专辑封面地址。
// 相对路径会按当前对象存储配置拼接公开 origin；历史回环地址仅在配置了非回环 origin 时替换，
// 避免剥离端口导致本地开发或独立 MinIO 场景裂图。
func NormalizeAlbumPublicCoverArtURLs(albums ...*model.Album) {
	for _, album := range albums {
		if album == nil {
			continue
		}
		album.CoverArtURL = objectstorage.BuildPublicURL(album.CoverArtURL)
	}
}

// CreateAlbum 新建专辑并自动规整文本字段。
func (s *Service) CreateAlbum(ctx context.Context, album *model.Album, skipNormalize bool) (*model.Album, error) {
	if album == nil {
		return nil, errors.New("专辑数据不能为空")
	}
	album.Name = normalizeText(album.Name, skipNormalize)
	album.NameSubtitle = normalizeText(album.NameSubtitle, skipNormalize)
	album.Artist = normalizeText(album.Artist, skipNormalize)
	album.Genre = strings.TrimSpace(album.Genre)
	album.ReleaseType = strings.TrimSpace(album.ReleaseType)
	if album.Name == "" || album.Artist == "" {
		return nil, errors.New("专辑名称与艺术家必填")
	}
	if album.TotalDiscs <= 0 {
		album.TotalDiscs = 1
	}
	if err := model.AdminCreateAlbum(ctx, album); err != nil {
		return nil, fmt.Errorf("创建专辑失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/albums*", "api:/api/dashboard/*")
	return album, nil
}

var allowedAlbumUpdateFields = []string{
	"name", "name_subtitle", "artist", "release_date", "original_release_date",
	"genre", "country", "status", "packaging", "barcode", "total_discs",
	"disc_infos", "sync_status", "release_type", "cover_art_url", "cover_art_mime",
	"cover_art_object_key", "play_count",
}

// UpdateAlbum 按白名单字段更新专辑并清理缓存。
func (s *Service) UpdateAlbum(ctx context.Context, id int64, fields map[string]any, skipNormalize bool) (
	*model.Album, error,
) {
	filtered := filterAllowedFields(fields, allowedAlbumUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的专辑字段")
	}
	normalizeTextFields(filtered, []string{"name", "name_subtitle", "artist"}, skipNormalize)
	updated, err := model.AdminUpdateAlbumFields(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	s.invalidateCache(ctx, "api:/api/albums*", "api:/api/track*", "api:/api/artwork/resolve*", "api:/api/dashboard/*")
	return updated, nil
}

// MergeAlbums 执行专辑事务安全合并（Dry-Run 预演或落库执行）。
func (s *Service) MergeAlbums(ctx context.Context, sourceID, targetID int64, dryRun bool) (
	*model.AlbumMergeReport, error,
) {
	report, err := model.MergeAlbums(ctx, sourceID, targetID, dryRun)
	if err != nil {
		return nil, err
	}
	if !dryRun {
		s.invalidateCache(
			ctx, "api:/api/albums*", "api:/api/track*", "api:/api/artwork/resolve*", "api:/api/dashboard/*",
		)
	}
	return report, nil
}

// ListTracks 分页多维查询曲目列表。
func (s *Service) ListTracks(ctx context.Context, filter model.AdminTrackFilter) ([]*model.Track, int64, error) {
	return model.AdminListTracks(ctx, filter)
}

// ListTrackAlbumGroups 按专辑分页聚合曲目统计列表。
func (s *Service) ListTrackAlbumGroups(
	ctx context.Context, filter model.AdminTrackFilter,
) ([]*model.AdminTrackAlbumGroup, int64, error) {
	return model.AdminListTrackAlbumGroups(ctx, filter)
}

// GetTrack 读取单条曲目详情。
func (s *Service) GetTrack(ctx context.Context, id int64) (*model.Track, error) {
	return model.AdminGetTrackByID(ctx, id)
}

// CreateTrack 手工新建曲目。
func (s *Service) CreateTrack(ctx context.Context, item *model.Track, skipNormalize bool) (*model.Track, error) {
	if item == nil {
		return nil, errors.New("曲目数据不能为空")
	}
	item.Artist = normalizeText(item.Artist, skipNormalize)
	item.Album = normalizeText(item.Album, skipNormalize)
	item.AlbumSubtitle = normalizeText(item.AlbumSubtitle, skipNormalize)
	item.Track = normalizeText(item.Track, skipNormalize)
	item.AlbumArtist = normalizeText(item.AlbumArtist, skipNormalize)
	if item.Artist == "" || item.Track == "" {
		return nil, errors.New("艺术家与曲目名称必填")
	}
	if err := model.AdminCreateTrack(ctx, item); err != nil {
		return nil, fmt.Errorf("创建曲目失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/track*", "api:/api/albums*", "api:/api/dashboard/*")
	return item, nil
}

var allowedTrackUpdateFields = []string{
	"artist", "album", "album_subtitle", "track", "play_count",
	"is_apple_music_fav", "is_last_fm_fav", "is_listenbrainz_fav",
	"album_artist", "track_number", "disc_number", "duration",
	"genre", "composer", "release_date", "music_brainz_id",
	"source", "bundle_id", "unique_id",
}

// UpdateTrack 更新单条曲目受控字段。
func (s *Service) UpdateTrack(ctx context.Context, id int64, fields map[string]any, skipNormalize bool) (
	*model.Track, error,
) {
	filtered := filterAllowedFields(fields, allowedTrackUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的曲目字段")
	}
	normalizeTextFields(filtered, []string{"artist", "album", "album_subtitle", "track", "album_artist"}, skipNormalize)
	updated, err := model.AdminUpdateTrackFields(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	s.invalidateCache(ctx, "api:/api/track*", "api:/api/albums*", "api:/api/dashboard/*")
	return updated, nil
}

// BatchUpdateTracks 批量更新曲目受控字段。
func (s *Service) BatchUpdateTracks(ctx context.Context, ids []int64, fields map[string]any, skipNormalize bool) (
	int64, error,
) {
	filtered := filterAllowedFields(fields, allowedTrackUpdateFields)
	if len(filtered) == 0 {
		return 0, errors.New("未提供任何可批量更新的曲目字段")
	}
	normalizeTextFields(filtered, []string{"artist", "album", "album_subtitle", "track", "album_artist"}, skipNormalize)
	affected, err := model.AdminBatchUpdateTracks(ctx, ids, filtered)
	if err != nil {
		return 0, err
	}
	s.invalidateCache(ctx, "api:/api/track*", "api:/api/albums*", "api:/api/dashboard/*")
	return affected, nil
}

// MergeTracks 执行曲目事务安全合并（Dry-Run 预演或落库执行）。
func (s *Service) MergeTracks(ctx context.Context, sourceID, targetID int64, dryRun bool) (
	*model.TrackMergeReport, error,
) {
	report, err := model.MergeTracks(ctx, sourceID, targetID, dryRun)
	if err != nil {
		return nil, err
	}
	if !dryRun {
		s.invalidateCache(ctx, "api:/api/track*", "api:/api/albums*", "api:/api/dashboard/*")
	}
	return report, nil
}

// SyncTrackFavorite 面向指定曲目发起外部平台收藏同步（复用意图事件 + Dispatcher + Outbox 补推）。
func (s *Service) SyncTrackFavorite(
	ctx context.Context,
	trackID int64,
	providers []string,
	isFavorite bool,
) (*model.Track, []track.FavoriteProviderSyncResult, error) {
	t, err := model.AdminGetTrackByID(ctx, trackID)
	if err != nil {
		return nil, nil, err
	}
	results, err := track.SyncTrackFavoriteToProviders(
		ctx, track.TrackFavoriteSyncInput{
			Track:      t,
			Providers:  providers,
			IsFavorite: isFavorite,
		},
	)
	if err != nil {
		return nil, nil, err
	}
	s.invalidateCache(ctx, "api:/api/track*", "api:/api/albums*", "api:/api/dashboard/*")
	refreshed, refreshErr := model.AdminGetTrackByID(ctx, trackID)
	if refreshErr != nil {
		return t, results, nil
	}
	return refreshed, results, nil
}

// ListTrackAlbums 联表分页检索曲目专辑关联。
func (s *Service) ListTrackAlbums(
	ctx context.Context, albumID, trackID int64, keyword string, limit, offset int, sortBy ...string,
) ([]model.AdminTrackAlbumRow, int64, error) {
	return model.AdminListTrackAlbums(ctx, albumID, trackID, keyword, limit, offset, sortBy...)
}

// CreateTrackAlbum 新建曲目专辑关联。
func (s *Service) CreateTrackAlbum(ctx context.Context, link *model.TrackAlbum) (*model.TrackAlbum, error) {
	if err := model.AdminCreateTrackAlbum(ctx, link); err != nil {
		return nil, fmt.Errorf("创建曲目专辑关联失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/albums*", "api:/api/track*")
	return link, nil
}

var allowedTrackAlbumUpdateFields = []string{
	"track_id", "album_id", "track_number", "disc_number", "mb_recording_id", "track",
}

// UpdateTrackAlbum 更新曲目专辑关联。
func (s *Service) UpdateTrackAlbum(ctx context.Context, id int64, fields map[string]any) (*model.TrackAlbum, error) {
	filtered := filterAllowedFields(fields, allowedTrackAlbumUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的关联字段")
	}
	updated, err := model.AdminUpdateTrackAlbum(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	s.invalidateCache(ctx, "api:/api/albums*", "api:/api/track*")
	return updated, nil
}

// SaveTrackAlbumOrder 在专辑尚未进入精选维护时保存曲目顺序。
func (s *Service) SaveTrackAlbumOrder(ctx context.Context, albumID int64, orders []model.AdminTrackAlbumOrder) error {
	if err := model.AdminSaveTrackAlbumOrder(ctx, albumID, orders); err != nil {
		return err
	}
	s.invalidateCache(ctx, "api:/api/albums*", "api:/api/track*")
	return nil
}

// DeleteTrackAlbum 解除曲目专辑关联。
func (s *Service) DeleteTrackAlbum(ctx context.Context, id int64) error {
	if err := model.AdminDeleteTrackAlbumByID(ctx, id); err != nil {
		return fmt.Errorf("解除曲目专辑关联失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/albums*", "api:/api/track*")
	return nil
}

// MergeGenres 合并冗余流派至标准流派并在非 Dry-Run 时刷新 GenreCache。
func (s *Service) MergeGenres(ctx context.Context, sourceID, targetID int64, dryRun bool) (
	*model.GenreMergeReport, error,
) {
	report, err := model.MergeGenres(ctx, sourceID, targetID, dryRun)
	if err != nil {
		return nil, err
	}
	if !dryRun {
		_ = cache.GetGenreCache().RefreshFromDB(ctx)
		s.invalidateCache(ctx, "api:/api/genres*", "api:/api/dashboard/top-genres*", "api:/api/albums*")
	}
	return report, nil
}

// ListArtistProfiles 分页检索艺术家资料。
func (s *Service) ListArtistProfiles(ctx context.Context, limit, offset int, keyword string) (
	[]model.ArtistProfile, int64, error,
) {
	return model.ListArtistProfiles(ctx, limit, offset, keyword)
}

// CreateArtistProfile 新建艺术家资料。
func (s *Service) CreateArtistProfile(ctx context.Context, p *model.ArtistProfile) (*model.ArtistProfile, error) {
	if err := model.AdminCreateArtistProfile(ctx, p); err != nil {
		return nil, fmt.Errorf("创建艺术家资料失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/dashboard/top-artists*")
	return p, nil
}

// GetArtistProfileDetail 查询艺术家全量详情及其所有关联表数据，并规范化头像与专辑封面 URL。
func (s *Service) GetArtistProfileDetail(ctx context.Context, id int64) (*model.AdminArtistProfileDetail, error) {
	detail, err := model.AdminGetArtistProfileDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	if detail.Profile != nil {
		detail.Profile.AvatarURL = objectstorage.BuildPublicURL(detail.Profile.AvatarURL)
	}
	NormalizeAlbumPublicCoverArtURLs(detail.Albums...)
	return detail, nil
}

// FindArtistProfileByName 按艺术家名称或已确认别名定位艺术家档案。
func (s *Service) FindArtistProfileByName(ctx context.Context, name string) (*model.ArtistProfile, error) {
	profile, err := model.AdminFindArtistProfileByName(ctx, name)
	if err != nil {
		return nil, err
	}
	profile.AvatarURL = objectstorage.BuildPublicURL(profile.AvatarURL)
	return profile, nil
}

// InvalidateArtistAvatarCaches 在艺术家头像变更后失效热门艺术家与仪表盘相关缓存。
func (s *Service) InvalidateArtistAvatarCaches(ctx context.Context) {
	s.invalidateCache(
		ctx,
		"api:/api/artist-profiles*",
		"api:/api/dashboard/top-artists*",
	)
}

var allowedArtistProfileUpdateFields = []string{
	"artist_name", "normalized_artist_key", "artist_mbid", "avatar_url", "avatar_mime", "avatar_object_key",
	"avatar_source_meta",
	"bio", "bio_source", "bio_source_url", "bio_updated_at", "bio_meta",
}

// UpdateArtistProfile 更新艺术家资料。
func (s *Service) UpdateArtistProfile(ctx context.Context, id int64, fields map[string]any) (
	*model.ArtistProfile, error,
) {
	filtered := filterAllowedFields(fields, allowedArtistProfileUpdateFields)
	if len(filtered) == 0 {
		return nil, errors.New("未提供任何可更新的艺术家资料字段")
	}
	if _, hasBio := filtered["bio"]; hasBio {
		if rawSource, ok := filtered["bio_source"]; !ok || strings.TrimSpace(fmt.Sprint(rawSource)) == "" {
			filtered["bio_source"] = string(common.ArtistBioSourceManual)
		}
		if _, hasUpdatedAt := filtered["bio_updated_at"]; !hasUpdatedAt {
			filtered["bio_updated_at"] = time.Now()
		}
	}
	updated, err := model.AdminUpdateArtistProfile(ctx, id, filtered)
	if err != nil {
		return nil, err
	}
	s.invalidateCache(ctx, "api:/api/artist-profiles*", "api:/api/dashboard/top-artists*")
	return updated, nil
}

// DeleteArtistProfile 删除艺术家资料。
func (s *Service) DeleteArtistProfile(ctx context.Context, id int64) error {
	if err := model.AdminDeleteArtistProfile(ctx, id); err != nil {
		return fmt.Errorf("删除艺术家资料失败: %w", err)
	}
	s.invalidateCache(ctx, "api:/api/artist-profiles*", "api:/api/dashboard/top-artists*")
	return nil
}
