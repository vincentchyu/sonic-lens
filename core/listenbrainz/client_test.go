package listenbrainz

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClientSubmitNowPlayingAndSingle(t *testing.T) {
	var capturedAuth, capturedUA string
	var capturedBodies []map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/1/submit-listens", r.URL.Path)
		capturedAuth = r.Header.Get("Authorization")
		capturedUA = r.Header.Get("User-Agent")

		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		capturedBodies = append(capturedBodies, body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-token", "vincentch1n", 3*time.Second)
	meta := TrackMetadata{
		ArtistName:  "Boards of Canada",
		TrackName:   "Roygbiv",
		ReleaseName: "Music Has the Right to Children",
		AdditionalInfo: &AdditionalInfo{
			RecordingMBID: "rec-mbid-1",
			ReleaseMBID:   "rel-mbid-1",
			TrackNumber:   4,
			DiscNumber:    1,
			DurationMs:    151000,
			MediaPlayer:   "Audirvana",
		},
	}

	require.NoError(t, client.SubmitNowPlaying(t.Context(), meta))
	require.NoError(t, client.SubmitSingle(t.Context(), 1750000000, meta))

	require.Equal(t, "Token test-token", capturedAuth)
	require.Equal(t, DefaultUserAgent, capturedUA)
	require.Len(t, capturedBodies, 2)

	nowPlayingPayload := capturedBodies[0]["payload"].([]any)[0].(map[string]any)
	require.Equal(t, ListenTypePlayingNow, capturedBodies[0]["listen_type"])
	_, hasListenedAt := nowPlayingPayload["listened_at"]
	require.False(t, hasListenedAt, "playing_now 严禁携带 listened_at")

	singlePayload := capturedBodies[1]["payload"].([]any)[0].(map[string]any)
	require.Equal(t, ListenTypeSingle, capturedBodies[1]["listen_type"])
	require.Equal(t, float64(1750000000), singlePayload["listened_at"])
	additional := singlePayload["track_metadata"].(map[string]any)["additional_info"].(map[string]any)
	require.Equal(t, "rec-mbid-1", additional["recording_mbid"])
	require.Equal(t, "rel-mbid-1", additional["release_mbid"])
	require.Equal(t, float64(151000), additional["duration_ms"])
}

func TestClientRateLimitRetryAndUnauthorizedError(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/1/validate-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":401,"error":"Invalid token"}`))
			return
		}
		if attempts.Add(1) == 1 {
			w.Header().Set("X-RateLimit-Reset-In", "0.05")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"code":429,"error":"Too many requests"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok", "vincentch1n", 3*time.Second)
	require.NoError(t, client.SubmitRecordingFeedback(t.Context(), "rec-mbid-1", FeedbackScoreLove))
	require.Equal(t, int32(2), attempts.Load())

	_, err := client.ValidateToken(t.Context())
	require.Error(t, err)
	apiErr, ok := errors.AsType[*APIError](err)
	require.True(t, ok)
	require.Equal(t, http.StatusUnauthorized, apiErr.HTTPStatus)
	require.Equal(t, 401, apiErr.Code)
}

func TestClientGetUserFeedbackForRecordings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/1/feedback/user/vincentch1n/get-feedback-for-recordings", r.URL.Path)
		require.Equal(t, "rec-1,rec-2", r.URL.Query().Get("recordings"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"feedback":[{"recording_mbid":"rec-1","score":1},{"recording_mbid":"rec-2","score":0}],"count":2,"total_count":2,"offset":0}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok", "vincentch1n", 3*time.Second)
	scores, err := client.GetUserFeedbackForRecordings(t.Context(), "", []string{"rec-1", "rec-2"})
	require.NoError(t, err)
	require.Equal(t, map[string]int{"rec-1": 1, "rec-2": 0}, scores)
}

func TestClientLookupMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/1/metadata/lookup/", r.URL.Path)
		require.Equal(t, "Jeff Buckley", r.URL.Query().Get("artist_name"))
		require.Equal(t, "Grace", r.URL.Query().Get("recording_name"))
		require.Equal(t, "Grace", r.URL.Query().Get("release_name"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"recording_mbid":"rec-grace","release_mbid":"rel-grace","artist_mbids":["art-jb"],"artist_credit_name":"Jeff Buckley","recording_name":"Grace","release_name":"Grace"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok", "vincentch1n", 3*time.Second)
	resp, err := client.LookupMetadata(t.Context(), "Jeff Buckley", "Grace", "Grace")
	require.NoError(t, err)
	require.Equal(t, "rec-grace", resp.RecordingMBID)
	require.Equal(t, "rel-grace", resp.ReleaseMBID)
	require.Equal(t, []string{"art-jb"}, resp.ArtistMBIDs)
}

func TestClientNowPlayingFailFastNoRetry(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":500,"error":"boom"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok", "vincentch1n", 3*time.Second)
	err := client.SubmitNowPlaying(t.Context(), TrackMetadata{ArtistName: "A", TrackName: "T"})
	require.Error(t, err)
	require.Equal(t, int32(1), attempts.Load(), "playing_now 瞬时态失败不应重试")
}

func TestClientSubmitImportChunksAndValidation(t *testing.T) {
	var batchSizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body SubmitListensRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, ListenTypeImport, body.ListenType)
		batchSizes = append(batchSizes, len(body.Payload))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "tok", "vincentch1n", 3*time.Second)

	// 空列表应直接早退不发请求。
	require.NoError(t, client.SubmitImport(t.Context(), nil))
	require.Empty(t, batchSizes)

	// 超过 100 条应自动分片（105 -> 100 + 5）。
	listens := make([]ListenPayload, 105)
	for i := range listens {
		listens[i] = ListenPayload{
			ListenedAt:    int64(1750000000 + i),
			TrackMetadata: TrackMetadata{ArtistName: "A", TrackName: "T"},
		}
	}
	require.NoError(t, client.SubmitImport(t.Context(), listens))
	require.Equal(t, []int{100, 5}, batchSizes)

	// LookupMetadata 参数校验。
	_, err := client.LookupMetadata(t.Context(), "", "Grace", "Grace")
	require.Error(t, err)

	// SubmitRecordingFeedback 空 MBID 校验。
	require.Error(t, client.SubmitRecordingFeedback(t.Context(), "   ", FeedbackScoreLove))
}

func TestClientSubmitRejectsNonOKOrHTMLResponse(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "html_200", body: "<html>502 Bad Gateway</html>"},
		{name: "status_error", body: `{"status":"error"}`},
		{name: "empty_body", body: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := NewClient(srv.URL, "tok", "vincentch1n", 3*time.Second)
			meta := TrackMetadata{ArtistName: "朴树", TrackName: "NEW BOY", ReleaseName: "我去2000年"}

			require.Error(t, client.SubmitNowPlaying(t.Context(), meta))
			require.Error(t, client.SubmitSingle(t.Context(), 1798096424, meta))
			require.Error(t, client.SubmitImport(t.Context(), []ListenPayload{{ListenedAt: 1798096424, TrackMetadata: meta}}))
			require.Error(t, client.SubmitRecordingFeedback(t.Context(), "rec-1", FeedbackScoreLove))
		})
	}
}
