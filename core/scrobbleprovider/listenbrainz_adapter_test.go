package scrobbleprovider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/core/listenbrainz"
)

func TestListenBrainzAdapterLookupFallbackAndFavoriteGuards(t *testing.T) {
	var lookupCalls atomic.Int32
	var feedbackScore int
	var lastScrobbleBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/1/metadata/lookup/":
			lookupCalls.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"recording_mbid":"rec-lookup-1","release_mbid":"rel-lookup-1","artist_mbids":["art-1"]}`))
		case "/1/submit-listens":
			require.NoError(t, json.NewDecoder(r.Body).Decode(&lastScrobbleBody))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/1/feedback/recording-feedback":
			var body listenbrainz.RecordingFeedbackRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Equal(t, "rec-lookup-1", body.RecordingMBID)
			feedbackScore = body.Score
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := listenbrainz.NewClient(srv.URL, "tok", "vincentch1n", 3*time.Second)
	adapter := &ListenBrainzAdapter{client: client}

	// IsFavorite 缺失 recording_mbid 时必须直接返回 ErrMissingRecordingMBID，严禁触发 lookup。
	_, err := adapter.IsFavorite(t.Context(), TrackPayload{Artist: "Jeff Buckley", Album: "Grace", Track: "Grace"})
	require.ErrorIs(t, err, ErrMissingRecordingMBID)
	require.Equal(t, int32(0), lookupCalls.Load())

	// Scrobble 缺失 MBID 时按需通过 lookup 补齐，并正确转换 duration_ms。
	err = adapter.Scrobble(t.Context(), TrackPayload{
		Artist:      "Jeff Buckley",
		Album:       "Grace",
		Track:       "Grace",
		TrackNumber: 2,
		DiscNumber:  1,
		DurationSec: 322,
		PlayedAt:    time.Unix(1750000000, 0),
		MediaPlayer: "Apple Music",
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), lookupCalls.Load())
	payload := lastScrobbleBody["payload"].([]any)[0].(map[string]any)
	additional := payload["track_metadata"].(map[string]any)["additional_info"].(map[string]any)
	require.Equal(t, "rec-lookup-1", additional["recording_mbid"])
	require.Equal(t, "rel-lookup-1", additional["release_mbid"])
	require.Equal(t, float64(322000), additional["duration_ms"])

	// SetFavorite 缺失 MBID 时同样通过 lookup 补齐并提交 score=1。
	require.NoError(t, adapter.SetFavorite(t.Context(), TrackPayload{
		Artist: "Jeff Buckley", Album: "Grace", Track: "Grace",
	}, true))
	require.Equal(t, listenbrainz.FeedbackScoreLove, feedbackScore)

	// UpdateNowPlaying 与 ScrobbleBatch 基本链路验证。
	require.NoError(t, adapter.UpdateNowPlaying(t.Context(), TrackPayload{Artist: "A", Track: "T"}))
	require.NoError(t, adapter.ScrobbleBatch(t.Context(), []TrackPayload{
		{Artist: "A", Track: "T", PlayedAt: time.Unix(1750000001, 0)},
	}))
}
