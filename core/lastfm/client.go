package lastfm

import (
	"cmp"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	defaultBaseURL   = "https://ws.audioscrobbler.com/2.0/"
	defaultAuthURL   = "https://www.last.fm/api/auth/"
	defaultUserAgent = "SonicLens/2.0"

	// ErrCodeProRequired 表示 Last.fm 扩展接口要求 API Key 所属账号具备 Pro 订阅。
	ErrCodeProRequired = 33

	lastfmDialTimeout           = 3 * time.Second
	lastfmTLSHandshakeTimeout   = 3 * time.Second
	lastfmResponseHeaderTimeout = 5 * time.Second
	lastfmHTTPClientTimeout     = 10 * time.Second

	lastfmReadTimeout  = 5 * time.Second
	lastfmWriteTimeout = 8 * time.Second

	maxScrobbleBatchSize = 50
)

var (
	transientRetryDelay = 300 * time.Millisecond

	// ErrProRequired 表示 Last.fm 扩展接口受 Pro 订阅限制而无法调用的固定错误。
	ErrProRequired = &APIError{
		Code:    ErrCodeProRequired,
		Message: "Pro Required - The owner of this API key must have an active Pro subscription to call this method",
	}
)

// APIError 表示 Last.fm 接口返回的结构化协议错误或 HTTP 异常状态。
type APIError struct {
	Code       int
	Message    string
	HTTPStatus int
}

// Error 返回兼容旧日志与负缓存判定的标准错误描述。
func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Code > 0 {
		return fmt.Sprintf("LastfmError[%d]: %s", e.Code, strings.TrimSpace(e.Message))
	}
	return fmt.Sprintf("LastfmHTTP[%d]: %s", e.HTTPStatus, strings.TrimSpace(e.Message))
}

// IsRetryable 判断该错误是否属于 Last.fm 瞬时可重试错误（8/11/16/29 或 HTTP 5xx）。
func (e *APIError) IsRetryable() bool {
	if e == nil {
		return false
	}
	switch e.Code {
	case 8, 11, 16, 29:
		return true
	}
	return e.HTTPStatus >= http.StatusInternalServerError
}

// IsProRequired 判断该错误是否为 Last.fm 扩展接口要求 Pro 订阅（错误码 33）。
func (e *APIError) IsProRequired() bool {
	return e != nil && e.Code == ErrCodeProRequired
}

// IsProRequiredError 判断错误链中是否包含 Last.fm Pro Required（错误码 33）错误。
func IsProRequiredError(err error) bool {
	if err == nil {
		return false
	}
	apiErr, ok := errors.AsType[*APIError](err)
	return ok && apiErr.IsProRequired()
}

func isRetryableError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if apiErr, ok := errors.AsType[*APIError](err); ok {
		return apiErr.IsRetryable()
	}
	if netErr, ok := errors.AsType[net.Error](err); ok {
		return netErr.Timeout()
	}
	return false
}

func isTrackNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr.Code == 6 {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "Track not found") || strings.Contains(msg, "LastfmError[6]")
}

type lfmEnvelope struct {
	XMLName xml.Name `xml:"lfm"`
	Status  string   `xml:"status,attr"`
	Inner   []byte   `xml:",innerxml"`
}

type xmlAPIError struct {
	Code    int    `xml:"code,attr"`
	Message string `xml:",chardata"`
}

type authSessionResult struct {
	Name       string `xml:"name"`
	Key        string `xml:"key"`
	Subscriber string `xml:"subscriber"`
}

type authTokenResult struct {
	Token string `xml:",chardata"`
}

// TrackGetInfoResult 表示 track.getInfo 接口的结构化 XML 解析结果。
type TrackGetInfoResult struct {
	XMLName       xml.Name `xml:"track"`
	ID            string   `xml:"id"`
	Name          string   `xml:"name"`
	Mbid          string   `xml:"mbid"`
	URL           string   `xml:"url"`
	Duration      string   `xml:"duration"`
	PlayCount     string   `xml:"playcount"`
	UserPlayCount string   `xml:"userplaycount"`
	UserLoved     string   `xml:"userloved"`
	Artist        struct {
		Name string `xml:"name"`
		Mbid string `xml:"mbid"`
		URL  string `xml:"url"`
	} `xml:"artist"`
}

