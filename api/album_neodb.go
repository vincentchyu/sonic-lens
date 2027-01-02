package api

import (
	"cmp"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	neodbsdk "github.com/vincentchyu/neodb-go"

	neodblogic "github.com/vincentchyu/sonic-lens/internal/logic/neodb"
)

func registerAlbumNeoDBRoutes(r *gin.Engine, neodbService neodblogic.Service) {
	// 获取专辑当前已绑定的 NeoDB 中文资料与评分快照
	r.GET(
		"/api/albums/:id/neodb", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			view, err := neodbService.GetAlbumNeoDB(c.Request.Context(), albumID)
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(
				http.StatusOK, gin.H{
					"bound": view != nil,
					"data":  view,
				},
			)
		},
	)

	// 搜索并消歧排序 NeoDB 候选专辑
	r.GET(
		"/api/albums/:id/neodb/candidates", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			candidates, err := neodbService.SearchCandidates(c.Request.Context(), albumID, c.Query("q"))
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(http.StatusOK, gin.H{"candidates": candidates})
		},
	)

	// 手动确认并绑定专辑对应的 NeoDB 条目
	r.POST(
		"/api/albums/:id/neodb/bind", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			var req struct {
				NeoDBUUID string `json:"neodb_uuid"`
				NeoDBURL  string `json:"neodb_url"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request payload"})
				return
			}
			target := cmp.Or(req.NeoDBUUID, req.NeoDBURL)
			view, err := neodbService.BindAlbum(c.Request.Context(), albumID, target, true)
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			if view != nil && view.CoverBackfilled {
				invalidateRedisCachePatterns(c.Request.Context(), "api:/api/artwork/*", "api:/api/albums/*")
			}
			c.JSON(
				http.StatusOK, gin.H{
					"bound":            true,
					"cover_backfilled": view != nil && view.CoverBackfilled,
					"data":             view,
				},
			)
		},
	)

	// 为已绑定 NeoDB 但仍缺失封面的专辑手动补全封面（仅补空，不覆盖）
	r.POST(
		"/api/albums/:id/neodb/backfill-cover", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			view, err := neodbService.BackfillAlbumCover(c.Request.Context(), albumID)
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			if view != nil && view.CoverBackfilled {
				invalidateRedisCachePatterns(c.Request.Context(), "api:/api/artwork/*", "api:/api/albums/*")
			}
			c.JSON(
				http.StatusOK, gin.H{
					"bound":            true,
					"cover_backfilled": view != nil && view.CoverBackfilled,
					"data":             view,
				},
			)
		},
	)

	// 刷新已绑定专辑的 NeoDB 元数据快照
	r.POST(
		"/api/albums/:id/neodb/refresh", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			view, err := neodbService.RefreshAlbum(c.Request.Context(), albumID)
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(
				http.StatusOK, gin.H{
					"bound": true,
					"data":  view,
				},
			)
		},
	)

	// 预览按本地专辑播放流水推算的 NeoDB 已听标记。
	r.GET(
		"/api/albums/:id/neodb/listened-preview", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			preview, err := neodbService.PreviewMarkAlbumListened(c.Request.Context(), albumID)
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(http.StatusOK, preview)
		},
	)

	// 将已绑定 NeoDB 专辑标记为已完成，完成时间由服务端重新计算。
	r.POST(
		"/api/albums/:id/neodb/mark-listened", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			marked, err := neodbService.MarkAlbumListened(c.Request.Context(), albumID)
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(http.StatusOK, marked)
		},
	)

	// 获取当前用户在已绑定 NeoDB 专辑下的长评（默认本地快照优先秒开；refresh=1 时强制同步远端）。
	r.GET(
		"/api/albums/:id/neodb/review", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			forceRemote := c.Query("refresh") == "1" || strings.EqualFold(strings.TrimSpace(c.Query("refresh")), "true")
			var (
				review *neodblogic.AlbumReviewView
				err    error
			)
			if forceRemote {
				review, err = neodbService.GetAlbumReviewWithOptions(c.Request.Context(), albumID, true)
			} else {
				review, err = neodbService.GetAlbumReview(c.Request.Context(), albumID)
			}
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(http.StatusOK, review)
		},
	)

	// 创建或覆盖更新当前用户在已绑定 NeoDB 专辑下的长评。
	r.POST(
		"/api/albums/:id/neodb/review", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			var req neodblogic.PublishAlbumReviewInput
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request payload"})
				return
			}
			review, err := neodbService.PublishAlbumReview(c.Request.Context(), albumID, req)
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(http.StatusOK, review)
		},
	)

	// 解除专辑与 NeoDB 条目的绑定关系
	r.DELETE(
		"/api/albums/:id/neodb", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			if err := neodbService.UnbindAlbum(c.Request.Context(), albumID); err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	// 获取用于人工预审的 NeoDB 详情及过滤自引用后的精选短评/长评
	r.GET(
		"/api/albums/:id/neodb/context-preview", func(c *gin.Context) {
			albumID, ok := parseAlbumIDParam(c)
			if !ok {
				return
			}
			commentLimit := parseOptionalLimitQuery(c, "comment_limit")
			reviewLimit := parseOptionalLimitQuery(c, "review_limit")
			autoMatch := c.Query("auto_match") == "1" || strings.EqualFold(
				strings.TrimSpace(c.Query("auto_match")), "true",
			)
			preview, err := neodbService.BuildContextPreviewWithAutoMatch(
				c.Request.Context(), albumID, commentLimit, reviewLimit, autoMatch,
			)
			if err != nil {
				respondAlbumNeoDBError(c, err)
				return
			}
			c.JSON(http.StatusOK, preview)
		},
	)
}

func parseOptionalLimitQuery(c *gin.Context, key string) int {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return -1
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < 0 {
		return -1
	}
	return parsed
}

func parseAlbumIDParam(c *gin.Context) (int64, bool) {
	albumID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || albumID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid album_id"})
		return 0, false
	}
	return albumID, true
}

func respondAlbumNeoDBError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, neodblogic.ErrInvalidAlbumID), errors.Is(err, neodblogic.ErrInvalidNeoDBTarget), errors.Is(
		err, neodblogic.ErrInvalidReviewInput,
	):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, neodblogic.ErrAlbumNotFound), errors.Is(err, neodblogic.ErrAlbumNotBound), errors.Is(
		err, neodblogic.ErrAlbumHasNoPlayRecords,
	):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, neodblogic.ErrNeoDBTokenNotConfigured):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		if _, ok := errors.AsType[*neodbsdk.APIError](err); ok {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
