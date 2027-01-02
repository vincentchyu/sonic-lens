package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/vincentchyu/sonic-lens/core/log"
)

// parsePositiveID 将纯数字关键字解析为正整数 ID，用于在列表搜索中精准命中主键或外键。
func parsePositiveID(raw string) (int64, bool) {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// resolveSortExpr 基于严格白名单映射构造 ORDER BY 表达式，杜绝 SQL 注入。
func resolveSortExpr(allowed map[string]string, sortBy, sortOrder, defaultExpr string) string {
	col, ok := allowed[strings.TrimSpace(sortBy)]
	if !ok {
		return defaultExpr
	}
	dir := "DESC"
	if strings.EqualFold(strings.TrimSpace(sortOrder), "asc") {
		dir = "ASC"
	}
	return col + " " + dir + ", id DESC"
}

func normalizeAdminPage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// AdminAlbumFilter 定义专辑管理列表筛选条件。
type AdminAlbumFilter struct {
	Keyword      string
	SyncStatus   *int
	ReleaseType  string
	Genre        string
	MissingCover bool
	MissingGenre bool
	// NeoDBFilter 按 NeoDB 绑定状态快速筛选：bound=已绑定，unbound=未绑定，marked=已标记已听（本地 listened_marked_at 非空），unmarked=已绑定但未标记。
	// 空值或非法值不参与筛选。
	NeoDBFilter string
	SortBy      string
	SortOrder   string
	Limit       int
	Offset      int
}

var albumSortWhitelist = map[string]string{
	"id":           "id",
	"name":         "name",
	"artist":       "artist",
	"release_date": "release_date",
	"play_count":   "play_count",
	"sync_status":  "sync_status",
	"updated_at":   "updated_at",
	"created_at":   "created_at",
}

// AdminListAlbums 分页多维查询专辑列表。
func AdminListAlbums(ctx context.Context, filter AdminAlbumFilter) ([]*Album, int64, error) {
	limit, offset := normalizeAdminPage(filter.Limit, filter.Offset)
	q := GetDB().WithContext(ctx).Model(&Album{})
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			q = q.Where(
				"id = ? OR name LIKE ? OR artist LIKE ? OR name_subtitle LIKE ? OR genre LIKE ?", idVal, like, like,
				like, like,
			)
		} else {
			q = q.Where("name LIKE ? OR artist LIKE ? OR name_subtitle LIKE ? OR genre LIKE ?", like, like, like, like)
		}
	}
	if filter.SyncStatus != nil {
		q = q.Where("sync_status = ?", *filter.SyncStatus)
	}
	if rt := strings.TrimSpace(filter.ReleaseType); rt != "" {
		q = q.Where("release_type = ?", rt)
	}
	if g := strings.TrimSpace(filter.Genre); g != "" {
		q = q.Where("genre = ?", g)
	}
	if filter.MissingCover {
		q = q.Where("(cover_art_url = '' OR cover_art_url IS NULL) AND (cover_art_object_key = '' OR cover_art_object_key IS NULL)")
	}
	if filter.MissingGenre {
		q = q.Where("genre = '' OR genre IS NULL")
	}
	switch strings.TrimSpace(filter.NeoDBFilter) {
	case "bound":
		q = q.Where("EXISTS (SELECT 1 FROM album_neodb n WHERE n.album_id = album.id)")
	case "unbound":
		q = q.Where("NOT EXISTS (SELECT 1 FROM album_neodb n WHERE n.album_id = album.id)")
	case "marked":
		q = q.Where("EXISTS (SELECT 1 FROM album_neodb n WHERE n.album_id = album.id AND n.listened_marked_at IS NOT NULL)")
	case "unmarked":
		q = q.Where("EXISTS (SELECT 1 FROM album_neodb n WHERE n.album_id = album.id) AND NOT EXISTS (SELECT 1 FROM album_neodb n WHERE n.album_id = album.id AND n.listened_marked_at IS NOT NULL)")
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计专辑数量失败: %w", err)
	}
	orderExpr := resolveSortExpr(albumSortWhitelist, filter.SortBy, filter.SortOrder, "play_count DESC, id DESC")
	rows := make([]*Album, 0)
	if err := q.Order(orderExpr).Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询专辑列表失败: %w", err)
	}
	// 按页批量反查 NeoDB 绑定状态与专辑音眸数量，一次性回填瞬态展示字段，避免逐行查询的 N+1。
	attachAlbumNeoDBSummary(ctx, rows)
	attachAlbumInsightSummary(ctx, rows)
	return rows, total, nil
}

