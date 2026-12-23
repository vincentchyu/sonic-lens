package scrobbleprovider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/core/lastfm"
	"github.com/vincentchyu/sonic-lens/core/listenbrainz"
)

func TestParseProviderNameAndFallbackAlbumArtist(t *testing.T) {
	require.Equal(t, ProviderLastFM, ParseProviderName(" Last.FM "))
	require.Equal(t, ProviderLastFM, ParseProviderName("lastfm"))
	require.Equal(t, ProviderListenBrainz, ParseProviderName("ListenBrainz"))
	require.Equal(t, ProviderListenBrainz, ParseProviderName("listen_brainz"))
	require.Equal(t, ProviderListenBrainz, ParseProviderName("lbz"))
	require.Equal(t, ProviderName(""), ParseProviderName("unknown"))

	require.Equal(t, "Pink Floyd", TrackPayload{Artist: "Pink Floyd", AlbumArtist: " "}.FallbackAlbumArtist())
	require.Equal(t, "Various Artists", TrackPayload{Artist: "Roger Waters", AlbumArtist: " Various Artists "}.FallbackAlbumArtist())
}

func TestLastfmAdapterFullLifecycle(t *testing.T) {
	origNowPlaying := lastfmUpdateNowPlaying
	origScrobble := lastfmPushScrobble
	origBatch := lastfmPushScrobbles
	origIsFav := lastfmIsFavorite
	origSetFav := lastfmSetFavorite
	origAvail := lastfmExtendedAvail
	t.Cleanup(func() {
		lastfmUpdateNowPlaying = origNowPlaying
		lastfmPushScrobble = origScrobble
		lastfmPushScrobbles = origBatch
		lastfmIsFavorite = origIsFav
		lastfmSetFavorite = origSetFav
		lastfmExtendedAvail = origAvail
	})

	adapter := NewLastfmAdapter()
	require.Equal(t, ProviderLastFM, adapter.Name())
	caps := adapter.Capabilities()
	require.True(t, caps.NowPlaying && caps.Scrobble && caps.BatchImport && caps.FavoriteRead && caps.FavoriteWrite)
	require.False(t, caps.RequiresMBIDForFavorite)

	lastfmExtendedAvail = func() bool { return true }
	require.True(t, adapter.IsFavoriteAvailable())

	playedAt := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	payload := TrackPayload{
		Artist:        "Roger Waters",
		Track:         "Smell the Roses",
		Album:         "Is This The Life We Really Want?",
		TrackNumber:   6,
		DurationSec:   315,
		PlayedAt:      playedAt,
		RecordingMBID: "rec-1",
	}

	var gotNowPlaying *lastfm.TrackUpdateNowPlayingReq
	lastfmUpdateNowPlaying = func(ctx context.Context, req *lastfm.TrackUpdateNowPlayingReq) error {
		gotNowPlaying = req
		return nil
	}
	require.NoError(t, adapter.UpdateNowPlaying(t.Context(), payload))
	require.NotNil(t, gotNowPlaying)
	require.Equal(t, "Roger Waters", gotNowPlaying.AlbumArtist)
	require.Equal(t, "rec-1", gotNowPlaying.MusicBrainzTrackID)

	var gotScrobble *lastfm.PushTrackScrobbleReq
	lastfmPushScrobble = func(ctx context.Context, req *lastfm.PushTrackScrobbleReq) (string, error) {
		gotScrobble = req
		return "ok", nil
	}
	require.NoError(t, adapter.Scrobble(t.Context(), payload))
	require.Equal(t, playedAt.Unix(), gotScrobble.Timestamp)

	batchCalls := 0
	lastfmPushScrobbles = func(ctx context.Context, reqs []*lastfm.PushTrackScrobbleReq) (*lastfm.TrackScrobbleResult, error) {
		batchCalls++
		require.Len(t, reqs, 2)
		return &lastfm.TrackScrobbleResult{}, nil
	}
	require.NoError(t, adapter.ScrobbleBatch(t.Context(), nil))
	require.Equal(t, 0, batchCalls)
	require.NoError(t, adapter.ScrobbleBatch(t.Context(), []TrackPayload{payload, payload}))
	require.Equal(t, 1, batchCalls)

	// 正常收藏读写
	lastfmIsFavorite = func(ctx context.Context, artist, track string) (bool, error) { return true, nil }
	fav, err := adapter.IsFavorite(t.Context(), payload)
	require.NoError(t, err)
	require.True(t, fav)

	lastfmSetFavorite = func(ctx context.Context, artist, track string, favorited bool) error {
		require.True(t, favorited)
		return nil
	}
	require.NoError(t, adapter.SetFavorite(t.Context(), payload, true))

	// Pro 受限错误必须包装 ErrFavoriteUnsupported
	proErr := &lastfm.APIError{Code: lastfm.ErrCodeProRequired, Message: "Last.fm Pro required"}
	lastfmIsFavorite = func(ctx context.Context, artist, track string) (bool, error) { return false, proErr }
	_, err = adapter.IsFavorite(t.Context(), payload)
	require.ErrorIs(t, err, ErrFavoriteUnsupported)

	lastfmSetFavorite = func(ctx context.Context, artist, track string, favorited bool) error { return proErr }
	err = adapter.SetFavorite(t.Context(), payload, true)
	require.ErrorIs(t, err, ErrFavoriteUnsupported)

	// 普通错误原样透传
	networkErr := errors.New("dial timeout")
	lastfmIsFavorite = func(ctx context.Context, artist, track string) (bool, error) { return false, networkErr }
	_, err = adapter.IsFavorite(t.Context(), payload)
	require.ErrorIs(t, err, networkErr)
	require.NotErrorIs(t, err, ErrFavoriteUnsupported)
}

