package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/websocket"
	"github.com/vincentchyu/sonic-lens/internal/scrobbler"
)

func TestPlayerControlRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("成功执行控制返回200与目标状态", func(t *testing.T) {
		router := gin.New()
		var gotReq scrobbler.PlaybackControlRequest
		registerPlayerControlRoutes(router, func(ctx context.Context, req scrobbler.PlaybackControlRequest) (scrobbler.PlaybackControlResult, error) {
			gotReq = req
			return scrobbler.PlaybackControlResult{
				Controlled: true,
				Source:     common.PlayerAppleMusic,
				Action:     common.PlaybackControlActionPause,
				State:      common.PlayerStatePaused,
				Message:    "已暂停 Apple Music",
			}, nil
		})

		req := httptest.NewRequest(http.MethodPost, "/api/player/control", strings.NewReader(`{"action":"toggle_play_pause","source":"Apple Music"}`))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, common.PlaybackControlActionTogglePlayPause, gotReq.Action)
		assert.Equal(t, common.PlayerAppleMusic, gotReq.Source)

		var resp scrobbler.PlaybackControlResult
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &resp))
		assert.True(t, resp.Controlled)
		assert.Equal(t, common.PlayerState(common.PlayerStatePaused), resp.State)
		assert.Equal(t, "已暂停 Apple Music", resp.Message)
	})

	t.Run("空请求体默认映射为toggle_play_pause", func(t *testing.T) {
		router := gin.New()
		var gotReq scrobbler.PlaybackControlRequest
		registerPlayerControlRoutes(router, func(ctx context.Context, req scrobbler.PlaybackControlRequest) (scrobbler.PlaybackControlResult, error) {
			gotReq = req
			return scrobbler.PlaybackControlResult{Controlled: true, Source: common.PlayerAudirvana, Action: common.PlaybackControlActionPlay, State: common.PlayerStatePlaying}, nil
		})

		req := httptest.NewRequest(http.MethodPost, "/api/player/control", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, common.PlaybackControlActionTogglePlayPause, gotReq.Action)
	})

	t.Run("非法动作返回400", func(t *testing.T) {
		router := gin.New()
		registerPlayerControlRoutes(router, func(ctx context.Context, req scrobbler.PlaybackControlRequest) (scrobbler.PlaybackControlResult, error) {
			t.Fatal("should not reach controller on invalid action")
			return scrobbler.PlaybackControlResult{}, nil
		})

		req := httptest.NewRequest(http.MethodPost, "/api/player/control", strings.NewReader(`{"action":"fast_forward"}`))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusBadRequest, recorder.Code)
	})

	t.Run("焦点冲突返回409并携带active_bundle_id", func(t *testing.T) {
		router := gin.New()
		registerPlayerControlRoutes(router, func(ctx context.Context, req scrobbler.PlaybackControlRequest) (scrobbler.PlaybackControlResult, error) {
			return scrobbler.PlaybackControlResult{}, &common.PlaybackControlError{
				Reason:         common.PlaybackControlFailureFocusMismatch,
				Source:         common.PlayerRoon,
				ActiveBundleID: "com.google.Chrome",
				Message:        "当前系统媒体焦点已切换，无法远程控制 Roon",
			}
		})

		req := httptest.NewRequest(http.MethodPost, "/api/player/control", strings.NewReader(`{"action":"play"}`))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusConflict, recorder.Code)
		var resp map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &resp))
		assert.Equal(t, false, resp["controlled"])
		assert.Equal(t, "focus_mismatch", resp["reason"])
		assert.Equal(t, "com.google.Chrome", resp["active_bundle_id"])
		assert.Equal(t, "当前系统媒体焦点已切换，无法远程控制 Roon", resp["error"])
	})

	t.Run("未知执行错误返回500", func(t *testing.T) {
		router := gin.New()
		registerPlayerControlRoutes(router, func(ctx context.Context, req scrobbler.PlaybackControlRequest) (scrobbler.PlaybackControlResult, error) {
			return scrobbler.PlaybackControlResult{}, errors.New("osascript crashed")
		})

		req := httptest.NewRequest(http.MethodPost, "/api/player/control", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		require.Equal(t, http.StatusInternalServerError, recorder.Code)
	})
}

func TestResolveInitialWebSocketPlaybackSnapshot(t *testing.T) {
	t.Run("存在活跃或暂停快照时原样返回", func(t *testing.T) {
		input := &websocket.WsInfo{
			Type:   "paused",
			Source: string(common.PlayerAppleMusic),
			Data: websocket.WsTrackData{
				Title:  "影子的最後變化",
				Artist: "如夢",
			},
		}

		got := resolveInitialWebSocketPlaybackSnapshot(input)
		require.Same(t, input, got)
		assert.Equal(t, "paused", got.Type)
		assert.Equal(t, string(common.PlayerAppleMusic), got.Source)
	})

	t.Run("服务端空闲时返回stop首帧用于重连对账", func(t *testing.T) {
		got := resolveInitialWebSocketPlaybackSnapshot(nil)
		require.NotNil(t, got)
		assert.Equal(t, "stop", got.Type)

		payload, err := json.Marshal(got)
		require.NoError(t, err)
		assert.Contains(t, string(payload), `"type":"stop"`)
	})
}
