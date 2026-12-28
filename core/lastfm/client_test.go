package lastfm

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func computeExpectedSig(vals url.Values, secret string) string {
	keys := make([]string, 0, len(vals))
	for k := range vals {
		if k == "api_sig" || k == "format" || k == "callback" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(vals.Get(k))
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func setupMockLastfmServer(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	resetExtendedAPICooldown()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	client := newClient("test-api-key", "test-api-secret")
	client.baseURL = srv.URL

	prevAPI := lastfmApi
	prevRedis := _redisClient
	_redisClient = nil
	lastfmApi = &Api{client: client}
	t.Cleanup(func() {
		lastfmApi = prevAPI
		_redisClient = prevRedis
		resetExtendedAPICooldown()
	})
	return client, srv
}

func TestClientSignatureAndAuthFlows(t *testing.T) {
	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			q := r.URL.Query()
			require.Equal(t, "auth.getToken", q.Get("method"))
			require.Equal(t, "test-api-key", q.Get("api_key"))
			require.Equal(t, computeExpectedSig(q, "test-api-secret"), q.Get("api_sig"))
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="ok"><token>tok-123</token></lfm>`))
		case http.MethodPost:
			require.NoError(t, r.ParseForm())
			require.Equal(t, computeExpectedSig(r.PostForm, "test-api-secret"), r.PostForm.Get("api_sig"))
			switch r.PostForm.Get("method") {
			case "auth.getMobileSession":
				require.Equal(t, "alice", r.PostForm.Get("username"))
				require.Equal(t, "secret-pw", r.PostForm.Get("password"))
				_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="ok"><session><name>alice</name><key>sk-mobile-1</key><subscriber>0</subscriber></session></lfm>`))
			case "auth.getSession":
				require.Equal(t, "tok-123", r.PostForm.Get("token"))
				_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="ok"><session><name>alice</name><key>sk-token-2</key><subscriber>1</subscriber></session></lfm>`))
			default:
				t.Fatalf("unexpected method: %s", r.PostForm.Get("method"))
			}
		}
	})

	require.NoError(t, client.Login(t.Context(), "alice", "secret-pw"))
	require.Equal(t, "sk-mobile-1", client.SessionKey())

	token, err := client.GetToken(t.Context())
	require.NoError(t, err)
	require.Equal(t, "tok-123", token)
	require.Contains(t, client.GetAuthTokenURL(token), "token=tok-123")

	require.NoError(t, client.LoginWithToken(t.Context(), token))
	require.Equal(t, "sk-token-2", client.SessionKey())
}

func TestClientTrackScrobbleFiltersZeroValuesAndBatching(t *testing.T) {
	var capturedForm url.Values
	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, r.ParseForm())
		capturedForm = r.PostForm
		require.Equal(t, "track.scrobble", r.PostForm.Get("method"))
		require.Equal(t, "sk-live", r.PostForm.Get("sk"))
		require.Equal(t, computeExpectedSig(r.PostForm, "test-api-secret"), r.PostForm.Get("api_sig"))
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<lfm status="ok">
  <scrobbles accepted="1" ignored="1">
    <scrobble>
      <track corrected="0">Track One</track>
      <artist corrected="0">Artist One</artist>
      <album corrected="0">Album One</album>
      <albumArtist corrected="0">Artist One</albumArtist>
      <timestamp>1700000000</timestamp>
      <ignoredMessage code="0"></ignoredMessage>
    </scrobble>
    <scrobble>
      <track corrected="0">Track Two</track>
      <artist corrected="0">Artist Two</artist>
      <album corrected="0"></album>
      <albumArtist corrected="0"></albumArtist>
      <timestamp>1700000300</timestamp>
      <ignoredMessage code="1">Too old</ignoredMessage>
    </scrobble>
  </scrobbles>
</lfm>`))
	})
	client.SetSessionKey("sk-live")

	// 单条请求验证零值字段不发送
	jsonResp, err := PushTrackScrobble(t.Context(), &PushTrackScrobbleReq{
		Artist:    "Artist One",
		Track:     "Track One",
		Album:     "Album One",
		Timestamp: 1700000000,
		Duration:  210,
	})
	require.NoError(t, err)
	require.Contains(t, jsonResp, "Track One")
	require.Equal(t, "Artist One", capturedForm.Get("artist[0]"))
	require.Equal(t, "210", capturedForm.Get("duration[0]"))
	require.False(t, capturedForm.Has("trackNumber[0]"))
	require.False(t, capturedForm.Has("streamId[0]"))
	require.False(t, capturedForm.Has("chosenByUser[0]"))
	require.False(t, capturedForm.Has("mbid[0]"))

	// 批量接口验证多条索引编码与 ignored 明细解析
	batchRes, err := PushTrackScrobbles(t.Context(), []*PushTrackScrobbleReq{
		{Artist: "Artist One", Track: "Track One", Album: "Album One", Timestamp: 1700000000},
		{Artist: "Artist Two", Track: "Track Two", Timestamp: 1700000300, TrackNumber: 4},
	})
	require.NoError(t, err)
	require.Equal(t, "1", batchRes.Accepted)
	require.Equal(t, "1", batchRes.Ignored)
	require.Len(t, batchRes.Scrobbles, 2)
	require.Equal(t, "Too old", batchRes.Scrobbles[1].IgnoredMessage.Body)
	require.Equal(t, "Track Two", capturedForm.Get("track[1]"))
	require.Equal(t, "4", capturedForm.Get("trackNumber[1]"))
}