func TestListenBrainzAdapterNilClientGuards(t *testing.T) {
	adapter := NewListenBrainzAdapter(nil)
	require.Equal(t, ProviderListenBrainz, adapter.Name())
	require.True(t, adapter.Capabilities().RequiresMBIDForFavorite)
	require.False(t, adapter.IsFavoriteAvailable())

	req := TrackPayload{Artist: "A", Track: "T"}
	require.ErrorIs(t, adapter.UpdateNowPlaying(t.Context(), req), ErrProviderNotConfigured)
	require.ErrorIs(t, adapter.Scrobble(t.Context(), req), ErrProviderNotConfigured)
	require.ErrorIs(t, adapter.ScrobbleBatch(t.Context(), []TrackPayload{req}), ErrProviderNotConfigured)
	_, err := adapter.IsFavorite(t.Context(), req)
	require.ErrorIs(t, err, ErrProviderNotConfigured)
	require.ErrorIs(t, adapter.SetFavorite(t.Context(), req, true), ErrProviderNotConfigured)
}

func TestListenBrainzAdapterOperationsWithStubServer(t *testing.T) {
	var (
		submitListensTypes []string
		feedbackScore      int
		lookupHits         int
		feedbackQueries    int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/1/submit-listens":
			var body struct {
				ListenType string `json:"listen_type"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			submitListensTypes = append(submitListensTypes, body.ListenType)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/1/metadata/lookup/":
			lookupHits++
			_, _ = w.Write([]byte(`{"recording_mbid":"lookup-rec-1","release_mbid":"lookup-rel-1","artist_mbids":["artist-1"]}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/get-feedback-for-recordings"):
			feedbackQueries++
			_, _ = w.Write([]byte(`{"feedback":[{"recording_mbid":"rec-loved","score":1}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/1/feedback/recording-feedback":
			var body struct {
				Score int `json:"score"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			feedbackScore = body.Score
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	client := listenbrainz.NewClient(server.URL, "test-token", "vincent", 5*time.Second)
	adapter := &ListenBrainzAdapter{client: client}
	require.True(t, adapter.IsFavoriteAvailable())

	baseReq := TrackPayload{
		Artist:      "Roger Waters",
		Album:       "Is This The Life We Really Want?",
		Track:       "Deja Vu",
		DurationSec: 267,
		PlayedAt:    time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC),
	}

	require.NoError(t, adapter.UpdateNowPlaying(t.Context(), baseReq))
	// Scrobble 缺失 MBID 时自动触发 metadata/lookup 兜底
	require.NoError(t, adapter.Scrobble(t.Context(), baseReq))
	require.Equal(t, 1, lookupHits)
	// 空批量应直接返回 nil 不发 HTTP
	require.NoError(t, adapter.ScrobbleBatch(t.Context(), nil))
	require.NoError(t, adapter.ScrobbleBatch(t.Context(), []TrackPayload{baseReq, baseReq}))
	require.Equal(t, []string{"playing_now", "single", "import"}, submitListensTypes)

	// IsFavorite 缺 MBID 返回 ErrMissingRecordingMBID
	_, err := adapter.IsFavorite(t.Context(), baseReq)
	require.ErrorIs(t, err, ErrMissingRecordingMBID)

	lovedReq := baseReq
	lovedReq.RecordingMBID = "rec-loved"
	fav, err := adapter.IsFavorite(t.Context(), lovedReq)
	require.NoError(t, err)
	require.True(t, fav)
	require.Equal(t, 1, feedbackQueries)

	// SetFavorite 缺失 MBID 同样会走 lookup 兜底并提交 score=1
	require.NoError(t, adapter.SetFavorite(t.Context(), baseReq, true))
	require.Equal(t, 2, lookupHits)
	require.Equal(t, 1, feedbackScore)
}

func TestDispatcherUpdateNowPlayingAndScrobbleBatch(t *testing.T) {
	stub := &fakeProvider{name: ProviderListenBrainz}
	dispatcher := NewDispatcher(
		map[ProviderName]Provider{ProviderListenBrainz: stub},
		DispatcherConfig{
			NowPlayingTargets: []ProviderName{ProviderListenBrainz},
			ScrobbleTargets:   []ProviderName{ProviderListenBrainz},
			FavoriteTargets:   []ProviderName{ProviderListenBrainz},
		},
	)

	require.Equal(t, []ProviderName{ProviderListenBrainz}, dispatcher.FavoriteTargets())
	require.True(t, dispatcher.HasFavoriteTarget(ProviderListenBrainz))
	require.False(t, dispatcher.HasFavoriteTarget(ProviderLastFM))
	require.Equal(t, []ProviderName{ProviderListenBrainz}, dispatcher.ScrobbleTargets())

	req := TrackPayload{Artist: "Pink Floyd", Track: "Time", PlayedAt: time.Now()}
	require.NoError(t, dispatcher.UpdateNowPlaying(t.Context(), req))
	require.NoError(t, dispatcher.ScrobbleBatch(t.Context(), []TrackPayload{req}))
	require.Equal(t, 1, stub.nowPlayingCalls)
	require.Equal(t, 1, stub.scrobbleCalls)

	// 未配置的目标端调用 ScrobbleBatchToProvider 应返回 ErrProviderNotConfigured
	require.ErrorIs(t, dispatcher.ScrobbleBatchToProvider(t.Context(), ProviderLastFM, []TrackPayload{req}), ErrProviderNotConfigured)
}
