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
	searchFn func(ctx context.Context, params neodbsdk.SearchParams) (
		*neodbsdk.PagedResponse[neodbsdk.Item], error,
	)
	getAlbumFn      func(ctx context.Context, uuid string) (*neodbsdk.Album, error)
	listItemPostsFn func(
		ctx context.Context, uuid string, params neodbsdk.ListPostsParams,
	) (*neodbsdk.PagedResponse[neodbsdk.Post], error)
	getMyMarkFn         func(ctx context.Context, itemUUID string) (*neodbsdk.ShelfRecord, error)
	getMyMarksByItemsFn func(ctx context.Context, itemUUIDs []string) ([]neodbsdk.ShelfRecord, error)
	markItemFn          func(ctx context.Context, itemUUID string, input neodbsdk.MarkInput) (
		*neodbsdk.ActionResult, error,
	)
	getMyReviewByItemFn func(ctx context.Context, itemUUID string) (*neodbsdk.Review, error)
	upsertReviewFn      func(ctx context.Context, itemUUID string, input neodbsdk.ReviewInput) (
		*neodbsdk.ActionResult, error,
	)
}

func (m *mockRemoteClient) Search(
	ctx context.Context, params neodbsdk.SearchParams,
) (*neodbsdk.PagedResponse[neodbsdk.Item], error) {
	return m.searchFn(ctx, params)
}

func (m *mockRemoteClient) GetAlbum(ctx context.Context, uuid string) (*neodbsdk.Album, error) {
	return m.getAlbumFn(ctx, uuid)
}

func (m *mockRemoteClient) ListItemPosts(
	ctx context.Context, uuid string, params neodbsdk.ListPostsParams,
) (*neodbsdk.PagedResponse[neodbsdk.Post], error) {
	return m.listItemPostsFn(ctx, uuid, params)
}

func (m *mockRemoteClient) GetMyMark(ctx context.Context, itemUUID string) (*neodbsdk.ShelfRecord, error) {
	if m.getMyMarkFn == nil {
		return nil, neodbsdk.ErrTokenRequired
	}
	return m.getMyMarkFn(ctx, itemUUID)
}

func (m *mockRemoteClient) GetMyMarksByItems(ctx context.Context, itemUUIDs []string) ([]neodbsdk.ShelfRecord, error) {
	if m.getMyMarksByItemsFn == nil {
		return nil, neodbsdk.ErrTokenRequired
	}
	return m.getMyMarksByItemsFn(ctx, itemUUIDs)
}

func (m *mockRemoteClient) MarkItem(
	ctx context.Context, itemUUID string, input neodbsdk.MarkInput,
) (*neodbsdk.ActionResult, error) {
	if m.markItemFn == nil {
		return nil, neodbsdk.ErrTokenRequired
	}
	return m.markItemFn(ctx, itemUUID, input)
}

func (m *mockRemoteClient) GetMyReviewByItem(ctx context.Context, itemUUID string) (*neodbsdk.Review, error) {
	if m.getMyReviewByItemFn == nil {
		return nil, neodbsdk.ErrTokenRequired
	}
	return m.getMyReviewByItemFn(ctx, itemUUID)
}