func TestClientTrackUpdateNowPlaying(t *testing.T) {
	var capturedForm url.Values
	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, r.ParseForm())
		capturedForm = r.PostForm
		require.Equal(t, "track.updateNowPlaying", r.PostForm.Get("method"))
		require.Equal(t, computeExpectedSig(r.PostForm, "test-api-secret"), r.PostForm.Get("api_sig"))
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<lfm status="ok">
  <nowplaying>
    <track corrected="0">Hey You</track>
    <artist corrected="0">Pink Floyd</artist>
    <album corrected="0">The Wall</album>
    <albumArtist corrected="0">Pink Floyd</albumArtist>
    <ignoredMessage code="0"></ignoredMessage>
  </nowplaying>
</lfm>`))
	})
	client.SetSessionKey("sk-live")

	err := TrackUpdateNowPlaying(t.Context(), &TrackUpdateNowPlayingReq{
		Artist:   "Pink Floyd",
		Track:    "Hey You",
		Album:    "The Wall",
		Duration: 280,
	})
	require.NoError(t, err)
	require.Equal(t, "Pink Floyd", capturedForm.Get("artist"))
	require.Equal(t, "280", capturedForm.Get("duration"))
	require.False(t, capturedForm.Has("trackNumber"))
}

func TestClientTimeoutCancelsSlowServer(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	client.SetSessionKey("sk-live")

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := IsFavorite(ctx, "Pink Floyd", "Time")
	elapsed := time.Since(start)
	require.Error(t, err)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, elapsed, 400*time.Millisecond)
}

func TestClientTransientErrorRetriesOnce(t *testing.T) {
	origDelay := transientRetryDelay
	transientRetryDelay = time.Millisecond
	t.Cleanup(func() { transientRetryDelay = origDelay })

	var getInfoCalls atomic.Int32
	var nowPlayingCalls atomic.Int32

	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			call := getInfoCalls.Add(1)
			if call == 1 {
				_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="failed"><error code="16">There was a temporary error processing your request. Please try again</error></lfm>`))
				return
			}
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="ok"><track><name>Time</name><userloved>1</userloved></track></lfm>`))
			return
		}

		require.NoError(t, r.ParseForm())
		if r.PostForm.Get("method") == "track.updateNowPlaying" {
			nowPlayingCalls.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("service unavailable"))
		}
	})
	client.SetSessionKey("sk-live")

	loved, err := IsFavorite(t.Context(), "Pink Floyd", "Time")
	require.NoError(t, err)
	require.True(t, loved)
	require.Equal(t, int32(2), getInfoCalls.Load())

	// track.updateNowPlaying 属于瞬时状态上报，失败绝不重试
	err = TrackUpdateNowPlaying(t.Context(), &TrackUpdateNowPlayingReq{
		Artist: "Pink Floyd",
		Track:  "Time",
	})
	require.Error(t, err)
	apiErr, ok := err.(*APIError)
	require.True(t, ok)
	require.Equal(t, http.StatusServiceUnavailable, apiErr.HTTPStatus)
	require.Equal(t, int32(1), nowPlayingCalls.Load())
}

func TestIsFavoriteHandlesTrackNotFoundCode6(t *testing.T) {
	_, _ = setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="failed"><error code="6">Track not found</error></lfm>`))
	})

	loved, err := IsFavorite(t.Context(), "Unknown", "Missing Track")
	require.NoError(t, err)
	require.False(t, loved)
}