// attachAlbumNeoDBSummary 为本页专辑批量回填 NeoDB 绑定与已标记时间瞬态字段。
// 仅用于列表展示（neodb_bound / neodb_listened_marked_at），不参与专辑唯一身份与持久化。
func attachAlbumNeoDBSummary(ctx context.Context, rows []*Album) {
	if len(rows) == 0 {
		return
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r != nil && r.ID > 0 {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	type neoDBSummaryRow struct {
		AlbumID          int64      `gorm:"column:album_id"`
		ListenedMarkedAt *time.Time `gorm:"column:listened_marked_at"`
	}
	summaryRows := make([]neoDBSummaryRow, 0)
	if err := GetDB().WithContext(ctx).Model(&AlbumNeoDB{}).
		Select("album_id, listened_marked_at").
		Where("album_id IN ?", ids).
		Find(&summaryRows).Error; err != nil {
		// 回填失败不阻断列表主查询，仅丢失徽标展示。
		log.Warn(ctx, "批量回填专辑 NeoDB 绑定状态失败", zap.Error(err))
		return
	}
	byAlbumID := make(map[int64]neoDBSummaryRow, len(summaryRows))
	for _, s := range summaryRows {
		byAlbumID[s.AlbumID] = s
	}
	for _, r := range rows {
		if r == nil {
			continue
		}
		if s, ok := byAlbumID[r.ID]; ok {
			r.NeoDBBound = true
			r.NeoDBListenedMarkedAt = s.ListenedMarkedAt
		}
	}
}

// attachAlbumInsightSummary 为本页专辑批量回填未禁用专辑音眸的存在标记与数量。
// 仅走 album_id / is_disabled 索引单次 GROUP BY 查询，失败只记日志不阻断列表主查询。
func attachAlbumInsightSummary(ctx context.Context, rows []*Album) {
	if len(rows) == 0 {
		return
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r != nil && r.ID > 0 {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	type albumInsightCountRow struct {
		AlbumID int64 `gorm:"column:album_id"`
		Cnt     int   `gorm:"column:cnt"`
	}
	counts := make([]albumInsightCountRow, 0)
	if err := GetDB().WithContext(ctx).
		Model(&AlbumInsight{}).
		Select("album_id, COUNT(*) AS cnt").
		Where("album_id IN ? AND is_disabled = ?", ids, false).
		Group("album_id").
		Scan(&counts).Error; err != nil {
		log.Warn(ctx, "批量回填专辑音眸状态失败", zap.Error(err))
		return
	}
	countMap := make(map[int64]int, len(counts))
	for _, c := range counts {
		countMap[c.AlbumID] = c.Cnt
	}
	for _, r := range rows {
		if r == nil {
			continue
		}
		cnt := countMap[r.ID]
		r.InsightCount = cnt
		r.HasInsight = cnt > 0
	}
}

// AdminCreateAlbum 手工新建专辑记录并自动写入变更日志（由 AfterCreate Hook 触发）。
func AdminCreateAlbum(ctx context.Context, album *Album) error {
	if album == nil {
		return errors.New("album is nil")
	}
	return GetDB().WithContext(ctx).Create(album).Error
}

// isUnlockingAlbum 判断本次更新请求是否显式将 sync_status 从 4 解锁为非 4。
func isUnlockingAlbum(fields map[string]any) bool {
	raw, ok := fields["sync_status"]
	if !ok {
		return false
	}
	switch v := raw.(type) {
	case int:
		return v != 4
	case int64:
		return v != 4
	case float64:
		return int(v) != 4
	default:
		return false
	}
}

// AdminUpdateAlbumFields 按受控字段 map 更新专辑并触发 LibraryChangeLog。
func AdminUpdateAlbumFields(ctx context.Context, id int64, fields map[string]any) (*Album, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的专辑 ID 或空更新字段")
	}
	var updated Album
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			if err := tx.First(&updated, id).Error; err != nil {
				return err
			}
			if updated.SyncStatus == 4 && !isUnlockingAlbum(fields) {
				return errors.New("专辑已锁定 (sync_status=4)，请先解锁后再修改")
			}
			oldName := updated.Name
			oldSubtitle := updated.NameSubtitle
			if err := tx.Model(&updated).Updates(fields).Error; err != nil {
				return err
			}
			if err := tx.First(&updated, id).Error; err != nil {
				return err
			}
			nameChanged := updated.Name != oldName
			subtitleChanged := updated.NameSubtitle != oldSubtitle
			if nameChanged || subtitleChanged {
				return syncAlbumTracksMetadataTx(
					tx, updated.ID, nameChanged, subtitleChanged, updated.Name, updated.NameSubtitle,
				)
			}
			return nil
		},
	)
	if err != nil {
		return nil, fmt.Errorf("更新专辑 %d 失败: %w", id, err)
	}
	return &updated, nil
}

// syncAlbumTracksMetadataTx 在专辑名称或副标题变更时，同事务联动同步关联曲目的 album 与 album_subtitle。
// 遇到六元组唯一键冲突（uidx_t_aaastdntn）时记录中文告警并跳过该曲目，避免阻断事务或误覆盖已有记录。
func syncAlbumTracksMetadataTx(
	tx *gorm.DB,
	albumID int64,
	nameChanged, subtitleChanged bool,
	newName, newSubtitle string,
) error {
	var trackIDs []int64
	if err := tx.Model(&TrackAlbum{}).
		Where("album_id = ?", albumID).
		Distinct("track_id").
		Pluck("track_id", &trackIDs).Error; err != nil {
		return fmt.Errorf("查询专辑关联曲目 ID 失败: %w", err)
	}
	if len(trackIDs) == 0 {
		return nil
	}

	var tracks []Track
	if err := tx.Where("id IN ?", trackIDs).Order("id ASC").Find(&tracks).Error; err != nil {
		return fmt.Errorf("加载专辑关联曲目失败: %w", err)
	}

	ctx := tx.Statement.Context
	for i := range tracks {
		t := &tracks[i]
		targetAlbum := t.Album
		targetSubtitle := t.AlbumSubtitle
		trackUpdates := make(map[string]any, 2)
		if nameChanged && t.Album != newName {
			targetAlbum = newName
			trackUpdates["album"] = newName
		}
		if subtitleChanged && t.AlbumSubtitle != newSubtitle {
			targetSubtitle = newSubtitle
			trackUpdates["album_subtitle"] = newSubtitle
		}
		if len(trackUpdates) == 0 {
			continue
		}

		// 唯一键预检：(artist, album, album_subtitle, track, disc_number, track_number)
		conflictQuery := tx.Model(&Track{}).
			Where(
				"id <> ? AND artist = ? AND album = ? AND track = ? AND disc_number = ? AND track_number = ?",
				t.ID, t.Artist, targetAlbum, t.Track, t.DiscNumber, t.TrackNumber,
			)
		if targetSubtitle == "" {
			conflictQuery = conflictQuery.Where("(album_subtitle = '' OR album_subtitle IS NULL)")
		} else {
			conflictQuery = conflictQuery.Where("album_subtitle = ?", targetSubtitle)
		}
		var conflictCount int64
		if err := conflictQuery.Count(&conflictCount).Error; err != nil {
			return fmt.Errorf("检查曲目 %d 唯一键冲突失败: %w", t.ID, err)
		}
		if conflictCount > 0 {
			log.Warn(
				ctx, "同步专辑曲目元数据遇到唯一键冲突，已跳过",
				zap.Int64("album_id", albumID),
				zap.Int64("track_id", t.ID),
				zap.String("artist", t.Artist),
				zap.String("track", t.Track),
				zap.String("target_album", targetAlbum),
				zap.String("target_subtitle", targetSubtitle),
			)
			continue
		}

		// 传入 &t 触发 Track.AfterUpdate Hook，确保写入 library_change_log。
		if err := tx.Model(t).Updates(trackUpdates).Error; err != nil {
			return fmt.Errorf("同步曲目 %d 专辑元数据失败: %w", t.ID, err)
		}
	}
	return nil
}

// AdminTrackFilter 定义曲目管理列表筛选条件。
type AdminTrackFilter struct {
	Keyword      string
	Source       string
	Genre        string
	OrphanOnly   bool
	MissingGenre bool
	FavoriteOnly bool
	AlbumID      int64
	SortBy       string
	SortOrder    string
	Limit        int
	Offset       int
}

var trackSortWhitelist = map[string]string{
	"id":           "id",
	"track":        "track",
	"artist":       "artist",
	"album":        "album",
	"play_count":   "play_count",
	"track_number": "track_number",
	"disc_number":  "disc_number",
	"duration":     "duration",
	"created_at":   "created_at",
	"updated_at":   "updated_at",
}

// AdminTrackAlbumGroup 描述按专辑聚合后的曲目统计视图。
type AdminTrackAlbumGroup struct {
	AlbumArtist     string `gorm:"column:album_artist" json:"album_artist"`
	Album           string `gorm:"column:album" json:"album"`
	AlbumSubtitle   string `gorm:"column:album_subtitle" json:"album_subtitle"`
	TrackCount      int64  `gorm:"column:track_count" json:"track_count"`
	PlayCount       int64  `gorm:"column:play_count" json:"play_count"`
	FavCount        int64  `gorm:"column:fav_count" json:"fav_count"`
	LatestUpdatedAt string `gorm:"column:latest_updated_at" json:"latest_updated_at"`
}

var trackAlbumGroupSortWhitelist = map[string]string{
	"track_count": "track_count",
	"play_count":  "play_count",
	"album":       "album",
	"updated_at":  "latest_updated_at",
}

func applyAdminTrackFilters(q *gorm.DB, filter AdminTrackFilter) *gorm.DB {
	q = q.Where("merged_into_track_id = 0")
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			q = q.Where(
				"id = ? OR track LIKE ? OR artist LIKE ? OR album LIKE ? OR album_subtitle LIKE ? OR genre LIKE ?",
				idVal, like, like, like, like, like,
			)
		} else {
			q = q.Where(
				"track LIKE ? OR artist LIKE ? OR album LIKE ? OR album_subtitle LIKE ? OR genre LIKE ?", like, like,
				like, like, like,
			)
		}
	}
	if src := strings.TrimSpace(filter.Source); src != "" {
		q = q.Where("source = ?", src)
	}
	if g := strings.TrimSpace(filter.Genre); g != "" {
		q = q.Where("genre = ?", g)
	}
	if filter.MissingGenre {
		q = q.Where("genre = '' OR genre IS NULL")
	}
	if filter.FavoriteOnly {
		q = q.Where("is_apple_music_fav = 1 OR is_last_fm_fav = 1 OR is_listenbrainz_fav = 1")
	}
	if filter.OrphanOnly {
		q = q.Where("NOT EXISTS (SELECT 1 FROM track_album ta WHERE ta.track_id = track.id)")
	}
	if filter.AlbumID > 0 {
		q = q.Where(
			"EXISTS (SELECT 1 FROM track_album ta WHERE ta.track_id = track.id AND ta.album_id = ?)", filter.AlbumID,
		)
	}
	return q
}

