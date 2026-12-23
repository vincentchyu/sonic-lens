package neodb

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	neodbsdk "github.com/vincentchyu/neodb-go"

	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

type mockRemoteClient struct {
	searchFn        func(ctx context.Context, params neodbsdk.SearchParams) (*neodbsdk.PagedResponse[neodbsdk.Item], error)
	getAlbumFn      func(ctx context.Context, uuid string) (*neodbsdk.Album, error)
	listItemPostsFn func(ctx context.Context, uuid string, params neodbsdk.ListPostsParams) (*neodbsdk.PagedResponse[neodbsdk.Post], error)
}

func (m *mockRemoteClient) Search(ctx context.Context, params neodbsdk.SearchParams) (*neodbsdk.PagedResponse[neodbsdk.Item], error) {
	return m.searchFn(ctx, params)
}

func (m *mockRemoteClient) GetAlbum(ctx context.Context, uuid string) (*neodbsdk.Album, error) {
	return m.getAlbumFn(ctx, uuid)
}

func (m *mockRemoteClient) ListItemPosts(ctx context.Context, uuid string, params neodbsdk.ListPostsParams) (*neodbsdk.PagedResponse[neodbsdk.Post], error) {
	return m.listItemPostsFn(ctx, uuid, params)
}

func setupNeoDBServiceTestDB(t *testing.T) {
	t.Helper()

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

	require.NoError(t, db.Create(&model.Album{
		ID:          101,
		Name:        "OK Computer",
		Artist:      "Radiohead",
		ReleaseDate: "1997-05-21",
	}).Error)
}

func TestSearchCandidatesDisambiguation(t *testing.T) {
	setupNeoDBServiceTestDB(t)

	mainRating := 9.3
	tributeRating := 7.0
	remote := &mockRemoteClient{
		searchFn: func(ctx context.Context, params neodbsdk.SearchParams) (*neodbsdk.PagedResponse[neodbsdk.Item], error) {
			if params.Query == "OK Computer" {
				return &neodbsdk.PagedResponse[neodbsdk.Item]{
					Data: []neodbsdk.Item{
						{
							UUID:         "tribute-uuid",
							Title:        "Strung Out On OK Computer: The String Quartet Tribute To Radiohead",
							DisplayTitle: "Strung Out On OK Computer: The String Quartet Tribute To Radiohead",
							Rating:       &tributeRating,
							RatingCount:  2,
							Brief:        "Tribute album",
						},
						{
							UUID:         "main-uuid",
							Title:        "OK Computer",
							DisplayTitle: "OK Computer",
							Rating:       &mainRating,
							RatingCount:  511,
							Tags:         []string{"1997", "Radiohead", "rock"},
							Credits:      []neodbsdk.Credit{{Role: "artist", Name: "Radiohead"}},
							LocalizedDescription: []neodbsdk.LocalizedText{
								{Lang: "zh-cn", Text: "Radiohead 1997年里程碑式的艺术摇滚专辑，深刻探讨现代科技异化与疏离感。"},
							},
						},
					},
				}, nil
			}
			// 模拟第二次带艺人搜索只返回一个冷门条目
			return &neodbsdk.PagedResponse[neodbsdk.Item]{
				Data: []neodbsdk.Item{
					{
						UUID:         "dup-cold-uuid",
						Title:        "Radiohead - OK Computer",
						DisplayTitle: "Radiohead - OK Computer",
						RatingCount:  1,
					},
				},
			}, nil
		},
	}

	svc := NewServiceWithClient(remote, nil)
	candidates, err := svc.SearchCandidates(t.Context(), 101, "")
	require.NoError(t, err)
	require.Len(t, candidates, 3)
	require.Equal(t, "main-uuid", candidates[0].UUID)
	require.Equal(t, "tribute-uuid", candidates[2].UUID)
	require.Greater(t, candidates[0].Score, candidates[1].Score)
}

