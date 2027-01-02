package model

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminUpdateAlbumFields_SyncsLinkedTrackAlbumAndSubtitle(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()

	ctx := context.Background()
	db := GetDB().WithContext(ctx)

	album := Album{
		Name:         "…’Til We Meet Again",
		NameSubtitle: "Old Subtitle",
		Artist:       "Norah Jones",
		Genre:        "Jazz",
		SyncStatus:   3,
	}
	require.NoError(t, db.Create(&album).Error)

	// 关联两首无冲突曲目
	track1 := Track{
		Artist:        "Norah Jones",
		Album:         "…’Til We Meet Again",
		AlbumSubtitle: "Old Subtitle",
		Track:         "Don't Know Why",
		DiscNumber:    1,
		TrackNumber:   13,
		Duration:      305,
	}
	track2 := Track{
		Artist:        "Norah Jones",
		Album:         "…’Til We Meet Again",
		AlbumSubtitle: "Old Subtitle",
		Track:         "It Was You",
		DiscNumber:    1,
		TrackNumber:   2,
		Duration:      260,
	}
	require.NoError(t, db.Create(&track1).Error)
	require.NoError(t, db.Create(&track2).Error)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				AlbumID: album.ID, TrackID: track1.ID, DiscNumber: 1, TrackNumber: 13, Track: track1.Track,
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				AlbumID: album.ID, TrackID: track2.ID, DiscNumber: 1, TrackNumber: 2, Track: track2.Track,
			},
		).Error,
	)

	// 1. 修改 album.name 和 album.name_subtitle，关联曲目应同步更新并写入 library_change_log
	var beforeLogCount int64
	require.NoError(
		t, db.Model(&LibraryChangeLog{}).Where("entity_type = ?", LibraryEntityTrack).Count(&beforeLogCount).Error,
	)

	updated, err := AdminUpdateAlbumFields(
		ctx, album.ID, map[string]any{
			"name":          "'Til We Meet Again",
			"name_subtitle": "",
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "'Til We Meet Again", updated.Name)
	assert.Equal(t, "", updated.NameSubtitle)

	var got1, got2 Track
	require.NoError(t, db.First(&got1, track1.ID).Error)
	require.NoError(t, db.First(&got2, track2.ID).Error)
	assert.Equal(t, "'Til We Meet Again", got1.Album)
	assert.Equal(t, "", got1.AlbumSubtitle)
	assert.Equal(t, "'Til We Meet Again", got2.Album)
	assert.Equal(t, "", got2.AlbumSubtitle)

	var afterLogCount int64
	require.NoError(
		t, db.Model(&LibraryChangeLog{}).Where("entity_type = ?", LibraryEntityTrack).Count(&afterLogCount).Error,
	)
	assert.Equal(t, beforeLogCount+2, afterLogCount)

	// 2. 仅修改 genre，不改 name/name_subtitle 时，不应触发关联曲目更新
	_, err = AdminUpdateAlbumFields(
		ctx, album.ID, map[string]any{
			"genre": "Vocal Jazz",
		},
	)
	require.NoError(t, err)

	var afterGenreLogCount int64
	require.NoError(
		t, db.Model(&LibraryChangeLog{}).Where("entity_type = ?", LibraryEntityTrack).Count(&afterGenreLogCount).Error,
	)
	assert.Equal(t, afterLogCount, afterGenreLogCount)

	// 3. 构造六元组唯一键冲突曲目：冲突曲目跳过保留原值，其他无冲突曲目正常同步
	conflictExisting := Track{
		Artist:        "Norah Jones",
		Album:         "Target Album",
		AlbumSubtitle: "",
		Track:         "It Was You",
		DiscNumber:    1,
		TrackNumber:   2,
		Duration:      260,
	}
	require.NoError(t, db.Create(&conflictExisting).Error)

	updated, err = AdminUpdateAlbumFields(
		ctx, album.ID, map[string]any{
			"name": "Target Album",
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "Target Album", updated.Name)

	require.NoError(t, db.First(&got1, track1.ID).Error)
	require.NoError(t, db.First(&got2, track2.ID).Error)
	assert.Equal(t, "Target Album", got1.Album)       // 无冲突，正常同步
	assert.Equal(t, "'Til We Meet Again", got2.Album) // 有唯一键冲突，安全跳过保留原值
}

func TestGetAdminOverviewAlertsTx_SidebarMetrics(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()

	ctx := context.Background()
	db := GetDB().WithContext(ctx)

	// 补齐测试中用到的附加表（SQLite 内存库）
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE IF NOT EXISTS artist_profile (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist_key TEXT NOT NULL UNIQUE,
			artist_name TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS scrobble_outbox (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider TEXT NOT NULL,
			op_type TEXT NOT NULL,
			ref_id INTEGER NOT NULL,
			payload_json TEXT NOT NULL,
			status TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS pending_album_work_item (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			normalized_identity_key TEXT NOT NULL,
			status TEXT NOT NULL,
			resolved_album_id INTEGER DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS insight_job (
			id TEXT PRIMARY KEY,
			status TEXT NOT NULL
		);
	`,
		).Error,
	)

	// 1. 专辑：2 张非锁定（sync_status=0, 3）+ 1 张已锁定（sync_status=4）
	require.NoError(t, db.Create(&Album{Name: "A1", Artist: "Ar1", SyncStatus: 0}).Error)
	a2 := Album{Name: "A2", Artist: "Ar1", SyncStatus: 3}
	require.NoError(t, db.Create(&a2).Error)
	require.NoError(t, db.Create(&Album{Name: "A3", Artist: "Ar1", SyncStatus: 4}).Error)

	// 2. 曲目：1 首已关联专辑 + 1 首孤儿曲目
	linkedTrack := Track{Artist: "Ar1", Album: "A2", Track: "T1", DiscNumber: 1, TrackNumber: 1}
	orphanTrack := Track{Artist: "Ar1", Album: "Orphan", Track: "T2", DiscNumber: 1, TrackNumber: 2}
	require.NoError(t, db.Create(&linkedTrack).Error)
	require.NoError(t, db.Create(&orphanTrack).Error)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				AlbumID: a2.ID, TrackID: linkedTrack.ID, DiscNumber: 1, TrackNumber: 1, Track: "T1",
			},
		).Error,
	)

	// 3. 未归因流派（内存全局状态，测试结束复位）
	prevUnmatched := GetUnmatchedGenres()
	setUnmatchedGenres(
		[]UnmatchedGenreItem{
			{RawGenre: "Indie Dream", PlayCount: 3},
			{RawGenre: "CityPop Test", PlayCount: 1},
		},
	)
	defer setUnmatchedGenres(prevUnmatched)

	// 4. 艺术家资料：2 条
	require.NoError(
		t, db.Exec(`INSERT INTO artist_profile (artist_key, artist_name) VALUES ('ar1', 'Ar1'), ('ar2', 'Ar2')`).Error,
	)

	// 5. 播放流水：2 条未入库（library_applied=0）+ 1 条已入库（library_applied=1）
	require.NoError(
		t, db.Exec(
			`
		INSERT INTO track_play_records (artist, track, album, library_applied, album_id, resolved_track_id) VALUES
		('Ar1', 'T1', 'A1', 0, 0, 0),
		('Ar1', 'T2', 'A2', 0, 1, 1),
		('Ar1', 'T3', 'A3', 1, 1, 1)
	`,
		).Error,
	)

	// 6. 上报外发队列：1 条 pending + 1 条 dead + 1 条 done（未完成=2）
	require.NoError(
		t, db.Exec(
			`
		INSERT INTO scrobble_outbox (provider, op_type, ref_id, payload_json, status) VALUES
		('lastfm', 'scrobble', 1, '{}', ?),
		('listenbrainz', 'scrobble', 2, '{}', ?),
		('lastfm', 'scrobble', 3, '{}', ?)
	`, ScrobbleOutboxStatusPending, ScrobbleOutboxStatusDead, ScrobbleOutboxStatusDone,
		).Error,
	)

	// 7. 待归因专辑工单：2 条维护中（open, staged 且 resolved_album_id=0）+ 1 条 failed + 1 条已关联完成
	require.NoError(
		t, db.Exec(
			`
		INSERT INTO pending_album_work_item (artist, album, normalized_identity_key, status, resolved_album_id) VALUES
		('Ar1', 'P1', 'k1', ?, 0),
		('Ar1', 'P2', 'k2', ?, 0),
		('Ar1', 'P3', 'k3', ?, 0),
		('Ar1', 'P4', 'k4', ?, 10),
		('Ar1', 'P5', 'k5', ?, 0)
	`, PendingAlbumWorkItemStatusOpen, PendingAlbumWorkItemStatusStaged, PendingAlbumWorkItemStatusFailed,
			PendingAlbumWorkItemStatusOpen, PendingAlbumWorkItemStatusCompleted,
		).Error,
	)

	// 8. 歌词：2 条无 track_id + 1 条已绑定 track_id
	require.NoError(
		t, db.Exec(
			`
		INSERT INTO track_lyrics (track_id, artist, album, track) VALUES
		(0, 'Ar1', 'A1', 'L1'),
		(NULL, 'Ar1', 'A1', 'L2'),
		(10, 'Ar1', 'A1', 'L3')
	`,
		).Error,
	)

	alerts, err := GetAdminOverviewAlertsTx(db)
	require.NoError(t, err)
	assert.Equal(t, int64(2), alerts.UnlockedAlbums)
	assert.Equal(t, int64(1), alerts.OrphanTracks)
	assert.Equal(t, int64(2), alerts.UnmatchedGenres)
	assert.Equal(t, int64(2), alerts.ArtistProfiles)
	assert.Equal(t, int64(2), alerts.UnappliedPlayRecords)
	assert.Equal(t, int64(1), alerts.OutboxPending)
	assert.Equal(t, int64(1), alerts.OutboxDead)
	assert.Equal(t, int64(2), alerts.OutboxUnfinished)
	assert.Equal(t, int64(2), alerts.PendingWorkItems)
	assert.Equal(t, int64(2), alerts.LyricsMissingTrackID)
}

func TestGetUniqueAlbumIDByTrackIDTx(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()

	ctx := context.Background()
	db := GetDB().WithContext(ctx)

	// 1. 仅关联 1 张专辑：返回该 album_id
	require.NoError(
		t, db.Create(&TrackAlbum{AlbumID: 4650, TrackID: 3019, DiscNumber: 1, TrackNumber: 11, Track: "未定名"}).Error,
	)
	assert.Equal(t, int64(4650), getUniqueAlbumIDByTrackIDTx(db, 3019))

	// 2. 关联多张专辑（如精选集）：返回 0 避免误归因
	require.NoError(
		t, db.Create(&TrackAlbum{AlbumID: 5001, TrackID: 3020, DiscNumber: 1, TrackNumber: 1, Track: "多专曲目"}).Error,
	)
	require.NoError(
		t, db.Create(&TrackAlbum{AlbumID: 5002, TrackID: 3020, DiscNumber: 1, TrackNumber: 2, Track: "多专曲目"}).Error,
	)
	assert.Equal(t, int64(0), getUniqueAlbumIDByTrackIDTx(db, 3020))

	// 3. 未关联任何专辑 / 无效 ID：返回 0
	assert.Equal(t, int64(0), getUniqueAlbumIDByTrackIDTx(db, 9999))
	assert.Equal(t, int64(0), getUniqueAlbumIDByTrackIDTx(db, 0))
}

func TestAdminListTrackAlbumGroups(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()

	ctx := t.Context()
	db := GetDB().WithContext(ctx)

	album := Album{Name: "Linked Album", Artist: "ArLinked", SyncStatus: 3}
	require.NoError(t, db.Create(&album).Error)

	linked := Track{Artist: "ArLinked", Album: "Linked Album", Track: "L1", DiscNumber: 1, TrackNumber: 1, PlayCount: 5}
	require.NoError(t, db.Create(&linked).Error)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				AlbumID: album.ID, TrackID: linked.ID, DiscNumber: 1, TrackNumber: 1, Track: linked.Track,
			},
		).Error,
	)

	// 孤儿专辑 A：2 首曲目、总播放 7、1 首收藏
	require.NoError(
		t, db.Create(
			&Track{
				Artist: "Artist A", Album: "Album A", Track: "A1", DiscNumber: 1, TrackNumber: 1, PlayCount: 3,
				IsAppleMusicFav: true,
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&Track{
				Artist: "Artist A", Album: "Album A", Track: "A2", DiscNumber: 1, TrackNumber: 2, PlayCount: 4,
			},
		).Error,
	)
	// 孤儿专辑 B：1 首曲目、总播放 10、0 首收藏
	require.NoError(
		t, db.Create(
			&Track{
				Artist: "Artist B", Album: "Album B", Track: "B1", DiscNumber: 1, TrackNumber: 1, PlayCount: 10,
			},
		).Error,
	)

	groups, total, err := AdminListTrackAlbumGroups(ctx, AdminTrackFilter{OrphanOnly: true, Limit: 20})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	require.Len(t, groups, 2)
	assert.Equal(t, "Album A", groups[0].Album)
	assert.Equal(t, int64(2), groups[0].TrackCount)
	assert.Equal(t, int64(7), groups[0].PlayCount)
	assert.Equal(t, int64(1), groups[0].FavCount)
	assert.Equal(t, "Album B", groups[1].Album)

	// 按总播放降序：Album B 应排在 Album A 前面
	byPlays, _, err := AdminListTrackAlbumGroups(
		ctx, AdminTrackFilter{OrphanOnly: true, SortBy: "play_count", SortOrder: "desc", Limit: 20},
	)
	require.NoError(t, err)
	require.Len(t, byPlays, 2)
	assert.Equal(t, "Album B", byPlays[0].Album)
	assert.Equal(t, "Album A", byPlays[1].Album)
}

func TestApplyTrackPlayRecordToResolvedTrackTx_NoDoubleCountTrack(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()

	ctx := context.Background()
	db := GetDB().WithContext(ctx)

	album := Album{Name: "爱情的尽头", Artist: "伍佰 & China Blue", PlayCount: 0, SyncStatus: 3}
	require.NoError(t, db.Create(&album).Error)

	track := Track{
		Artist:      "伍佰 & China Blue",
		Album:       "爱情的尽头",
		Track:       "Last Dance",
		DiscNumber:  1,
		TrackNumber: 6,
		PlayCount:   1, // 播放发生时已计过 1 次
	}
	require.NoError(t, db.Create(&track).Error)
	require.NoError(
		t, db.Create(
			&TrackAlbum{
				AlbumID: album.ID, TrackID: track.ID, DiscNumber: 1, TrackNumber: 6, Track: track.Track,
			},
		).Error,
	)

	// 场景：流水已归因到 track.ID，但未入库（album_id = 0, library_applied = 0）
	require.NoError(
		t, db.Exec(
			`
		INSERT INTO track_play_records (artist, track, album, disc_number, track_number, album_id, resolved_track_id, resolution_status, library_applied)
		VALUES (?, ?, ?, 1, 6, 0, ?, 'resolved', 0)
	`, track.Artist, track.Track, track.Album, track.ID,
		).Error,
	)
	var recID int64
	require.NoError(t, db.Raw(`SELECT id FROM track_play_records LIMIT 1`).Scan(&recID).Error)

	applied, err := ApplyTrackPlayRecordToResolvedTrackTx(db, recID, track.ID, 4)
	require.NoError(t, err)
	assert.True(t, applied)

	var gotTrack Track
	var gotAlbum Album
	require.NoError(t, db.First(&gotTrack, track.ID).Error)
	require.NoError(t, db.First(&gotAlbum, album.ID).Error)
	assert.Equal(t, 1, gotTrack.PlayCount) // 严禁重复 +1
	assert.Equal(t, int64(1), gotAlbum.PlayCount)
}

func TestGenreExtraParsingAndMutation(t *testing.T) {
	// 1. 兼容旧纯文本格式 merged_into:#15 Ambient
	legacy := ParseGenreExtra("merged_into:#15 Ambient")
	assert.Equal(t, int64(15), legacy.MergedIntoID)
	assert.Equal(t, "Ambient", legacy.MergedIntoName)
	assert.Empty(t, legacy.Aliases)

	// 2. 结构化 JSON 追加别名并忽略大小写去重
	updated := AppendGenreAlias("", "沙发", "Lounge", "lounge", " ")
	meta := ParseGenreExtra(updated)
	assert.Equal(t, []string{"沙发", "Lounge"}, meta.Aliases)

	// 3. 写入合并目标保留已有别名
	merged := SetGenreMergedInto(updated, 15, "Ambient")
	mergedMeta := ParseGenreExtra(merged)
	assert.Equal(t, int64(15), mergedMeta.MergedIntoID)
	assert.Equal(t, "Ambient", mergedMeta.MergedIntoName)
	assert.Equal(t, []string{"沙发", "Lounge"}, mergedMeta.Aliases)
}

func TestMapUnmatchedGenre_PersistsAliasAndCleansHistory(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()

	ctx := context.Background()
	db := GetDB().WithContext(ctx)
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE IF NOT EXISTS genre (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			name_zh TEXT DEFAULT '',
			extra TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`,
		).Error,
	)

	require.NoError(t, db.Create(&Genre{Name: "Lounge", NameZh: "弛放", PlayCount: 3}).Error)
	require.NoError(t, db.Create(&Album{Name: "Sofa Beats", Artist: "Tester", Genre: "沙发"}).Error)
	require.NoError(t, db.Create(&Track{Artist: "Tester", Album: "Sofa Beats", Track: "T1", Genre: "沙发"}).Error)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_play_records (artist, track, album, genre) VALUES ('Tester', 'T1', 'Sofa Beats', '沙发')`).Error,
	)

	report, err := MapUnmatchedGenre(ctx, "沙发", "Lounge", "")
	require.NoError(t, err)
	assert.Equal(t, "Lounge", report.TargetGenre)
	assert.Equal(t, int64(1), report.AlbumsUpdated)
	assert.Equal(t, int64(1), report.TracksUpdated)
	assert.Equal(t, int64(1), report.PlayRecordsUpdated)
	assert.Equal(t, []string{"沙发"}, report.Aliases)

	var gotGenre Genre
	require.NoError(t, db.Where("name = ?", "Lounge").First(&gotGenre).Error)
	assert.Equal(t, []string{"沙发"}, ParseGenreExtra(gotGenre.Extra).Aliases)
}

func TestMergeGenres_DryRunAndExtraSync(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()

	ctx := context.Background()
	db := GetDB().WithContext(ctx)
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE IF NOT EXISTS genre (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			name_zh TEXT DEFAULT '',
			extra TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`,
		).Error,
	)

	src := Genre{Name: "氛围音乐", NameZh: "", PlayCount: 5}
	dst := Genre{Name: "Ambient", NameZh: "氛围", PlayCount: 10}
	require.NoError(t, db.Create(&src).Error)
	require.NoError(t, db.Create(&dst).Error)
	require.NoError(t, db.Create(&Album{Name: "Calm", Artist: "Tester", Genre: "氛围音乐"}).Error)

	// 1. Dry-Run 仅统计不写库
	dryReport, err := MergeGenres(ctx, src.ID, dst.ID, true)
	require.NoError(t, err)
	assert.True(t, dryReport.DryRun)
	assert.Equal(t, int64(1), dryReport.AlbumsUpdated)

	var checkSrc, checkDst Genre
	require.NoError(t, db.First(&checkSrc, src.ID).Error)
	require.NoError(t, db.First(&checkDst, dst.ID).Error)
	assert.Equal(t, int64(5), checkSrc.PlayCount)
	assert.Equal(t, int64(10), checkDst.PlayCount)
	assert.Equal(t, "", checkSrc.Extra)

	// 2. 真实合并：源归零写 merged_into，目标累加播放数并追加 aliases
	realReport, err := MergeGenres(ctx, src.ID, dst.ID, false)
	require.NoError(t, err)
	assert.False(t, realReport.DryRun)
	assert.Equal(t, int64(1), realReport.AlbumsUpdated)

	require.NoError(t, db.First(&checkSrc, src.ID).Error)
	require.NoError(t, db.First(&checkDst, dst.ID).Error)
	assert.Equal(t, int64(0), checkSrc.PlayCount)
	assert.Equal(t, int64(15), checkDst.PlayCount)
	srcMeta := ParseGenreExtra(checkSrc.Extra)
	assert.Equal(t, dst.ID, srcMeta.MergedIntoID)
	assert.Equal(t, "Ambient", srcMeta.MergedIntoName)
	assert.Equal(t, []string{"氛围音乐"}, ParseGenreExtra(checkDst.Extra).Aliases)
}
