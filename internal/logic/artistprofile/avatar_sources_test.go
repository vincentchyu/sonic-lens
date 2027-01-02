package artistprofile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/lastfm"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

type fakeAvatarStorage struct {
	uploadedKey   string
	uploadedMime  string
	uploadedBytes []byte
}

func (f *fakeAvatarStorage) CheckObjectExists(context.Context, string) (bool, string, error) {
	return false, "", nil
}
func (f *fakeAvatarStorage) UploadFileToObject(context.Context, string, string, string) error {
	return nil
}
func (f *fakeAvatarStorage) UploadBytesToObject(
	_ context.Context, objectKey string, payload []byte, contentType string,
) error {
	f.uploadedKey = objectKey
	f.uploadedMime = contentType
	f.uploadedBytes = payload
	return nil
}
func (f *fakeAvatarStorage) DeleteObject(context.Context, string) error    { return nil }
func (f *fakeAvatarStorage) DeleteObjects(context.Context, []string) error { return nil }
func (f *fakeAvatarStorage) GetObjectCDNURL(objectKey string) string {
	return "/bucket/" + objectKey
}
func (f *fakeAvatarStorage) BuildOriginalObjectKey(bucket, seed string) string {
	return bucket + "/orig/" + seed
}

type fakeAvatarProvider struct {
	name      common.ArtistAvatarSource
	enabled   bool
	exactMBID bool
	result    *AvatarProviderResult
	err       error
}

func (f *fakeAvatarProvider) Name() common.ArtistAvatarSource { return f.name }
func (f *fakeAvatarProvider) Enabled() bool                   { return f.enabled }
func (f *fakeAvatarProvider) SupportsExactMBID() bool         { return f.exactMBID }
func (f *fakeAvatarProvider) Search(context.Context, AvatarQuery) (*AvatarProviderResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

const artistProfileTestDDL = `
	CREATE TABLE artist_profile (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		artist_name TEXT NOT NULL,
		normalized_artist_key TEXT NOT NULL UNIQUE,
		artist_mbid TEXT DEFAULT '',
		avatar_url TEXT DEFAULT '',
		avatar_mime TEXT DEFAULT '',
		avatar_object_key TEXT DEFAULT '',
		avatar_source_meta TEXT DEFAULT '',
		bio TEXT DEFAULT '',
		bio_source TEXT DEFAULT '',
		bio_source_url TEXT DEFAULT '',
		bio_updated_at DATETIME DEFAULT NULL,
		bio_meta TEXT DEFAULT '',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
`

var tinyPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00,
	0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
}

func setupAvatarSourceTest(t *testing.T, providers []AvatarSourceProvider) (*fakeAvatarStorage, *httptest.Server) {
	t.Helper()
	db := testutil.NewMemoryDB(t, artistProfileTestDDL)
	testutil.SetupTestGlobalMySQL(t, db)

	storage := &fakeAvatarStorage{}
	origStorage := objectStorageGet
	objectStorageGet = func() objectstorage.Provider { return storage }
	t.Cleanup(func() { objectStorageGet = origStorage })

	origFactory := avatarProvidersFactory
	avatarProvidersFactory = func() []AvatarSourceProvider { return providers }
	t.Cleanup(func() { avatarProvidersFactory = origFactory })

	imgSrv := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(tinyPNG)
			},
		),
	)
	t.Cleanup(imgSrv.Close)

	origDownload := downloadArtistImage
	downloadArtistImage = func(ctx context.Context, rawURL string) ([]byte, string, error) {
		return tinyPNG, "image/png", nil
	}
	t.Cleanup(func() { downloadArtistImage = origDownload })

	return storage, imgSrv
}

func TestPreviewAvatarsCombinesFanartAndDeezerFallback(t *testing.T) {
	setupAvatarSourceTest(
		t, []AvatarSourceProvider{
			&fakeAvatarProvider{
				name:      common.ArtistAvatarSourceFanartTV,
				enabled:   true,
				exactMBID: true,
				result: &AvatarProviderResult{
					Source: common.ArtistAvatarSourceFanartTV,
					MBID:   "mb-radiohead",
					Candidates: []AvatarCandidate{
						{
							Source: common.ArtistAvatarSourceFanartTV, Size: "artistthumb",
							URL: "https://assets.fanart.tv/a.jpg", ExactMatch: true,
						},
					},
					RawJSON: `{"name":"Radiohead"}`,
				},
			},
			&fakeAvatarProvider{
				name:      common.ArtistAvatarSourceDeezer,
				enabled:   true,
				exactMBID: false,
				result: &AvatarProviderResult{
					Source: common.ArtistAvatarSourceDeezer,
					Candidates: []AvatarCandidate{
						{
							Source: common.ArtistAvatarSourceDeezer, SourceArtistName: "Radiohead", Size: "xl",
							Fans: 99999, URL: "https://cdn-images.dzcdn.net/b.jpg", ExactMatch: true,
						},
					},
					RawJSON: `{"total":1}`,
				},
			},
		},
	)

	svc := NewService()
	preview, err := svc.PreviewAvatars(t.Context(), "Radiohead")
	require.NoError(t, err)
	require.Equal(t, "mb-radiohead", preview.MBID)
	require.Len(t, preview.Candidates, 2)
	require.Equal(t, common.ArtistAvatarSourceFanartTV, preview.Candidates[0].Source)
	require.Equal(t, common.ArtistAvatarSourceDeezer, preview.Candidates[1].Source)
	require.Empty(t, preview.SourceErrors)
}