func (m *mockRemoteClient) UpsertReview(
	ctx context.Context, itemUUID string, input neodbsdk.ReviewInput,
) (*neodbsdk.ActionResult, error) {
	if m.upsertReviewFn == nil {
		return nil, neodbsdk.ErrTokenRequired
	}
	return m.upsertReviewFn(ctx, itemUUID, input)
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
		`CREATE TABLE track_play_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			play_time DATETIME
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
				ID:          101,
				Name:        "OK Computer",
				Artist:      "Radiohead",
				ReleaseDate: "1997-05-21",
			},
		).Error,
	)
}

func TestSearchCandidatesDisambiguation(t *testing.T) {
	setupNeoDBServiceTestDB(t)

	mainRating := 9.3
	tributeRating := 7.0
	remote := &mockRemoteClient{
		searchFn: func(ctx context.Context, params neodbsdk.SearchParams) (
			*neodbsdk.PagedResponse[neodbsdk.Item], error,
		) {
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
								{
									Lang: "zh-cn",
									Text: "Radiohead 1997年里程碑式的艺术摇滚专辑，深刻探讨现代科技异化与疏离感。",
								},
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

func TestSearchCandidatesPinsMarkedListened(t *testing.T) {
	setupNeoDBServiceTestDB(t)

	// 高分候选（未标记）与低分候选（用户已标记「已完成」）；期望后者被置顶，前者按评分顺序随后。
	remote := &mockRemoteClient{
		searchFn: func(ctx context.Context, params neodbsdk.SearchParams) (
			*neodbsdk.PagedResponse[neodbsdk.Item], error,
		) {
			return &neodbsdk.PagedResponse[neodbsdk.Item]{
				Data: []neodbsdk.Item{
					{
						UUID: "high-unmarked", Title: "OK Computer", DisplayTitle: "OK Computer", RatingCount: 511,
						Credits: []neodbsdk.Credit{{Role: "artist", Name: "Radiohead"}},
					},
					{
						UUID: "low-marked", Title: "OK Computer (Deluxe)", DisplayTitle: "OK Computer (Deluxe)",
						RatingCount: 1,
						Credits:     []neodbsdk.Credit{{Role: "artist", Name: "Radiohead"}},
					},
				},
			}, nil
		},
		getMyMarksByItemsFn: func(ctx context.Context, itemUUIDs []string) ([]neodbsdk.ShelfRecord, error) {
			// 仅低分候选被用户标记为已完成。
			return []neodbsdk.ShelfRecord{
				{
					ShelfType:   string(neodbsdk.ShelfComplete),
					CreatedTime: time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC),
					Item:        neodbsdk.Item{UUID: "low-marked"},
				},
			}, nil
		},
	}

	svc := NewServiceWithClient(remote, nil)
	candidates, err := svc.SearchCandidates(t.Context(), 101, "")
	require.NoError(t, err)
	require.Len(t, candidates, 2)
	// 已标记候选置顶。
	require.Equal(t, "low-marked", candidates[0].UUID)
	require.True(t, candidates[0].MarkedListened)
	require.Equal(t, string(neodbsdk.ShelfComplete), candidates[0].MyMarkShelfType)
	require.NotNil(t, candidates[0].MyMarkedAt)
	// 未标记候选随后，且不标记为已听。
	require.Equal(t, "high-unmarked", candidates[1].UUID)
	require.False(t, candidates[1].MarkedListened)
	require.Empty(t, candidates[1].MyMarkShelfType)
}

func TestSearchCandidatesDegradesWithoutToken(t *testing.T) {
	setupNeoDBServiceTestDB(t)

	remote := &mockRemoteClient{
		searchFn: func(ctx context.Context, params neodbsdk.SearchParams) (
			*neodbsdk.PagedResponse[neodbsdk.Item], error,
		) {
			return &neodbsdk.PagedResponse[neodbsdk.Item]{
				Data: []neodbsdk.Item{
					{
						UUID: "only-uuid", Title: "OK Computer", DisplayTitle: "OK Computer", RatingCount: 511,
						Credits: []neodbsdk.Credit{{Role: "artist", Name: "Radiohead"}},
					},
				},
			}, nil
		},
		// 未设置 getMyMarksByItemsFn：模拟未配置 Token，应静默降级。
	}

	svc := NewServiceWithClient(remote, nil)
	candidates, err := svc.SearchCandidates(t.Context(), 101, "")
	require.NoError(t, err)
	require.Len(t, candidates, 1)
	require.Equal(t, "only-uuid", candidates[0].UUID)
	require.False(t, candidates[0].MarkedListened, "未配置 Token 时应静默降级，不误标已听")
}

func TestBindRefreshUnbindAndBuildContextPreview(t *testing.T) {
	setupNeoDBServiceTestDB(t)
	// 本用例走非锁定专辑路径；锁定拦截由 TestLockedAlbumFreezesNeoDBMetaOps 单独覆盖。
	require.NoError(t, model.GetDB().Exec("UPDATE album SET sync_status = 3 WHERE id = 101").Error)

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
		listItemPostsFn: func(
			ctx context.Context, uuid string, params neodbsdk.ListPostsParams,
		) (*neodbsdk.PagedResponse[neodbsdk.Post], error) {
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
								{
									Type:    "Review",
									Content: "真实社区长评：从 Airbag 到 The Tourist 完成了精妙的闭环结构。",
								},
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
		listItemPostsFn: func(
			ctx context.Context, uuid string, params neodbsdk.ListPostsParams,
		) (*neodbsdk.PagedResponse[neodbsdk.Post], error) {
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
	require.NoError(
		t, model.GetDB().Create(
			&model.Album{
				ID:          102,
				Name:        "Ambiguous Demo",
				Artist:      "Unknown Artist",
				ReleaseDate: "2020-01-01",
			},
		).Error,
	)

	rating := 9.3
	searchCalls := 0
	remote := &mockRemoteClient{
		searchFn: func(ctx context.Context, params neodbsdk.SearchParams) (
			*neodbsdk.PagedResponse[neodbsdk.Item], error,
		) {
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
								{
									Lang: "zh-cn",
									Text: "Radiohead 1997年里程碑式的艺术摇滚专辑，深刻探讨现代科技异化与疏离感。",
								},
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
		listItemPostsFn: func(
			ctx context.Context, uuid string, params neodbsdk.ListPostsParams,
		) (*neodbsdk.PagedResponse[neodbsdk.Post], error) {
			return &neodbsdk.PagedResponse[neodbsdk.Post]{
				Data: []neodbsdk.Post{
					{
						ID:              "c-auto-1",
						FavouritesCount: 6,
						Account:         neodbsdk.Account{Username: "u1"},
						ExtNeoDB: &neodbsdk.ExtNeoDB{
							RelatedWith: []neodbsdk.ExtNeoDBRelation{
								{
									Type: "Comment", Content: "自动匹配命中后带出的短评",
								},
							},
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
	srv := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				requestCount++
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(
					w, `{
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
		}`,
				)
			},
		),
	)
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

func TestMarkAlbumListenedUsesAveragePlayTime(t *testing.T) {
	setupNeoDBServiceTestDB(t)
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(
		t, model.GetDB().Exec(
			"INSERT INTO track_play_records (album_id, play_time) VALUES (?, ?), (?, ?), (?, ?)",
			101, base, 101, base.Add(48*time.Hour), 202, base.Add(365*24*time.Hour),
		).Error,
	)
	require.NoError(
		t, model.UpsertAlbumNeoDB(
			t.Context(), &model.AlbumNeoDB{
				AlbumID: 101, NeoDBUUID: "album-101", Confirmed: false, Title: "测试专辑",
			},
		),
	)

	var gotUUID string
	var gotInput neodbsdk.MarkInput
	myMarkCalls := 0
	remote := &mockRemoteClient{
		getMyMarkFn: func(context.Context, string) (*neodbsdk.ShelfRecord, error) {
			myMarkCalls++
			return &neodbsdk.ShelfRecord{ShelfType: string(neodbsdk.ShelfProgress)}, nil
		},
		markItemFn: func(_ context.Context, uuid string, input neodbsdk.MarkInput) (*neodbsdk.ActionResult, error) {
			gotUUID, gotInput = uuid, input
			return &neodbsdk.ActionResult{Message: "ok"}, nil
		},
	}
	svc := NewServiceWithClient(remote, nil)
	preview, err := svc.PreviewMarkAlbumListened(t.Context(), 101)
	require.NoError(t, err)
	require.Equal(t, int64(2), preview.PlayRecordCount)
	require.Equal(t, base.Add(24*time.Hour), preview.AveragePlayTime)
	require.Equal(t, string(neodbsdk.ShelfProgress), preview.ExistingShelfType)

	marked, err := svc.MarkAlbumListened(t.Context(), 101)
	require.NoError(t, err)
	require.Equal(t, "album-101", gotUUID)
	require.Equal(t, neodbsdk.ShelfComplete, gotInput.ShelfType)
	require.Equal(t, 0, gotInput.Visibility)
	require.False(t, gotInput.PostToFediverse)
	require.NotNil(t, gotInput.CreatedTime)
	require.Equal(t, base.Add(24*time.Hour).UTC().Format(time.RFC3339), *gotInput.CreatedTime)
	require.Equal(t, string(neodbsdk.ShelfComplete), marked.ExistingShelfType)
	require.True(t, marked.AlreadyMarked)
	require.NotNil(t, marked.ListenedMarkedAt)
	require.Equal(t, preview.AveragePlayTime, *marked.ListenedMarkedAt)
	record, err := model.GetAlbumNeoDBByAlbumID(t.Context(), 101)
	require.NoError(t, err)
	require.Equal(t, marked.ListenedMarkedAt, record.ListenedMarkedAt)

	_, err = svc.PreviewMarkAlbumListened(t.Context(), 101)
	require.NoError(t, err)
	require.Equal(t, 2, myMarkCalls, "本地已听标志存在时不应再次查询 NeoDB")
}

func TestPreviewMarkAlbumListenedWithoutRecords(t *testing.T) {
	setupNeoDBServiceTestDB(t)
	require.NoError(
		t, model.UpsertAlbumNeoDB(
			t.Context(), &model.AlbumNeoDB{
				AlbumID: 101, NeoDBUUID: "album-101", Confirmed: true,
			},
		),
	)
	svc := NewServiceWithClient(
		&mockRemoteClient{
			getMyMarkFn: func(context.Context, string) (*neodbsdk.ShelfRecord, error) {
				return nil, &neodbsdk.APIError{StatusCode: http.StatusNotFound}
			},
		}, nil,
	)
	_, err := svc.PreviewMarkAlbumListened(t.Context(), 101)
	require.ErrorIs(t, err, ErrAlbumHasNoPlayRecords)
}

func TestPreviewMarkAlbumListenedPersistsRemoteCompleteWithoutPlayRecords(t *testing.T) {
	setupNeoDBServiceTestDB(t)
	require.NoError(
		t, model.UpsertAlbumNeoDB(
			t.Context(), &model.AlbumNeoDB{
				AlbumID: 101, NeoDBUUID: "album-101", Confirmed: true,
			},
		),
	)
	remoteMarkedAt := time.Date(2022, 8, 9, 10, 11, 12, 0, time.FixedZone("NeoDB", 8*60*60))
	svc := NewServiceWithClient(
		&mockRemoteClient{
			getMyMarkFn: func(context.Context, string) (*neodbsdk.ShelfRecord, error) {
				return &neodbsdk.ShelfRecord{
					ShelfType:   string(neodbsdk.ShelfComplete),
					CreatedTime: remoteMarkedAt,
				}, nil
			},
		}, nil,
	)

	preview, err := svc.PreviewMarkAlbumListened(t.Context(), 101)
	require.NoError(t, err)
	require.True(t, preview.AlreadyMarked)
	require.Equal(t, string(neodbsdk.ShelfComplete), preview.ExistingShelfType)
	require.NotNil(t, preview.ListenedMarkedAt)
	require.Equal(t, remoteMarkedAt.UTC(), *preview.ListenedMarkedAt)
	record, err := model.GetAlbumNeoDBByAlbumID(t.Context(), 101)
	require.NoError(t, err)
	require.Equal(t, preview.ListenedMarkedAt, record.ListenedMarkedAt)
}

func TestLockedAlbumFreezesNeoDBMetaOps(t *testing.T) {
	setupNeoDBServiceTestDB(t)
	// 将专辑置为已锁定 (sync_status=4) 并预置一条绑定，验证元数据维护全部被冻结。
	require.NoError(t, model.GetDB().Exec("UPDATE album SET sync_status = 4 WHERE id = 101").Error)
	require.NoError(
		t, model.UpsertAlbumNeoDB(
			t.Context(), &model.AlbumNeoDB{
				AlbumID: 101, NeoDBUUID: "album-101", Confirmed: true, Title: "锁定专辑",
			},
		),
	)
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(
		t, model.GetDB().Exec("INSERT INTO track_play_records (album_id, play_time) VALUES (?, ?)", 101, base).Error,
	)

	svc := NewServiceWithClient(
		&mockRemoteClient{
			getMyMarkFn: func(context.Context, string) (*neodbsdk.ShelfRecord, error) {
				// 远端尚无个人标记（404）：走本地流水推算完成时间的路径。
				return nil, &neodbsdk.APIError{StatusCode: http.StatusNotFound}
			},
			markItemFn: func(_ context.Context, _ string, _ neodbsdk.MarkInput) (*neodbsdk.ActionResult, error) {
				return &neodbsdk.ActionResult{Message: "ok"}, nil
			},
		}, nil,
	)

	_, err := svc.BindAlbum(t.Context(), 101, "album-locked-target", true)
	require.ErrorIs(t, err, ErrAlbumLocked, "锁定专辑禁止绑定 NeoDB 条目")
	_, err = svc.RefreshAlbum(t.Context(), 101)
	require.ErrorIs(t, err, ErrAlbumLocked, "锁定专辑禁止刷新 NeoDB 快照")
	require.ErrorIs(t, svc.UnbindAlbum(t.Context(), 101), ErrAlbumLocked, "锁定专辑禁止解绑")

	// 「标记已听」属于播放事实记录，锁定态仍应放行。
	marked, err := svc.MarkAlbumListened(t.Context(), 101)
	require.NoError(t, err, "标记已听不受锁定限制")
	require.NotNil(t, marked.ListenedMarkedAt)
}

func TestGetAndPublishAlbumReview(t *testing.T) {
	setupNeoDBServiceTestDB(t)
	ctx := t.Context()

	// 未绑定时直接返回 ErrAlbumNotBound
	emptySvc := NewServiceWithClient(&mockRemoteClient{}, nil)
	_, err := emptySvc.GetAlbumReview(ctx, 101)
	require.ErrorIs(t, err, ErrAlbumNotBound)

	require.NoError(
		t, model.UpsertAlbumNeoDB(
			ctx, &model.AlbumNeoDB{
				AlbumID:   101,
				NeoDBUUID: "album-uuid-101",
				NeoDBURL:  "https://neodb.social/album/album-uuid-101",
				Title:     "24'相见恨晚",
				Confirmed: true,
			},
		),
	)

	// 1. 远端无长评（404）返回 exists=false
	svcNotFound := NewServiceWithClient(
		&mockRemoteClient{
			getMyReviewByItemFn: func(context.Context, string) (*neodbsdk.Review, error) {
				return nil, &neodbsdk.APIError{StatusCode: http.StatusNotFound}
			},
		}, nil,
	)
	view, err := svcNotFound.GetAlbumReview(ctx, 101)
	require.NoError(t, err)
	require.False(t, view.Exists)
	require.Equal(t, "album-uuid-101", view.NeoDBUUID)

	// 2. 缺少 Token 返回 ErrNeoDBTokenNotConfigured
	_, err = emptySvc.GetAlbumReview(ctx, 101)
	require.ErrorIs(t, err, ErrNeoDBTokenNotConfigured)

	// 3. 参数校验失败
	_, err = svcNotFound.PublishAlbumReview(
		ctx, 101, PublishAlbumReviewInput{Title: "  ", Content: "正文", Visibility: 0},
	)
	require.ErrorIs(t, err, ErrInvalidReviewInput)
	_, err = svcNotFound.PublishAlbumReview(
		ctx, 101, PublishAlbumReviewInput{Title: "标题", Content: "  ", Visibility: 0},
	)
	require.ErrorIs(t, err, ErrInvalidReviewInput)
	_, err = svcNotFound.PublishAlbumReview(
		ctx, 101, PublishAlbumReviewInput{Title: "标题", Content: "正文", Visibility: 9},
	)
	require.ErrorIs(t, err, ErrInvalidReviewInput)

	// 4. 正常发布长评并失效缓存、回查权威 URL
	var capturedInput neodbsdk.ReviewInput
	publishedAt := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	getCalls := 0
	cache := &memPostsCache{
		data: map[string]string{
			postsCacheKey("album-uuid-101", neodbsdk.PostTypeReview): "stale",
		},
	}
	svc := newServiceWithDeps(
		&mockRemoteClient{
			upsertReviewFn: func(
				_ context.Context, itemUUID string, input neodbsdk.ReviewInput,
			) (*neodbsdk.ActionResult, error) {
				require.Equal(t, "album-uuid-101", itemUUID)
				capturedInput = input
				return &neodbsdk.ActionResult{Message: "ok"}, nil
			},
			getMyReviewByItemFn: func(_ context.Context, itemUUID string) (*neodbsdk.Review, error) {
				getCalls++
				require.Equal(t, "album-uuid-101", itemUUID)
				return &neodbsdk.Review{
					UUID:        "rev-uuid-9",
					URL:         "/review/rev-uuid-9",
					Title:       "我的长评标题",
					Content:     "长评正文",
					Visibility:  1,
					CreatedTime: publishedAt,
				}, nil
			},
		}, cache, nil,
	)

	res, err := svc.PublishAlbumReview(
		ctx, 101, PublishAlbumReviewInput{
			Title:           "我的长评标题",
			Content:         "长评正文",
			Visibility:      1,
			PostToFediverse: false,
		},
	)
	require.NoError(t, err)
	require.True(t, res.Exists)
	require.Equal(t, "rev-uuid-9", res.ReviewUUID)
	require.Equal(t, "https://neodb.social/review/rev-uuid-9", res.ReviewURL)
	require.Equal(t, 1, getCalls)
	require.Equal(t, "我的长评标题", capturedInput.Title)
	require.Equal(t, "长评正文", capturedInput.Content)
	require.NotNil(t, capturedInput.Body)
	require.Equal(t, "长评正文", *capturedInput.Body)
	require.Equal(t, 1, capturedInput.Visibility)
	_, stillCached := cache.Get(ctx, postsCacheKey("album-uuid-101", neodbsdk.PostTypeReview))
	require.False(t, stillCached, "发布长评后应失效 NeoDB 长评缓存")

	// 验证长评已持久化到本地 album_neodb 快照
	stored, err := model.GetAlbumNeoDBByAlbumID(ctx, 101)
	require.NoError(t, err)
	require.Equal(t, "rev-uuid-9", stored.ReviewUUID)
	require.Equal(t, "https://neodb.social/review/rev-uuid-9", stored.ReviewURL)
	require.Equal(t, "我的长评标题", stored.ReviewTitle)
	require.Equal(t, "长评正文", stored.ReviewContent)
	require.Equal(t, 1, stored.ReviewVisibility)
	require.NotNil(t, stored.ReviewSyncedAt)

	// 5. 刷新远端专辑元数据（相同 UUID）时必须保留本地长评快照
	require.NoError(
		t, model.UpsertAlbumNeoDB(
			ctx, &model.AlbumNeoDB{
				AlbumID:   101,
				NeoDBUUID: "album-uuid-101",
				Title:     "24'相见恨晚（刷新）",
				Confirmed: true,
			},
		),
	)
	afterRefresh, err := model.GetAlbumNeoDBByAlbumID(ctx, 101)
	require.NoError(t, err)
	require.Equal(t, "我的长评标题", afterRefresh.ReviewTitle)
	require.Equal(t, "长评正文", afterRefresh.ReviewContent)
	require.NotNil(t, afterRefresh.ReviewSyncedAt)

	// 6. 默认读取优先返回本地快照（零远端调用，毫秒级秒开）
	remoteCalls := 0
	remoteSvc := NewServiceWithClient(
		&mockRemoteClient{
			getMyReviewByItemFn: func(context.Context, string) (*neodbsdk.Review, error) {
				remoteCalls++
				return &neodbsdk.Review{
					UUID:    "rev-uuid-9",
					Title:   "远端更新后的标题",
					Content: "远端正文",
				}, nil
			},
		}, nil,
	)
	localView, err := remoteSvc.GetAlbumReview(ctx, 101)
	require.NoError(t, err)
	require.Equal(t, 0, remoteCalls, "有本地快照时默认不应请求 NeoDB 远端")
	require.Equal(t, "我的长评标题", localView.Title)

	// 7. forceRemote=true 时强制同步远端并回写本地快照
	forcedView, err := remoteSvc.GetAlbumReviewWithOptions(ctx, 101, true)
	require.NoError(t, err)
	require.Equal(t, 1, remoteCalls)
	require.Equal(t, "远端更新后的标题", forcedView.Title)
	reloaded, err := model.GetAlbumNeoDBByAlbumID(ctx, 101)
	require.NoError(t, err)
	require.Equal(t, "远端更新后的标题", reloaded.ReviewTitle)
}

type memPostsCache struct {
	data map[string]string
}

func (c *memPostsCache) Get(_ context.Context, key string) (string, bool) {
	v, ok := c.data[key]
	return v, ok
}

func (c *memPostsCache) Set(_ context.Context, key string, val string, _ time.Duration) {
	c.data[key] = val
}

func (c *memPostsCache) Delete(_ context.Context, keys ...string) {
	for _, k := range keys {
		delete(c.data, k)
	}
}