// TrackScrobbleItem 表示 track.scrobble 响应中的单条结果明细。
type TrackScrobbleItem struct {
	Track struct {
		Corrected string `xml:"corrected,attr"`
		Name      string `xml:",chardata"`
	} `xml:"track"`
	Artist struct {
		Corrected string `xml:"corrected,attr"`
		Name      string `xml:",chardata"`
	} `xml:"artist"`
	Album struct {
		Corrected string `xml:"corrected,attr"`
		Name      string `xml:",chardata"`
	} `xml:"album"`
	AlbumArtist struct {
		Corrected string `xml:"corrected,attr"`
		Name      string `xml:",chardata"`
	} `xml:"albumArtist"`
	Timestamp      string `xml:"timestamp"`
	IgnoredMessage struct {
		Code      string `xml:"code,attr"`
		Corrected string `xml:"corrected,attr"`
		Body      string `xml:",chardata"`
	} `xml:"ignoredMessage"`
}

// TrackScrobbleResult 表示 track.scrobble 的单条或批量返回结果。
type TrackScrobbleResult struct {
	XMLName   xml.Name            `xml:"scrobbles"`
	Accepted  string              `xml:"accepted,attr"`
	Ignored   string              `xml:"ignored,attr"`
	Scrobbles []TrackScrobbleItem `xml:"scrobble"`
}

// TrackUpdateNowPlayingResult 表示 track.updateNowPlaying 的结构化响应。
type TrackUpdateNowPlayingResult struct {
	XMLName xml.Name `xml:"nowplaying"`
	Track   struct {
		Corrected string `xml:"corrected,attr"`
		Name      string `xml:",chardata"`
	} `xml:"track"`
	Artist struct {
		Corrected string `xml:"corrected,attr"`
		Name      string `xml:",chardata"`
	} `xml:"artist"`
	Album struct {
		Corrected string `xml:"corrected,attr"`
		Name      string `xml:",chardata"`
	} `xml:"album"`
	AlbumArtist struct {
		Corrected string `xml:"corrected,attr"`
		Name      string `xml:",chardata"`
	} `xml:"albumArtist"`
	IgnoredMessage struct {
		Code      string `xml:"code,attr"`
		Corrected string `xml:"corrected,attr"`
		Body      string `xml:",chardata"`
	} `xml:"ignoredMessage"`
}

type userLovedTracksXML struct {
	XMLName    xml.Name `xml:"lovedtracks"`
	User       string   `xml:"user,attr"`
	Total      int      `xml:"total,attr"`
	Page       int      `xml:"page,attr"`
	PerPage    int      `xml:"perPage,attr"`
	TotalPages int      `xml:"totalPages,attr"`
	Tracks     []struct {
		Name string `xml:"name"`
		Mbid string `xml:"mbid"`
		URL  string `xml:"url"`
		Date struct {
			Uts  string `xml:"uts,attr"`
			Date string `xml:",chardata"`
		} `xml:"date"`
		Artist struct {
			Name string `xml:"name"`
			Mbid string `xml:"mbid"`
			URL  string `xml:"url"`
		} `xml:"artist"`
		Images []struct {
			Size string `xml:"size,attr"`
			URL  string `xml:",chardata"`
		} `xml:"image"`
		Streamable struct {
			FullTrack  string `xml:"fulltrack,attr"`
			Streamable string `xml:",chardata"`
		} `xml:"streamable"`
	} `xml:"track"`
}

// Client 是可控超时、支持 Context 取消与 OTel 链路追踪的 Last.fm v2.0 HTTP 客户端。
type Client struct {
	apiKey     string
	apiSecret  string
	baseURL    string
	authURL    string
	userAgent  string
	httpClient *http.Client

	mu         sync.RWMutex
	sessionKey string
}

