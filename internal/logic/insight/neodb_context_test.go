package insight

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	neodblogic "github.com/vincentchyu/sonic-lens/internal/logic/neodb"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

type stubNeoDBService struct {
	previewFn func(ctx context.Context, albumID int64, commentLimit, reviewLimit int) (
		*neodblogic.ContextPreview, error,
	)
}

func (s *stubNeoDBService) GetAlbumNeoDB(context.Context, int64) (*neodblogic.AlbumNeoDBView, error) {
	return nil, nil
}

func (s *stubNeoDBService) SearchCandidates(context.Context, int64, string) ([]neodblogic.CandidateView, error) {
	return nil, nil
}

func (s *stubNeoDBService) BindAlbum(context.Context, int64, string, bool) (*neodblogic.AlbumNeoDBView, error) {
	return nil, nil
}

func (s *stubNeoDBService) RefreshAlbum(context.Context, int64) (*neodblogic.AlbumNeoDBView, error) {
	return nil, nil
}

func (s *stubNeoDBService) BackfillAlbumCover(context.Context, int64) (*neodblogic.AlbumNeoDBView, error) {
	return nil, nil
}

func (s *stubNeoDBService) UnbindAlbum(context.Context, int64) error {
	return nil
}

func (s *stubNeoDBService) PreviewMarkAlbumListened(context.Context, int64) (
	*neodblogic.MarkAlbumListenedPreview, error,
) {
	return nil, nil
}

func (s *stubNeoDBService) MarkAlbumListened(context.Context, int64) (*neodblogic.MarkAlbumListenedPreview, error) {
	return nil, nil
}

func (s *stubNeoDBService) GetAlbumReview(context.Context, int64) (*neodblogic.AlbumReviewView, error) {
	return nil, nil
}

func (s *stubNeoDBService) GetAlbumReviewWithOptions(context.Context, int64, bool) (
	*neodblogic.AlbumReviewView, error,
) {
	return nil, nil
}

func (s *stubNeoDBService) PublishAlbumReview(
	context.Context, int64, neodblogic.PublishAlbumReviewInput,
) (*neodblogic.AlbumReviewView, error) {
	return nil, nil
}

func (s *stubNeoDBService) BuildContextPreview(
	ctx context.Context, albumID int64, commentLimit, reviewLimit int,
) (*neodblogic.ContextPreview, error) {
	return s.previewFn(ctx, albumID, commentLimit, reviewLimit)
}

func (s *stubNeoDBService) BuildContextPreviewWithAutoMatch(
	ctx context.Context, albumID int64, commentLimit, reviewLimit int, _ bool,
) (*neodblogic.ContextPreview, error) {
	return s.previewFn(ctx, albumID, commentLimit, reviewLimit)
}

