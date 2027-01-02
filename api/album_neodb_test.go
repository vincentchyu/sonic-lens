package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	neodbsdk "github.com/vincentchyu/neodb-go"

	neodblogic "github.com/vincentchyu/sonic-lens/internal/logic/neodb"
)

type stubNeoDBService struct {
	getFn        func(ctx context.Context, albumID int64) (*neodblogic.AlbumNeoDBView, error)
	candidatesFn func(ctx context.Context, albumID int64, customQuery string) ([]neodblogic.CandidateView, error)
	bindFn       func(ctx context.Context, albumID int64, uuidOrURL string, confirmed bool) (
		*neodblogic.AlbumNeoDBView, error,
	)
	refreshFn func(ctx context.Context, albumID int64) (*neodblogic.AlbumNeoDBView, error)
	unbindFn  func(ctx context.Context, albumID int64) error
	previewFn func(ctx context.Context, albumID int64, commentLimit, reviewLimit int) (
		*neodblogic.ContextPreview, error,
	)
	autoMatchFn func(
		ctx context.Context, albumID int64, commentLimit, reviewLimit int, autoMatch bool,
	) (*neodblogic.ContextPreview, error)
	markPreviewFn  func(ctx context.Context, albumID int64) (*neodblogic.MarkAlbumListenedPreview, error)
	markListenedFn func(ctx context.Context, albumID int64) (*neodblogic.MarkAlbumListenedPreview, error)
	getReviewFn    func(ctx context.Context, albumID int64) (*neodblogic.AlbumReviewView, error)
	publishRevFn   func(
		ctx context.Context, albumID int64, input neodblogic.PublishAlbumReviewInput,
	) (*neodblogic.AlbumReviewView, error)
}

func (s *stubNeoDBService) GetAlbumNeoDB(ctx context.Context, albumID int64) (*neodblogic.AlbumNeoDBView, error) {
	return s.getFn(ctx, albumID)
}

func (s *stubNeoDBService) SearchCandidates(
	ctx context.Context, albumID int64, customQuery string,
) ([]neodblogic.CandidateView, error) {
	return s.candidatesFn(ctx, albumID, customQuery)
}

func (s *stubNeoDBService) BindAlbum(
	ctx context.Context, albumID int64, uuidOrURL string, confirmed bool,
) (*neodblogic.AlbumNeoDBView, error) {
	return s.bindFn(ctx, albumID, uuidOrURL, confirmed)
}

func (s *stubNeoDBService) RefreshAlbum(ctx context.Context, albumID int64) (*neodblogic.AlbumNeoDBView, error) {
	return s.refreshFn(ctx, albumID)
}

func (s *stubNeoDBService) BackfillAlbumCover(_ context.Context, _ int64) (*neodblogic.AlbumNeoDBView, error) {
	return nil, nil
}

func (s *stubNeoDBService) UnbindAlbum(ctx context.Context, albumID int64) error {
	return s.unbindFn(ctx, albumID)
}

func (s *stubNeoDBService) PreviewMarkAlbumListened(
	ctx context.Context, albumID int64,
) (*neodblogic.MarkAlbumListenedPreview, error) {
	return s.markPreviewFn(ctx, albumID)
}

func (s *stubNeoDBService) MarkAlbumListened(ctx context.Context, albumID int64) (
	*neodblogic.MarkAlbumListenedPreview, error,
) {
	return s.markListenedFn(ctx, albumID)
}

func (s *stubNeoDBService) GetAlbumReview(ctx context.Context, albumID int64) (*neodblogic.AlbumReviewView, error) {
	if s.getReviewFn == nil {
		return &neodblogic.AlbumReviewView{AlbumID: albumID, Exists: false}, nil
	}
	return s.getReviewFn(ctx, albumID)
}

func (s *stubNeoDBService) GetAlbumReviewWithOptions(
	ctx context.Context, albumID int64, _ bool,
) (*neodblogic.AlbumReviewView, error) {
	return s.GetAlbumReview(ctx, albumID)
}