// AdminListTracks 分页多维查询曲目列表。
func AdminListTracks(ctx context.Context, filter AdminTrackFilter) ([]*Track, int64, error) {
	limit, offset := normalizeAdminPage(filter.Limit, filter.Offset)
	q := applyAdminTrackFilters(GetDB().WithContext(ctx).Model(&Track{}), filter)

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计曲目数量失败: %w", err)
	}
	orderExpr := resolveSortExpr(trackSortWhitelist, filter.SortBy, filter.SortOrder, "play_count DESC, id DESC")
	rows := make([]*Track, 0)
	if err := q.Order(orderExpr).Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询曲目列表失败: %w", err)
	}
	return rows, total, nil
}

// AdminListTrackAlbumGroups 按 (归属艺人, 专辑, 副标题) 分页聚合曲目统计，便于集中排查整张未挂载专辑。
func AdminListTrackAlbumGroups(ctx context.Context, filter AdminTrackFilter) ([]*AdminTrackAlbumGroup, int64, error) {
	limit, offset := normalizeAdminPage(filter.Limit, filter.Offset)
	const ownerExpr = "COALESCE(NULLIF(TRIM(album_artist), ''), artist)"
	const subExpr = "COALESCE(album_subtitle, '')"

	grouped := applyAdminTrackFilters(GetDB().WithContext(ctx).Table("track"), filter).
		Select(
			ownerExpr + " AS album_artist, album, " + subExpr + " AS album_subtitle, " +
				"COUNT(*) AS track_count, COALESCE(SUM(play_count), 0) AS play_count, " +
				"SUM(CASE WHEN is_apple_music_fav = 1 OR is_last_fm_fav = 1 OR is_listenbrainz_fav = 1 THEN 1 ELSE 0 END) AS fav_count, " +
				"MAX(updated_at) AS latest_updated_at",
		).
		Group(ownerExpr + ", album, " + subExpr)

	var total int64
	if err := GetDB().WithContext(ctx).Table("(?) AS grouped_tracks", grouped).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计聚合专辑数量失败: %w", err)
	}

	col, ok := trackAlbumGroupSortWhitelist[strings.ToLower(strings.TrimSpace(filter.SortBy))]
	var orderExpr string
	if ok {
		dir := "DESC"
		if strings.EqualFold(strings.TrimSpace(filter.SortOrder), "asc") {
			dir = "ASC"
		}
		orderExpr = col + " " + dir + ", album_artist ASC, album ASC, album_subtitle ASC"
	} else {
		orderExpr = "track_count DESC, play_count DESC, album_artist ASC, album ASC, album_subtitle ASC"
	}
	rows := make([]*AdminTrackAlbumGroup, 0)
	if err := grouped.Order(orderExpr).Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("查询聚合专辑列表失败: %w", err)
	}
	return rows, total, nil
}

