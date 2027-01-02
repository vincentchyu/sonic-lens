package model

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
)

const (
	PendingAlbumWorkItemStatusOpen           = "open"
	PendingAlbumWorkItemStatusMBSelected     = "mb_selected"
	PendingAlbumWorkItemStatusStaged         = "staged"
	PendingAlbumWorkItemStatusDeepMaintaning = "deep_maintaining"
	PendingAlbumWorkItemStatusApplying       = "applying"
	PendingAlbumWorkItemStatusCompleted      = "completed"
	PendingAlbumWorkItemStatusFailed         = "failed"
)

var pendingAlbumOpenStatuses = []string{
	PendingAlbumWorkItemStatusOpen,
	PendingAlbumWorkItemStatusMBSelected,
	PendingAlbumWorkItemStatusStaged,
	PendingAlbumWorkItemStatusDeepMaintaning,
	PendingAlbumWorkItemStatusApplying,
}

// PendingAlbumWorkItem 记录一次人工待归因专辑维护的冻结上下文。
type PendingAlbumWorkItem struct {
	ID                    int64      `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Artist                string     `gorm:"column:artist;type:varchar(255);not null;index:idx_pawi_identity_key" json:"artist"`
	Album                 string     `gorm:"column:album;type:varchar(255);not null;index:idx_pawi_identity_key" json:"album"`
	AlbumSubtitle         string     `gorm:"column:album_subtitle;type:varchar(255)" json:"album_subtitle"`
	AlbumArtist           string     `gorm:"column:album_artist;type:varchar(255)" json:"album_artist"`
	NormalizedIdentityKey string     `gorm:"column:normalized_identity_key;type:varchar(255);not null;index:idx_pawi_identity_key" json:"normalized_identity_key"`
	PlayRecordIDsJSON     string     `gorm:"column:play_record_ids_json;type:longtext" json:"play_record_ids_json"`
	FavoriteEventIDsJSON  string     `gorm:"column:favorite_event_ids_json;type:longtext" json:"favorite_event_ids_json"`
	SelectedReleaseMBID   int64      `gorm:"column:selected_release_mb_id;type:bigint;default:0" json:"selected_release_mb_id"`
	SelectedMBID          string     `gorm:"column:selected_mbid;type:varchar(255)" json:"selected_mbid"`
	StagingDraftJSON      string     `gorm:"column:staging_draft_json;type:longtext" json:"staging_draft_json"`
	Status                string     `gorm:"column:status;type:varchar(64);not null;default:'open';index:idx_pawi_status" json:"status"`
	ResolvedAlbumID       int64      `gorm:"column:resolved_album_id;type:bigint;default:0" json:"resolved_album_id"`
	LastError             string     `gorm:"column:last_error;type:text" json:"last_error"`
	CompletedAt           *time.Time `gorm:"column:completed_at;type:timestamp" json:"completed_at"`
	CreatedAt             time.Time  `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt             time.Time  `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
}

func (PendingAlbumWorkItem) TableName() string {
	return "pending_album_work_item"
}

// PendingAlbumGroup 描述待归因专辑列表中的聚合结果。
type PendingAlbumGroup struct {
	IdentityKey        string    `json:"identity_key"`
	Artist             string    `json:"artist"`
	Album              string    `json:"album"`
	AlbumSubtitle      string    `json:"album_subtitle"`
	AlbumArtist        string    `json:"album_artist"`
	PlayRecordCount    int       `json:"play_record_count"`
	FavoriteEventCount int       `json:"favorite_event_count"`
	Sources            []string  `json:"sources"`
	TrackNames         []string  `json:"track_names"`
	PlayRecordIDs      []int64   `json:"play_record_ids"`
	FavoriteEventIDs   []int64   `json:"favorite_event_ids"`
	EarliestPlayTime   time.Time `json:"earliest_play_time"`
	LatestPlayTime     time.Time `json:"latest_play_time"`
	LatestActivityTime time.Time `json:"latest_activity_time"`
	OpenWorkItemID     int64     `json:"open_work_item_id"`
	OpenWorkItemStatus string    `json:"open_work_item_status"`
}

// PendingAlbumContextTrack 描述同一待归因专辑下的上下文曲目摘要。
type PendingAlbumContextTrack struct {
	Track            string   `json:"track"`
	DiscNumber       int8     `json:"disc_number"`
	TrackNumber      int8     `json:"track_number"`
	Duration         int64    `json:"duration"`
	PlayRecordCount  int      `json:"play_record_count"`
	FavoriteCount    int      `json:"favorite_count"`
	Sources          []string `json:"sources"`
	PlayRecordIDs    []int64  `json:"play_record_ids"`
	FavoriteEventIDs []int64  `json:"favorite_event_ids"`
}

// PendingAlbumWorkItemDetail 返回工作项详情和冻结的上下文数据。
type PendingAlbumWorkItemDetail struct {
	WorkItem       *PendingAlbumWorkItem       `json:"work_item"`
	PlayRecords    []*TrackPlayRecord          `json:"play_records"`
	FavoriteEvents []*TrackFavoriteEvent       `json:"favorite_events"`
	ContextTracks  []*PendingAlbumContextTrack `json:"context_tracks"`
	LiveGroup      *PendingAlbumGroup          `json:"live_group,omitempty"`
	ContextStale   bool                        `json:"context_stale"`
}

func normalizePendingAlbumSearchText(value string) string {
	return strings.ToLower(common.ConversionSimplifiedFx(common.UnityFixAll(strings.TrimSpace(value))))
}

func normalizePendingAlbumIdentity(artist, albumArtist, album, albumSubtitle string) string {
	owner := cmp.Or(common.NormalizeAlbumArtist(albumArtist), strings.TrimSpace(artist))
	cleanAlbum, _ := common.ParseAlbumTitleAndReleaseType(album)
	return normalizePendingAlbumSearchText(owner) + "||" +
		normalizePendingAlbumSearchText(cleanAlbum) + "||" +
		normalizePendingAlbumSearchText(albumSubtitle)
}

func pendingAlbumTitleKey(album, albumSubtitle string) string {
	cleanAlbum, _ := common.ParseAlbumTitleAndReleaseType(album)
	return normalizePendingAlbumSearchText(cleanAlbum) + "||" +
		normalizePendingAlbumSearchText(albumSubtitle)
}

func matchesPendingAlbumGroupKeyword(group *PendingAlbumGroup, normalizedKeyword string) bool {
	if normalizedKeyword == "" {
		return true
	}
	if strings.Contains(group.IdentityKey, normalizedKeyword) {
		return true
	}
	for _, field := range []string{group.Artist, group.AlbumArtist, group.Album, group.AlbumSubtitle} {
		if strings.Contains(normalizePendingAlbumSearchText(field), normalizedKeyword) {
			return true
		}
	}
	return slices.ContainsFunc(
		group.TrackNames, func(title string) bool {
			return strings.Contains(normalizePendingAlbumSearchText(title), normalizedKeyword)
		},
	)
}

func comparePendingAlbumTimeDesc(a, b time.Time) int {
	switch {
	case a.After(b):
		return -1
	case a.Before(b):
		return 1
	default:
		return 0
	}
}

func encodeInt64Slice(values []int64) string {
	if len(values) == 0 {
		return "[]"
	}
	raw, _ := json.Marshal(values)
	return string(raw)
}

func decodeInt64Slice(raw string) ([]int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var values []int64
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, err
	}
	return values, nil
}

func sameInt64SliceSet(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	left := append([]int64(nil), a...)
	right := append([]int64(nil), b...)
	slices.Sort(left)
	slices.Sort(right)
	return slices.Equal(left, right)
}

// PendingAlbumGroupQueryOptions 定义待归因专辑分组的查询、搜索、排序与分页条件。
type PendingAlbumGroupQueryOptions struct {
	Limit   int    // 最大返回条数，0 表示不限制
	Offset  int    // 分页偏移量，小于 0 时按 0 处理
	Filter  string // 过滤模式：""/"all"（全部），"uncreated"（仅未建单），"created"（仅已建单）
	Keyword string // 分组级关键词（匹配艺术家、专辑名、版本副标题或组内曲名）
	Sort    string // 排序方式："priority"（默认点赞优先），"latest_play"（最近活跃/播放），"play_count"（播放次数）
}

func listPendingAlbumPlayRecords(ctx context.Context) ([]*TrackPlayRecord, error) {
	var records []*TrackPlayRecord
	err := GetDB().WithContext(ctx).
		Select("id, artist, album_artist, album, album_subtitle, track, source, play_time, genre, release_type").
		Where("library_applied = ?", false).
		Order("play_time DESC, id DESC").
		Find(&records).Error
	return records, err
}

func listPendingAlbumFavoriteEvents(ctx context.Context) ([]*TrackFavoriteEvent, error) {
	var events []*TrackFavoriteEvent
	err := GetDB().WithContext(ctx).
		Select("id, artist, album_artist, album, album_subtitle, track, source, created_at").
		Where("applied = ?", false).
		Where(
			"resolution_status IN ?", []string{
				TrackFavoriteEventResolutionPending,
				TrackFavoriteEventResolutionUnresolved,
				TrackFavoriteEventResolutionAmbiguous,
			},
		).
		Order("created_at DESC, id DESC").
		Find(&events).Error
	return events, err
}

func getPendingAlbumGroupByIdentity(ctx context.Context, identityKey string) (*PendingAlbumGroup, error) {
	groups, err := GetPendingAlbumGroups(ctx, 0)
	if err != nil {
		return nil, err
	}
	for _, group := range groups {
		if group.IdentityKey == identityKey {
			return group, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func getOpenPendingAlbumWorkItemsByKeys(ctx context.Context, keys []string) (map[string]*PendingAlbumWorkItem, error) {
	if len(keys) == 0 {
		return map[string]*PendingAlbumWorkItem{}, nil
	}

	results := make(map[string]*PendingAlbumWorkItem, len(keys))
	const chunkSize = 200 // 每批最多查询 200 个 key，规避 SQLite 等占位符上限并保护数据库性能

	for i := 0; i < len(keys); i += chunkSize {
		end := i + chunkSize
		if end > len(keys) {
			end = len(keys)
		}
		chunk := keys[i:end]

		var rows []*PendingAlbumWorkItem
		if err := GetDB().WithContext(ctx).
			Where("normalized_identity_key IN ?", chunk).
			Where("status IN ?", pendingAlbumOpenStatuses).
			Order("id DESC").
			Find(&rows).Error; err != nil {
			return nil, err
		}

		for _, row := range rows {
			if _, ok := results[row.NormalizedIdentityKey]; ok {
				continue
			}
			results[row.NormalizedIdentityKey] = row
		}
	}

	return results, nil
}

// GetPendingAlbumGroupsPageWithOptions 按指定过滤、搜索、排序与分页选项获取待归因专辑分组列表及匹配总数。
func GetPendingAlbumGroupsPageWithOptions(
	ctx context.Context, opts PendingAlbumGroupQueryOptions,
) ([]*PendingAlbumGroup, int64, error) {
	playRecords, err := listPendingAlbumPlayRecords(ctx)
	if err != nil {
		return nil, 0, err
	}
	favoriteEvents, err := listPendingAlbumFavoriteEvents(ctx)
	if err != nil {
		return nil, 0, err
	}

	groupMap := make(map[string]*PendingAlbumGroup)
	playRecordIDSets := make(map[string]map[int64]struct{})
	favoriteEventIDSets := make(map[string]map[int64]struct{})
	favoriteIntentSets := make(map[string]map[string]struct{})
	trackNameMaps := make(map[string]map[string]string)
	sourceSets := make(map[string]map[string]struct{})

	getGroup := func(key, artist, albumArtist, album, albumSubtitle string) *PendingAlbumGroup {
		group, ok := groupMap[key]
		if ok {
			if group.AlbumSubtitle == "" && albumSubtitle != "" {
				group.AlbumSubtitle = albumSubtitle
			}
			if group.AlbumArtist != common.CompilationAlbumArtist && albumArtist == common.CompilationAlbumArtist {
				group.AlbumArtist = common.CompilationAlbumArtist
			}
			return group
		}
		group = &PendingAlbumGroup{
			IdentityKey:   key,
			Artist:        artist,
			AlbumArtist:   albumArtist,
			Album:         album,
			AlbumSubtitle: albumSubtitle,
		}
		groupMap[key] = group
		playRecordIDSets[key] = make(map[int64]struct{})
		favoriteEventIDSets[key] = make(map[int64]struct{})
		favoriteIntentSets[key] = make(map[string]struct{})
		trackNameMaps[key] = make(map[string]string)
		sourceSets[key] = make(map[string]struct{})
		return group
	}

	// 第一遍扫描：识别已有明确合辑信号（群星 / Various Artists）的专辑，用于归并早期云播放缺失回退流水。
	compilationAlbumKeys := make(map[string]bool)
	for _, record := range playRecords {
		if common.IsCompilationAlbumArtist(record.AlbumArtist) {
			compilationAlbumKeys[pendingAlbumTitleKey(record.Album, record.AlbumSubtitle)] = true
		}
	}
	for _, event := range favoriteEvents {
		if common.IsCompilationAlbumArtist(event.AlbumArtist) {
			compilationAlbumKeys[pendingAlbumTitleKey(event.Album, event.AlbumSubtitle)] = true
		}
	}

	resolveEffectiveAlbumArtist := func(artist, albumArtist, album, albumSubtitle string) string {
		normAlbumArtist := common.NormalizeAlbumArtist(albumArtist)
		if compilationAlbumKeys[pendingAlbumTitleKey(album, albumSubtitle)] {
			if normAlbumArtist == "" || normalizePendingAlbumSearchText(normAlbumArtist) == normalizePendingAlbumSearchText(artist) {
				return common.CompilationAlbumArtist
			}
		}
		return normAlbumArtist
	}

	addTrackName := func(key, rawTitle string) {
		title := strings.TrimSpace(rawTitle)
		if title == "" {
			return
		}
		normTitle := cmp.Or(normalizePendingAlbumSearchText(title), title)
		if _, exists := trackNameMaps[key][normTitle]; !exists {
			trackNameMaps[key][normTitle] = title
		}
	}

	resolvePendingGroupAlbum := func(effectiveAlbumArtist, rawAlbum string) string {
		if res, ok := common.ResolveAlbumAlias(
			effectiveAlbumArtist, rawAlbum,
		); ok && strings.TrimSpace(res.CanonicalTitle) != "" {
			return strings.TrimSpace(res.CanonicalTitle)
		}
		return rawAlbum
	}

	for _, record := range playRecords {
		effectiveAlbumArtist := resolveEffectiveAlbumArtist(
			record.Artist, record.AlbumArtist, record.Album, record.AlbumSubtitle,
		)
		groupAlbum := resolvePendingGroupAlbum(effectiveAlbumArtist, record.Album)
		key := normalizePendingAlbumIdentity(record.Artist, effectiveAlbumArtist, groupAlbum, record.AlbumSubtitle)
		group := getGroup(key, record.Artist, effectiveAlbumArtist, groupAlbum, record.AlbumSubtitle)
		if _, exists := playRecordIDSets[key][record.ID]; !exists {
			playRecordIDSets[key][record.ID] = struct{}{}
			group.PlayRecordCount++
			group.PlayRecordIDs = append(group.PlayRecordIDs, record.ID)
		}
		if group.LatestPlayTime.IsZero() || record.PlayTime.After(group.LatestPlayTime) {
			group.LatestPlayTime = record.PlayTime
		}
		if group.EarliestPlayTime.IsZero() || record.PlayTime.Before(group.EarliestPlayTime) {
			group.EarliestPlayTime = record.PlayTime
		}
		if group.LatestActivityTime.IsZero() || record.PlayTime.After(group.LatestActivityTime) {
			group.LatestActivityTime = record.PlayTime
		}
		if record.Source != "" {
			sourceSets[key][record.Source] = struct{}{}
		}
		addTrackName(key, record.Track)
	}

	for _, event := range favoriteEvents {
		effectiveAlbumArtist := resolveEffectiveAlbumArtist(
			event.Artist, event.AlbumArtist, event.Album, event.AlbumSubtitle,
		)
		groupAlbum := resolvePendingGroupAlbum(effectiveAlbumArtist, event.Album)
		key := normalizePendingAlbumIdentity(event.Artist, effectiveAlbumArtist, groupAlbum, event.AlbumSubtitle)
		group := getGroup(key, event.Artist, effectiveAlbumArtist, groupAlbum, event.AlbumSubtitle)
		if _, exists := favoriteEventIDSets[key][event.ID]; !exists {
			favoriteEventIDSets[key][event.ID] = struct{}{}
			// 保留全部事件 ID 供归因回填收口，展示计数按归一化收藏意图去重避免历史重复行虚高。
			group.FavoriteEventIDs = append(group.FavoriteEventIDs, event.ID)
			trackNumber, discNumber := normalizeTrackFavoriteEventPosition(event.TrackNumber, event.DiscNumber)
			cleanAlbum, _ := normalizeAlbumTitleForStorage(event.Album)
			intentKey := fmt.Sprintf(
				"%s\x00%t\x00%s\x00%s\x00%s\x00%s\x00%d\x00%d",
				event.Source,
				event.ProviderFavorite,
				normalizeTrackStorageText(event.Artist),
				cleanAlbum,
				normalizeTrackStorageText(event.AlbumSubtitle),
				normalizeTrackStorageText(event.Track),
				trackNumber,
				discNumber,
			)
			if _, dup := favoriteIntentSets[key][intentKey]; !dup {
				favoriteIntentSets[key][intentKey] = struct{}{}
				group.FavoriteEventCount++
			}
		}
		if !event.CreatedAt.IsZero() && (group.LatestActivityTime.IsZero() || event.CreatedAt.After(group.LatestActivityTime)) {
			group.LatestActivityTime = event.CreatedAt
		}
		if event.Source != "" {
			sourceSets[key][event.Source] = struct{}{}
		}
		addTrackName(key, event.Track)
	}

	keys := slices.Collect(maps.Keys(groupMap))
	openItems, err := getOpenPendingAlbumWorkItemsByKeys(ctx, keys)
	if err != nil {
		return nil, 0, err
	}

	filterMode := common.ParsePendingAlbumGroupFilter(opts.Filter)
	normalizedKeyword := normalizePendingAlbumSearchText(opts.Keyword)
	results := make([]*PendingAlbumGroup, 0, len(groupMap))
	for _, key := range keys {
		group := groupMap[key]
		if len(group.PlayRecordIDs) == 0 && len(group.FavoriteEventIDs) == 0 {
			continue
		}
		if item := openItems[key]; item != nil {
			group.OpenWorkItemID = item.ID
			group.OpenWorkItemStatus = item.Status
		}

		// 先按建单状态过滤，再构建稳定排序后的来源与去重曲目摘要
		switch filterMode {
		case common.PendingAlbumGroupFilterUncreated:
			if group.OpenWorkItemID > 0 {
				continue
			}
		case common.PendingAlbumGroupFilterCreated:
			if group.OpenWorkItemID == 0 {
				continue
			}
		}

		group.Sources = slices.Sorted(maps.Keys(sourceSets[key]))
		group.TrackNames = slices.Sorted(maps.Values(trackNameMaps[key]))
		if !matchesPendingAlbumGroupKeyword(group, normalizedKeyword) {
			continue
		}

		results = append(results, group)
	}

	sortMode := common.ParsePendingAlbumGroupSort(opts.Sort)
	slices.SortFunc(
		results, func(a, b *PendingAlbumGroup) int {
			switch sortMode {
			case common.PendingAlbumGroupSortLatestPlay:
				return cmp.Or(
					comparePendingAlbumTimeDesc(a.LatestActivityTime, b.LatestActivityTime),
					comparePendingAlbumTimeDesc(a.LatestPlayTime, b.LatestPlayTime),
					cmp.Compare(len(b.PlayRecordIDs), len(a.PlayRecordIDs)),
					cmp.Compare(b.FavoriteEventCount, a.FavoriteEventCount),
					cmp.Compare(a.IdentityKey, b.IdentityKey),
				)
			case common.PendingAlbumGroupSortPlayCount:
				return cmp.Or(
					cmp.Compare(len(b.PlayRecordIDs), len(a.PlayRecordIDs)),
					cmp.Compare(b.FavoriteEventCount, a.FavoriteEventCount),
					comparePendingAlbumTimeDesc(a.LatestActivityTime, b.LatestActivityTime),
					cmp.Compare(a.IdentityKey, b.IdentityKey),
				)
			case common.PendingAlbumGroupSortTrackCount:
				return cmp.Or(
					cmp.Compare(len(b.TrackNames), len(a.TrackNames)),
					cmp.Compare(len(b.PlayRecordIDs), len(a.PlayRecordIDs)),
					cmp.Compare(b.FavoriteEventCount, a.FavoriteEventCount),
					comparePendingAlbumTimeDesc(a.LatestActivityTime, b.LatestActivityTime),
					cmp.Compare(a.IdentityKey, b.IdentityKey),
				)
			default:
				return cmp.Or(
					cmp.Compare(b.FavoriteEventCount, a.FavoriteEventCount),
					cmp.Compare(len(b.PlayRecordIDs), len(a.PlayRecordIDs)),
					comparePendingAlbumTimeDesc(a.LatestPlayTime, b.LatestPlayTime),
					comparePendingAlbumTimeDesc(a.LatestActivityTime, b.LatestActivityTime),
					cmp.Compare(a.IdentityKey, b.IdentityKey),
				)
			}
		},
	)

	total := int64(len(results))
	offset := max(opts.Offset, 0)
	if offset >= len(results) {
		return []*PendingAlbumGroup{}, total, nil
	}
	results = results[offset:]
	if opts.Limit > 0 && len(results) > opts.Limit {
		results = results[:opts.Limit]
	}
	return results, total, nil
}

// GetPendingAlbumGroupsWithOptions 按指定过滤与分页选项获取待归因专辑分组列表。
func GetPendingAlbumGroupsWithOptions(ctx context.Context, opts PendingAlbumGroupQueryOptions) (
	[]*PendingAlbumGroup, error,
) {
	groups, _, err := GetPendingAlbumGroupsPageWithOptions(ctx, opts)
	return groups, err
}

// GetPendingAlbumGroups 获取按专辑维度聚合的待归因上下文列表。
func GetPendingAlbumGroups(ctx context.Context, limit int) ([]*PendingAlbumGroup, error) {
	return GetPendingAlbumGroupsWithOptions(ctx, PendingAlbumGroupQueryOptions{Limit: limit})
}

// ListPendingAlbumWorkItems 返回分页的工作项列表。
func ListPendingAlbumWorkItems(
	ctx context.Context, limit, offset int, keyword string, statusGroup string,
) ([]*PendingAlbumWorkItem, int64, error) {
	db := GetDB().WithContext(ctx).Model(&PendingAlbumWorkItem{})
	if keyword != "" {
		key := "%" + keyword + "%"
		db = db.Where("artist LIKE ? OR album LIKE ? OR album_artist LIKE ?", key, key, key)
	}

	if statusGroup == "completed" {
		db = db.Where("status = ? OR resolved_album_id > 0", PendingAlbumWorkItemStatusCompleted)
	} else if statusGroup == "open" || statusGroup == "working" {
		db = db.Where("status IN ? AND resolved_album_id = 0", pendingAlbumOpenStatuses)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []*PendingAlbumWorkItem
	err := db.Order("updated_at DESC, id DESC").Limit(limit).Offset(offset).Find(&items).Error
	return items, total, err
}

// CreateOrGetPendingAlbumWorkItem 根据 identity key 冻结当前上下文并返回工作项。
func CreateOrGetPendingAlbumWorkItem(ctx context.Context, identityKey string) (*PendingAlbumWorkItem, error) {
	groups, err := GetPendingAlbumGroups(ctx, 0)
	if err != nil {
		return nil, err
	}

	var selected *PendingAlbumGroup
	for _, group := range groups {
		if group.IdentityKey == identityKey {
			selected = group
			break
		}
	}
	if selected == nil {
		return nil, gorm.ErrRecordNotFound
	}
	if selected.OpenWorkItemID > 0 {
		return GetPendingAlbumWorkItemByID(ctx, selected.OpenWorkItemID)
	}

	item := &PendingAlbumWorkItem{
		Artist:                selected.Artist,
		Album:                 selected.Album,
		AlbumSubtitle:         selected.AlbumSubtitle,
		AlbumArtist:           selected.AlbumArtist,
		NormalizedIdentityKey: selected.IdentityKey,
		PlayRecordIDsJSON:     encodeInt64Slice(selected.PlayRecordIDs),
		FavoriteEventIDsJSON:  encodeInt64Slice(selected.FavoriteEventIDs),
		Status:                PendingAlbumWorkItemStatusOpen,
	}
	if err := GetDB().WithContext(ctx).Create(item).Error; err != nil {
		return nil, err
	}
	return item, nil
}

// GetPendingAlbumWorkItemByID 获取单个工作项。
func GetPendingAlbumWorkItemByID(ctx context.Context, id int64) (*PendingAlbumWorkItem, error) {
	var item PendingAlbumWorkItem
	if err := GetDB().WithContext(ctx).First(&item, id).Error; err != nil {
		return nil, err
	}
	if item.ResolvedAlbumID > 0 && item.Status != PendingAlbumWorkItemStatusCompleted {
		item.Status = PendingAlbumWorkItemStatusCompleted
		_ = GetDB().WithContext(ctx).Model(&PendingAlbumWorkItem{}).Where("id = ?", item.ID).Update(
			"status", PendingAlbumWorkItemStatusCompleted,
		).Error
	}
	return &item, nil
}

// UpdatePendingAlbumWorkItemSelection 更新工作项绑定的 MB 候选。
func UpdatePendingAlbumWorkItemSelection(ctx context.Context, workItemID, releaseMBID int64, mbid string) error {
	var item PendingAlbumWorkItem
	if err := GetDB().WithContext(ctx).First(&item, workItemID).Error; err != nil {
		return err
	}
	if item.Status == PendingAlbumWorkItemStatusCompleted || item.ResolvedAlbumID > 0 {
		return errors.New("已完成归因落库的工作项已挂载稳定专辑，不允许重新修改候选版本")
	}
	status := PendingAlbumWorkItemStatusOpen
	if strings.TrimSpace(mbid) != "" {
		status = PendingAlbumWorkItemStatusMBSelected
	}
	return GetDB().WithContext(ctx).
		Model(&PendingAlbumWorkItem{}).
		Where("id = ?", workItemID).
		Updates(
			map[string]interface{}{
				"selected_release_mb_id": releaseMBID,
				"selected_mbid":          mbid,
				"status":                 status,
				"last_error":             "",
			},
		).Error
}

// SavePendingAlbumWorkItemStagingDraft 保存工作项的预审草稿并推进到 staged 状态。
func SavePendingAlbumWorkItemStagingDraft(
	ctx context.Context, workItemID, releaseMBID int64, mbid, draftJSON string,
) error {
	var item PendingAlbumWorkItem
	if err := GetDB().WithContext(ctx).First(&item, workItemID).Error; err != nil {
		return err
	}
	if item.Status == PendingAlbumWorkItemStatusCompleted || item.ResolvedAlbumID > 0 {
		return errors.New("已完成归因落库的工作项已挂载稳定专辑，不允许保存预审草稿")
	}
	return GetDB().WithContext(ctx).
		Model(&PendingAlbumWorkItem{}).
		Where("id = ?", workItemID).
		Updates(
			map[string]interface{}{
				"selected_release_mb_id": releaseMBID,
				"selected_mbid":          mbid,
				"staging_draft_json":     draftJSON,
				"status":                 PendingAlbumWorkItemStatusStaged,
				"last_error":             "",
			},
		).Error
}

// GetPendingAlbumWorkItemByResolvedAlbumID 根据绑定的正式专辑 ID 获取工作项。
func GetPendingAlbumWorkItemByResolvedAlbumID(ctx context.Context, albumID int64) (*PendingAlbumWorkItem, error) {
	if albumID <= 0 {
		return nil, errors.New("invalid album id")
	}
	var item PendingAlbumWorkItem
	err := GetDB().WithContext(ctx).Where("resolved_album_id = ?", albumID).First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// SaveAlbumStagingDraftDB 为正式专辑保存草稿。
func SaveAlbumStagingDraftDB(ctx context.Context, albumID, releaseMBID int64, mbid, draftJSON string) error {
	if albumID <= 0 {
		return errors.New("invalid album id")
	}
	item, err := GetPendingAlbumWorkItemByResolvedAlbumID(ctx, albumID)
	if err != nil || item == nil {
		album, getErr := GetAlbum(ctx, albumID)
		if getErr != nil || album == nil {
			return errors.New("album not found")
		}
		item = &PendingAlbumWorkItem{
			Artist:                album.Artist,
			Album:                 album.Name,
			AlbumSubtitle:         album.NameSubtitle,
			AlbumArtist:           album.Artist,
			NormalizedIdentityKey: fmt.Sprintf("%s||%s||%s", album.Artist, album.Name, album.NameSubtitle),
			ResolvedAlbumID:       albumID,
			Status:                PendingAlbumWorkItemStatusCompleted,
		}
		if createErr := GetDB().WithContext(ctx).Create(item).Error; createErr != nil {
			return createErr
		}
	}
	return GetDB().WithContext(ctx).
		Model(&PendingAlbumWorkItem{}).
		Where("id = ?", item.ID).
		Updates(
			map[string]interface{}{
				"selected_release_mb_id": releaseMBID,
				"selected_mbid":          mbid,
				"staging_draft_json":     draftJSON,
			},
		).Error
}

// UpdatePendingAlbumWorkItemProgress 更新工作项过程状态。
func UpdatePendingAlbumWorkItemProgress(
	ctx context.Context, workItemID int64, status string, resolvedAlbumID int64, lastError string,
) error {
	fields := map[string]interface{}{
		"status":     status,
		"last_error": lastError,
	}
	if resolvedAlbumID > 0 {
		fields["resolved_album_id"] = resolvedAlbumID
	}
	if status == PendingAlbumWorkItemStatusCompleted {
		now := time.Now()
		fields["completed_at"] = &now
	}
	return GetDB().WithContext(ctx).Model(&PendingAlbumWorkItem{}).Where("id = ?", workItemID).Updates(fields).Error
}

// GetTrackPlayRecordsByIDs 获取一组播放流水。
func GetTrackPlayRecordsByIDs(ctx context.Context, ids []int64) ([]*TrackPlayRecord, error) {
	return GetTrackPlayRecordsByIDsTx(GetDB().WithContext(ctx), ids)
}

// GetTrackPlayRecordsByIDsTx 在事务内获取一组播放流水。
func GetTrackPlayRecordsByIDsTx(tx *gorm.DB, ids []int64) ([]*TrackPlayRecord, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var records []*TrackPlayRecord
	err := tx.Where("id IN ?", ids).Order("play_time ASC, id ASC").Find(&records).Error
	return records, err
}

// GetTrackFavoriteEventsByIDs 获取一组收藏事件。
func GetTrackFavoriteEventsByIDs(ctx context.Context, ids []int64) ([]*TrackFavoriteEvent, error) {
	return GetTrackFavoriteEventsByIDsTx(GetDB().WithContext(ctx), ids)
}

// GetTrackFavoriteEventsByIDsTx 在事务内获取一组收藏事件。
func GetTrackFavoriteEventsByIDsTx(tx *gorm.DB, ids []int64) ([]*TrackFavoriteEvent, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var events []*TrackFavoriteEvent
	err := tx.Where("id IN ?", ids).Order("created_at ASC, id ASC").Find(&events).Error
	return events, err
}

// GetPendingAlbumWorkItemDetail 返回工作项详情和冻结上下文。
func GetPendingAlbumWorkItemDetail(ctx context.Context, workItemID int64) (*PendingAlbumWorkItemDetail, error) {
	item, err := GetPendingAlbumWorkItemByID(ctx, workItemID)
	if err != nil {
		return nil, err
	}
	playRecordIDs, err := decodeInt64Slice(item.PlayRecordIDsJSON)
	if err != nil {
		return nil, err
	}
	favoriteEventIDs, err := decodeInt64Slice(item.FavoriteEventIDsJSON)
	if err != nil {
		return nil, err
	}

	playRecords, err := GetTrackPlayRecordsByIDs(ctx, playRecordIDs)
	if err != nil {
		return nil, err
	}
	favoriteEvents, err := GetTrackFavoriteEventsByIDs(ctx, favoriteEventIDs)
	if err != nil {
		return nil, err
	}

	liveGroup := (*PendingAlbumGroup)(nil)
	contextStale := false
	if item.Status != PendingAlbumWorkItemStatusCompleted {
		liveGroup, err = getPendingAlbumGroupByIdentity(ctx, item.NormalizedIdentityKey)
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
			contextStale = len(playRecordIDs) > 0 || len(favoriteEventIDs) > 0
		} else {
			contextStale = !sameInt64SliceSet(
				playRecordIDs, liveGroup.PlayRecordIDs,
			) || !sameInt64SliceSet(favoriteEventIDs, liveGroup.FavoriteEventIDs)
		}
	}

	trackMap := make(map[string]*PendingAlbumContextTrack)
	for _, record := range playRecords {
		key := strings.TrimSpace(record.Track)
		entry, ok := trackMap[key]
		if !ok {
			entry = &PendingAlbumContextTrack{Track: record.Track}
			trackMap[key] = entry
		}
		entry.PlayRecordCount++
		if entry.DiscNumber <= 0 && record.DiscNumber > 0 {
			entry.DiscNumber = record.DiscNumber
		}
		if entry.TrackNumber <= 0 && record.TrackNumber > 0 {
			entry.TrackNumber = record.TrackNumber
		}
		if entry.Duration <= 0 && record.Duration > 0 {
			entry.Duration = record.Duration
		}
		entry.PlayRecordIDs = append(entry.PlayRecordIDs, record.ID)
		if record.Source != "" && !slices.Contains(entry.Sources, record.Source) {
			entry.Sources = append(entry.Sources, record.Source)
		}
	}
	for _, event := range favoriteEvents {
		key := strings.TrimSpace(event.Track)
		entry, ok := trackMap[key]
		if !ok {
			entry = &PendingAlbumContextTrack{Track: event.Track}
			trackMap[key] = entry
		}
		entry.FavoriteCount++
		if entry.DiscNumber <= 0 && event.DiscNumber > 0 {
			entry.DiscNumber = event.DiscNumber
		}
		if entry.TrackNumber <= 0 && event.TrackNumber > 0 {
			entry.TrackNumber = event.TrackNumber
		}
		entry.FavoriteEventIDs = append(entry.FavoriteEventIDs, event.ID)
		if event.Source != "" && !slices.Contains(entry.Sources, event.Source) {
			entry.Sources = append(entry.Sources, event.Source)
		}
	}

	contextTracks := make([]*PendingAlbumContextTrack, 0, len(trackMap))
	for _, entry := range trackMap {
		slices.Sort(entry.Sources)
		contextTracks = append(contextTracks, entry)
	}
	slices.SortFunc(
		contextTracks, func(a, b *PendingAlbumContextTrack) int {
			if a.PlayRecordCount == b.PlayRecordCount {
				return strings.Compare(a.Track, b.Track)
			}
			if a.PlayRecordCount > b.PlayRecordCount {
				return -1
			}
			return 1
		},
	)

	return &PendingAlbumWorkItemDetail{
		WorkItem:       item,
		PlayRecords:    playRecords,
		FavoriteEvents: favoriteEvents,
		ContextTracks:  contextTracks,
		LiveGroup:      liveGroup,
		ContextStale:   contextStale,
	}, nil
}

// RefreshPendingAlbumWorkItemContext 用当前实时列表重置工作项的冻结上下文。
func RefreshPendingAlbumWorkItemContext(ctx context.Context, workItemID int64) (*PendingAlbumWorkItem, error) {
	item, err := GetPendingAlbumWorkItemByID(ctx, workItemID)
	if err != nil {
		return nil, err
	}
	if item.Status == PendingAlbumWorkItemStatusCompleted {
		return nil, errors.New("completed work item cannot refresh context")
	}
	if item.Status == PendingAlbumWorkItemStatusDeepMaintaning || item.Status == PendingAlbumWorkItemStatusApplying {
		return nil, errors.New("work item is busy and cannot refresh context")
	}

	liveGroup, err := getPendingAlbumGroupByIdentity(ctx, item.NormalizedIdentityKey)
	if err != nil {
		return nil, err
	}

	fields := map[string]interface{}{
		"artist":                  liveGroup.Artist,
		"album":                   liveGroup.Album,
		"album_subtitle":          liveGroup.AlbumSubtitle,
		"album_artist":            liveGroup.AlbumArtist,
		"normalized_identity_key": liveGroup.IdentityKey,
		"play_record_ids_json":    encodeInt64Slice(liveGroup.PlayRecordIDs),
		"favorite_event_ids_json": encodeInt64Slice(liveGroup.FavoriteEventIDs),
		"last_error":              "",
	}
	if err := GetDB().WithContext(ctx).Model(&PendingAlbumWorkItem{}).Where(
		"id = ?", workItemID,
	).Updates(fields).Error; err != nil {
		return nil, err
	}
	return GetPendingAlbumWorkItemByID(ctx, workItemID)
}

// ResolveCanonicalAlbumForPendingContextTx 在事务内为待归因专辑选择唯一目标专辑。
func ResolveCanonicalAlbumForPendingContextTx(tx *gorm.DB, candidate *Album) (*Album, error) {
	if tx == nil || candidate == nil {
		return nil, errors.New("album candidate is nil")
	}

	working := *candidate
	if err := getOrCreateAlbumTx(tx, &working); err != nil {
		return nil, err
	}
	return &working, nil
}
