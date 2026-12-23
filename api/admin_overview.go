package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/logic/admin"
)

func registerAdminOverviewRoutes(r gin.IRoutes, adminService *admin.Service) {
	r.GET("/api/admin/overview", func(c *gin.Context) {
		ctx := c.Request.Context()
		resp, err := adminService.GetOverview(ctx)
		if err != nil {
			log.Error(ctx, "获取管理后台总览失败", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, resp)
	})

	r.GET("/api/admin/health-check", func(c *gin.Context) {
		ctx := c.Request.Context()
		report, err := adminService.RunHealthCheck(ctx)
		if err != nil {
			log.Error(ctx, "执行全库一致性体检失败", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, report)
	})
}
