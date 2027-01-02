package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupAdminTestSchema(t *testing.T) func() {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			name_subtitle TEXT DEFAULT '',
			title_metadata TEXT,
			artist TEXT NOT NULL,
			release_date TEXT DEFAULT '',
			original_release_date TEXT DEFAULT '',
			genre TEXT DEFAULT '',
			country TEXT DEFAULT '',
			status TEXT DEFAULT '',
			packaging TEXT DEFAULT '',
			barcode TEXT DEFAULT '',
			total_discs INTEGER DEFAULT 1,
			disc_infos TEXT DEFAULT '',
			sync_status INTEGER DEFAULT 0,
			release_type TEXT DEFAULT '',
			cover_art_url TEXT DEFAULT '',
			cover_art_mime TEXT DEFAULT '',
			cover_art_object_key TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0,
			version INTEGER DEFAULT 1,
			album_artist TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			composer TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			source TEXT DEFAULT '',
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			merged_into_track_id INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			mb_recording_id TEXT DEFAULT '',
			track TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			genre TEXT DEFAULT '',
			album_id INTEGER DEFAULT 0,
			duration INTEGER DEFAULT 0,
			play_time DATETIME DEFAULT CURRENT_TIMESTAMP,
			scrobbled INTEGER DEFAULT 0,
			music_brainz_id TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			source TEXT DEFAULT 'Apple Music',
			release_type TEXT DEFAULT '',
			cover_art_path TEXT DEFAULT '',
			trace_id TEXT DEFAULT '',
			root_span_id TEXT DEFAULT '',
			trace_sampled INTEGER DEFAULT 0,
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT DEFAULT 'pending',
			resolution_confidence INTEGER DEFAULT 0,
			library_applied INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_favorite_event (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL,
			provider_favorite INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			music_brainz_id TEXT DEFAULT '',
			duration INTEGER DEFAULT 0,
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			resolved_track_id INTEGER DEFAULT 0,
			resolution_status TEXT DEFAULT 'pending',
			resolution_confidence INTEGER DEFAULT 0,
			applied INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			lyrics_original TEXT DEFAULT '',
			lyrics_source TEXT DEFAULT '',
			lang_code TEXT DEFAULT '',
			synced INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL,
			lyrics_translation TEXT DEFAULT '',
			analysis_summary TEXT DEFAULT '',
			analysis_by_section TEXT DEFAULT '',
			background_info TEXT DEFAULT '',
			era_context TEXT DEFAULT '',
			llm_provider TEXT DEFAULT '',
			lang_source TEXT DEFAULT '',
			lang_target TEXT DEFAULT '',
			metadata TEXT DEFAULT '',
			like_count INTEGER DEFAULT 0,
			dislike_count INTEGER DEFAULT 0,
			is_disabled INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			last_used_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			analysis_summary TEXT DEFAULT '',
			analysis_by_section TEXT DEFAULT '',
			background_info TEXT DEFAULT '',
			era_context TEXT DEFAULT '',
			llm_provider TEXT DEFAULT '',
			metadata TEXT DEFAULT '',
			like_count INTEGER DEFAULT 0,
			dislike_count INTEGER DEFAULT 0,
			is_disabled INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			last_used_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE release_mb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			mbid TEXT NOT NULL,
			name TEXT NOT NULL,
			json_data TEXT DEFAULT '',
			album_id INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album_release_mb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			release_mb_id INTEGER DEFAULT 0,
			mbid TEXT NOT NULL,
			confirmed INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album_neodb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			neodb_uuid TEXT DEFAULT '',
			neodb_url TEXT DEFAULT '',
			confirmed INTEGER DEFAULT 0,
			title TEXT DEFAULT '',
			description TEXT DEFAULT '',
			company TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			rating REAL DEFAULT 0,
			rating_count INTEGER DEFAULT 0,
			rating_distribution_json TEXT DEFAULT '',
			tags_json TEXT DEFAULT '',
			external_resources_json TEXT DEFAULT '',
			track_list TEXT DEFAULT '',
			raw_json TEXT DEFAULT '',
			fetched_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			listened_marked_at DATETIME DEFAULT NULL,
			review_uuid TEXT DEFAULT '',
			review_url TEXT DEFAULT '',
			review_title TEXT DEFAULT '',
			review_content TEXT,
			review_visibility INTEGER DEFAULT 0,
			review_synced_at DATETIME DEFAULT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE pending_album_work_item (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT DEFAULT '',
			album TEXT DEFAULT '',
			album_subtitle TEXT DEFAULT '',
			album_artist TEXT DEFAULT '',
			normalized_identity_key TEXT DEFAULT '',
			play_record_ids_json TEXT DEFAULT '',
			favorite_event_ids_json TEXT DEFAULT '',
			selected_release_mb_id INTEGER DEFAULT 0,
			selected_mbid TEXT DEFAULT '',
			staging_draft_json TEXT DEFAULT '',
			status TEXT DEFAULT 'pending',
			resolved_album_id INTEGER DEFAULT 0,
			last_error TEXT DEFAULT '',
			completed_at DATETIME,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE top_album_stat (
			period_days INTEGER NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			artist TEXT NOT NULL,
			play_count INTEGER DEFAULT 0,
			rank INTEGER NOT NULL,
			album_id INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`).Error)
	orig := GlobalDBForMysql
	GlobalDBForMysql = db
	return func() { GlobalDBForMysql = orig }
}

func TestAdminQueryWhitelistAnd28Tables(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()

	tables, err := GetAllTableRowCounts(t.Context())
	require.NoError(t, err)
	assert.Len(t, tables, 28)

	// 非白名单表名必须拒绝
	_, _, err = QueryStatTablePage(t.Context(), "album; DROP TABLE album", 10, 0)
	require.ErrorIs(t, err, ErrInvalidStatTable)

	// 白名单只读快照表正常返回
	require.NoError(t, GetDB().Exec(`INSERT INTO top_album_stat(period_days, album, artist, play_count, rank, album_id) VALUES (30, 'Kid A', 'Radiohead', 12, 1, 1)`).Error)
	rows, total, err := QueryStatTablePage(t.Context(), "top_album_stat", 10, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, rows, 1)
	assert.Equal(t, "Kid A", rows[0]["album"])
}

func TestMergeAlbumsNoPhysicalDelete(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()
	ctx := t.Context()

	src := &Album{Name: "Kid A - EP", Artist: "Radiohead", PlayCount: 3}
	dst := &Album{Name: "Kid A", Artist: "Radiohead", PlayCount: 2}
	require.NoError(t, GetDB().Create(src).Error)
	require.NoError(t, GetDB().Create(dst).Error)

	require.NoError(t, GetDB().Create(&TrackPlayRecord{Artist: "Radiohead", Album: "Kid A - EP", Track: "T1", AlbumID: src.ID}).Error)
	require.NoError(t, GetDB().Create(&TrackPlayRecord{Artist: "Radiohead", Album: "Kid A", Track: "T2", AlbumID: dst.ID}).Error)
	require.NoError(t, GetDB().Create(&TrackAlbum{TrackID: 10, AlbumID: src.ID, DiscNumber: 1, TrackNumber: 1}).Error)
	require.NoError(t, GetDB().Create(&AlbumNeoDB{AlbumID: src.ID, NeoDBUUID: "uuid-1", Title: "Kid A"}).Error)

	// 1. Dry-Run 不改动数据库
	dry, err := MergeAlbums(ctx, src.ID, dst.ID, true)
	require.NoError(t, err)
	assert.True(t, dry.DryRun)
	assert.Equal(t, int64(1), dry.PlayRecordsMigrated)
	assert.Equal(t, int64(1), dry.TrackAlbumMigrated)
	assert.Equal(t, "migrate_to_target", dry.AlbumNeoDBAction)

	var unchangedCount int64
	require.NoError(t, GetDB().Model(&TrackPlayRecord{}).Where("album_id = ?", src.ID).Count(&unchangedCount).Error)
	assert.Equal(t, int64(1), unchangedCount)

	// 2. Execute 迁移关联并归零源专辑，严禁物理 DELETE
	done, err := MergeAlbums(ctx, src.ID, dst.ID, false)
	require.NoError(t, err)
	assert.False(t, done.DryRun)
	assert.Equal(t, int64(2), done.TargetPlayCountAfter)

	var srcAfter, dstAfter Album
	require.NoError(t, GetDB().First(&srcAfter, src.ID).Error) // 源专辑必须仍然存在
	require.NoError(t, GetDB().First(&dstAfter, dst.ID).Error)
	assert.Equal(t, int64(0), srcAfter.PlayCount)
	assert.Equal(t, int64(2), dstAfter.PlayCount)
}

func TestMergeTracksNoPhysicalDelete(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()
	ctx := t.Context()

	src := &Track{Artist: "Radiohead", Album: "Kid A", Track: "Everything In Its Right Place (Old)", PlayCount: 2, IsAppleMusicFav: true}
	dst := &Track{Artist: "Radiohead", Album: "Kid A", Track: "Everything In Its Right Place", PlayCount: 5}
	require.NoError(t, GetDB().Create(src).Error)
	require.NoError(t, GetDB().Create(dst).Error)

	require.NoError(t, GetDB().Create(&TrackPlayRecord{Artist: "Radiohead", Album: "Kid A", Track: "Old", ResolvedTrackID: src.ID}).Error)
	require.NoError(t, GetDB().Create(&TrackLyrics{Artist: "Radiohead", Album: "Kid A", Track: "Old", TrackID: src.ID, LyricsOriginal: "lrc"}).Error)

	report, err := MergeTracks(ctx, src.ID, dst.ID, false)
	require.NoError(t, err)
	assert.Equal(t, int64(1), report.PlayRecordsMigrated)
	assert.Equal(t, int64(1), report.LyricsMigrated)
	assert.Equal(t, int64(7), report.TargetPlayCountAfter)

	var srcAfter, dstAfter Track
	require.NoError(t, GetDB().First(&srcAfter, src.ID).Error) // 源曲目必须仍然存在
	require.NoError(t, GetDB().First(&dstAfter, dst.ID).Error)
	assert.Equal(t, 0, srcAfter.PlayCount)
	assert.Equal(t, dst.ID, srcAfter.MergedIntoTrackID)
	assert.Equal(t, 7, dstAfter.PlayCount)
	assert.True(t, dstAfter.IsAppleMusicFav)

	visibleTracks, total, err := AdminListTracks(ctx, AdminTrackFilter{Limit: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, visibleTracks, 1)
	require.Equal(t, dst.ID, visibleTracks[0].ID)
}

func TestAdminListTrackAlbumsScansMBRecordingID(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()
	ctx := t.Context()

	alb := &Album{Name: "Better Late Than Never", Artist: "腰"}
	require.NoError(t, GetDB().Create(alb).Error)
	trk := &Track{Artist: "腰", Album: "Better Late Than Never", Track: "情书", TrackNumber: 1, DiscNumber: 1}
	require.NoError(t, GetDB().Create(trk).Error)
	require.NoError(t, GetDB().Create(&TrackAlbum{
		TrackID:                trk.ID,
		AlbumID:                alb.ID,
		TrackNumber:            1,
		DiscNumber:             1,
		Track:                  "情书",
		MusicBrainzRecordingID: "50344f3c-a004-44ed-9691-0be6a884eabb",
	}).Error)

	rows, total, err := AdminListTrackAlbums(ctx, alb.ID, 0, "", 50, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, rows, 1)
	assert.Equal(t, "50344f3c-a004-44ed-9691-0be6a884eabb", rows[0].MusicBrainzRecordingID)
}

func TestTerminalStateGuards(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()
	ctx := t.Context()

	require.NoError(t, GetDB().Exec(`
		CREATE TABLE scrobble_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL,
			op_type TEXT NOT NULL,
			ref_id INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0,
			next_retry_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			last_error TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)
	`).Error)

	// 1. 已深度维护完成的工单严禁修改或重置
	wi := &PendingAlbumWorkItem{
		Artist: "Beyries", Album: "To Love Somebody",
		Status: PendingAlbumWorkItemStatusCompleted, ResolvedAlbumID: 4796,
	}
	require.NoError(t, GetDB().Create(wi).Error)
	_, err := AdminUpdatePendingWorkItem(ctx, wi.ID, map[string]any{"status": "pending"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "终态")

	var wiAfter PendingAlbumWorkItem
	require.NoError(t, GetDB().First(&wiAfter, wi.ID).Error)
	assert.Equal(t, PendingAlbumWorkItemStatusCompleted, wiAfter.Status)

	// 2. scrobble_outbox 已 done 记录不受重试/忽略影响
	doneItem := &ScrobbleOutbox{Provider: "lastfm", OpType: ScrobbleOutboxOpScrobble, RefID: 1, PayloadJSON: "{}", Status: ScrobbleOutboxStatusDone}
	deadItem := &ScrobbleOutbox{Provider: "lastfm", OpType: ScrobbleOutboxOpScrobble, RefID: 2, PayloadJSON: "{}", Status: ScrobbleOutboxStatusDead}
	require.NoError(t, GetDB().Create(doneItem).Error)
	require.NoError(t, GetDB().Create(deadItem).Error)

	affected, err := AdminResetScrobbleOutboxRetry(ctx, []int64{doneItem.ID, deadItem.ID})
	require.NoError(t, err)
	assert.Equal(t, int64(1), affected)

	var doneAfter, deadAfter ScrobbleOutbox
	require.NoError(t, GetDB().First(&doneAfter, doneItem.ID).Error)
	require.NoError(t, GetDB().First(&deadAfter, deadItem.ID).Error)
	assert.Equal(t, ScrobbleOutboxStatusDone, doneAfter.Status)
	assert.Equal(t, ScrobbleOutboxStatusPending, deadAfter.Status)

	// 3. 已锁定专辑 (sync_status=4) 严禁修改（除解锁）与参与合并
	lockedAlbum := &Album{Name: "时光·漫步", Artist: "许巍", SyncStatus: 4}
	normalAlbum := &Album{Name: "在别处", Artist: "许巍", SyncStatus: 3}
	require.NoError(t, GetDB().Create(lockedAlbum).Error)
	require.NoError(t, GetDB().Create(normalAlbum).Error)

	_, err = AdminUpdateAlbumFields(ctx, lockedAlbum.ID, map[string]any{"name": "被篡改"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "已锁定")

	_, err = MergeAlbums(ctx, lockedAlbum.ID, normalAlbum.ID, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "已锁定")

	// 显式解锁 (sync_status=3) 必须放行
	unlocked, err := AdminUpdateAlbumFields(ctx, lockedAlbum.ID, map[string]any{"sync_status": 3})
	require.NoError(t, err)
	assert.Equal(t, 3, unlocked.SyncStatus)

	// 4. 已应用收藏事件 (applied=true) 严禁修改
	appliedFav := &TrackFavoriteEvent{Source: "Apple Music", Artist: "许巍", Album: "时光·漫步", Track: "礼物", Applied: true}
	require.NoError(t, GetDB().Create(appliedFav).Error)
	_, err = AdminUpdateTrackFavoriteEvent(ctx, appliedFav.ID, map[string]any{"track": "篡改"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "终态")
}

func TestAdminUpdateInsightContent_JSONValidation(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()
	ctx := t.Context()

	trackInsight := &TrackInsight{
		TrackID:           10,
		Artist:            "Radiohead",
		Album:             "OK Computer",
		Track:             "Paranoid Android",
		AnalysisSummary:   "初始总结",
		AnalysisBySection: JSONText{"verse": "主歌解析"},
	}
	require.NoError(t, GetDB().Create(trackInsight).Error)

	// 1. 非法字符串（如前端未序列化导致的 "[object Object]"）必须被拒绝且不破坏原数据
	_, err := AdminUpdateTrackInsightContent(ctx, trackInsight.ID, map[string]any{
		"analysis_summary":    "修改后总结",
		"analysis_by_section": "[object Object]",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "analysis_by_section")

	var reloaded TrackInsight
	require.NoError(t, GetDB().First(&reloaded, trackInsight.ID).Error)
	assert.Equal(t, "初始总结", reloaded.AnalysisSummary)
	assert.Equal(t, JSONText{"verse": "主歌解析"}, reloaded.AnalysisBySection)

	// 2. 非键值对 JSON（如数组）必须被拒绝
	_, err = AdminUpdateTrackInsightContent(ctx, trackInsight.ID, map[string]any{
		"analysis_by_section": `["not","object"]`,
	})
	require.Error(t, err)

	// 3. 合法 JSON 字符串必须正确更新并可正常 Scan
	updated, err := AdminUpdateTrackInsightContent(ctx, trackInsight.ID, map[string]any{
		"analysis_summary":    "订正后总结",
		"analysis_by_section": `{"verse":"新主歌解析","chorus":"副歌解析"}`,
	})
	require.NoError(t, err)
	assert.Equal(t, "订正后总结", updated.AnalysisSummary)
	assert.Equal(t, JSONText{"verse": "新主歌解析", "chorus": "副歌解析"}, updated.AnalysisBySection)

	// 4. 空字符串应允许清空且正常 Scan
	cleared, err := AdminUpdateTrackInsightContent(ctx, trackInsight.ID, map[string]any{
		"analysis_by_section": "",
	})
	require.NoError(t, err)
	assert.Nil(t, cleared.AnalysisBySection)

	// 5. 专辑音眸同样受保护
	albumInsight := &AlbumInsight{
		AlbumID:           20,
		Artist:            "Radiohead",
		Album:             "OK Computer",
		AnalysisSummary:   "专辑初始总结",
		AnalysisBySection: JSONText{"theme": "科技异化"},
	}
	require.NoError(t, GetDB().Create(albumInsight).Error)

	_, err = AdminUpdateAlbumInsightContent(ctx, albumInsight.ID, map[string]any{
		"analysis_by_section": "[object Object]",
	})
	require.Error(t, err)

	updatedAlbum, err := AdminUpdateAlbumInsightContent(ctx, albumInsight.ID, map[string]any{
		"analysis_by_section": `{"theme":"更新主题"}`,
	})
	require.NoError(t, err)
	assert.Equal(t, JSONText{"theme": "更新主题"}, updatedAlbum.AnalysisBySection)
}