func TestResolveAlbumExternalContext(t *testing.T) {
	t.Parallel()

	longDesc := strings.Repeat("白", 1300)
	samplePreview := &neodblogic.ContextPreview{
		AlbumID:           7,
		Bound:             true,
		FilteredSelfCount: 1,
		Album: &neodblogic.AlbumNeoDBView{
			AlbumID:            7,
			NeoDBUUID:          "7VVMknuzuiYJnk9bunjO4A",
			NeoDBURL:           "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A",
			Title:              "如意里",
			Description:        longDesc,
			Company:            "兵马司唱片 Maybe Mars",
			ReleaseDate:        "2020-01-13",
			Rating:             8.0,
			RatingCount:        23,
			RatingDistribution: []int{4, 0, 13, 57, 26},
			Tags:               []string{"rock", "南京"},
			FetchedAt:          time.Now(),
		},
		Comments: []neodblogic.PostContextItem{
			{PostID: "c1", Kind: "comment", Author: "A", Rating: 10, FavouritesCount: 5, Content: "短评一"},
			{PostID: "c2", Kind: "comment", Author: "B", Rating: 8, FavouritesCount: 2, Content: "短评二"},
			{PostID: "c3", Kind: "comment", Author: "C", FavouritesCount: 1, Content: strings.Repeat("评", 250)},
		},
		Reviews: []neodblogic.PostContextItem{
			{PostID: "r1", Kind: "review", Author: "R1", FavouritesCount: 9, Content: strings.Repeat("长", 700)},
			{PostID: "r2", Kind: "review", Author: "R2", FavouritesCount: 3, Content: "第二篇长评"},
		},
	}

	svc := &stubNeoDBService{
		previewFn: func(ctx context.Context, albumID int64, commentLimit, reviewLimit int) (
			*neodblogic.ContextPreview, error,
		) {
			return samplePreview, nil
		},
	}

	t.Run(
		"disabled_mode", func(t *testing.T) {
			ctxData, audit := resolveAlbumExternalContext(
				t.Context(), svc, 7, &AlbumExternalContextOptions{Mode: "disabled"},
			)
			require.Nil(t, ctxData)
			require.Nil(t, audit)
		},
	)

	t.Run(
		"auto_mode_with_truncation", func(t *testing.T) {
			ctxData, audit := resolveAlbumExternalContext(t.Context(), svc, 7, nil)
			require.NotNil(t, ctxData)
			require.NotNil(t, audit)
			require.Equal(t, "neodb", ctxData.Source)
			require.Equal(t, "7VVMknuzuiYJnk9bunjO4A", ctxData.SourceUUID)
			require.LessOrEqual(t, len([]rune(ctxData.Description)), maxNeoDBDescriptionRunes+1)
			require.Len(t, ctxData.Comments, 3)
			require.LessOrEqual(t, len([]rune(ctxData.Comments[2].Content)), maxNeoDBCommentRunes+1)
			require.Len(t, ctxData.Reviews, 1)
			require.LessOrEqual(t, len([]rune(ctxData.Reviews[0].Content)), maxNeoDBReviewRunes+1)
			require.Equal(t, 1, audit["filtered_self_count"])
			require.Equal(t, "auto", audit["mode"])
		},
	)

	t.Run(
		"custom_mode_exact_selection", func(t *testing.T) {
			incDesc := false
			incMeta := true
			ctxData, audit := resolveAlbumExternalContext(
				t.Context(), svc, 7, &AlbumExternalContextOptions{
					Mode:               "custom",
					IncludeDescription: &incDesc,
					IncludeMeta:        &incMeta,
					SelectedCommentIDs: []string{"c2"},
					SelectedReviewIDs:  []string{"r2"},
				},
			)
			require.NotNil(t, ctxData)
			require.Empty(t, ctxData.Description)
			require.Equal(t, "兵马司唱片 Maybe Mars", ctxData.Company)
			require.Len(t, ctxData.Comments, 1)
			require.Equal(t, "短评二", ctxData.Comments[0].Content)
			require.Len(t, ctxData.Reviews, 1)
			require.Equal(t, "第二篇长评", ctxData.Reviews[0].Content)
			require.Equal(t, false, audit["included_description"])
			require.Equal(t, true, audit["included_meta"])
		},
	)

	t.Run(
		"silent_fallback_on_error_or_unbound", func(t *testing.T) {
			errSvc := &stubNeoDBService{
				previewFn: func(context.Context, int64, int, int) (*neodblogic.ContextPreview, error) {
					return nil, errors.New("network timeout")
				},
			}
			ctxData, audit := resolveAlbumExternalContext(t.Context(), errSvc, 7, nil)
			require.Nil(t, ctxData)
			require.Nil(t, audit)

			unboundSvc := &stubNeoDBService{
				previewFn: func(context.Context, int64, int, int) (*neodblogic.ContextPreview, error) {
					return &neodblogic.ContextPreview{AlbumID: 7, Bound: false}, nil
				},
			}
			ctxData, audit = resolveAlbumExternalContext(t.Context(), unboundSvc, 7, nil)
			require.Nil(t, ctxData)
			require.Nil(t, audit)
		},
	)
}

func TestExternalContextOptionsSerialization(t *testing.T) {
	t.Parallel()

	incDesc := true
	incMeta := false
	raw := marshalAlbumExternalContextOptions(
		&AlbumExternalContextOptions{
			Mode:               "custom",
			NeoDBUUID:          "7VVMknuzuiYJnk9bunjO4A",
			IncludeDescription: &incDesc,
			IncludeMeta:        &incMeta,
			SelectedCommentIDs: []string{"c1"},
		},
	)
	require.NotEmpty(t, raw)

	restored := unmarshalAlbumExternalContextOptions(raw)
	require.NotNil(t, restored)
	require.Equal(t, "custom", restored.Mode)
	require.NotNil(t, restored.IncludeDescription)
	require.True(t, *restored.IncludeDescription)
	require.NotNil(t, restored.IncludeMeta)
	require.False(t, *restored.IncludeMeta)
	require.Equal(t, []string{"c1"}, restored.SelectedCommentIDs)
}