func TestBindRefreshUnbindAndBuildContextPreview(t *testing.T) {
	setupNeoDBServiceTestDB(t)

	rating := 9.3
	star10 := 10
	star8 := 8
	callCount := 0
	remote := &mockRemoteClient{
		getAlbumFn: func(ctx context.Context, uuid string) (*neodbsdk.Album, error) {
			callCount++
			return &neodbsdk.Album{
				Item: neodbsdk.Item{
					UUID:               uuid,
					URL:                "/album/" + uuid,
					DisplayTitle:       "OK Computer",
					Rating:             &rating,
					RatingCount:        511 + callCount,
					RatingDistribution: []int{1, 2, 10, 80, 418},
					Tags:               []string{"1997", "英伦摇滚"},
					LocalizedTitle:     []neodbsdk.LocalizedText{{Lang: "zh-cn", Text: "OK Computer"}},
					LocalizedDescription: []neodbsdk.LocalizedText{
						{Lang: "zh-cn", Text: "九十年代最具影响力的另类摇滚专辑之一。"},
					},
					ExternalResources: []neodbsdk.ExternalResource{{URL: "https://music.douban.com/subject/1400000/"}},
				},
				Company:     []string{"Parlophone", "Capitol"},
				ReleaseDate: "1997-05-21",
				TrackList:   "1. Airbag\n2. Paranoid Android",
			}, nil
		},
		listItemPostsFn: func(ctx context.Context, uuid string, params neodbsdk.ListPostsParams) (*neodbsdk.PagedResponse[neodbsdk.Post], error) {
			if params.Type == neodbsdk.PostTypeComment {
				return &neodbsdk.PagedResponse[neodbsdk.Post]{
					Data: []neodbsdk.Post{
						{
							ID:              "c-self-handle",
							FavouritesCount: 99,
							Account:         neodbsdk.Account{Username: "mybot", Acct: "mybot@neodb.social"},
							ExtNeoDB: &neodbsdk.ExtNeoDB{
								RelatedWith: []neodbsdk.ExtNeoDBRelation{
									{Type: "Comment", Content: "这条应该被 excludeHandles 过滤掉"},
								},
							},
						},
						{
							ID:              "c-low",
							FavouritesCount: 1,
							CreatedAt:       time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
							Account:         neodbsdk.Account{Username: "listener_a", DisplayName: "听众A"},
							ExtNeoDB: &neodbsdk.ExtNeoDB{
								RelatedWith: []neodbsdk.ExtNeoDBRelation{
									{Type: "Comment", Content: "耐听。"},
									{Type: "Rating", Value: &star8},
								},
							},
						},
						{
							ID:              "c-high",
							FavouritesCount: 15,
							ReblogsCount:    2,
							CreatedAt:       time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC),
							Account:         neodbsdk.Account{Username: "listener_b", DisplayName: "听众B"},
							ExtNeoDB: &neodbsdk.ExtNeoDB{
								RelatedWith: []neodbsdk.ExtNeoDBRelation{
									{Type: "Comment", Content: "科技疏离感的预言式唱片，编曲层次至今惊艳。"},
									{Type: "Rating", Value: &star10},
								},
							},
						},
					},
				}, nil
			}
			return &neodbsdk.PagedResponse[neodbsdk.Post]{
				Data: []neodbsdk.Post{
					{
						ID:              "r-soniclens",
						FavouritesCount: 100,
						Account:         neodbsdk.Account{Username: "vincent", Acct: "vincent@neodb.social"},
						ExtNeoDB: &neodbsdk.ExtNeoDB{
							RelatedWith: []neodbsdk.ExtNeoDBRelation{
								{Type: "Review", Content: "这是一篇历史生成的乐评。\n\nby：soniclens"},
							},
						},
					},
					{
						ID:              "r-real",
						FavouritesCount: 8,
						Account:         neodbsdk.Account{Username: "critic", DisplayName: "乐评人"},
						ExtNeoDB: &neodbsdk.ExtNeoDB{
							RelatedWith: []neodbsdk.ExtNeoDBRelation{
								{Type: "Review", Content: "真实社区长评：从 Airbag 到 The Tourist 完成了精妙的闭环结构。"},
							},
						},
					},
				},
			}, nil
		},
	}

	svc := NewServiceWithClient(remote, []string{"@mybot@neodb.social"})

	boundView, err := svc.BindAlbum(t.Context(), 101, "https://neodb.social/album/2JijjtZBJhIH8uahKKKQtz/", true)
	require.NoError(t, err)
	require.Greater(t, boundView.ID, int64(0))
	require.Equal(t, "2JijjtZBJhIH8uahKKKQtz", boundView.NeoDBUUID)
	require.Equal(t, "Parlophone / Capitol", boundView.Company)
	require.Equal(t, 512, boundView.RatingCount)

	gotView, err := svc.GetAlbumNeoDB(t.Context(), 101)
	require.NoError(t, err)
	require.NotNil(t, gotView)
	require.Equal(t, boundView.ID, gotView.ID)
	require.Equal(t, "OK Computer", gotView.Title)

	refreshed, err := svc.RefreshAlbum(t.Context(), 101)
	require.NoError(t, err)
	require.Equal(t, 513, refreshed.RatingCount)

	preview, err := svc.BuildContextPreview(t.Context(), 101, 10, 5)
	require.NoError(t, err)
	require.True(t, preview.Bound)
	require.Equal(t, 2, preview.FilteredSelfCount)
	require.Len(t, preview.Comments, 2)
	require.Equal(t, "c-high", preview.Comments[0].PostID)
	require.True(t, preview.Comments[0].HasRating)
	require.Equal(t, 10, preview.Comments[0].Rating)
	require.Len(t, preview.Reviews, 1)
	require.Equal(t, "r-real", preview.Reviews[0].PostID)

	require.NoError(t, svc.UnbindAlbum(t.Context(), 101))
	afterUnbind, err := svc.GetAlbumNeoDB(t.Context(), 101)
	require.NoError(t, err)
	require.Nil(t, afterUnbind)
}