func TestPreviewAvatarsReadsSavedMetaBeforeSearchingAndSupportsForceRefresh(t *testing.T) {
	searchCalls := 0
	setupAvatarSourceTest(
		t, []AvatarSourceProvider{
			&countingAvatarProvider{
				fakeAvatarProvider: fakeAvatarProvider{
					name:    common.ArtistAvatarSourceDeezer,
					enabled: true,
					result: &AvatarProviderResult{
						Source: common.ArtistAvatarSourceDeezer,
						Candidates: []AvatarCandidate{
							{
								Source: common.ArtistAvatarSourceDeezer, SourceArtistName: "Dana and Alden", Size: "xl",
								URL: "https://cdn-images.dzcdn.net/fresh.jpg", ExactMatch: true,
							},
						},
						RawJSON: `{"data":[{"id":2,"name":"Dana and Alden","picture_xl":"https://cdn-images.dzcdn.net/fresh.jpg"}]}`,
					},
				},
				calls: &searchCalls,
			},
		},
	)

	savedRaw := `{"deezer":{"data":[{"id":1,"name":"Dana and Alden","nb_fan":123,"picture_xl":"https://cdn-images.dzcdn.net/saved.jpg"}]}}`
	savedMeta := buildAvatarSourceMeta(
		common.ArtistAvatarSourceDeezer, "cfd2dfbb-test", "https://cdn-images.dzcdn.net/saved.jpg", savedRaw,
	)
	require.NoError(
		t, model.UpsertArtistProfile(
			t.Context(), &model.ArtistProfile{
				ArtistName:          "Dana and Alden",
				NormalizedArtistKey: "dana and alden",
				ArtistMBID:          "cfd2dfbb-test",
				AvatarObjectKey:     "artist/v1/originals/saved",
				AvatarURL:           "/bucket/artist/v1/originals/saved",
				AvatarSourceMeta:    savedMeta,
			},
		),
	)

	svc := NewService()
	// 默认优先读取本地存档，不得触发外部搜索接口。
	cached, err := svc.PreviewAvatarsWithOptions(t.Context(), "Dana and Alden", false)
	require.NoError(t, err)
	require.True(t, cached.FromCache)
	require.Equal(t, 0, searchCalls)
	require.Equal(t, "cfd2dfbb-test", cached.MBID)
	require.Equal(t, "https://cdn-images.dzcdn.net/saved.jpg", cached.SavedChosenURL)
	require.Len(t, cached.Candidates, 1)
	require.Equal(t, "https://cdn-images.dzcdn.net/saved.jpg", cached.Candidates[0].URL)

	// 用户主动刷新时才调用外部搜索接口并返回最新结果。
	fresh, err := svc.PreviewAvatarsWithOptions(t.Context(), "Dana and Alden", true)
	require.NoError(t, err)
	require.False(t, fresh.FromCache)
	require.Equal(t, 1, searchCalls)
	require.Len(t, fresh.Candidates, 1)
	require.Equal(t, "https://cdn-images.dzcdn.net/fresh.jpg", fresh.Candidates[0].URL)
}

type countingAvatarProvider struct {
	fakeAvatarProvider
	calls *int
}

func (c *countingAvatarProvider) Search(ctx context.Context, q AvatarQuery) (*AvatarProviderResult, error) {
	*c.calls++
	return c.fakeAvatarProvider.Search(ctx, q)
}