func TestSetFavoriteLoveAndUnlove(t *testing.T) {
	var methods []string
	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.NoError(t, r.ParseForm())
		require.Equal(t, "sk-live", r.PostForm.Get("sk"))
		require.Equal(t, computeExpectedSig(r.PostForm, "test-api-secret"), r.PostForm.Get("api_sig"))
		methods = append(methods, r.PostForm.Get("method"))
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="ok"></lfm>`))
	})
	client.SetSessionKey("sk-live")

	require.NoError(t, SetFavorite(t.Context(), "Pink Floyd", "Time", true))
	require.NoError(t, SetFavorite(t.Context(), "Pink Floyd", "Time", false))
	require.Equal(t, []string{"track.love", "track.unlove"}, methods)
}

func TestProRequiredCooldownShortCircuitsExtendedAPIs(t *testing.T) {
	var loveCalls atomic.Int32
	var getInfoCalls atomic.Int32
	var scrobbleCalls atomic.Int32

	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			q := r.URL.Query()
			if q.Get("method") == "track.getInfo" {
				getInfoCalls.Add(1)
			}
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="failed"><error code="33">Pro Required - The owner of this API key must have an active Pro subscription to call this method</error></lfm>`))
			return
		}

		require.NoError(t, r.ParseForm())
		switch r.PostForm.Get("method") {
		case "track.love":
			loveCalls.Add(1)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="failed"><error code="33">Pro Required - The owner of this API key must have an active Pro subscription to call this method</error></lfm>`))
		case "track.scrobble":
			scrobbleCalls.Add(1)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><lfm status="ok"><scrobbles accepted="1" ignored="0"></scrobbles></lfm>`))
		default:
			t.Fatalf("unexpected method: %s", r.PostForm.Get("method"))
		}
	})
	client.SetSessionKey("sk-live")

	require.True(t, IsExtendedAPIAvailable())

	// 首次调用 track.love 触发 Error 33，应立即进入冷却
	err := SetFavorite(t.Context(), "OneRepublic", "Counting Stars", true)
	require.Error(t, err)
	require.True(t, IsProRequiredError(err))
	require.False(t, IsExtendedAPIAvailable())
	require.Equal(t, int32(1), loveCalls.Load())

	// 冷却期内再次调用 SetFavorite 与 IsFavorite 应直接短路，不发 HTTP 请求
	err = SetFavorite(t.Context(), "OneRepublic", "Counting Stars", false)
	require.True(t, IsProRequiredError(err))
	require.Equal(t, int32(1), loveCalls.Load())

	loved, err := IsFavorite(t.Context(), "OneRepublic", "Counting Stars")
	require.False(t, loved)
	require.True(t, IsProRequiredError(err))
	require.Equal(t, int32(0), getInfoCalls.Load())

	// 核心 scrobble 不受扩展接口冷却影响，仍正常发送
	_, err = PushTrackScrobble(t.Context(), &PushTrackScrobbleReq{
		Artist:    "OneRepublic",
		Track:     "Counting Stars",
		Album:     "Native",
		Timestamp: 1700000000,
		Duration:  257,
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), scrobbleCalls.Load())
}

