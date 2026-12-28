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
	t.Cleanup(func() {
		config.ConfigObj.AI.Gemini.APIKey = oldGeminiKey
	})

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
