package artistprofile

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/theaudiodb"
	"github.com/vincentchyu/sonic-lens/core/wikipedia"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

func TestFetchBioCascadeAndSave(t *testing.T) {
	db := testutil.NewMemoryDB(t, artistProfileTestDDL)
	testutil.SetupTestGlobalMySQL(t, db)

	profile := &model.ArtistProfile{
		ArtistName:          "Pink Floyd",
		NormalizedArtistKey: model.NormalizeArtistProfileKey("Pink Floyd"),
		ArtistMBID:          "83d91898-7763-47d7-b03b-b92132375c47",
	}
	require.NoError(t, db.Create(profile).Error)

	oldFactory := defaultBioFetcherFactory
	t.Cleanup(func() { defaultBioFetcherFactory = oldFactory })
	defaultBioFetcherFactory = func() BioFetcher {
		return BioFetcher{
			LookupURLRels: func(_ context.Context, _ string) ([]string, error) {
				return []string{"https://www.wikidata.org/wiki/Q1299"}, nil
			},
			ResolveSitelinks: func(_ context.Context, qid string) (map[string]string, error) {
				require.Equal(t, "Q1299", qid)
				return map[string]string{"zh": "平克·弗洛伊德", "en": "Pink Floyd"}, nil
			},
			FetchWikiSummary: func(_ context.Context, lang, title string) (*wikipedia.SummaryResult, error) {
				if lang == "zh" {
					return &wikipedia.SummaryResult{
						Lang:    "zh",
						Title:   title,
						Extract: "平克·弗洛伊德是一支英国摇滚乐队。",
						PageURL: "https://zh.wikipedia.org/wiki/Pink_Floyd",
					}, nil
				}
				return &wikipedia.SummaryResult{
					Lang:    "en",
					Title:   title,
					Extract: "Pink Floyd are an English rock band.",
					PageURL: "https://en.wikipedia.org/wiki/Pink_Floyd",
				}, nil
			},
			FetchWikiInfobox: func(_ context.Context, lang, _ string) (*wikipedia.ArtistInfobox, error) {
				if lang == "zh" {
					return &wikipedia.ArtistInfobox{
						Type:        "乐队",
						Origin:      "英国伦敦",
						YearsActive: "1965年—1995年",
						Genres:      []string{"前卫摇滚", "迷幻摇滚"},
					}, nil
				}
				return nil, wikipedia.ErrNotFound
			},
			LookupAudioDBMBID: func(_ context.Context, _ string) (*theaudiodb.Artist, error) {
				return &theaudiodb.Artist{
					IDArtist: "111258", StrArtist: "Pink Floyd", StrBiographyEN: "English rock band.",
				}, nil
			},
			SearchAudioDBName: func(_ context.Context, _ string) (*theaudiodb.Artist, error) {
				return nil, theaudiodb.ErrNotFound
			},
		}
	}

	svc := NewService()
	res, err := svc.FetchBio(t.Context(), profile.ID, BioFetchRequest{Save: true})
	require.NoError(t, err)
	require.Equal(t, "ok", res.Status)
	require.True(t, res.Saved)
	require.NotNil(t, res.Selected)
	require.Equal(t, common.ArtistBioSourceWikipediaZH, res.Selected.Source)
	require.Len(t, res.Candidates, 3)

	stored, err := model.GetArtistProfileByID(t.Context(), profile.ID)
	require.NoError(t, err)
	require.Equal(t, "平克·弗洛伊德是一支英国摇滚乐队。", stored.Bio)
	require.Equal(t, "wikipedia_zh", stored.BioSource)
	require.Equal(t, "https://zh.wikipedia.org/wiki/Pink_Floyd", stored.BioSourceURL)
	require.Contains(t, stored.BioMeta, "前卫摇滚")
	require.Contains(t, stored.BioMeta, "英国伦敦")
	require.NotNil(t, stored.BioUpdatedAt)
}