// AdminGetTrackByID 根据主键读取曲目。
func AdminGetTrackByID(ctx context.Context, id int64) (*Track, error) {
	var row Track
	if err := GetDB().WithContext(ctx).First(&row, id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// AdminCreateTrack 手工新建曲目记录。
func AdminCreateTrack(ctx context.Context, track *Track) error {
	if track == nil {
		return errors.New("track is nil")
	}
	if track.DiscNumber <= 0 {
		track.DiscNumber = 1
	}
	return GetDB().WithContext(ctx).Create(track).Error
}

// AdminUpdateTrackFields 按受控字段更新曲目，并在修改 music_brainz_id 时同步更新关联的 track_album.mb_recording_id。
func AdminUpdateTrackFields(ctx context.Context, id int64, fields map[string]any) (*Track, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的曲目 ID 或空更新字段")
	}
	var updated Track
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			if err := tx.First(&updated, id).Error; err != nil {
				return err
			}
			if err := tx.Model(&updated).Updates(fields).Error; err != nil {
				return err
			}
			if mbid, ok := fields["music_brainz_id"]; ok {
				if err := tx.Model(&TrackAlbum{}).Where("track_id = ?", id).Update(
					"mb_recording_id", mbid,
				).Error; err != nil {
					return err
				}
			}
			return tx.First(&updated, id).Error
		},
	)
	if err != nil {
		return nil, fmt.Errorf("更新曲目 %d 失败: %w", id, err)
	}
	return &updated, nil
}

