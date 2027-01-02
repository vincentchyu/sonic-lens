package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/core/log"
	coreredis "github.com/vincentchyu/sonic-lens/core/redis"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/internal/logic/admin"
	"github.com/vincentchyu/sonic-lens/internal/logic/insight"
)

// registerAdminRoutes 注册管理后台全部 /api/admin/* 路由。
func registerAdminRoutes(r gin.IRoutes, adminService *admin.Service, insightService insight.Service) {
	registerAdminOverviewRoutes(r, adminService)
	registerAdminCatalogRoutes(r, adminService)
	registerAdminPlaybackRoutes(r, adminService)
	registerAdminMetadataRoutes(r, adminService)
	registerAdminContentRoutes(r, adminService, insightService)
	registerAdminGovernanceRoutes(r, adminService)
}

func parseAdminPagination(c *gin.Context) (int, int) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		offset = 0
	}
	return limit, offset
}

func parseAdminIDParam(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 ID 参数"})
		return 0, false
	}
	return id, true
}

func parseOptionalBoolQuery(c *gin.Context, key string) *bool {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil
	}
	switch strings.ToLower(raw) {
	case "1", "true", "yes":
		return new(true)
	case "0", "false", "no":
		return new(false)
	default:
		return nil
	}
}

func parseOptionalIntQuery(c *gin.Context, key string) *int {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return nil
	}
	return &v
}

func parseOptionalInt64Query(c *gin.Context, key string) *int64 {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

func extractSkipNormalize(fields map[string]any) bool {
	if fields == nil {
		return false
	}
	val, ok := fields["skip_normalize"].(bool)
	delete(fields, "skip_normalize")
	return ok && val
}

func respondAdminList(c *gin.Context, items any, total int64, limit, offset int) {
	c.JSON(http.StatusOK, gin.H{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

func invalidateRedisCachePatterns(ctx context.Context, patterns ...string) {
	client := coreredis.GetRedisClient()
	if client == nil || len(patterns) == 0 {
		return
	}
	telemetry.GoSafeDetached(ctx, "api.admin.invalidate_redis_cache", func(goCtx context.Context) {
		for _, pattern := range patterns {
			var cursor uint64
			for {
				keys, next, err := client.Scan(goCtx, cursor, pattern, 100).Result()
				if err != nil {
					log.Warn(goCtx, "管理后台扫描待失效缓存键失败", zap.String("pattern", pattern), zap.Error(err))
					break
				}
				if len(keys) > 0 {
					if delErr := client.Del(goCtx, keys...).Err(); delErr != nil {
						log.Warn(goCtx, "管理后台失效缓存键失败", zap.String("pattern", pattern), zap.Error(delErr))
					}
				}
				cursor = next
				if cursor == 0 {
					break
				}
			}
		}
	})
}
