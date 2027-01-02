package insight

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/ai"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

func TestPickBestTrackInsightWithScoresPrefersHigherScore(t *testing.T) {
	t.Parallel()

	older := &model.TrackInsight{
		ID:        1,
		CreatedAt: time.Date(2026, 3, 20, 10, 0, 0, 0, time.UTC),
	}
	newer := &model.TrackInsight{
		ID:        2,
		CreatedAt: time.Date(2026, 3, 21, 10, 0, 0, 0, time.UTC),
	}

	best := pickBestTrackInsightWithScores(
		[]*model.TrackInsight{older, newer},
		map[int64]int{
			1: 5,
			2: 3,
		},
	)

	require.NotNil(t, best)
	require.Equal(t, int64(1), best.ID)
}

func TestPickBestTrackInsightWithScoresPrefersNewestOnTie(t *testing.T) {
	t.Parallel()

	older := &model.TrackInsight{
		ID:        11,
		CreatedAt: time.Date(2026, 3, 20, 10, 0, 0, 0, time.UTC),
	}
	newer := &model.TrackInsight{
		ID:        12,
		CreatedAt: time.Date(2026, 3, 21, 10, 0, 0, 0, time.UTC),
	}

	best := pickBestTrackInsightWithScores(
		[]*model.TrackInsight{older, newer},
		map[int64]int{
			11: 4,
			12: 4,
		},
	)

	require.NotNil(t, best)
	require.Equal(t, int64(12), best.ID)
}

func TestBuildInsightJobNormalizesTrackIdentityFromLibrary(t *testing.T) {
	db := testutil.NewMemoryDB(
		t,
		`CREATE TABLE IF NOT EXISTS track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			album_subtitle TEXT NOT NULL DEFAULT '',
			track TEXT NOT NULL DEFAULT '',
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0,
			version INTEGER DEFAULT 1,
			album_artist TEXT DEFAULT '',
			track_number INTEGER NOT NULL DEFAULT 0,
			disc_number INTEGER NOT NULL DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			composer TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			source TEXT DEFAULT '',
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			created_at DATETIME,
			updated_at DATETIME,
			merged_into_track_id INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL DEFAULT '',
			entity_id INTEGER NOT NULL DEFAULT 0,
			operation TEXT NOT NULL DEFAULT '',
			created_at DATETIME
		);`,
	)
	testutil.SetupTestGlobalMySQL(t, db)

	require.NoError(
		t, db.Create(
			&model.Track{
				Artist:      "声音玩具",
				Album:       "劳动之余",
				Track:       "你的城市",
				TrackNumber: 2,
				DiscNumber:  1,
			},
		).Error,
	)

	oldGeminiKey := config.ConfigObj.AI.Gemini.APIKey
	config.ConfigObj.AI.Gemini.APIKey = "test-key"
	t.Cleanup(
		func() {
			config.ConfigObj.AI.Gemini.APIKey = oldGeminiKey
		},
	)

	svc := &serviceImpl{}
	job, err := svc.buildInsightJob(
		t.Context(),
		CreateInsightJobRequest{
			TargetType:  common.AnalysisTargetTypeTrack,
			Artist:      "声音玩具",
			Album:       "劳动之余 - EP",
			Track:       "你的城市",
			TrackNumber: 0,
			DiscNumber:  0,
		},
		ai.ResolvedProviderSelection{
			Platform: common.AIModelPlatformGemini,
			Model:    "models/gemini-4-hydrogen",
		},
	)
	require.NoError(t, err)
	require.Equal(t, int8(2), job.TrackNumber)
	require.Equal(t, int8(1), job.DiscNumber)
	require.Equal(t, "劳动之余", job.Album)
	require.Equal(t, "track::声音玩具::劳动之余::你的城市::2::1", job.TargetKey)
}

func TestTruncatePromptTextUsesRuneLength(t *testing.T) {
	t.Parallel()

	got := truncatePromptText("你好世界和平", 4)
	require.Equal(t, "你好世界...", got)
}

func TestGetInsightOnlyByTrackIDIgnoresStaleAlbumName(t *testing.T) {
	db := testutil.NewMemoryDB(
		t,
		`CREATE TABLE IF NOT EXISTS track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL DEFAULT '',
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0,
			version INTEGER DEFAULT 1,
			album_artist TEXT DEFAULT '',
			track_number INTEGER NOT NULL DEFAULT 0,
			disc_number INTEGER NOT NULL DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			composer TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			source TEXT DEFAULT '',
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			created_at DATETIME,
			updated_at DATETIME,
			merged_into_track_id INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			disc_number INTEGER DEFAULT 1,
			track_number INTEGER DEFAULT 0,
			track TEXT DEFAULT '',
			mb_recording_id TEXT DEFAULT '',
			created_at DATETIME,
			updated_at DATETIME
		);
		CREATE TABLE IF NOT EXISTS track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL DEFAULT 0,
			artist TEXT NOT NULL DEFAULT '',
			album TEXT NOT NULL DEFAULT '',
			track TEXT NOT NULL DEFAULT '',
			lyrics_translation TEXT DEFAULT '',
			analysis_summary TEXT DEFAULT '',
			analysis_by_section TEXT DEFAULT '{}',
			background_info TEXT DEFAULT '',
			era_context TEXT DEFAULT '',
			llm_provider TEXT DEFAULT '',
			lang_source TEXT DEFAULT '',
			lang_target TEXT DEFAULT '',
			metadata TEXT DEFAULT '',
			like_count INTEGER DEFAULT 0,
			dislike_count INTEGER DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME,
			last_used_at DATETIME,
			is_disabled INTEGER DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS track_insight_feedbacks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			insight_id INTEGER NOT NULL,
			score INTEGER NOT NULL,
			comment TEXT DEFAULT '',
			reason_codes TEXT DEFAULT '[]',
			section_key TEXT DEFAULT '',
			source_platform TEXT DEFAULT '',
			created_at DATETIME
		);
		CREATE TABLE IF NOT EXISTS library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL DEFAULT '',
			entity_id INTEGER NOT NULL DEFAULT 0,
			operation TEXT NOT NULL DEFAULT '',
			created_at DATETIME
		);`,
	)
	testutil.SetupTestGlobalMySQL(t, db)

	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, track_number, disc_number) VALUES (5603, '腰', 'Better Late Than Never (相見恨晚)', '情书', 1, 1)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_album (track_id, album_id, disc_number, track_number, track) VALUES (5603, 4694, 1, 1, '情书')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_insight (id, track_id, artist, album, track, analysis_summary, is_disabled) VALUES (901, 5603, '腰', '相见恨晚', '情书', '目标专辑音眸', 0)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_insight (id, track_id, artist, album, track, analysis_summary, is_disabled) VALUES (902, 381, '腰', 'Better Late Than Never (相見恨晚)', '情书', '同名其他专辑音眸', 0)`).Error,
	)

	svc := &serviceImpl{}
	results, err := svc.GetInsightOnlyByTrackID(
		t.Context(), 5603, "腰", "Better Late Than Never (相見恨晚)", "情书", 1, 1,
	)
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, int64(901), results[0].ID)
	require.Equal(t, int64(4694), results[0].AlbumID)
}