// AdminBatchUpdateTracks 批量更新曲目受控字段（如统一流派/来源），并在包含 music_brainz_id 时同步 track_album。
func AdminBatchUpdateTracks(ctx context.Context, ids []int64, fields map[string]any) (int64, error) {
	if len(ids) == 0 || len(fields) == 0 {
		return 0, errors.New("ids 与更新字段不能为空")
	}
	var affected int64
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			res := tx.Model(&Track{}).Where("id IN ?", ids).Updates(fields)
			if res.Error != nil {
				return res.Error
			}
			affected = res.RowsAffected
			if mbid, ok := fields["music_brainz_id"]; ok {
				if err := tx.Model(&TrackAlbum{}).Where("track_id IN ?", ids).Update(
					"mb_recording_id", mbid,
				).Error; err != nil {
					return err
				}
			}
			return nil
		},
	)
	if err != nil {
		return 0, fmt.Errorf("批量更新曲目失败: %w", err)
	}
	return affected, nil
}

// AdminTrackAlbumRow 附带专辑与曲目展示名称的关联行。
type AdminTrackAlbumRow struct {
	ID                     int64  `gorm:"column:id" json:"id"`
	TrackID                int64  `gorm:"column:track_id" json:"track_id"`
	AlbumID                int64  `gorm:"column:album_id" json:"album_id"`
	DiscNumber             int8   `gorm:"column:disc_number" json:"disc_number"`
	TrackNumber            int8   `gorm:"column:track_number" json:"track_number"`
	Track                  string `gorm:"column:track" json:"track"`
	MusicBrainzRecordingID string `gorm:"column:mb_recording_id" json:"mb_recording_id"`
	TrackTitle             string `gorm:"column:track_title" json:"track_title"`
	TrackArtist            string `gorm:"column:track_artist" json:"track_artist"`
	AlbumName              string `gorm:"column:album_name" json:"album_name"`
	AlbumArtist            string `gorm:"column:album_artist" json:"album_artist"`
	CreatedAt              string `gorm:"column:created_at" json:"created_at"`
	UpdatedAt              string `gorm:"column:updated_at" json:"updated_at"`
	HasInsight             bool   `gorm:"-" json:"has_insight"`
	InsightCount           int    `gorm:"-" json:"insight_count"`
}

// AdminTrackAlbumOrder 描述一条曲目关联在专辑中的目标碟号与轨号。
type AdminTrackAlbumOrder struct {
	ID          int64 `json:"id"`
	DiscNumber  int8  `json:"disc_number"`
	TrackNumber int8  `json:"track_number"`
}

// AdminSaveTrackAlbumOrder 在专辑未进入精选维护/锁定状态时事务性保存完整曲目顺序。
func AdminSaveTrackAlbumOrder(ctx context.Context, albumID int64, orders []AdminTrackAlbumOrder) error {
	if albumID <= 0 {
		return errors.New("album_id 必须为正整数")
	}
	return InTx(
		ctx, func(tx *gorm.DB) error {
			var album struct {
				SyncStatus int `gorm:"column:sync_status"`
			}
			if err := tx.Table("album").Clauses(clause.Locking{Strength: "UPDATE"}).Select("sync_status").Where(
				"id = ?", albumID,
			).First(&album).Error; err != nil {
				return fmt.Errorf("读取专辑状态失败: %w", err)
			}
			if album.SyncStatus >= 3 {
				return errors.New("专辑已进入精选维护或锁定状态，不能调整曲目顺序")
			}

			var currentIDs []int64
			if err := tx.Model(&TrackAlbum{}).Where("album_id = ?", albumID).Pluck(
				"id", &currentIDs,
			).Error; err != nil {
				return fmt.Errorf("读取专辑曲目关联失败: %w", err)
			}
			if len(currentIDs) != len(orders) {
				return errors.New("曲目列表已变化，请刷新后重试")
			}
			current := make(map[int64]struct{}, len(currentIDs))
			for _, id := range currentIDs {
				current[id] = struct{}{}
			}
			seen := make(map[int64]struct{}, len(orders))
			for _, order := range orders {
				if order.ID <= 0 || order.DiscNumber <= 0 || order.TrackNumber <= 0 {
					return errors.New("曲目关联 ID、碟号和轨号必须为正整数")
				}
				if _, ok := current[order.ID]; !ok {
					return fmt.Errorf("曲目关联 %d 不属于专辑 %d", order.ID, albumID)
				}
				if _, ok := seen[order.ID]; ok {
					return fmt.Errorf("曲目关联 %d 重复", order.ID)
				}
				seen[order.ID] = struct{}{}
			}
			for _, order := range orders {
				if err := tx.Model(&TrackAlbum{}).Where("id = ? AND album_id = ?", order.ID, albumID).
					Updates(
						map[string]any{
							"disc_number": order.DiscNumber, "track_number": order.TrackNumber,
						},
					).Error; err != nil {
					return fmt.Errorf("保存曲目关联 %d 顺序失败: %w", order.ID, err)
				}
			}
			return appendLibraryChangeTx(tx, LibraryEntityAlbum, albumID, LibraryOpUpsert)
		},
	)
}

