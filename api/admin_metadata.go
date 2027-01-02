package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/internal/logic/admin"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func registerAdminMetadataRoutes(r gin.IRoutes, adminService *admin.Service) {
	// 1. pending_album_work_item 底层维修
	r.PUT(
		"/api/admin/pending-work-items/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := adminService.UpdatePendingWorkItem(c.Request.Context(), id, fields)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	r.POST(
		"/api/admin/pending-work-items/:id/reset", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			updated, err := adminService.ResetPendingWorkItem(c.Request.Context(), id)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	// 2. release_mb 发行缓存管理
	r.GET(
		"/api/admin/release-mbs", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			albumID, _ := strconv.ParseInt(c.Query("album_id"), 10, 64)
			items, total, err := adminService.ListReleaseMBs(
				c.Request.Context(), c.Query("keyword"), albumID, limit, offset,
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.GET(
		"/api/admin/release-mbs/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			item, err := adminService.GetReleaseMB(c.Request.Context(), id)
			if err != nil {
				status := http.StatusInternalServerError
				if errors.Is(err, gorm.ErrRecordNotFound) {
					status = http.StatusNotFound
				}
				c.JSON(status, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, item)
		},
	)

	r.POST(
		"/api/admin/release-mbs/:id/refresh", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			item, err := adminService.RefreshReleaseMB(c.Request.Context(), id)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, item)
		},
	)

	r.POST(
		"/api/admin/release-mbs/lookup", func(c *gin.Context) {
			var req struct {
				ReleaseMBID  int64  `json:"release_mb_id"`
				MBID         string `json:"mbid"`
				ForceRefresh bool   `json:"force_refresh"`
				CacheOnly    bool   `json:"cache_only"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			item, fromCache, err := adminService.LookupReleaseMBDetailWithOptions(
				c.Request.Context(), req.ReleaseMBID, req.MBID, req.ForceRefresh, req.CacheOnly,
			)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			if item == nil {
				c.JSON(http.StatusOK, gin.H{"from_cache": false, "cache_hit": false})
				return
			}
			c.JSON(
				http.StatusOK, gin.H{
					"id":         item.ID,
					"mbid":       item.MBID,
					"name":       item.Name,
					"json_data":  item.JSONData,
					"from_cache": fromCache,
					"cache_hit":  fromCache,
				},
			)
		},
	)

	// 2b. MusicBrainz Release Group 检索与版本对比展开（供待归因工单与正式专辑维护共享复用）
	r.GET(
		"/api/admin/musicbrainz/release-groups", func(c *gin.Context) {
			items, err := adminService.SearchMBReleaseGroups(
				c.Request.Context(),
				c.Query("artist"),
				c.Query("album"),
				c.Query("keyword"),
			)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"items": items})
		},
	)

	r.GET(
		"/api/admin/musicbrainz/release-groups/:mbid/releases", func(c *gin.Context) {
			forceRaw := c.Query("force_refresh")
			forceRefresh := forceRaw == "1" || forceRaw == "true"
			items, fromCache, err := adminService.ListReleasesByReleaseGroupWithOptions(
				c.Request.Context(), c.Param("mbid"), forceRefresh,
			)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(
				http.StatusOK, gin.H{
					"release_group_mbid": c.Param("mbid"),
					"items":              items,
					"from_cache":         fromCache,
				},
			)
		},
	)

	r.DELETE(
		"/api/admin/release-mbs/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			if err := adminService.DeleteReleaseMB(c.Request.Context(), id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	// 3. album_release_mb 全局绑定管理
	r.GET(
		"/api/admin/album-release-mbs", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			items, total, err := adminService.ListAlbumReleaseMBs(
				c.Request.Context(), c.Query("keyword"), parseOptionalBoolQuery(c, "confirmed"), limit, offset,
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.POST(
		"/api/admin/album-release-mbs", func(c *gin.Context) {
			var item model.AlbumReleaseMB
			if err := c.ShouldBindJSON(&item); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			created, err := adminService.CreateAlbumReleaseMB(c.Request.Context(), &item)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusCreated, created)
		},
	)

	r.PUT(
		"/api/admin/album-release-mbs/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := adminService.UpdateAlbumReleaseMB(c.Request.Context(), id, fields)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	r.DELETE(
		"/api/admin/album-release-mbs/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			if err := adminService.DeleteAlbumReleaseMB(c.Request.Context(), id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	// 4. album_neodb 全局绑定管理
	r.GET(
		"/api/admin/album-neodbs", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			items, total, err := adminService.ListAlbumNeoDBs(
				c.Request.Context(), c.Query("keyword"), parseOptionalBoolQuery(c, "confirmed"), limit, offset,
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.PUT(
		"/api/admin/album-neodbs/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := adminService.UpdateAlbumNeoDB(c.Request.Context(), id, fields)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)
}