type memoryPostsCache struct {
	data map[string]string
}

func newMemoryPostsCache() *memoryPostsCache {
	return &memoryPostsCache{data: make(map[string]string)}
}

func (m *memoryPostsCache) Get(_ context.Context, key string) (string, bool) {
	val, ok := m.data[key]
	return val, ok
}

func (m *memoryPostsCache) Set(_ context.Context, key string, val string, _ time.Duration) {
	m.data[key] = val
}

func (m *memoryPostsCache) Delete(_ context.Context, keys ...string) {
	for _, key := range keys {
		delete(m.data, key)
	}
}

func TestBuildContextPreviewRedisCacheAndSkipZero(t *testing.T) {
	setupNeoDBServiceTestDB(t)

	commentCalls := 0
	reviewCalls := 0
	rating := 9.3
	remote := &mockRemoteClient{
		getAlbumFn: func(ctx context.Context, uuid string) (*neodbsdk.Album, error) {
			return &neodbsdk.Album{
				Item: neodbsdk.Item{
					UUID:         uuid,
					URL:          "/album/" + uuid,
					DisplayTitle: "OK Computer",
					Rating:       &rating,
					RatingCount:  511,
				},
			}, nil
		},
		listItemPostsFn: func(ctx context.Context, uuid string, params neodbsdk.ListPostsParams) (*neodbsdk.PagedResponse[neodbsdk.Post], error) {
			if params.Type == neodbsdk.PostTypeReview {
				reviewCalls++
				return &neodbsdk.PagedResponse[neodbsdk.Post]{
					Data: []neodbsdk.Post{
						{
							ID:              "r-1",
							FavouritesCount: 5,
							Account:         neodbsdk.Account{Username: "u1"},
							ExtNeoDB: &neodbsdk.ExtNeoDB{
								RelatedWith: []neodbsdk.ExtNeoDBRelation{{Type: "Review", Content: "长评一"}},
							},
						},
					},
				}, nil
			}
			commentCalls++
			return &neodbsdk.PagedResponse[neodbsdk.Post]{
				Data: []neodbsdk.Post{
					{
						ID:              "c-1",
						FavouritesCount: 10,
						Account:         neodbsdk.Account{Username: "u2"},
						ExtNeoDB: &neodbsdk.ExtNeoDB{
							RelatedWith: []neodbsdk.ExtNeoDBRelation{{Type: "Comment", Content: "短评一"}},
						},
					},
					{
						ID:              "c-2",
						FavouritesCount: 2,
						Account:         neodbsdk.Account{Username: "u3"},
						ExtNeoDB: &neodbsdk.ExtNeoDB{
							RelatedWith: []neodbsdk.ExtNeoDBRelation{{Type: "Comment", Content: "短评二"}},
						},
					},
				},
			}, nil
		},
	}

	cache := newMemoryPostsCache()
	svc := newServiceWithDeps(remote, cache, nil)

	_, err := svc.BindAlbum(t.Context(), 101, "2JijjtZBJhIH8uahKKKQtz", true)
	require.NoError(t, err)

	// 1. 客户端模式：comment_limit=5, review_limit=0 -> 应跳过长评拉取并写入短评缓存
	p1, err := svc.BuildContextPreview(t.Context(), 101, 5, 0)
	require.NoError(t, err)
	require.Len(t, p1.Comments, 2)
	require.Empty(t, p1.Reviews)
	require.Equal(t, 1, commentCalls)
	require.Equal(t, 0, reviewCalls)
	_, hasCommentCache := cache.data["neodb:posts:comment:2JijjtZBJhIH8uahKKKQtz"]
	require.True(t, hasCommentCache)

	// 2. 再次按不同 limit=1 读取短评：应命中同一份缓存，不触发远端请求
	p2, err := svc.BuildContextPreview(t.Context(), 101, 1, 0)
	require.NoError(t, err)
	require.Len(t, p2.Comments, 1)
	require.Equal(t, "c-1", p2.Comments[0].PostID)
	require.Equal(t, 1, commentCalls)
	require.Equal(t, 0, reviewCalls)

	// 3. 默认传负值：commentLimit=-1, reviewLimit=-1 -> 短评命中缓存，长评走默认值拉取一次
	p3, err := svc.BuildContextPreview(t.Context(), 101, -1, -1)
	require.NoError(t, err)
	require.Len(t, p3.Comments, 2)
	require.Len(t, p3.Reviews, 1)
	require.Equal(t, 1, commentCalls)
	require.Equal(t, 1, reviewCalls)

	// 4. RefreshAlbum 后应主动清理缓存，再次读取重新回源
	_, err = svc.RefreshAlbum(t.Context(), 101)
	require.NoError(t, err)
	_, hasCommentCacheAfterRefresh := cache.data["neodb:posts:comment:2JijjtZBJhIH8uahKKKQtz"]
	require.False(t, hasCommentCacheAfterRefresh)

	_, err = svc.BuildContextPreview(t.Context(), 101, 5, 0)
	require.NoError(t, err)
	require.Equal(t, 2, commentCalls)

	// 5. UnbindAlbum 也应主动清理缓存
	require.NoError(t, svc.UnbindAlbum(t.Context(), 101))
	_, hasCommentCacheAfterUnbind := cache.data["neodb:posts:comment:2JijjtZBJhIH8uahKKKQtz"]
	require.False(t, hasCommentCacheAfterUnbind)
}

