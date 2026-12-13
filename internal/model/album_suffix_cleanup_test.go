package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
)

func newAlbumSuffixCleanupTestDB(t *testing.T, name string) *gorm.DB {
	t.Helper()

	db := newTrackResolutionTestDB(t, name)
	require.NoError(
		t, db.Exec(`
			CREATE UNIQUE INDEX IF NOT EXISTS uidx_t_aaastdntn
			ON track(artist, album, album_subtitle, track, disc_number, track_number);
		`).Error,
	)
	require.NoError(
		t, db.Exec(`
			CREATE TABLE IF NOT EXISTS track_lyrics (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				track_id INTEGER NOT NULL DEFAULT 0,
				artist TEXT NOT NULL DEFAULT '',
				album TEXT NOT NULL DEFAULT '',
				track TEXT NOT NULL DEFAULT '',
				lyrics_original TEXT,
				lyrics_source TEXT NOT NULL DEFAULT '',
				lang_code TEXT NOT NULL DEFAULT '',
				synced INTEGER NOT NULL DEFAULT 0,
				created_at DATETIME,
				updated_at DATETIME
			);
		`).Error,
	)
	require.NoError(
		t, db.Exec(`
			CREATE UNIQUE INDEX IF NOT EXISTS idx_lyrics_artist_album_track
			ON track_lyrics(artist, album, track);
		`).Error,
	)
	require.NoError(
		t, db.Exec(`
			CREATE TABLE IF NOT EXISTS track_insight (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				track_id INTEGER NOT NULL DEFAULT 0,
				artist TEXT NOT NULL DEFAULT '',
				album TEXT NOT NULL DEFAULT '',
				track TEXT NOT NULL DEFAULT '',
				lyrics_translation TEXT,
				analysis_summary TEXT,
				analysis_by_section TEXT,
				background_info TEXT,
				era_context TEXT,
				llm_provider TEXT NOT NULL DEFAULT '',
				lang_source TEXT NOT NULL DEFAULT '',
				lang_target TEXT NOT NULL DEFAULT '',
				metadata TEXT,
				like_count INTEGER NOT NULL DEFAULT 0,
				dislike_count INTEGER NOT NULL DEFAULT 0,
				created_at DATETIME,
				updated_at DATETIME,
				last_used_at DATETIME,
				is_disabled INTEGER NOT NULL DEFAULT 0
			);
		`).Error,
	)
	require.NoError(
		t, db.Exec(`
			CREATE TABLE IF NOT EXISTS album_insight (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				album_id INTEGER NOT NULL DEFAULT 0,
				artist TEXT NOT NULL DEFAULT '',
				album TEXT NOT NULL DEFAULT '',
				analysis_summary TEXT,
				analysis_by_section TEXT,
				background_info TEXT,
				era_context TEXT,
				llm_provider TEXT NOT NULL DEFAULT '',
				metadata TEXT,
				like_count INTEGER NOT NULL DEFAULT 0,
				dislike_count INTEGER NOT NULL DEFAULT 0,
				created_at DATETIME,
				updated_at DATETIME,
				last_used_at DATETIME,
				is_disabled INTEGER NOT NULL DEFAULT 0
			);
		`).Error,
	)
	require.NoError(
		t, db.Exec(`
			CREATE TABLE IF NOT EXISTS insight_job (
				id TEXT PRIMARY KEY,
				analysis_target_type TEXT NOT NULL DEFAULT '',
				status TEXT NOT NULL DEFAULT '',
				target_key TEXT NOT NULL DEFAULT '',
				album_id INTEGER DEFAULT 0,
				artist TEXT,
				album TEXT,
				track TEXT,
				track_number INTEGER DEFAULT 0,
				disc_number INTEGER DEFAULT 0,
				provider TEXT NOT NULL DEFAULT '',
				model TEXT NOT NULL DEFAULT '',
				provider_display_name TEXT,
				model_display_name TEXT,
				client_platform TEXT,
				live_activity_push_token TEXT,
				cover_art_url TEXT,
				result_insight_id INTEGER,
				result_available INTEGER NOT NULL DEFAULT 0,
				current_step_code TEXT NOT NULL DEFAULT '',
				current_step TEXT NOT NULL DEFAULT '',
				current_step_index INTEGER NOT NULL DEFAULT 0,
				total_steps INTEGER NOT NULL DEFAULT 0,
				progress INTEGER NOT NULL DEFAULT 0,
				steps_json TEXT,
				external_context_json TEXT,
				error_message TEXT,
				started_at DATETIME,
				finished_at DATETIME,
				created_at DATETIME,
				updated_at DATETIME
			);
		`).Error,
	)

	return db
}

