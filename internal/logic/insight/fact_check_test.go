package insight

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/ai"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

type stubFactCheckerLLM struct {
	checkFn func(ctx context.Context, req ai.FactCheckRequest) (*ai.FactCheckResult, error)
	calls   int
	lastReq ai.FactCheckRequest
}

func (s *stubFactCheckerLLM) AnalyzeTrack(_ context.Context, _ ai.TrackAnalysisRequest) (
	*ai.TrackAnalysisResult, error,
) {
	return nil, errors.New("unused")
}

func (s *stubFactCheckerLLM) AnalyzeAlbum(_ context.Context, _ ai.AlbumAnalysisRequest) (
	*ai.AlbumAnalysisResult, error,
) {
	return nil, errors.New("unused")
}

func (s *stubFactCheckerLLM) AnalyzeTrackStream(_ context.Context, _ ai.TrackAnalysisRequest) (<-chan string, error) {
	return nil, errors.New("unused")
}

func (s *stubFactCheckerLLM) FactCheck(ctx context.Context, req ai.FactCheckRequest) (*ai.FactCheckResult, error) {
	s.calls++
	s.lastReq = req
	if s.checkFn != nil {
		return s.checkFn(ctx, req)
	}
	return &ai.FactCheckResult{
		Verdict:         "pass",
		Summary:         "ok",
		Issues:          []ai.FactCheckIssue{},
		CheckerProvider: "gemini:stub",
	}, nil
}

func TestCleanLyricsForFactCheck(t *testing.T) {
	t.Parallel()

	raw := "[00:01.20]In the next world war\n\n[00:05.30]In a jackknifed juggernaut\n[01:12.456]I am born again"
	cleaned := cleanLyricsForFactCheck(raw, 200)
	require.Equal(t, "In the next world war\nIn a jackknifed juggernaut\nI am born again", cleaned)
	require.Equal(t, "", cleanLyricsForFactCheck("   \n ", 200))

	longLyrics := "[00:01.00]Opening verse line one here\n[00:30.00]Middle chorus filler filler filler filler filler filler\n[03:10.00]For a minute there I lost myself"
	headTail := cleanLyricsForFactCheck(longLyrics, 60)
	require.Contains(t, headTail, "Opening verse")
	require.Contains(t, headTail, "...")
	require.Contains(t, headTail, "I lost myself")
}