var trackAlbumSortWhitelist = map[string]string{
	"id":         "ta.id",
	"album_id":   "ta.album_id",
	"track_id":   "ta.track_id",
	"created_at": "ta.created_at",
	"updated_at": "ta.updated_at",
}

// AdminListTrackAlbums 按 album_id / track_id / keyword 联表分页检索曲目专辑关联。
func AdminListTrackAlbums(
	ctx context.Context, albumID, trackID int64, keyword string, limit, offset int, sortBy ...string,
) ([]AdminTrackAlbumRow, int64, error) {
	limit, offset = normalizeAdminPage(limit, offset)
	base := GetDB().WithContext(ctx).Table("track_album ta").
		Joins("LEFT JOIN track t ON t.id = ta.track_id").
		Joins("LEFT JOIN album a ON a.id = ta.album_id")
	if albumID > 0 {
		base = base.Where("ta.album_id = ?", albumID)
	}
	if trackID > 0 {
		base = base.Where("ta.track_id = ?", trackID)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		if idVal, ok := parsePositiveID(kw); ok {
			base = base.Where(
				"ta.id = ? OR ta.album_id = ? OR ta.track_id = ? OR ta.track LIKE ? OR t.track LIKE ? OR t.artist LIKE ? OR a.name LIKE ?",
				idVal, idVal, idVal, like, like, like, like,
			)
		} else {
			base = base.Where(
				"ta.track LIKE ? OR t.track LIKE ? OR t.artist LIKE ? OR a.name LIKE ?", like, like, like, like,
			)
		}
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计曲目专辑关联失败: %w", err)
	}
	orderExpr := "ta.album_id DESC, ta.disc_number ASC, ta.track_number ASC, ta.id ASC"
	if len(sortBy) > 0 {
		sb := strings.TrimSpace(sortBy[0])
		so := "DESC"
		if len(sortBy) > 1 && strings.EqualFold(strings.TrimSpace(sortBy[1]), "asc") {
			so = "ASC"
		}
		if col, ok := trackAlbumSortWhitelist[sb]; ok {
			orderExpr = col + " " + so + ", ta.id DESC"
		}
	}
	rows := make([]AdminTrackAlbumRow, 0)
	err := base.Select(
		`
		ta.id, ta.track_id, ta.album_id, ta.disc_number, ta.track_number,
		ta.track, ta.mb_recording_id,
		COALESCE(t.track, '') AS track_title,
		COALESCE(t.artist, '') AS track_artist,
		COALESCE(a.name, '') AS album_name,
		COALESCE(a.artist, '') AS album_artist,
		ta.created_at, ta.updated_at
	`,
	).Order(orderExpr).
		Limit(limit).Offset(offset).Scan(&rows).Error
	if err != nil {
		return nil, 0, fmt.Errorf("查询曲目专辑关联列表失败: %w", err)
	}
	if err := fillAdminTrackAlbumInsightMeta(ctx, rows); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// fillAdminTrackAlbumInsightMeta 批量按 track_id 聚合未禁用的音眸数量，避免列表页 N+1 查询。
func fillAdminTrackAlbumInsightMeta(ctx context.Context, rows []AdminTrackAlbumRow) error {
	if len(rows) == 0 {
		return nil
	}
	trackIDSet := make(map[int64]struct{}, len(rows))
	trackIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		if row.TrackID <= 0 {
			continue
		}
		if _, exists := trackIDSet[row.TrackID]; exists {
			continue
		}
		trackIDSet[row.TrackID] = struct{}{}
		trackIDs = append(trackIDs, row.TrackID)
	}
	if len(trackIDs) == 0 {
		return nil
	}
	type insightCountRow struct {
		TrackID int64 `gorm:"column:track_id"`
		Cnt     int   `gorm:"column:cnt"`
	}
	var counts []insightCountRow
	err := GetDB().WithContext(ctx).
		Model(&TrackInsight{}).
		Select("track_id, COUNT(*) AS cnt").
		Where("track_id IN ? AND is_disabled = ?", trackIDs, false).
		Group("track_id").
		Scan(&counts).Error
	if err != nil {
		return fmt.Errorf("统计曲目音眸数量失败: %w", err)
	}
	countMap := make(map[int64]int, len(counts))
	for _, c := range counts {
		countMap[c.TrackID] = c.Cnt
	}
	for i := range rows {
		cnt := countMap[rows[i].TrackID]
		rows[i].InsightCount = cnt
		rows[i].HasInsight = cnt > 0
	}
	return nil
}

