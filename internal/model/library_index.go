package model

import (
	"context"
	"time"
)

// AlbumIndexRow 表示专辑列表页使用的轻量索引行
type AlbumIndexRow struct {
	ID                  int64     `json:"id"`
	Name                string    `json:"name"`
	NameSubtitle        string    `json:"name_subtitle"`
	Artist              string    `json:"artist"`
	ReleaseDate         string    `json:"release_date"`
	OriginalReleaseDate string    `json:"original_release_date"`
	CoverArtURL         string    `json:"cover_art_url"`
	CoverArtMime        string    `json:"cover_art_mime"`
	CoverArtObjectKey   string    `json:"cover_art_object_key"`
	HasInsight          bool      `json:"has_insight"`
	PlayCount           int       `json:"play_count"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// TrackIndexRow 表示曲目列表页使用的轻量索引行
type TrackIndexRow struct {
	ID                int64     `json:"id"`
	Artist            string    `json:"artist"`
	Album             string    `json:"album"`
	AlbumSubtitle     string    `json:"album_subtitle"`
	Track             string    `json:"track"`
	PlayCount         int       `json:"play_count"`
	TrackNumber       int8      `json:"track_number"`
	DiscNumber        int8      `json:"disc_number"`
	Duration          int64     `json:"duration"`
	IsAppleMusicFav   bool      `json:"is_apple_music_fav"`
	IsLastFmFav       bool      `json:"is_last_fm_fav"`
	IsListenBrainzFav bool      `json:"is_listenbrainz_fav"`
	HasInsight        bool      `json:"has_insight"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// LibrarySyncDelta 表示资料库索引同步增量
type LibrarySyncDelta struct {
	Albums          []*AlbumIndexRow
	Tracks          []*TrackIndexRow
	DeletedAlbumIDs []int64
	DeletedTrackIDs []int64
	Version         int64
}

// hydrateAlbumIndexHasInsight 一次性加载启用中的专辑音眸键并在内存中 O(1) 回填 HasInsight，
// 避免在 SQL 中使用带 OR 的相关子查询触发 MySQL 逐行扫表。
func hydrateAlbumIndexHasInsight(ctx context.Context, rows []*AlbumIndexRow) error {
	if len(rows) == 0 {
		return nil
	}
	var insights []struct {
		AlbumID int64  `gorm:"column:album_id"`
		Artist  string `gorm:"column:artist"`
		Album   string `gorm:"column:album"`
	}
	if err := GetDB().WithContext(ctx).
		Table("album_insight").
		Select("album_id, artist, album").
		Where("is_disabled = false").
		Find(&insights).Error; err != nil {
		return err
	}
	byAlbumID := make(map[int64]struct{}, len(insights))
	byIdentity := make(map[string]struct{})
	for _, ai := range insights {
		if ai.AlbumID > 0 {
			byAlbumID[ai.AlbumID] = struct{}{}
			continue
		}
		byIdentity[ai.Artist+"\x00"+ai.Album] = struct{}{}
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		if _, ok := byAlbumID[row.ID]; ok {
			row.HasInsight = true
			continue
		}
		if _, ok := byIdentity[row.Artist+"\x00"+row.Name]; ok {
			row.HasInsight = true
		}
	}
	return nil
}

// hydrateTrackIndexHasInsight 一次性加载启用中的曲目音眸键并在内存中 O(1) 回填 HasInsight，
// 消除原 SQL EXISTS (... OR (...)) 导致 MySQL 退化为 DEPENDENT SUBQUERY（1.6s+）。
func hydrateTrackIndexHasInsight(ctx context.Context, rows []*TrackIndexRow) error {
	if len(rows) == 0 {
		return nil
	}
	var insights []struct {
		TrackID int64  `gorm:"column:track_id"`
		Artist  string `gorm:"column:artist"`
		Album   string `gorm:"column:album"`
		Track   string `gorm:"column:track"`
	}
	if err := GetDB().WithContext(ctx).
		Table("track_insight").
		Select("track_id, artist, album, track").
		Where("is_disabled = false").
		Find(&insights).Error; err != nil {
		return err
	}
	byTrackID := make(map[int64]struct{}, len(insights))
	byIdentity := make(map[string]struct{})
	for _, ti := range insights {
		if ti.TrackID > 0 {
			byTrackID[ti.TrackID] = struct{}{}
			continue
		}
		byIdentity[ti.Artist+"\x00"+ti.Album+"\x00"+ti.Track] = struct{}{}
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		if _, ok := byTrackID[row.ID]; ok {
			row.HasInsight = true
			continue
		}
		if _, ok := byIdentity[row.Artist+"\x00"+row.Album+"\x00"+row.Track]; ok {
			row.HasInsight = true
		}
	}
	return nil
}

// GetAlbumIndexRows 获取专辑索引快照；当 since 非零时，仅返回自身或关联曲目有更新的专辑
func GetAlbumIndexRows(ctx context.Context, since time.Time) ([]*AlbumIndexRow, error) {
	var rows []*AlbumIndexRow

	query := GetDB().WithContext(ctx).
		Table("album AS a").
		Select(
			`a.id, a.name, a.name_subtitle, a.artist, a.release_date, a.original_release_date,
a.cover_art_url, a.cover_art_mime, a.cover_art_object_key,
a.play_count AS play_count,
a.created_at, a.updated_at`,
		)

	if !since.IsZero() {
		query = query.Where("a.updated_at >= ?", since)
	}

	err := query.Order("a.id ASC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if err := hydrateAlbumIndexHasInsight(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// GetAlbumIndexRowsByIDs 根据专辑 ID 批量获取索引行
func GetAlbumIndexRowsByIDs(ctx context.Context, ids []int64) ([]*AlbumIndexRow, error) {
	var rows []*AlbumIndexRow
	if len(ids) == 0 {
		return rows, nil
	}

	err := GetDB().WithContext(ctx).
		Table("album AS a").
		Select(
			`a.id, a.name, a.name_subtitle, a.artist, a.release_date, a.original_release_date,
a.cover_art_url, a.cover_art_mime, a.cover_art_object_key,
a.play_count AS play_count,
a.created_at, a.updated_at`,
		).
		Where("a.id IN ?", ids).
		Order("a.id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if err := hydrateAlbumIndexHasInsight(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// GetTrackIndexRows 获取曲目索引快照
func GetTrackIndexRows(ctx context.Context, since time.Time) ([]*TrackIndexRow, error) {
	var rows []*TrackIndexRow

	query := GetDB().WithContext(ctx).
		Table("track AS t").
		Select(
			`t.id, t.artist, t.album, t.album_subtitle, t.track, t.play_count, t.track_number, t.disc_number, t.duration,
t.is_apple_music_fav, t.is_last_fm_fav, t.is_listenbrainz_fav,
t.created_at, t.updated_at`,
		)
	if !since.IsZero() {
		query = query.Where("t.updated_at >= ?", since)
	}
	query = query.Where("t.merged_into_track_id = 0")

	err := query.Order("t.id ASC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if err := hydrateTrackIndexHasInsight(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// GetTrackIndexRowsByIDs 根据曲目 ID 批量获取索引行
func GetTrackIndexRowsByIDs(ctx context.Context, ids []int64) ([]*TrackIndexRow, error) {
	var rows []*TrackIndexRow
	if len(ids) == 0 {
		return rows, nil
	}

	err := GetDB().WithContext(ctx).
		Table("track AS t").
		Select(
			`t.id, t.artist, t.album, t.album_subtitle, t.track, t.play_count, t.track_number, t.disc_number, t.duration,
t.is_apple_music_fav, t.is_last_fm_fav, t.is_listenbrainz_fav,
t.created_at, t.updated_at`,
		).
		Where("t.id IN ? AND t.merged_into_track_id = 0", ids).
		Order("t.id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if err := hydrateTrackIndexHasInsight(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// GetLibrarySyncVersion 返回资料库同步游标，当前使用专辑/曲目最新 updated_at 的 Unix 秒值
func GetLibrarySyncDelta(ctx context.Context, sinceVersion int64) (*LibrarySyncDelta, error) {
	version, err := GetLatestLibraryChangeVersion(ctx)
	if err != nil {
		return nil, err
	}

	delta := &LibrarySyncDelta{
		Albums:          []*AlbumIndexRow{},
		Tracks:          []*TrackIndexRow{},
		DeletedAlbumIDs: []int64{},
		DeletedTrackIDs: []int64{},
		Version:         version,
	}

	if sinceVersion <= 0 {
		delta.Albums, err = GetAlbumIndexRows(ctx, time.Time{})
		if err != nil {
			return nil, err
		}
		delta.Tracks, err = GetTrackIndexRows(ctx, time.Time{})
		if err != nil {
			return nil, err
		}
		return delta, nil
	}

	changes, err := GetLibraryChangesSince(ctx, sinceVersion)
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return delta, nil
	}

	albumOps := make(map[int64]string)
	trackOps := make(map[int64]string)
	for _, change := range changes {
		switch change.EntityType {
		case LibraryEntityAlbum:
			albumOps[change.EntityID] = change.Operation
		case LibraryEntityTrack:
			trackOps[change.EntityID] = change.Operation
		}
	}

	var upsertAlbumIDs []int64
	for id, op := range albumOps {
		if op == LibraryOpDelete {
			delta.DeletedAlbumIDs = append(delta.DeletedAlbumIDs, id)
			continue
		}
		upsertAlbumIDs = append(upsertAlbumIDs, id)
	}

	var upsertTrackIDs []int64
	for id, op := range trackOps {
		if op == LibraryOpDelete {
			delta.DeletedTrackIDs = append(delta.DeletedTrackIDs, id)
			continue
		}
		upsertTrackIDs = append(upsertTrackIDs, id)
	}

	if len(upsertAlbumIDs) > 0 {
		delta.Albums, err = GetAlbumIndexRowsByIDs(ctx, upsertAlbumIDs)
		if err != nil {
			return nil, err
		}
	}
	if len(upsertTrackIDs) > 0 {
		delta.Tracks, err = GetTrackIndexRowsByIDs(ctx, upsertTrackIDs)
		if err != nil {
			return nil, err
		}
	}

	return delta, nil
}
