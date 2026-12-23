package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/logic/admin"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func registerAdminGovernanceRoutes(r gin.IRoutes, adminService *admin.Service) {
	// 统计快照白名单清单
	r.GET("/api/admin/stats-tables", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"items": adminService.GetAllowedStatTables()})
	})

	// 8 张 *_stat 只读快照表分页查询（严格白名单校验）
	r.GET("/api/admin/stats-tables/:table", func(c *gin.Context) {
		limit, offset := parseAdminPagination(c)
		tableName := c.Param("table")
		items, total, err := adminService.QueryStatTablePage(c.Request.Context(), tableName, limit, offset)
		if err != nil {
			if errors.Is(err, model.ErrInvalidStatTable) {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"table":  tableName,
			"items":  items,
			"total":  total,
			"limit":  limit,
			"offset": offset,
		})
	})

	// 收口原 /api/admin/stats/reconcile/status 与 POST /api/admin/stats/reconcile
	r.GET("/api/admin/stats/reconcile/status", func(c *gin.Context) {
		resp, err := adminService.GetReconcileStatus(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, resp)
	})

	r.POST("/api/admin/stats/reconcile", func(c *gin.Context) {
		ctx := c.Request.Context()
		log.Info(ctx, "开始执行 Web 管理后台播放数据一致性对账与修复")
		if err := adminService.RunFullStatsReconcile(ctx); err != nil {
			log.Error(ctx, "Web 管理后台播放数据一致性对账失败", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":    "success",
			"message":   "播放统计与一致性全量对账执行完成",
			"timestamp": time.Now().Format(time.RFC3339),
		})
	})

	// 专辑发行后缀清洗（复用 CleanAlbumReleaseTypeSuffixes，支持 Dry-Run 预演与 Apply 落库）
	r.POST("/api/admin/governance/clean-album-suffix", func(c *gin.Context) {
		var req struct {
			Apply bool `json:"apply"`
		}
		_ = c.ShouldBindJSON(&req)
		report, err := adminService.CleanAlbumSuffixes(c.Request.Context(), req.Apply)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, report)
	})

	// Cloudflare D1 同步诊断与修复
	r.GET("/api/admin/d1/status", func(c *gin.Context) {
		report, err := adminService.GetD1SyncStatus(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, report)
	})

	r.POST("/api/admin/d1/sync", func(c *gin.Context) {
		var req struct {
			Table      string `json:"table"`
			Mode       string `json:"mode"`
			BatchLimit int    `json:"batch_limit"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		res, err := adminService.RunD1ManualSync(c.Request.Context(), req.Table, req.Mode, req.BatchLimit)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})

	r.POST("/api/admin/d1/watermark", func(c *gin.Context) {
		var req struct {
			Table      string `json:"table"`
			TargetTime string `json:"target_time"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误"})
			return
		}
		res, err := adminService.AdvanceD1Watermark(c.Request.Context(), req.Table, req.TargetTime)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, res)
	})
}