// AdminCreateTrackAlbum 新建曲目专辑关联。
func AdminCreateTrackAlbum(ctx context.Context, link *TrackAlbum) error {
	if link == nil || link.TrackID <= 0 || link.AlbumID <= 0 {
		return errors.New("track_id 与 album_id 必须为正整数")
	}
	if link.DiscNumber <= 0 {
		link.DiscNumber = 1
	}
	return InTx(
		ctx, func(tx *gorm.DB) error {
			if err := tx.Create(link).Error; err != nil {
				return err
			}
			return appendLibraryChangeTx(tx, LibraryEntityAlbum, link.AlbumID, LibraryOpUpsert)
		},
	)
}

// AdminUpdateTrackAlbum 更新曲目专辑关联位置或冗余字段，并在修改 mb_recording_id 时同步回写 track.music_brainz_id。
func AdminUpdateTrackAlbum(ctx context.Context, id int64, fields map[string]any) (*TrackAlbum, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的关联 ID 或空更新字段")
	}
	var updated TrackAlbum
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			if err := tx.First(&updated, id).Error; err != nil {
				return err
			}
			if err := tx.Model(&updated).Updates(fields).Error; err != nil {
				return err
			}
			if err := tx.First(&updated, id).Error; err != nil {
				return err
			}
			if mbid, ok := fields["mb_recording_id"]; ok && updated.TrackID > 0 {
				if err := tx.Model(&Track{}).Where("id = ?", updated.TrackID).Update(
					"music_brainz_id", mbid,
				).Error; err != nil {
					return err
				}
			}
			return appendLibraryChangeTx(tx, LibraryEntityAlbum, updated.AlbumID, LibraryOpUpsert)
		},
	)
	if err != nil {
		return nil, fmt.Errorf("更新曲目专辑关联 %d 失败: %w", id, err)
	}
	return &updated, nil
}

// AdminDeleteTrackAlbumByID 解除单条曲目专辑关联（Tier 2 关系表允许解绑）。
func AdminDeleteTrackAlbumByID(ctx context.Context, id int64) error {
	return InTx(
		ctx, func(tx *gorm.DB) error {
			var link TrackAlbum
			if err := tx.First(&link, id).Error; err != nil {
				return err
			}
			if err := tx.Delete(&link).Error; err != nil {
				return err
			}
			return appendLibraryChangeTx(tx, LibraryEntityAlbum, link.AlbumID, LibraryOpUpsert)
		},
	)
}

// GenreMergeReport 描述流派安全合并结果。
type GenreMergeReport struct {
	DryRun             bool   `json:"dry_run"`
	SourceID           int64  `json:"source_id"`
	TargetID           int64  `json:"target_id"`
	SourceName         string `json:"source_name"`
	TargetName         string `json:"target_name"`
	AlbumsUpdated      int64  `json:"albums_updated"`
	TracksUpdated      int64  `json:"tracks_updated"`
	PlayRecordsUpdated int64  `json:"play_records_updated"`
	MergedMark         string `json:"merged_mark,omitempty"`
}