func TestBuildContextPreviewAutoMatchAndNoMatchCache(t *testing.T) {
	setupNeoDBServiceTestDB(t)

	// 插入一张无明确高置信候选的模糊专辑 102
	require.NoError(t, model.GetDB().Create(&model.Album{
		ID:          102,
		Name:        "Ambiguous Demo",
		Artist:      "Unknown Artist",
		ReleaseDate: "2020-01-01",
	}).Error)

	rating := 9.3
	searchCalls := 0
	remote := &mockRemoteClient{
		searchFn: func(ctx context.Context, params neodbsdk.SearchParams) (*neodbsdk.PagedResponse[neodbsdk.Item], error) {
			searchCalls++
			if strings.Contains(params.Query, "OK Computer") {
				return &neodbsdk.PagedResponse[neodbsdk.Item]{
					Data: []neodbsdk.Item{
						{
							UUID:         "high-conf-uuid",
							Title:        "OK Computer",
							DisplayTitle: "OK Computer",
							Rating:       &rating,
							RatingCount:  511,
							Tags:         []string{"1997", "Radiohead"},
							Credits:      []neodbsdk.Credit{{Role: "artist", Name: "Radiohead"}},
							LocalizedDescription: []neodbsdk.LocalizedText{
								{Lang: "zh-cn", Text: "Radiohead 1997年里程碑式的艺术摇滚专辑，深刻探讨现代科技异化与疏离感。"},
							},
						},
						{
							UUID:         "low-conf-uuid",
							Title:        "OK Computer Tribute",
							DisplayTitle: "OK Computer Tribute",
							RatingCount:  2,
							Brief:        "Tribute",
						},
					},
				}, nil
			}
			// 102 返回低热度/仅 1 人评分，不足以自动匹配
			return &neodbsdk.PagedResponse[neodbsdk.Item]{
				Data: []neodbsdk.Item{
					{
						UUID:        "weak-uuid",
						Title:       "Ambiguous Demo",
						RatingCount: 1,
					},
				},
			}, nil
		},
		getAlbumFn: func(ctx context.Context, uuid string) (*neodbsdk.Album, error) {
			return &neodbsdk.Album{
				Item: neodbsdk.Item{
					UUID:         uuid,
					URL:          "/album/" + uuid,
					DisplayTitle: "OK Computer",
					Rating:       &rating,
					RatingCount:  511,
				},
				Company: []string{"Parlophone"},
			}, nil
		},
		listItemPostsFn: func(ctx context.Context, uuid string, params neodbsdk.ListPostsParams) (*neodbsdk.PagedResponse[neodbsdk.Post], error) {
			return &neodbsdk.PagedResponse[neodbsdk.Post]{
				Data: []neodbsdk.Post{
					{
						ID:              "c-auto-1",
						FavouritesCount: 6,
						Account:         neodbsdk.Account{Username: "u1"},
						ExtNeoDB: &neodbsdk.ExtNeoDB{
							RelatedWith: []neodbsdk.ExtNeoDBRelation{{Type: "Comment", Content: "自动匹配命中后带出的短评"}},
						},
					},
				},
			}, nil
		},
	}

	cache := newMemoryPostsCache()
	svc := newServiceWithDeps(remote, cache, nil)

	// 1. 高置信专辑 101 开启 autoMatch -> 自动落库 confirmed=false 并返回完整预览
	p1, err := svc.BuildContextPreviewWithAutoMatch(t.Context(), 101, 5, 0, true)
	require.NoError(t, err)
	require.True(t, p1.Bound)
	require.NotNil(t, p1.Album)
	require.False(t, p1.Album.Confirmed)
	require.Equal(t, "high-conf-uuid", p1.Album.NeoDBUUID)
	require.Len(t, p1.Comments, 1)

	// 2. 模糊专辑 102 开启 autoMatch -> 不自动绑定，且写入 24h 负缓存
	callsBefore102 := searchCalls
	p2, err := svc.BuildContextPreviewWithAutoMatch(t.Context(), 102, 5, 0, true)
	require.NoError(t, err)
	require.False(t, p2.Bound)
	require.Greater(t, searchCalls, callsBefore102)
	_, hasNoMatch := cache.data["neodb:nomatch:102"]
	require.True(t, hasNoMatch)

	// 3. 再次请求 102 应直接命中负缓存，不再调用 Search
	callsBeforeSecond := searchCalls
	p2Second, err := svc.BuildContextPreviewWithAutoMatch(t.Context(), 102, 5, 0, true)
	require.NoError(t, err)
	require.False(t, p2Second.Bound)
	require.Equal(t, callsBeforeSecond, searchCalls)

	// 4. 人工绑定 102 后应清理负缓存
	_, err = svc.BindAlbum(t.Context(), 102, "high-conf-uuid", true)
	require.NoError(t, err)
	_, hasNoMatchAfterBind := cache.data["neodb:nomatch:102"]
	require.False(t, hasNoMatchAfterBind)
}