type requestOptions struct {
	signed         bool
	requireSession bool
	timeout        time.Duration
	retryable      bool
}

func newClient(apiKey, apiSecret string) *Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   lastfmDialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   lastfmTLSHandshakeTimeout,
		ResponseHeaderTimeout: lastfmResponseHeaderTimeout,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
	}

	httpClient := telemetry.WrapHTTPClient(&http.Client{
		Timeout:   lastfmHTTPClientTimeout,
		Transport: transport,
	})

	return &Client{
		apiKey:     apiKey,
		apiSecret:  apiSecret,
		baseURL:    defaultBaseURL,
		authURL:    defaultAuthURL,
		userAgent:  defaultUserAgent,
		httpClient: httpClient,
	}
}

// SetSessionKey 并发安全地更新当前会话密钥。
func (c *Client) SetSessionKey(sk string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessionKey = sk
}

// SessionKey 并发安全地读取当前会话密钥。
func (c *Client) SessionKey() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sessionKey
}

// GetAuthTokenURL 构造浏览器端授权跳转地址。
func (c *Client) GetAuthTokenURL(token string) string {
	q := url.Values{}
	q.Set("api_key", c.apiKey)
	q.Set("token", token)
	return c.authURL + "?" + q.Encode()
}

// Login 使用用户名与密码执行 auth.getMobileSession 登录。
func (c *Client) Login(ctx context.Context, username, password string) error {
	var res authSessionResult
	params := map[string]string{
		"username": username,
		"password": password,
	}
	err := c.doRequest(ctx, http.MethodPost, "auth.getMobileSession", params, requestOptions{
		signed:  true,
		timeout: lastfmWriteTimeout,
	}, &res)
	if err != nil {
		return err
	}
	if strings.TrimSpace(res.Key) == "" {
		return errors.New("last.fm login returned empty session key")
	}
	c.SetSessionKey(res.Key)
	return nil
}

// GetToken 请求桌面授权所需的临时 Token（auth.getToken）。
func (c *Client) GetToken(ctx context.Context) (string, error) {
	var res authTokenResult
	err := c.doRequest(ctx, http.MethodGet, "auth.getToken", nil, requestOptions{
		signed:    true,
		timeout:   lastfmWriteTimeout,
		retryable: true,
	}, &res)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Token), nil
}

// LoginWithToken 使用已授权 Token 换取持久 Session Key（auth.getSession）。
func (c *Client) LoginWithToken(ctx context.Context, token string) error {
	var res authSessionResult
	params := map[string]string{
		"token": token,
	}
	err := c.doRequest(ctx, http.MethodPost, "auth.getSession", params, requestOptions{
		signed:  true,
		timeout: lastfmWriteTimeout,
	}, &res)
	if err != nil {
		return err
	}
	if strings.TrimSpace(res.Key) == "" {
		return errors.New("last.fm getSession returned empty session key")
	}
	c.SetSessionKey(res.Key)
	return nil
}