func TestClientArtistGetInfoParsesImages(t *testing.T) {
	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		require.Equal(t, "artist.getInfo", q.Get("method"))
		require.Equal(t, "mb-123", q.Get("mbid"))
		require.Empty(t, q.Get("artist"))
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<lfm status="ok">
  <artist>
    <name>Radiohead</name>
    <mbid>mb-123</mbid>
    <url>https://www.last.fm/music/Radiohead</url>
    <image size="small">https://lastfm.freetls.fastly.net/i/u/74x74/small.jpg</image>
    <image size="medium">https://lastfm.freetls.fastly.net/i/u/174x174/medium.jpg</image>
    <image size="large"></image>
    <image size="extralarge">https://lastfm.freetls.fastly.net/i/u/300x300/big.jpg</image>
  </artist>
</lfm>`))
	})

	res, err := client.ArtistGetInfo(t.Context(), "mb-123", "")
	require.NoError(t, err)
	require.Equal(t, "Radiohead", res.Name)
	require.Len(t, res.Images, 4)
	require.Equal(t, "small", res.Images[0].Size)
	require.Equal(t, "extralarge", res.Images[3].Size)
}

func TestClientArtistGetInfoRequiresParam(t *testing.T) {
	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("不应发出 HTTP 请求")
	})
	_, err := client.ArtistGetInfo(t.Context(), "", "  ")
	require.Error(t, err)
}

func TestClientArtistSearchParsesCandidates(t *testing.T) {
	client, _ := setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		require.Equal(t, "artist.search", q.Get("method"))
		require.Equal(t, "Radiohead", q.Get("artist"))
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<lfm status="ok">
  <results for="Radiohead" xmlns:opensearch="http://a9.com/-/spec/opensearch/1.1/">
    <opensearch:totalResults>2</opensearch:totalResults>
    <artistmatches>
      <artist>
        <name>Radiohead</name>
        <mbid>mb-123</mbid>
        <url>https://www.last.fm/music/Radiohead</url>
        <match>0.95</match>
      </artist>
      <artist>
        <name>Radiohead Tribute</name>
        <mbid></mbid>
        <url>https://www.last.fm/music/Radiohead+Tribute</url>
        <match>0.40</match>
      </artist>
    </artistmatches>
  </results>
</lfm>`))
	})

	res, err := client.ArtistSearch(t.Context(), "Radiohead")
	require.NoError(t, err)
	require.Equal(t, 2, res.TotalResults)
	require.Len(t, res.Artists, 2)
	require.Equal(t, "mb-123", res.Artists[0].Mbid)
}

func TestFetchArtistImagesSkipsEmptyURLs(t *testing.T) {
	_, _ = setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<lfm status="ok">
  <artist>
    <name>Test Artist</name>
    <mbid>mb-1</mbid>
    <image size="large"></image>
    <image size="medium">https://example.com/m.jpg</image>
  </artist>
</lfm>`))
	})

	images, raw, err := FetchArtistImages(t.Context(), "mb-1", "")
	require.NoError(t, err)
	require.Len(t, images, 1)
	require.Equal(t, "medium", images[0].Size)
	require.NotNil(t, raw)
	require.Equal(t, "Test Artist", raw.Name)
}

func TestSearchArtistMBIDSkipsEmptyCandidates(t *testing.T) {
	_, _ = setupMockLastfmServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<lfm status="ok">
  <results for="Unknown Band" xmlns:opensearch="http://a9.com/-/spec/opensearch/1.1/">
    <opensearch:totalResults>1</opensearch:totalResults>
    <artistmatches>
      <artist>
        <name>Unknown Band</name>
        <mbid></mbid>
        <url>https://www.last.fm/music/Unknown+Band</url>
        <match>0.9</match>
      </artist>
    </artistmatches>
  </results>
</lfm>`))
	})

	mbid, _, err := SearchArtistMBID(t.Context(), "Unknown Band")
	require.Error(t, err)
	require.Empty(t, mbid)
}