func TestDAOWritesAndReadsStripAlbumReleaseTypeSuffix(t *testing.T) {
	newAlbumSuffixCleanupTestDB(t, "dao_strip_album_suffix")
	ctx := t.Context()

	// 1. TrackLyrics 写入时自动剥离 " - EP"，带后缀查询命中同一行。
	createdLyrics, err := GetOrCreateTrackLyrics(
		ctx,
		&TrackLyrics{
			TrackID:        656,
			Artist:         "Re-TROS",
			Album:          "CUT OFF! - EP",
			Track:          "A deathbed song",
			LyricsOriginal: "[00:01.00]Test",
			LyricsSource:   "LrcAPI",
		},
	)
	require.NoError(t, err)
	require.Equal(t, "CUT OFF!", createdLyrics.Album)

	foundLyrics, err := GetTrackLyricsByLookup(
		ctx,
		TrackLyricsLookup{Artist: "Re-TROS", Album: "CUT OFF! - EP", Track: "A deathbed song"},
	)
	require.NoError(t, err)
	require.Equal(t, createdLyrics.ID, foundLyrics.ID)

	// 2. TrackInsight / AlbumInsight / InsightJob 写入与查询均剥离后缀。
	require.NoError(
		t, CreateTrackInsight(
			ctx,
			&TrackInsight{
				TrackID:     656,
				Artist:      "Glass Beams",
				Album:       "Mahal - EP",
				Track:       "Black Sand",
				LLMProvider: "openai:gpt-5",
			},
		),
	)
	foundInsight, err := GetTrackInsight(ctx, "Glass Beams", "Mahal - EP", "Black Sand")
	require.NoError(t, err)
	require.Equal(t, "Mahal", foundInsight.Album)

	require.NoError(
		t, CreateAlbumInsight(
			ctx,
			&AlbumInsight{
				AlbumID:     4678,
				Artist:      "Glass Beams",
				Album:       "Mahal - EP",
				LLMProvider: "openai:gpt-5",
			},
		),
	)
	foundAlbumInsight, err := GetAlbumInsightByLookup(
		ctx,
		AlbumInsightLookup{Artist: "Glass Beams", Album: "Mahal - EP"},
	)
	require.NoError(t, err)
	require.Equal(t, "Mahal", foundAlbumInsight.Album)

	job := &InsightJob{
		ID:                 "job-1",
		AnalysisTargetType: common.AnalysisTargetTypeTrack,
		Status:             common.InsightJobPhaseQueued,
		TargetKey:          BuildTrackInsightJobTargetKey("Glass Beams", "Mahal - EP", "Black Sand", 5, 1),
		Artist:             "Glass Beams",
		Album:              "Mahal - EP",
		Track:              "Black Sand",
		TrackNumber:        5,
		DiscNumber:         1,
		Provider:           "openai",
		Model:              "gpt-5",
	}
	require.Equal(t, "track::Glass Beams::Mahal::Black Sand::5::1", job.TargetKey)
	require.NoError(t, CreateInsightJob(ctx, job))
	storedJob, err := GetInsightJobByID(ctx, "job-1")
	require.NoError(t, err)
	require.Equal(t, "Mahal", storedJob.Album)

	// 3. TrackFavoriteEvent 与 TrackPlayRecord 落库自动剥离后缀与补充 release_type。
	require.NoError(
		t, CreateTrackFavoriteEvent(
			ctx,
			&TrackFavoriteEvent{
				Source:           TrackFavoriteEventSourceAppleMusic,
				ProviderFavorite: true,
				Artist:           "Re-TROS",
				Album:            "CUT OFF! - EP",
				Track:            "A deathbed song",
			},
		),
	)
	var favEvent TrackFavoriteEvent
	require.NoError(t, GlobalDBForMysql.First(&favEvent).Error)
	require.Equal(t, "CUT OFF!", favEvent.Album)

	playRec := &TrackPlayRecord{
		Source:   "Apple Music",
		Artist:   "Re-TROS",
		Album:    "CUT OFF! - EP",
		Track:    "A deathbed song",
		PlayTime: time.Now(),
	}
	require.NoError(t, InsertTrackPlayRecord(ctx, playRec))
	require.Equal(t, "CUT OFF!", playRec.Album)
	require.Equal(t, "ep", playRec.ReleaseType)

	// 4. 待归因 IdentityKey 对带后缀与干净标题归为同一键。
	require.Equal(
		t,
		normalizePendingAlbumIdentity("Re-TROS", "", "CUT OFF! - EP", ""),
		normalizePendingAlbumIdentity("Re-TROS", "", "CUT OFF!", ""),
	)
}