func (s *stubNeoDBService) PublishAlbumReview(
	ctx context.Context, albumID int64, input neodblogic.PublishAlbumReviewInput,
) (*neodblogic.AlbumReviewView, error) {
	if s.publishRevFn == nil {
		return &neodblogic.AlbumReviewView{
			AlbumID: albumID, Exists: true, Title: input.Title, Content: input.Content, Visibility: input.Visibility,
		}, nil
	}
	return s.publishRevFn(ctx, albumID, input)
}

func (s *stubNeoDBService) BuildContextPreview(
	ctx context.Context, albumID int64, commentLimit, reviewLimit int,
) (*neodblogic.ContextPreview, error) {
	return s.previewFn(ctx, albumID, commentLimit, reviewLimit)
}

func (s *stubNeoDBService) BuildContextPreviewWithAutoMatch(
	ctx context.Context, albumID int64, commentLimit, reviewLimit int, autoMatch bool,
) (*neodblogic.ContextPreview, error) {
	if s.autoMatchFn != nil {
		return s.autoMatchFn(ctx, albumID, commentLimit, reviewLimit, autoMatch)
	}
	return s.previewFn(ctx, albumID, commentLimit, reviewLimit)
}

func TestAlbumNeoDBRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	stub := &stubNeoDBService{
		getFn: func(ctx context.Context, albumID int64) (*neodblogic.AlbumNeoDBView, error) {
			if albumID == 999 {
				return nil, nil
			}
			return &neodblogic.AlbumNeoDBView{
				AlbumID: albumID, NeoDBUUID: "7VVMknuzuiYJnk9bunjO4A", Title: "如意里",
			}, nil
		},
		candidatesFn: func(ctx context.Context, albumID int64, customQuery string) ([]neodblogic.CandidateView, error) {
			require.Equal(t, "白象", customQuery)
			return []neodblogic.CandidateView{{UUID: "7VVMknuzuiYJnk9bunjO4A", Title: "如意里"}}, nil
		},
		bindFn: func(ctx context.Context, albumID int64, uuidOrURL string, confirmed bool) (
			*neodblogic.AlbumNeoDBView, error,
		) {
			require.True(t, confirmed)
			if uuidOrURL == "bad" {
				return nil, neodblogic.ErrInvalidNeoDBTarget
			}
			return &neodblogic.AlbumNeoDBView{
				AlbumID: albumID, NeoDBUUID: "7VVMknuzuiYJnk9bunjO4A", Confirmed: true,
			}, nil
		},
		refreshFn: func(ctx context.Context, albumID int64) (*neodblogic.AlbumNeoDBView, error) {
			return nil, neodblogic.ErrAlbumNotBound
		},
		unbindFn: func(ctx context.Context, albumID int64) error {
			return nil
		},
		markPreviewFn: func(context.Context, int64) (*neodblogic.MarkAlbumListenedPreview, error) {
			return &neodblogic.MarkAlbumListenedPreview{AlbumID: 1, AlbumTitle: "如意里", PlayRecordCount: 4}, nil
		},
		markListenedFn: func(context.Context, int64) (*neodblogic.MarkAlbumListenedPreview, error) {
			return &neodblogic.MarkAlbumListenedPreview{
				AlbumID: 1, AlbumTitle: "如意里", PlayRecordCount: 4, ExistingShelfType: "complete",
			}, nil
		},
		previewFn: func(ctx context.Context, albumID int64, commentLimit, reviewLimit int) (
			*neodblogic.ContextPreview, error,
		) {
			return &neodblogic.ContextPreview{
				AlbumID:  albumID,
				Bound:    true,
				Comments: []neodblogic.PostContextItem{{PostID: "c1", Kind: "comment", Content: "好听"}},
				Reviews:  []neodblogic.PostContextItem{},
			}, nil
		},
	}
	registerAlbumNeoDBRoutes(r, stub)

	// 1. GET 已绑定
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/1/neodb", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var getResp map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &getResp))
	require.Equal(t, true, getResp["bound"])

	// 2. GET 未绑定
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/999/neodb", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &getResp))
	require.Equal(t, false, getResp["bound"])

	// 3. GET 候选搜索
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/1/neodb/candidates?q=%E7%99%BD%E8%B1%A1", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	// 4. POST 绑定校验错误 -> 400
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/albums/1/neodb/bind", strings.NewReader(`{"neodb_url":"bad"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// 5. POST 刷新未绑定 -> 404
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/albums/1/neodb/refresh", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)

	// 6. GET context-preview（含显式 0、缺省 -1 与 auto_match=1）
	var gotCommentLimit, gotReviewLimit int
	var gotAutoMatch bool
	stub.autoMatchFn = func(
		ctx context.Context, albumID int64, commentLimit, reviewLimit int, autoMatch bool,
	) (*neodblogic.ContextPreview, error) {
		gotCommentLimit = commentLimit
		gotReviewLimit = reviewLimit
		gotAutoMatch = autoMatch
		return &neodblogic.ContextPreview{AlbumID: albumID, Bound: true}, nil
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(
		rec, httptest.NewRequest(
			http.MethodGet, "/api/albums/1/neodb/context-preview?comment_limit=5&review_limit=0&auto_match=1", nil,
		),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 5, gotCommentLimit)
	require.Equal(t, 0, gotReviewLimit)
	require.True(t, gotAutoMatch)

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/1/neodb/context-preview", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, -1, gotCommentLimit)
	require.Equal(t, -1, gotReviewLimit)
	require.False(t, gotAutoMatch)

	// 7. 预览与执行 NeoDB 已听标记。
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/1/neodb/listened-preview", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"play_record_count":4`)

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/albums/1/neodb/mark-listened", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"existing_shelf_type":"complete"`)

	stub.markPreviewFn = func(context.Context, int64) (*neodblogic.MarkAlbumListenedPreview, error) {
		return nil, neodblogic.ErrNeoDBTokenNotConfigured
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/1/neodb/listened-preview", nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	stub.markPreviewFn = func(context.Context, int64) (*neodblogic.MarkAlbumListenedPreview, error) {
		return nil, errors.New("数据库连接失败")
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/1/neodb/listened-preview", nil))
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	stub.markPreviewFn = func(context.Context, int64) (*neodblogic.MarkAlbumListenedPreview, error) {
		return nil, fmt.Errorf("包装远端错误: %w", &neodbsdk.APIError{StatusCode: http.StatusBadGateway})
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/1/neodb/listened-preview", nil))
	require.Equal(t, http.StatusBadGateway, rec.Code)

	// 8. GET / POST NeoDB 专辑长评
	stub.getReviewFn = func(_ context.Context, albumID int64) (*neodblogic.AlbumReviewView, error) {
		return &neodblogic.AlbumReviewView{AlbumID: albumID, NeoDBUUID: "u-1", Exists: true, Title: "旧标题"}, nil
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/albums/1/neodb/review", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"exists":true`)

	stub.publishRevFn = func(
		_ context.Context, albumID int64, input neodblogic.PublishAlbumReviewInput,
	) (*neodblogic.AlbumReviewView, error) {
		if strings.TrimSpace(input.Title) == "" {
			return nil, neodblogic.ErrInvalidReviewInput
		}
		return &neodblogic.AlbumReviewView{
			AlbumID: albumID, Exists: true, Title: input.Title, ReviewURL: "https://neodb.social/review/r1",
		}, nil
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(
		rec, httptest.NewRequest(
			http.MethodPost, "/api/albums/1/neodb/review",
			strings.NewReader(`{"title":"","content":"正文","visibility":0}`),
		),
	)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = httptest.NewRecorder()
	r.ServeHTTP(
		rec, httptest.NewRequest(
			http.MethodPost, "/api/albums/1/neodb/review",
			strings.NewReader(`{"title":"新标题","content":"正文","visibility":0,"post_to_fediverse":false}`),
		),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"review_url":"https://neodb.social/review/r1"`)

	// 9. DELETE 解绑
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/albums/1/neodb", nil))
	require.Equal(t, http.StatusOK, rec.Code)
}