func TestFactCheckInsightBuildsAlbumAndTrackGroundTruth(t *testing.T) {
	db := testutil.NewMemoryDB(
		t,
		`CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT, name TEXT, name_subtitle TEXT, release_date TEXT,
			original_release_date TEXT, genre TEXT, cover_art_url TEXT, cover_art_mime TEXT,
			cover_art_object_key TEXT, disc_count INTEGER DEFAULT 1, track_count INTEGER DEFAULT 0,
			release_type TEXT DEFAULT 'album', total_duration INTEGER DEFAULT 0, play_count INTEGER DEFAULT 0,
			sync_status INTEGER DEFAULT 0, musicbrainz_id TEXT, version INTEGER DEFAULT 1,
			created_at DATETIME, updated_at DATETIME
		);`,
		`CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT, album TEXT, album_subtitle TEXT, track TEXT, track_number INTEGER,
			disc_number INTEGER, duration INTEGER DEFAULT 0, play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0, is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0, album_id INTEGER DEFAULT 0,
			genre TEXT, release_date TEXT, musicbrainz_id TEXT, recording_mbid TEXT,
			merged_into_track_id INTEGER DEFAULT 0, version INTEGER DEFAULT 1,
			created_at DATETIME, updated_at DATETIME
		);`,
		`CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER, track_id INTEGER, disc_number INTEGER, track_number INTEGER,
			musicbrainz_recording_id TEXT, is_confirmed INTEGER DEFAULT 1, created_at DATETIME, updated_at DATETIME
		);`,
		`CREATE TABLE track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER, artist TEXT, album TEXT, track TEXT,
			lyrics_original TEXT, lyrics_translated TEXT, language TEXT, source TEXT,
			synced INTEGER DEFAULT 0, fetched_at DATETIME, created_at DATETIME, updated_at DATETIME
		);`,
		`CREATE TABLE album_neodb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER UNIQUE, neodb_uuid TEXT, neodb_url TEXT, confirmed INTEGER DEFAULT 0,
			title TEXT, description TEXT, company TEXT, release_date TEXT, rating REAL DEFAULT 0,
			rating_count INTEGER DEFAULT 0, rating_distribution_json TEXT, tags_json TEXT,
			external_resources_json TEXT, track_list TEXT, raw_json TEXT, fetched_at DATETIME,
			listened_marked_at DATETIME, review_uuid TEXT, review_url TEXT, review_title TEXT,
			review_content TEXT, review_visibility INTEGER DEFAULT 0, review_synced_at DATETIME,
			created_at DATETIME, updated_at DATETIME
		);`,
		`CREATE TABLE album_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER, artist TEXT, album TEXT, analysis_summary TEXT,
			analysis_by_section TEXT, background_info TEXT, era_context TEXT, llm_provider TEXT,
			metadata TEXT, is_disabled INTEGER DEFAULT 0, last_used_at DATETIME, created_at DATETIME, updated_at DATETIME
		);`,
		`CREATE TABLE track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER, album_id INTEGER, artist TEXT, album TEXT, track TEXT,
			track_number INTEGER, disc_number INTEGER, lyrics_translation TEXT, analysis_summary TEXT,
			analysis_by_section TEXT, background_info TEXT, era_context TEXT, llm_provider TEXT,
			metadata TEXT, is_disabled INTEGER DEFAULT 0, last_used_at DATETIME, created_at DATETIME, updated_at DATETIME
		);`,
	)
	testutil.SetupTestGlobalMySQL(t, db)

	require.NoError(
		t,
		db.Exec(`INSERT INTO album (id, artist, name, release_date, genre) VALUES (201, 'Radiohead', 'OK Computer', '1997-05-21', 'Alternative Rock')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, album_id, artist, album, track, track_number, disc_number, duration) VALUES (1, 201, 'Radiohead', 'OK Computer', 'Karma Police', 6, 1, 261)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, album_id, artist, album, track, track_number, disc_number, duration) VALUES (2, 201, 'Radiohead', 'OK Computer', 'Fitter Happier', 7, 1, 117)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_album (album_id, track_id, disc_number, track_number) VALUES (201, 1, 1, 6), (201, 2, 1, 7)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_lyrics (track_id, artist, album, track, lyrics_original) VALUES (1, 'Radiohead', 'OK Computer', 'Karma Police', '[03:10.00]For a minute there, I lost myself')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO album_neodb (album_id, neodb_uuid, company, description, release_date) VALUES (201, 'uuid-201', 'Parlophone', 'Third studio album by Radiohead.', '1997-05-21')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO album_insight (id, album_id, artist, album, analysis_summary, analysis_by_section, background_info, era_context, llm_provider) VALUES (52, 201, 'Radiohead', 'OK Computer', '总结文本', '{"musical_analysis":"我不在这儿"}', '封面是键盘', '1997语境', 'omlx:Qwen4-35B')`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_insight (id, track_id, album_id, artist, album, track, track_number, disc_number, analysis_summary, analysis_by_section, llm_provider) VALUES (571, 1, 201, 'Radiohead', 'OK Computer', 'Karma Police', 6, 1, '单曲总结', '{"literary_analysis":"分析正文"}', 'omlx:Qwen4-35B')`).Error,
	)

	// 验证底层 GroundTruth 聚合与 Sections 构建
	albumInsight, err := model.GetAlbumInsightByID(t.Context(), 52)
	require.NoError(t, err)
	albumGT := loadAlbumGroundTruth(t.Context(), albumInsight.AlbumID)
	require.Equal(t, "1997-05-21", albumGT.ReleaseDate)
	require.Equal(t, "Parlophone", albumGT.Company)
	require.Equal(t, "Alternative Rock", albumGT.Genre)
	require.Len(t, albumGT.Tracklist, 2)
	require.Equal(t, int8(6), albumGT.Tracklist[0].TrackNumber)
	require.Equal(t, "Karma Police", albumGT.Tracklist[0].Title)
	require.Len(t, albumGT.Lyrics, 1)
	require.Equal(t, "For a minute there, I lost myself", albumGT.Lyrics[0].Lyrics)

	trackInsight, err := model.GetTrackInsightByID(t.Context(), 571)
	require.NoError(t, err)
	trackGT := loadTrackGroundTruth(t.Context(), trackInsight)
	require.Equal(t, "Parlophone", trackGT.Company)
	require.Len(t, trackGT.Lyrics, 1)
	require.Equal(t, "For a minute there, I lost myself", trackGT.Lyrics[0].Lyrics)

	sections := buildInsightSectionsMap(
		albumInsight.AnalysisSummary,
		albumInsight.BackgroundInfo,
		albumInsight.EraContext,
		albumInsight.AnalysisBySection,
	)
	require.Equal(t, "总结文本", sections["analysis_summary"])
	require.Equal(t, "我不在这儿", sections["musical_analysis"])
	require.Equal(t, "封面是键盘", sections["background_info"])
	require.Equal(t, "1997语境", sections["era_context"])

	// stub checker 验证接口契约
	stub := &stubFactCheckerLLM{}
	res, err := stub.FactCheck(
		t.Context(), ai.FactCheckRequest{
			TargetType:  common.AnalysisTargetTypeAlbum,
			InsightID:   52,
			Sections:    sections,
			GroundTruth: albumGT,
		},
	)
	require.NoError(t, err)
	require.Equal(t, "pass", res.Verdict)
	require.Equal(t, 1, stub.calls)
}
