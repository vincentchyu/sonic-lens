package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	"github.com/vincentchyu/sonic-lens/internal/logic/admin"
	"github.com/vincentchyu/sonic-lens/internal/logic/track"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

type adminIDsRequest struct {
	IDs []int64 `json:"ids"`
}

func registerAdminPlaybackRoutes(r gin.IRoutes, adminService *admin.Service) {
	// 1. track_play_records 全量播放流水（Tier 1：严禁物理 DELETE）
	r.GET("/api/admin/play-records", func(c *gin.Context) {
		limit, offset := parseAdminPagination(c)
		filter := model.AdminPlayRecordFilter{
			Keyword:          c.Query("keyword"),
			Source:           c.Query("source"),
			Genre:            c.Query("genre"),
			ResolutionStatus: c.Query("resolution_status"),
			TraceID:          c.Query("trace_id"),
			AlbumID:          parseOptionalInt64Query(c, "album_id"),
			ResolvedTrackID:  parseOptionalInt64Query(c, "resolved_track_id"),
			HasAlbumID:       parseOptionalBoolQuery(c, "has_album_id"),
			HasTrackID:       parseOptionalBoolQuery(c, "has_track_id"),
			Scrobbled:        parseOptionalBoolQuery(c, "scrobbled"),
			LibraryApplied:   parseOptionalBoolQuery(c, "library_applied"),
			Unattributed:     c.Query("unattributed") == "1" || c.Query("unattributed") == "true",
			SortBy:           c.Query("sort_by"),
			SortOrder:        c.Query("sort_order"),
			Limit:            limit,
			Offset:           offset,
		}
		if raw := strings.TrimSpace(c.Query("start_time")); raw != "" {
			if t, err := time.Parse("2006-01-02", raw); err == nil {
				filter.StartTime = &t
			}
		}
		if raw := strings.TrimSpace(c.Query("end_time")); raw != "" {
			if t, err := time.Parse("2006-01-02", raw); err == nil {
				end := t.Add(24*time.Hour - time.Second)
				filter.EndTime = &end
			}
		}
		items, total, err := adminService.ListPlayRecords(c.Request.Context(), filter)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		respondAdminList(c, items, total, limit, offset)
	})

	r.GET("/api/admin/play-records/:id", func(c *gin.Context) {
		id, ok := parseAdminIDParam(c, "id")
		if !ok {
			return
		}
		item, err := adminService.GetPlayRecord(c.Request.Context(), id)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, gorm.ErrRecordNotFound) {
				status = http.StatusNotFound
			}
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, item)
	})

	r.PUT("/api/admin/play-records/:id", func(c *gin.Context) {
		id, ok := parseAdminIDParam(c, "id")
		if !ok {
			return
		}
		var fields map[string]any
		if err := c.ShouldBindJSON(&fields); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		skip := extractSkipNormalize(fields)
		updated, err := adminService.UpdatePlayRecord(c.Request.Context(), id, fields, skip)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, updated)
	})

	r.POST("/api/admin/play-records/batch-update", func(c *gin.Context) {
		var req adminBatchUpdateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		affected, err := adminService.BatchUpdatePlayRecords(c.Request.Context(), req.IDs, req.Fields, req.SkipNormalize)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "affected": affected})
	})

	r.POST("/api/admin/play-records/replay", func(c *gin.Context) {
		var req struct {
			RecordIDs []int64 `json:"record_ids"`
			Limit     int     `json:"limit"`
			DryRun    bool    `json:"dry_run"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		report, err := adminService.ReplayPlayRecords(c.Request.Context(), req.RecordIDs, req.Limit, req.DryRun)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, report)
	})

	// 2. track_favorite_event 收藏意图事件（Tier 1：严禁物理 DELETE）
	r.GET("/api/admin/favorite-events", func(c *gin.Context) {
		limit, offset := parseAdminPagination(c)
		filter := model.AdminFavoriteEventFilter{
			Keyword:          c.Query("keyword"),
			Source:           c.Query("source"),
			ResolutionStatus: c.Query("resolution_status"),
			Applied:          parseOptionalBoolQuery(c, "applied"),
			ProviderFavorite: parseOptionalBoolQuery(c, "provider_favorite"),
			Limit:            limit,
			Offset:           offset,
		}
		items, total, err := adminService.ListFavoriteEvents(c.Request.Context(), filter)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		respondAdminList(c, items, total, limit, offset)
	})

	r.PUT("/api/admin/favorite-events/:id", func(c *gin.Context) {
		id, ok := parseAdminIDParam(c, "id")
		if !ok {
			return
		}
		var fields map[string]any
		if err := c.ShouldBindJSON(&fields); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		skip := extractSkipNormalize(fields)
		updated, err := adminService.UpdateFavoriteEvent(c.Request.Context(), id, fields, skip)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, updated)
	})

	r.POST("/api/admin/favorite-events/apply", func(c *gin.Context) {
		var req struct {
			EventIDs []int64 `json:"event_ids"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		res, err := adminService.ApplyFavoriteEvents(c.Request.Context(), req.EventIDs)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})

	// 3. scrobble_outbox 外发队列（Tier 3）
	r.GET("/api/admin/scrobble-outbox", func(c *gin.Context) {
		limit, offset := parseAdminPagination(c)
		items, total, err := adminService.ListScrobbleOutbox(
			c.Request.Context(), c.Query("provider"), c.Query("op_type"), c.Query("status"), limit, offset,
		)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		respondAdminList(c, items, total, limit, offset)
	})

	r.POST("/api/admin/scrobble-outbox/retry", func(c *gin.Context) {
		var req adminIDsRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		affected, err := adminService.RetryScrobbleOutbox(c.Request.Context(), req.IDs)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "affected": affected})
	})

	r.POST("/api/admin/scrobble-outbox/dismiss", func(c *gin.Context) {
		var req adminIDsRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		affected, err := adminService.DismissScrobbleOutbox(c.Request.Context(), req.IDs)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "affected": affected})
	})

	r.DELETE("/api/admin/scrobble-outbox/cleanup", func(c *gin.Context) {
		days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
		affected, err := adminService.CleanupScrobbleOutbox(c.Request.Context(), days)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "deleted": affected})
	})

	// 立即触发一轮 Outbox 批量补推排空（不必等待下一个 60s Worker 周期）
	r.POST("/api/admin/scrobble-outbox/drain", func(c *gin.Context) {
		processed := track.ProcessDueScrobbleOutbox(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"status": "ok", "processed": processed})
	})

	// 3.5 运行健康处置：外部上报端一键重检鉴权与手动重置熔断器
	r.POST("/api/admin/health/providers/:name/probe", func(c *gin.Context) {
		name := scrobbleprovider.ProviderName(strings.TrimSpace(c.Param("name")))
		snap, err := scrobbleprovider.DefaultDispatcher().ProbeProviderAuth(c.Request.Context(), name)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, scrobbleprovider.ErrProviderNotFound) {
				status = http.StatusNotFound
			}
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "provider": snap})
	})

	r.POST("/api/admin/health/providers/:name/reset-circuit", func(c *gin.Context) {
		name := scrobbleprovider.ProviderName(strings.TrimSpace(c.Param("name")))
		snap, ok := scrobbleprovider.DefaultDispatcher().ResetCircuit(name)
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "未找到指定的上报端"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "provider": snap})
	})

	// 4. library_change_log 增量变更日志（Tier 3）
	r.GET("/api/admin/library-change-logs", func(c *gin.Context) {
		limit, offset := parseAdminPagination(c)
		entityID, _ := strconv.ParseInt(c.Query("entity_id"), 10, 64)
		items, total, err := adminService.ListLibraryChangeLogs(
			c.Request.Context(), c.Query("entity_type"), entityID, c.Query("operation"), limit, offset,
		)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		respondAdminList(c, items, total, limit, offset)
	})

	r.POST("/api/admin/library-change-logs/bump", func(c *gin.Context) {
		var req struct {
			EntityType string `json:"entity_type"`
			EntityID   int64  `json:"entity_id"`
			Operation  string `json:"operation"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		if err := adminService.BumpLibraryChangeLog(c.Request.Context(), req.EntityType, req.EntityID, req.Operation); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
}