// TrackGetInfo 查询曲目信息与当前用户喜欢状态（track.getInfo）。
func (c *Client) TrackGetInfo(ctx context.Context, artist, track, username string) (*TrackGetInfoResult, error) {
	params := map[string]string{
		"artist": artist,
		"track":  track,
	}
	if strings.TrimSpace(username) != "" {
		params["username"] = username
	}
	var res TrackGetInfoResult
	err := c.doRequest(ctx, http.MethodGet, "track.getInfo", params, requestOptions{
		timeout:   lastfmReadTimeout,
		retryable: true,
	}, &res)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// TrackUpdateNowPlaying 上报当前正在播放曲目（track.updateNowPlaying，瞬时展示态不做重试）。
func (c *Client) TrackUpdateNowPlaying(
	ctx context.Context, req *TrackUpdateNowPlayingReq,
) (*TrackUpdateNowPlayingResult, error) {
	if req == nil {
		return nil, errors.New("track update now playing req is nil")
	}
	params := map[string]string{
		"artist": req.Artist,
		"track":  req.Track,
	}
	if strings.TrimSpace(req.Album) != "" {
		params["album"] = req.Album
	}
	if strings.TrimSpace(req.AlbumArtist) != "" {
		params["albumArtist"] = req.AlbumArtist
	}
	if req.TrackNumber > 0 {
		params["trackNumber"] = strconv.FormatInt(req.TrackNumber, 10)
	}
	if strings.TrimSpace(req.MusicBrainzTrackID) != "" {
		params["mbid"] = req.MusicBrainzTrackID
	}
	if strings.TrimSpace(req.Context) != "" {
		params["context"] = req.Context
	}
	if req.Duration > 0 {
		params["duration"] = strconv.FormatInt(req.Duration, 10)
	}

	var res TrackUpdateNowPlayingResult
	err := c.doRequest(ctx, http.MethodPost, "track.updateNowPlaying", params, requestOptions{
		signed:         true,
		requireSession: true,
		timeout:        lastfmReadTimeout,
	}, &res)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// TrackScrobbleBatch 单条或批量推送听歌记录（track.scrobble，单批上限 50 条），自动过滤零值可选参数。
func (c *Client) TrackScrobbleBatch(
	ctx context.Context, reqs []*PushTrackScrobbleReq,
) (*TrackScrobbleResult, error) {
	if len(reqs) == 0 {
		return &TrackScrobbleResult{}, nil
	}
	if len(reqs) > maxScrobbleBatchSize {
		return nil, fmt.Errorf("last.fm scrobble batch size %d exceeds max %d", len(reqs), maxScrobbleBatchSize)
	}

	params := make(map[string]string, len(reqs)*8)
	for i, req := range reqs {
		if req == nil {
			return nil, fmt.Errorf("scrobble request at index %d is nil", i)
		}
		suffix := fmt.Sprintf("[%d]", i)
		params["artist"+suffix] = req.Artist
		params["track"+suffix] = req.Track
		params["timestamp"+suffix] = strconv.FormatInt(req.Timestamp, 10)

		if strings.TrimSpace(req.Album) != "" {
			params["album"+suffix] = req.Album
		}
		if strings.TrimSpace(req.AlbumArtist) != "" {
			params["albumArtist"+suffix] = req.AlbumArtist
		}
		if req.TrackNumber > 0 {
			params["trackNumber"+suffix] = strconv.FormatInt(req.TrackNumber, 10)
		}
		if strings.TrimSpace(req.MusicBrainzTrackID) != "" {
			params["mbid"+suffix] = req.MusicBrainzTrackID
		}
		if strings.TrimSpace(req.Context) != "" {
			params["context"+suffix] = req.Context
		}
		if req.StreamId > 0 {
			params["streamId"+suffix] = strconv.FormatInt(req.StreamId, 10)
		}
		if req.Duration > 0 {
			params["duration"+suffix] = strconv.FormatInt(req.Duration, 10)
		}
		if req.ChosenByUser > 0 {
			params["chosenByUser"+suffix] = strconv.FormatInt(req.ChosenByUser, 10)
		}
	}

	var res TrackScrobbleResult
	err := c.doRequest(ctx, http.MethodPost, "track.scrobble", params, requestOptions{
		signed:         true,
		requireSession: true,
		timeout:        lastfmWriteTimeout,
		retryable:      true,
	}, &res)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// TrackLove 标记喜欢曲目（track.love）。
func (c *Client) TrackLove(ctx context.Context, artist, track string) error {
	return c.doRequest(ctx, http.MethodPost, "track.love", map[string]string{
		"artist": artist,
		"track":  track,
	}, requestOptions{
		signed:         true,
		requireSession: true,
		timeout:        lastfmWriteTimeout,
		retryable:      true,
	}, nil)
}

// TrackUnlove 取消喜欢曲目（track.unlove）。
func (c *Client) TrackUnlove(ctx context.Context, artist, track string) error {
	return c.doRequest(ctx, http.MethodPost, "track.unlove", map[string]string{
		"artist": artist,
		"track":  track,
	}, requestOptions{
		signed:         true,
		requireSession: true,
		timeout:        lastfmWriteTimeout,
		retryable:      true,
	}, nil)
}

// UserGetLovedTracks 获取指定用户喜欢的曲目列表（user.getLovedTracks）。
func (c *Client) UserGetLovedTracks(ctx context.Context, user string, limit int) (*userLovedTracksXML, error) {
	if limit <= 0 {
		limit = 10
	}
	params := map[string]string{
		"user":  user,
		"limit": strconv.Itoa(limit),
	}
	var res userLovedTracksXML
	err := c.doRequest(ctx, http.MethodGet, "user.getLovedTracks", params, requestOptions{
		timeout:   lastfmReadTimeout,
		retryable: true,
	}, &res)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (c *Client) doRequest(
	ctx context.Context,
	httpMethod string,
	apiMethod string,
	rawParams map[string]string,
	opts requestOptions,
	out any,
) error {
	if ctx == nil {
		ctx = context.Background()
	}

	params := make(map[string]string, len(rawParams)+4)
	maps.Copy(params, rawParams)
	params["method"] = apiMethod
	params["api_key"] = c.apiKey

	if opts.requireSession {
		sk := c.SessionKey()
		if strings.TrimSpace(sk) == "" {
			return &APIError{Code: 9, Message: "last.fm session key is empty"}
		}
		params["sk"] = sk
	}
	if opts.signed {
		params["api_sig"] = signParams(params, c.apiSecret)
	}

	timeout := cmp.Or(opts.timeout, lastfmReadTimeout)
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err := c.executeOnce(reqCtx, httpMethod, params, out)
	if err != nil && opts.retryable && isRetryableError(err) && reqCtx.Err() == nil {
		if transientRetryDelay > 0 {
			timer := time.NewTimer(transientRetryDelay)
			select {
			case <-reqCtx.Done():
				timer.Stop()
				return err
			case <-timer.C:
			}
		}
		if reqCtx.Err() == nil {
			if retryErr := c.executeOnce(reqCtx, httpMethod, params, out); retryErr == nil {
				return nil
			} else {
				err = retryErr
			}
		}
	}
	return err
}

func (c *Client) executeOnce(
	ctx context.Context,
	httpMethod string,
	params map[string]string,
	out any,
) error {
	values := url.Values{}
	for _, k := range slices.Sorted(maps.Keys(params)) {
		values.Set(k, params[k])
	}

	var req *http.Request
	var err error
	if httpMethod == http.MethodPost {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL, strings.NewReader(values.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		targetURL := c.baseURL + "?" + values.Encode()
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return err
		}
	}

	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode >= http.StatusInternalServerError {
		return &APIError{
			HTTPStatus: resp.StatusCode,
			Message:    cmp.Or(strings.TrimSpace(string(body)), resp.Status),
		}
	}

	var env lfmEnvelope
	if unmarshalErr := xml.Unmarshal(body, &env); unmarshalErr != nil {
		if resp.StatusCode >= http.StatusBadRequest {
			return &APIError{
				HTTPStatus: resp.StatusCode,
				Message:    resp.Status,
			}
		}
		return fmt.Errorf("parse last.fm xml envelope: %w", unmarshalErr)
	}

	if strings.EqualFold(env.Status, "failed") {
		var apiErr xmlAPIError
		if err := xml.Unmarshal(env.Inner, &apiErr); err != nil {
			return fmt.Errorf("parse last.fm api error: %w", err)
		}
		return &APIError{
			Code:       apiErr.Code,
			Message:    apiErr.Message,
			HTTPStatus: resp.StatusCode,
		}
	}

	if resp.StatusCode >= http.StatusBadRequest {
		return &APIError{
			HTTPStatus: resp.StatusCode,
			Message:    resp.Status,
		}
	}

	if out == nil {
		return nil
	}
	if err := xml.Unmarshal(env.Inner, out); err != nil {
		return fmt.Errorf("unmarshal last.fm payload: %w", err)
	}
	return nil
}

// signParams 按 Last.fm v2.0 签名规范拼接字典序参数和 secret 计算 MD5 hex。
func signParams(params map[string]string, secret string) string {
	var builder strings.Builder
	for _, key := range slices.Sorted(maps.Keys(params)) {
		if key == "format" || key == "callback" {
			continue
		}
		builder.WriteString(key)
		builder.WriteString(params[key])
	}
	builder.WriteString(secret)
	sum := md5.Sum([]byte(builder.String()))
	return hex.EncodeToString(sum[:])
}

// ArtistImage 描述 artist.getInfo 返回的单张艺术家图片（含 Last.fm 尺寸标签）。
type ArtistImage struct {
	Size string `xml:"size,attr"`
	URL  string `xml:",chardata"`
}

// ArtistGetInfoResult 表示 artist.getInfo 接口的结构化 XML 解析结果。
// Last.fm 的 artist.image 会返回 extralarge/mega/large/medium/small 多个尺寸，空 URL 表示该尺寸无图。
type ArtistGetInfoResult struct {
	XMLName xml.Name      `xml:"artist"`
	Name    string        `xml:"name"`
	Mbid    string        `xml:"mbid"`
	URL     string        `xml:"url"`
	Images  []ArtistImage `xml:"image"`
}

// ArtistSearchItem 表示 artist.search 返回的单个艺术家候选。
type ArtistSearchItem struct {
	Name          string `xml:"name"`
	Mbid          string `xml:"mbid"`
	URL           string `xml:"url"`
	Match         string `xml:"match"`
}

// ArtistSearchResult 表示 artist.search 接口的结构化 XML 解析结果（按匹配度排序）。
// Last.fm 真实响应格式为 <results><opensearch:totalResults>...</opensearch:totalResults><artistmatches><artist>...</artist></artistmatches></results>。
type ArtistSearchResult struct {
	XMLName      xml.Name           `xml:"results"`
	TotalResults int                `xml:"totalResults"`
	Artists      []ArtistSearchItem `xml:"artistmatches>artist"`
}

// ArtistGetInfo 调用 artist.getInfo 拉取艺术家资料与多尺寸头像列表。
// mbid 与 artist 至少提供一个；mbid 优先，可避免同名艺人错配。
func (c *Client) ArtistGetInfo(ctx context.Context, mbid, artist string) (*ArtistGetInfoResult, error) {
	params := make(map[string]string, 2)
	if mbid = strings.TrimSpace(mbid); mbid != "" {
		params["mbid"] = mbid
	}
	if artist = strings.TrimSpace(artist); artist != "" && params["mbid"] == "" {
		params["artist"] = artist
	}
	if len(params) == 0 {
		return nil, fmt.Errorf("artist.getInfo requires mbid or artist")
	}
	var res ArtistGetInfoResult
	if err := c.doRequest(ctx, http.MethodGet, "artist.getInfo", params, requestOptions{
		timeout:   lastfmReadTimeout,
		retryable: true,
	}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// ArtistSearch 调用 artist.search 按名字检索艺术家，返回按匹配度排序的候选列表。
func (c *Client) ArtistSearch(ctx context.Context, artist string) (*ArtistSearchResult, error) {
	artist = strings.TrimSpace(artist)
	if artist == "" {
		return nil, fmt.Errorf("artist.search requires artist name")
	}
	var res ArtistSearchResult
	if err := c.doRequest(ctx, http.MethodGet, "artist.search", map[string]string{
		"artist": artist,
		"limit":  "10",
	}, requestOptions{
		timeout:   lastfmReadTimeout,
		retryable: true,
	}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}