func TestCleanAlbumReleaseTypeSuffixesDryRunAndApply(t *testing.T) {
	db := newAlbumSuffixCleanupTestDB(t, "clean_album_suffix_e2e")
	ctx := t.Context()

	// 准备专辑（已无后缀）
	require.NoError(
		t, db.Exec(
			`INSERT INTO album(id, name, artist, release_type, play_count) VALUES (273, 'CUT OFF!', 'Re-TROS', 'album', 10)`,
		).Error,
	)

	// 准备 track：
	// - id=656：无冲突的脏 track（"CUT OFF! - EP"）
	// - id=501：干净 track（"CUT OFF!" / "Laugh From The Time"）
	// - id=533：与 id=501 冲突的脏 track（"CUT OFF! - EP" / "Laugh From The Time"），必须保留不删并迁移引用
	require.NoError(
		t, db.Exec(
			`INSERT INTO track(id, artist, album, album_subtitle, track, disc_number, track_number, play_count, genre)
			 VALUES
			 (656, 'Re-TROS', 'CUT OFF! - EP', '', 'A deathbed song', 1, 2, 1, 'Post-Punk'),
			 (501, 'Re-TROS', 'CUT OFF!', '', 'Laugh From The Time', 1, 3, 6, 'Post-Punk'),
			 (533, 'Re-TROS', 'CUT OFF! - EP', '', 'Laugh From The Time', 1, 3, 0, '')`,
		).Error,
	)

	// 准备 track_lyrics：
	// - id=2603 (track_id=656, "CUT OFF! - EP") 与 id=4139 (track_id=0, "CUT OFF!") 重复冲突 -> 合并 track_id 后去重
	// - id=1275 (track_id=533, "CUT OFF! - EP", "Laugh From The Time") 无干净歌词行 -> 更新 album 并迁移 track_id 到 501
	require.NoError(
		t, db.Exec(
			`INSERT INTO track_lyrics(id, track_id, artist, album, track, lyrics_original, lyrics_source)
			 VALUES
			 (2603, 656, 'Re-TROS', 'CUT OFF! - EP', 'A deathbed song', '[00:01]old', 'LrcAPI'),
			 (4139, 0, 'Re-TROS', 'CUT OFF!', 'A deathbed song', '[00:01]new', 'LrcAPI'),
			 (1275, 533, 'Re-TROS', 'CUT OFF! - EP', 'Laugh From The Time', '[00:02]laugh', 'LrcAPI')`,
		).Error,
	)

	// 准备 track_play_records：
	// - id=8430：带 " - EP" 后缀，错标 release_type='album'
	// - id=10944：新插入的干净名记录，此前因 track.id=656 仍带后缀导致 resolved_track_id=0, album_id=0
	require.NoError(
		t, db.Exec(
			`INSERT INTO track_play_records(id, source, artist, album, album_subtitle, track, track_number, disc_number, release_type, resolved_track_id, album_id, resolution_status, play_time)
			 VALUES
			 (8430, 'Apple Music', 'Re-TROS', 'CUT OFF! - EP', '', 'A deathbed song', 2, 1, 'album', 656, 273, 'resolved', '2026-07-03 17:16:01'),
			 (10944, 'Apple Music', 'Re-TROS', 'CUT OFF!', '', 'A deathbed song', 2, 1, 'ep', 0, 0, 'pending', '2026-12-09 12:24:19')`,
		).Error,
	)

	// 准备其余各表脏记录
	require.NoError(
		t, db.Exec(
			`INSERT INTO track_insight(id, track_id, artist, album, track) VALUES (436, 533, 'Re-TROS', 'CUT OFF! - EP', 'Laugh From The Time')`,
		).Error,
	)
	require.NoError(
		t, db.Exec(
			`INSERT INTO album_insight(id, album_id, artist, album) VALUES (26, 273, 'Re-TROS', 'CUT OFF! - EP')`,
		).Error,
	)
	require.NoError(
		t, db.Exec(
			`INSERT INTO insight_job(id, analysis_target_type, status, target_key, album_id, artist, album, track, track_number, disc_number)
			 VALUES ('job-dirty', 'track', 'completed', 'track::Re-TROS::CUT OFF! - EP::A deathbed song::2::1', 0, 'Re-TROS', 'CUT OFF! - EP', 'A deathbed song', 2, 1)`,
		).Error,
	)
	require.NoError(
		t, db.Exec(
			`INSERT INTO track_favorite_event(id, source, artist, album, track, resolved_track_id)
			 VALUES (1, 'Apple Music', 'Re-TROS', 'CUT OFF! - EP', 'Laugh From The Time', 533)`,
		).Error,
	)
	require.NoError(
		t, db.Exec(
			`INSERT INTO pending_album_work_item(id, artist, album, album_subtitle, normalized_identity_key)
			 VALUES (1, 'Re-TROS', 'CUT OFF! - EP', '', 're-tros||cut off! - ep||')`,
		).Error,
	)

	// 1. 先执行 Dry-Run：必须精确统计但不改写数据库。
	dryReport, err := CleanAlbumReleaseTypeSuffixes(ctx, false)
	require.NoError(t, err)
	require.False(t, dryReport.Apply)
	require.Equal(t, int64(2), dryReport.TrackScanned)
	require.Equal(t, int64(1), dryReport.TrackUpdated)
	require.Equal(t, int64(1), dryReport.TrackConflicts)
	require.Equal(t, int64(2), dryReport.LyricsScanned)
	require.Equal(t, int64(1), dryReport.LyricsUpdated)
	require.Equal(t, int64(1), dryReport.LyricsMerged)
	require.Equal(t, int64(1), dryReport.PlayRecordsScanned)
	require.Equal(t, int64(1), dryReport.PlayRecordsUpdated)
	require.Equal(t, int64(1), dryReport.TrackInsightUpdated)
	require.Equal(t, int64(1), dryReport.AlbumInsightUpdated)
	require.Equal(t, int64(1), dryReport.InsightJobUpdated)
	require.Equal(t, int64(1), dryReport.FavoriteEventUpdated)
	require.Equal(t, int64(1), dryReport.PendingWorkItemUpdated)

	var untouchedTrack Track
	require.NoError(t, db.First(&untouchedTrack, 656).Error)
	require.Equal(t, "CUT OFF! - EP", untouchedTrack.Album)

	// 2. 执行 Apply：落库清洗、合并去重并对账流水。
	applyReport, err := CleanAlbumReleaseTypeSuffixes(ctx, true)
	require.NoError(t, err)
	require.True(t, applyReport.Apply)
	require.Equal(t, int64(1), applyReport.TrackUpdated)
	require.Equal(t, int64(1), applyReport.TrackConflicts)
	require.Equal(t, int64(3), applyReport.TrackRefsMigrated) // lyrics + insight + favorite_event
	require.Equal(t, int64(1), applyReport.LyricsUpdated)
	require.Equal(t, int64(1), applyReport.LyricsMerged)
	require.Equal(t, int64(1), applyReport.LyricsTrackIDBackfill)
	require.NotNil(t, applyReport.PlayRecordsReconciled)

	// 校验 track：656 已清洗，533 未被物理删除
	var cleanedTrack, conflictTrack Track
	require.NoError(t, db.First(&cleanedTrack, 656).Error)
	require.Equal(t, "CUT OFF!", cleanedTrack.Album)
	require.NoError(t, db.First(&conflictTrack, 533).Error)
	require.Equal(t, "CUT OFF! - EP", conflictTrack.Album)

	// 校验 track_lyrics：2603 已合并去重，4139 继承了 track_id=656，1275 迁移了 track_id=501 且清洗了专辑名
	var lyricsCount int64
	require.NoError(t, db.Model(&TrackLyrics{}).Count(&lyricsCount).Error)
	require.Equal(t, int64(2), lyricsCount)

	var keptLyrics, laughLyrics TrackLyrics
	require.NoError(t, db.First(&keptLyrics, 4139).Error)
	require.Equal(t, int64(656), keptLyrics.TrackID)
	require.Equal(t, "[00:01]new", keptLyrics.LyricsOriginal)
	require.NoError(t, db.First(&laughLyrics, 1275).Error)
	require.Equal(t, int64(501), laughLyrics.TrackID)
	require.Equal(t, "CUT OFF!", laughLyrics.Album)

	// 校验 track_play_records：8430 修复为 ep，10944 自动对账关联到 track_id=656 与 album_id=273
	var rec8430, rec10944 TrackPlayRecord
	require.NoError(t, db.First(&rec8430, 8430).Error)
	require.Equal(t, "CUT OFF!", rec8430.Album)
	require.Equal(t, "ep", rec8430.ReleaseType)
	require.NoError(t, db.First(&rec10944, 10944).Error)
	require.Equal(t, int64(656), rec10944.ResolvedTrackID)
	require.Equal(t, int64(273), rec10944.AlbumID)
	require.Equal(t, TrackPlayRecordResolutionResolved, rec10944.ResolutionStatus)

	// 校验其余关联表
	var ti TrackInsight
	require.NoError(t, db.First(&ti, 436).Error)
	require.Equal(t, "CUT OFF!", ti.Album)
	require.Equal(t, int64(501), ti.TrackID)

	var ai AlbumInsight
	require.NoError(t, db.First(&ai, 26).Error)
	require.Equal(t, "CUT OFF!", ai.Album)

	var ij InsightJob
	require.NoError(t, db.First(&ij, "id = ?", "job-dirty").Error)
	require.Equal(t, "CUT OFF!", ij.Album)
	require.Equal(t, "track::Re-TROS::CUT OFF!::A deathbed song::2::1", ij.TargetKey)

	var tfe TrackFavoriteEvent
	require.NoError(t, db.First(&tfe, 1).Error)
	require.Equal(t, "CUT OFF!", tfe.Album)
	require.Equal(t, int64(501), tfe.ResolvedTrackID)

	var pawi PendingAlbumWorkItem
	require.NoError(t, db.First(&pawi, 1).Error)
	require.Equal(t, "CUT OFF!", pawi.Album)
	require.Equal(t, "re-tros||cut off!||", pawi.NormalizedIdentityKey)
}