func TestFetchAvatarSkipsExistingAndRejectsDisallowedHost(t *testing.T) {
	storage, _ := setupAvatarSourceTest(t, nil)
	svc := NewService()

	// 非白名单域名必须拒绝（SSRF 防护）。
	res, err := svc.FetchAvatar(
		t.Context(), AvatarFetchRequest{
			ArtistName:   "Radiohead",
			Source:       common.ArtistAvatarSourceDeezer,
			CandidateURL: "http://169.254.169.254/latest/meta-data/",
		},
	)
	require.NoError(t, err)
	require.Equal(t, "failed", res.Status)
	require.Contains(t, res.Reason, "不支持的外部头像 URL 域名")
	require.Empty(t, storage.uploadedKey)

	// 先写入已有头像。
	require.NoError(
		t, model.UpsertArtistProfile(
			t.Context(), &model.ArtistProfile{
				ArtistName:          "Radiohead",
				NormalizedArtistKey: "radiohead",
				AvatarObjectKey:     "artist/v1/originals/existing",
				AvatarURL:           "/bucket/artist/v1/originals/existing",
			},
		),
	)
	// 默认不覆盖已有头像（批量安全保护）。
	res, err = svc.FetchAvatar(
		t.Context(), AvatarFetchRequest{
			ArtistName:   "Radiohead",
			Source:       common.ArtistAvatarSourceFanartTV,
			CandidateURL: "https://assets.fanart.tv/new.jpg",
		},
	)
	require.NoError(t, err)
	require.Equal(t, "skipped_existing", res.Status)

	// 管理员主动选择并传入 Overwrite=true 时允许覆盖。
	res, err = svc.FetchAvatar(
		t.Context(), AvatarFetchRequest{
			ArtistName:   "Radiohead",
			Source:       common.ArtistAvatarSourceFanartTV,
			CandidateURL: "https://assets.fanart.tv/new.jpg",
			Overwrite:    true,
		},
	)
	require.NoError(t, err)
	require.Equal(t, "fetched", res.Status)
	require.NotEmpty(t, storage.uploadedKey)
}

func TestBatchFetchAvatarsConservativeDeezerPolicy(t *testing.T) {
	storage, _ := setupAvatarSourceTest(
		t, []AvatarSourceProvider{
			&fakeAvatarProvider{
				name:    common.ArtistAvatarSourceFanartTV,
				enabled: true,
				err:     errors.New("404 not found"),
			},
			&fakeAvatarProvider{
				name:      common.ArtistAvatarSourceDeezer,
				enabled:   true,
				exactMBID: false,
				result: &AvatarProviderResult{
					Source: common.ArtistAvatarSourceDeezer,
					Candidates: []AvatarCandidate{
						{
							Source: common.ArtistAvatarSourceDeezer, SourceArtistName: "周杰伦", Size: "xl",
							URL: "https://cdn-images.dzcdn.net/jay.jpg", ExactMatch: true,
						},
					},
					RawJSON: `{"total":1}`,
				},
			},
		},
	)

	svc := NewService()
	// 保守模式：Deezer 仅返回 needs_review，不自动写入。
	results, err := svc.BatchFetchAvatars(t.Context(), []string{"周杰伦"}, false)
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, "needs_review", results[0].Status)
	require.Empty(t, storage.uploadedKey)

	// 开启 allowDeezerExactAuto 后，精确同名且排首位自动入库。
	results, err = svc.BatchFetchAvatars(t.Context(), []string{"周杰伦"}, true)
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, "fetched", results[0].Status)
	require.Equal(t, common.ArtistAvatarSourceDeezer, results[0].Source)
	require.NotEmpty(t, storage.uploadedBytes)
}

func TestBatchFetchAvatarsFailsFastWithoutStorage(t *testing.T) {
	origStorage := objectStorageGet
	objectStorageGet = func() objectstorage.Provider { return nil }
	t.Cleanup(func() { objectStorageGet = origStorage })

	svc := NewService()
	_, err := svc.BatchFetchAvatars(t.Context(), []string{"Radiohead"}, false)
	require.Error(t, err)
	require.Contains(t, err.Error(), "对象存储未启用")
}

func TestLastfmAvatarProviderRemainsAvailable(t *testing.T) {
	origFetch := lastfmFetchArtistImages
	origSearch := lastfmSearchArtistMBID
	lastfmFetchArtistImages = func(ctx context.Context, mbid, artist string) (
		[]lastfm.ArtistImage, *lastfm.ArtistGetInfoResult, error,
	) {
		return []lastfm.ArtistImage{
			{
				Size: "extralarge", URL: "https://lastfm.freetls.fastly.net/i/u/300x300/x.jpg",
			},
		}, &lastfm.ArtistGetInfoResult{Name: artist, Mbid: mbid}, nil
	}
	lastfmSearchArtistMBID = func(ctx context.Context, artist string) (string, string, error) {
		return "mb-lastfm", artist, nil
	}
	t.Cleanup(
		func() {
			lastfmFetchArtistImages = origFetch
			lastfmSearchArtistMBID = origSearch
		},
	)

	p := &lastfmAvatarProvider{}
	res, err := p.Search(t.Context(), AvatarQuery{ArtistName: "Radiohead"})
	require.NoError(t, err)
	require.Equal(t, common.ArtistAvatarSourceLastfm, res.Source)
	require.Equal(t, "mb-lastfm", res.MBID)
	require.Len(t, res.Candidates, 1)
}