func TestOKComputerObjectTagPostsDecodeAndRedisCache(t *testing.T) {
	requestCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"data": [
				{
					"id": "ok-post-1",
					"created_at": "2026-01-02T00:00:00Z",
					"favourites_count": 15,
					"account": {"username": "rh_fan", "display_name": "RH Fan", "acct": "rh_fan@neodb.social"},
					"ext_neodb": {
						"tag": {"href": "https://neodb.social/album/2JijjtZBJhIH8uahKKKQtz", "name": "OK Computer", "type": "Album", "image": "https://neodb.social/m/album/ok.jpg"},
						"relatedWith": {"id": "r1", "href": "https://neodb.social/p/1", "type": "Comment", "content": "二十世纪末最伟大的科技疏离寓言"}
					}
				},
				{
					"id": "ok-post-2",
					"created_at": "2026-01-01T00:00:00Z",
					"favourites_count": 3,
					"account": {"username": "rh_fan2", "display_name": "RH Fan 2", "acct": "rh_fan2@neodb.social"},
					"ext_neodb": {
						"tag": "",
						"relatedWith": [{"id": "r2", "href": "https://neodb.social/p/2", "type": "Comment", "content": "Paranoid Android 编曲封神"}]
					}
				}
			],
			"pages": 1,
			"count": 2
		}`)
	}))
	defer srv.Close()

	sdkClient := neodbsdk.NewClient(neodbsdk.WithBaseURL(srv.URL))
	cache := newMemoryPostsCache()
	svc := newServiceWithDeps(sdkClient, cache, nil)

	// 首次查询：应兼容单对象/空字符串 ext_neodb.tag，成功解码并写入缓存
	items, filtered, err := svc.fetchFilteredPosts(t.Context(), "2JijjtZBJhIH8uahKKKQtz", neodbsdk.PostTypeComment, 5)
	require.NoError(t, err)
	require.Equal(t, 0, filtered)
	require.Len(t, items, 2)
	require.Equal(t, "二十世纪末最伟大的科技疏离寓言", items[0].Content)
	require.Equal(t, 1, requestCount)
	_, hasCached := cache.data["neodb:posts:comment:2JijjtZBJhIH8uahKKKQtz"]
	require.True(t, hasCached)

	// 第二次查询：直接命中缓存，不再请求远端
	items2, _, err := svc.fetchFilteredPosts(t.Context(), "2JijjtZBJhIH8uahKKKQtz", neodbsdk.PostTypeComment, 5)
	require.NoError(t, err)
	require.Len(t, items2, 2)
	require.Equal(t, 1, requestCount)
}