func TestResolveTrackAlbumContext(t *testing.T) {
	db := testutil.NewMemoryDB(
		t,
		`CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			name_subtitle TEXT,
			title_metadata TEXT,
			artist TEXT NOT NULL,
			release_date TEXT,
			original_release_date TEXT,
			genre TEXT,
			country TEXT,
			status TEXT,
			packaging TEXT,
			barcode TEXT,
			total_discs INTEGER DEFAULT 1,
			disc_infos TEXT,
			sync_status INTEGER DEFAULT 0,
			release_type TEXT,
			cover_art_url TEXT,
			cover_art_mime TEXT,
			cover_art_object_key TEXT,
			play_count INTEGER DEFAULT 0,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			track_number INTEGER,
			disc_number INTEGER DEFAULT 1,
			mb_recording_id TEXT,
			track TEXT,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE album_neodb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL UNIQUE,
			neodb_uuid TEXT NOT NULL,
			neodb_url TEXT,
			confirmed INTEGER DEFAULT 0,
			title TEXT,
			description TEXT,
			company TEXT,
			release_date TEXT,
			rating REAL DEFAULT 0,
			rating_count INTEGER DEFAULT 0,
			rating_distribution_json TEXT,
			tags_json TEXT,
			external_resources_json TEXT,
			track_list TEXT,
			raw_json TEXT,
			fetched_at DATETIME,
			listened_marked_at DATETIME,
			review_uuid TEXT DEFAULT '',
			review_url TEXT DEFAULT '',
			review_title TEXT DEFAULT '',
			review_content TEXT,
			review_visibility INTEGER DEFAULT 0,
			review_synced_at DATETIME,
			created_at DATETIME,
			updated_at DATETIME
		)`,
		`CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME
		)`,
	)
	testutil.SetupTestGlobalMySQL(t, db)

	require.NoError(
		t, db.Create(
			&model.Album{
				ID:          273,
				Artist:      "Re-TROS",
				Name:        "Cut Off!",
				ReleaseDate: "2005-11-25",
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&model.Album{
				ID:          274,
				Artist:      "Re-TROS",
				Name:        "Unbound Album",
				ReleaseDate: "2017-01-01",
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&model.TrackAlbum{
				TrackID:     901,
				AlbumID:     273,
				TrackNumber: 1,
				DiscNumber:  1,
				Track:       "Die in 1977",
			},
		).Error,
	)
	require.NoError(
		t, db.Create(
			&model.AlbumNeoDB{
				AlbumID:     273,
				NeoDBUUID:   "5mPJQuIs9SO8eTMoerVX9q",
				Title:       "CUT OFF！",
				Company:     "摩登天空",
				ReleaseDate: "2005-01-01",
				TagsJSON:    `["t1","t2","t3","t4","t5","t6","t7","t8","t9","t10"]`,
				Description: strings.Repeat("重", 700),
			},
		).Error,
	)

	ctx := t.Context()

	// 1. 通过 track_album 关联命中本地 album_neodb
	albumCtx, audit := resolveTrackAlbumContext(ctx, &model.Track{ID: 901}, "Re-TROS", "Cut Off!")
	require.NotNil(t, albumCtx)
	require.NotNil(t, audit)
	require.Equal(t, int64(273), albumCtx.AlbumID)
	require.Equal(t, "2005-11-25", albumCtx.ReleaseDate)
	require.Equal(t, "摩登天空", albumCtx.Company)
	require.Len(t, albumCtx.Tags, maxTrackNeoDBTags)
	require.LessOrEqual(t, len([]rune(albumCtx.Description)), maxTrackNeoDBDescriptionRunes+1)
	require.Equal(t, true, audit["included_description"])

	// 2. trackObj 未传时兜底按 (artist, album) 命中
	fallbackCtx, _ := resolveTrackAlbumContext(ctx, nil, "Re-TROS", "Cut Off!")
	require.NotNil(t, fallbackCtx)
	require.Equal(t, "5mPJQuIs9SO8eTMoerVX9q", fallbackCtx.NeoDBUUID)

	// 3. 未绑定 album_neodb 的专辑静默返回 nil
	unboundCtx, unboundAudit := resolveTrackAlbumContext(ctx, nil, "Re-TROS", "Unbound Album")
	require.Nil(t, unboundCtx)
	require.Nil(t, unboundAudit)
}
