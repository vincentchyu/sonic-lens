package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/scrobbler"
)

func registerPlayerControlRoutes(
	r *gin.Engine,
	controlFn func(context.Context, scrobbler.PlaybackControlRequest) (scrobbler.PlaybackControlResult, error),
) {
	r.POST("/api/player/control", func(c *gin.Context) {
		ctx := c.Request.Context()

		var rawReq struct {
			Action string `json:"action"`
			Source string `json:"source"`
		}
		if c.Request.ContentLength != 0 {
			if err := c.ShouldBindJSON(&rawReq); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式非法"})
				return
			}
		}

		action, valid := common.ParsePlaybackControlAction(rawReq.Action)
		if !valid {
			c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的播放控制动作"})
			return
		}

		req := scrobbler.PlaybackControlRequest{
			Action: action,
			Source: common.PlayerType(rawReq.Source),
		}

		result, err := controlFn(ctx, req)
		if err != nil {
			if controlErr, ok := errors.AsType[*common.PlaybackControlError](err); ok && controlErr != nil {
				c.JSON(http.StatusConflict, gin.H{
					"controlled":       false,
					"source":           controlErr.Source,
					"reason":           controlErr.Reason,
					"active_bundle_id": controlErr.ActiveBundleID,
					"error":            controlErr.Error(),
				})
				return
			}
			log.Error(ctx, "执行播放器控制失败", zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{
				"controlled": false,
				"error":      err.Error(),
			})
			return
		}

		c.JSON(http.StatusOK, result)
	})
}