// MergeGenres 在不物理 DELETE 源流派的前提下，将冗余流派引用合并至标准流派并归零源流派播放数。
// dryRun 为 true 时仅只读统计影响范围，不执行任何写库操作。
func MergeGenres(ctx context.Context, sourceID, targetID int64, dryRun bool) (*GenreMergeReport, error) {
	if sourceID <= 0 || targetID <= 0 || sourceID == targetID {
		return nil, errors.New("source_id 与 target_id 必须为不同的正整数")
	}
	var report *GenreMergeReport
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			var src, dst Genre
			if err := tx.First(&src, sourceID).Error; err != nil {
				return fmt.Errorf("查询源流派失败: %w", err)
			}
			if err := tx.First(&dst, targetID).Error; err != nil {
				return fmt.Errorf("查询目标流派失败: %w", err)
			}
			dstCanonical := cmp.Or(strings.TrimSpace(dst.Name), src.Name)
			mergedMark := fmt.Sprintf("merged_into:#%d %s", targetID, dstCanonical)
			report = &GenreMergeReport{
				DryRun:     dryRun,
				SourceID:   sourceID,
				TargetID:   targetID,
				SourceName: src.Name,
				TargetName: dst.Name,
				MergedMark: mergedMark,
			}

			if dryRun {
				if err := tx.Model(&Album{}).Where(
					"genre = ?", src.Name,
				).Count(&report.AlbumsUpdated).Error; err != nil {
					return err
				}
				if err := tx.Model(&Track{}).Where(
					"genre = ?", src.Name,
				).Count(&report.TracksUpdated).Error; err != nil {
					return err
				}
				if err := tx.Model(&TrackPlayRecord{}).Where(
					"genre = ?", src.Name,
				).Count(&report.PlayRecordsUpdated).Error; err != nil {
					return err
				}
				return nil
			}

			resA := tx.Model(&Album{}).Where("genre = ?", src.Name).Update("genre", dstCanonical)
			if resA.Error != nil {
				return resA.Error
			}
			report.AlbumsUpdated = resA.RowsAffected

			resT := tx.Model(&Track{}).Where("genre = ?", src.Name).Update("genre", dstCanonical)
			if resT.Error != nil {
				return resT.Error
			}
			report.TracksUpdated = resT.RowsAffected

			resP := tx.Model(&TrackPlayRecord{}).Where("genre = ?", src.Name).Update("genre", dstCanonical)
			if resP.Error != nil {
				return resP.Error
			}
			report.PlayRecordsUpdated = resP.RowsAffected

			// 严格遵守“只改不删”红线：源流派归零并在 extra 写入结构化合并重定向标记，
			// 同时把源流派名（及中文译名）追加进目标流派 aliases，确保 GenreCache 双向可查。
			srcExtra := SetGenreMergedInto(src.Extra, targetID, dstCanonical)
			if err := tx.Model(&Genre{}).Where("id = ?", sourceID).Updates(
				map[string]any{
					"play_count": 0,
					"extra":      srcExtra,
				},
			).Error; err != nil {
				return err
			}
			var aliasesToAdd []string
			if !strings.EqualFold(strings.TrimSpace(src.Name), dstCanonical) {
				aliasesToAdd = append(aliasesToAdd, src.Name)
			}
			if zh := strings.TrimSpace(src.NameZh); zh != "" && !strings.EqualFold(
				zh, dstCanonical,
			) && !strings.EqualFold(zh, strings.TrimSpace(dst.NameZh)) {
				aliasesToAdd = append(aliasesToAdd, zh)
			}
			dstUpdates := map[string]any{
				"play_count": dst.PlayCount + src.PlayCount,
			}
			if len(aliasesToAdd) > 0 {
				dstUpdates["extra"] = AppendGenreAlias(dst.Extra, aliasesToAdd...)
			}
			return tx.Model(&Genre{}).Where("id = ?", targetID).Updates(dstUpdates).Error
		},
	)
	if err != nil {
		return nil, fmt.Errorf("合并流派失败: %w", err)
	}
	return report, nil
}

// AdminCreateArtistProfile 新建艺术家资料。
func AdminCreateArtistProfile(ctx context.Context, p *ArtistProfile) error {
	if p == nil || strings.TrimSpace(p.ArtistName) == "" {
		return errors.New("artist_name 不能为空")
	}
	p.ArtistName = strings.TrimSpace(p.ArtistName)
	if strings.TrimSpace(p.NormalizedArtistKey) == "" {
		p.NormalizedArtistKey = NormalizeArtistProfileKey(p.ArtistName)
	}
	return GetDB().WithContext(ctx).Create(p).Error
}

// AdminUpdateArtistProfile 更新艺术家资料。
func AdminUpdateArtistProfile(ctx context.Context, id int64, fields map[string]any) (*ArtistProfile, error) {
	if id <= 0 || len(fields) == 0 {
		return nil, errors.New("无效的艺术家资料 ID 或空更新字段")
	}
	var updated ArtistProfile
	err := InTx(
		ctx, func(tx *gorm.DB) error {
			if err := tx.First(&updated, id).Error; err != nil {
				return err
			}
			if err := tx.Model(&updated).Updates(fields).Error; err != nil {
				return err
			}
			return tx.First(&updated, id).Error
		},
	)
	if err != nil {
		return nil, fmt.Errorf("更新艺术家资料 %d 失败: %w", id, err)
	}
	return &updated, nil
}

// AdminDeleteArtistProfile 删除艺术家资料（Tier 2 资料表）。
func AdminDeleteArtistProfile(ctx context.Context, id int64) error {
	return GetDB().WithContext(ctx).Delete(&ArtistProfile{}, id).Error
}
