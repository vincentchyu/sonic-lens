package api

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/internal/logic/admin"
	"github.com/vincentchyu/sonic-lens/internal/logic/insight"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func registerAdminContentRoutes(r gin.IRoutes, adminService *admin.Service, insightService insight.Service) {
	// 1. track_lyrics 歌词库全量管理
	r.GET(
		"/api/admin/lyrics", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			filter := model.AdminLyricsFilter{
				Keyword:        c.Query("keyword"),
				Source:         c.Query("source"),
				Synced:         parseOptionalBoolQuery(c, "synced"),
				MissingTrackID: c.Query("missing_track_id") == "1" || c.Query("missing_track_id") == "true",
				EmptyOnly:      c.Query("empty_only") == "1" || c.Query("empty_only") == "true",
				Limit:          limit,
				Offset:         offset,
			}
			items, total, err := adminService.ListLyrics(c.Request.Context(), filter)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.GET(
		"/api/admin/lyrics/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			item, err := adminService.GetLyrics(c.Request.Context(), id)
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
		"/api/admin/lyrics", func(c *gin.Context) {
			var item model.TrackLyrics
			if err := c.ShouldBindJSON(&item); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			created, err := adminService.CreateLyrics(c.Request.Context(), &item)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusCreated, created)
		},
	)

	r.PUT(
		"/api/admin/lyrics/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := adminService.UpdateLyrics(c.Request.Context(), id, fields)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	r.DELETE(
		"/api/admin/lyrics/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			if err := adminService.DeleteLyrics(c.Request.Context(), id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	r.POST(
		"/api/admin/lyrics/:id/refetch", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			status, err := adminService.RefetchLyrics(c.Request.Context(), id)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": status})
		},
	)

	// 2. track_insight / album_insight 正文在线修订
	r.PUT(
		"/api/admin/insights/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			targetType := c.DefaultQuery("analysis_target_type", "track")
			var fields map[string]any
			if err := c.ShouldBindJSON(&fields); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			updated, err := adminService.UpdateInsightContent(c.Request.Context(), targetType, id, fields)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, updated)
		},
	)

	// 2.1 音眸轻量事实核查（只读，不改动数据库原音眸）
	r.POST(
		"/api/admin/insights/:id/fact-check", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			targetTypeRaw := strings.ToLower(strings.TrimSpace(c.DefaultQuery("analysis_target_type", "track")))
			var targetType common.AnalysisTargetType
			switch targetTypeRaw {
			case "track":
				targetType = common.AnalysisTargetTypeTrack
			case "album":
				targetType = common.AnalysisTargetTypeAlbum
			default:
				c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 analysis_target_type，仅支持 track 或 album"})
				return
			}

			var body struct {
				Provider string `json:"provider"`
				Model    string `json:"model"`
			}
			if err := c.ShouldBindJSON(&body); err != nil && !errors.Is(err, io.EOF) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			if insightService == nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "音眸服务未初始化"})
				return
			}

			res, err := insightService.FactCheckInsight(c.Request.Context(), targetType, id, body.Provider, body.Model)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		},
	)

	// 3. 全局音眸反馈收件箱（track_insight_feedbacks / album_insight_feedbacks）
	r.GET(
		"/api/admin/insight-feedbacks", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			targetType := c.DefaultQuery("target_type", "track")
			items, total, err := adminService.ListInsightFeedbacks(
				c.Request.Context(), targetType, parseOptionalIntQuery(c, "score"), c.Query("keyword"), limit, offset,
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.DELETE(
		"/api/admin/insight-feedbacks/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			targetType := c.DefaultQuery("target_type", "track")
			if err := adminService.DeleteInsightFeedback(c.Request.Context(), targetType, id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		},
	)

	// 4. llm_call_logs 全局检索与按天数清理
	r.GET(
		"/api/admin/llm-call-logs", func(c *gin.Context) {
			limit, offset := parseAdminPagination(c)
			filter := model.AdminLLMCallLogFilter{
				Keyword:  c.Query("keyword"),
				Provider: c.Query("provider"),
				Model:    c.Query("model"),
				Status:   c.Query("status"),
				CallType: c.Query("call_type"),
				JobID:    c.Query("job_id"),
				Limit:    limit,
				Offset:   offset,
			}
			items, total, err := adminService.ListLLMCallLogs(c.Request.Context(), filter)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			respondAdminList(c, items, total, limit, offset)
		},
	)

	r.GET(
		"/api/admin/llm-call-logs/:id", func(c *gin.Context) {
			id, ok := parseAdminIDParam(c, "id")
			if !ok {
				return
			}
			item, err := adminService.GetLLMCallLog(c.Request.Context(), id)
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
		"/api/admin/llm-call-logs/cleanup", func(c *gin.Context) {
			var req struct {
				RetentionDays int  `json:"retention_days"`
				OnlySuccess   bool `json:"only_success"`
				DryRun        bool `json:"dry_run"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
				return
			}
			affected, err := adminService.CleanupLLMCallLogs(
				c.Request.Context(), req.RetentionDays, req.OnlySuccess, req.DryRun,
			)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(
				http.StatusOK, gin.H{
					"status":   "ok",
					"dry_run":  req.DryRun,
					"affected": affected,
				},
			)
		},
	)
}
