package listenbrainz

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	tracerName = "sonic-lens/core/listenbrainz"

	defaultDialTimeout           = 8 * time.Second
	defaultTLSHandshakeTimeout   = 8 * time.Second
	defaultResponseHeaderTimeout = 15 * time.Second
	defaultHTTPClientTimeout     = 20 * time.Second
	nowPlayingTimeout            = 6 * time.Second
	metadataLookupTimeout        = 10 * time.Second

	maxRetryDelay  = 3 * time.Second
	maxImportBatch = 100
)

var retryBackoffs = []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}

// Client 封装 ListenBrainz REST API 的纯净传输层原语，不含任何业务编排逻辑。
type Client struct {
	baseURL    string
	userToken  string
	username   string
	userAgent  string
	httpClient *http.Client
}

// NewClient 创建一个具备可控超时、OTel 追踪与限流退避能力的 ListenBrainz 客户端。
func NewClient(baseURL, userToken, username string, timeout time.Duration) *Client {
	normalizedBase := strings.TrimRight(cmp.Or(strings.TrimSpace(baseURL), DefaultBaseURL), "/")
	clientTimeout := cmp.Or(timeout, defaultHTTPClientTimeout)

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   defaultDialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   defaultTLSHandshakeTimeout,
		ResponseHeaderTimeout: min(defaultResponseHeaderTimeout, clientTimeout),
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
	}

	httpClient := &http.Client{
		Transport: transport,
		Timeout:   clientTimeout,
	}
	httpClient = telemetry.WrapHTTPClient(httpClient)

	return &Client{
		baseURL:    normalizedBase,
		userToken:  strings.TrimSpace(userToken),
		username:   strings.TrimSpace(username),
		userAgent:  DefaultUserAgent,
		httpClient: httpClient,
	}
}

// Username 返回客户端配置的默认 ListenBrainz 用户名。
func (c *Client) Username() string {
	if c == nil {
		return ""
	}
	return c.username
}

// ValidateToken 调用 GET /1/validate-token 校验当前 user token 是否有效。
func (c *Client) ValidateToken(ctx context.Context) (*ValidateTokenResponse, error) {
	spanCtx, span := startClientSpan(ctx, "listenbrainz.validate_token", "validate_token")
	defer span.End()

	var resp ValidateTokenResponse
	if err := c.doJSON(spanCtx, http.MethodGet, "/1/validate-token", nil, &resp); err != nil {
		markSpanError(span, err)
		return nil, err
	}
	span.SetAttributes(attribute.Bool("listenbrainz.token_valid", resp.Valid))
	return &resp, nil
}

// SubmitNowPlaying 上报当前正在播放曲目（严格省略 listened_at；3s 短超时 0 重试快速失败）。
func (c *Client) SubmitNowPlaying(ctx context.Context, meta TrackMetadata) error {
	spanCtx, span := startClientSpan(
		ctx,
		"listenbrainz.submit_now_playing",
		"submit_now_playing",
		metadataSpanAttributes(meta)...,
	)
	defer span.End()

	reqCtx, cancel := context.WithTimeout(spanCtx, nowPlayingTimeout)
	defer cancel()

	reqBody := SubmitListensRequest{
		ListenType: ListenTypePlayingNow,
		Payload: []ListenPayload{
			{
				ListenedAt:    0,
				TrackMetadata: meta,
			},
		},
	}
	var resp StatusResponse
	if err := c.doJSONWithRetries(reqCtx, http.MethodPost, "/1/submit-listens", reqBody, &resp, 0); err != nil {
		markSpanError(span, err)
		return err
	}
	if err := validateStatusOK(resp); err != nil {
		markSpanError(span, err)
		return err
	}
	return nil
}

// LookupMetadata 按艺术家/曲目/专辑反查 MusicBrainz recording_mbid 与 release_mbid（4s 短超时 0 重试）。
func (c *Client) LookupMetadata(ctx context.Context, artist, recording, release string) (*MetadataLookupResponse, error) {
	spanCtx, span := startClientSpan(ctx, "listenbrainz.metadata_lookup", "metadata_lookup")
	defer span.End()

	artist = strings.TrimSpace(artist)
	recording = strings.TrimSpace(recording)
	release = strings.TrimSpace(release)
	if artist == "" || recording == "" {
		return nil, errors.New("artist 和 recording 不能为空")
	}

	reqCtx, cancel := context.WithTimeout(spanCtx, metadataLookupTimeout)
	defer cancel()

	query := url.Values{}
	query.Set("artist_name", artist)
	query.Set("recording_name", recording)
	if release != "" {
		query.Set("release_name", release)
	}
	path := "/1/metadata/lookup/?" + query.Encode()

	var resp MetadataLookupResponse
	if err := c.doJSONWithRetries(reqCtx, http.MethodGet, path, nil, &resp, 0); err != nil {
		markSpanError(span, err)
		return nil, err
	}
	span.SetAttributes(
		attribute.Bool("listenbrainz.has_recording_mbid", strings.TrimSpace(resp.RecordingMBID) != ""),
		attribute.Bool("listenbrainz.has_release_mbid", strings.TrimSpace(resp.ReleaseMBID) != ""),
	)
	return &resp, nil
}

// SubmitSingle 上报单条已完成播放的听歌记录。
func (c *Client) SubmitSingle(ctx context.Context, listenedAt int64, meta TrackMetadata) error {
	spanCtx, span := startClientSpan(
		ctx,
		"listenbrainz.submit_single",
		"submit_single",
		metadataSpanAttributes(meta)...,
	)
	defer span.End()

	reqBody := SubmitListensRequest{
		ListenType: ListenTypeSingle,
		Payload: []ListenPayload{
			{
				ListenedAt:    listenedAt,
				TrackMetadata: meta,
			},
		},
	}
	var resp StatusResponse
	if err := c.doJSON(spanCtx, http.MethodPost, "/1/submit-listens", reqBody, &resp); err != nil {
		markSpanError(span, err)
		return err
	}
	if err := validateStatusOK(resp); err != nil {
		markSpanError(span, err)
		return err
	}
	return nil
}

// SubmitImport 批量上报听歌记录，自动按每批最多 100 条分片发送。
func (c *Client) SubmitImport(ctx context.Context, listens []ListenPayload) error {
	spanCtx, span := startClientSpan(
		ctx,
		"listenbrainz.submit_import",
		"submit_import",
		attribute.Int("listenbrainz.batch_size", len(listens)),
	)
	defer span.End()

	if len(listens) == 0 {
		return nil
	}
	for start := 0; start < len(listens); start += maxImportBatch {
		end := min(start+maxImportBatch, len(listens))
		reqBody := SubmitListensRequest{
			ListenType: ListenTypeImport,
			Payload:    listens[start:end],
		}
		var resp StatusResponse
		if err := c.doJSON(spanCtx, http.MethodPost, "/1/submit-listens", reqBody, &resp); err != nil {
			markSpanError(span, err)
			return err
		}
		if err := validateStatusOK(resp); err != nil {
			markSpanError(span, err)
			return err
		}
	}
	return nil
}

// SubmitRecordingFeedback 提交指定 recording MBID 的收藏/取消收藏评价（score: 1/0/-1）。
func (c *Client) SubmitRecordingFeedback(ctx context.Context, recordingMBID string, score int) error {
	mbid := strings.TrimSpace(recordingMBID)
	spanCtx, span := startClientSpan(
		ctx,
		"listenbrainz.recording_feedback",
		"recording_feedback",
		attribute.Bool("listenbrainz.has_recording_mbid", mbid != ""),
		attribute.Int("listenbrainz.feedback_score", score),
	)
	defer span.End()

	if mbid == "" {
		err := errors.New("recording_mbid 不能为空")
		markSpanError(span, err)
		return err
	}
	reqBody := RecordingFeedbackRequest{
		RecordingMBID: mbid,
		Score:         score,
	}
	var resp StatusResponse
	if err := c.doJSON(spanCtx, http.MethodPost, "/1/feedback/recording-feedback", reqBody, &resp); err != nil {
		markSpanError(span, err)
		return err
	}
	if err := validateStatusOK(resp); err != nil {
		markSpanError(span, err)
		return err
	}
	return nil
}

// GetUserFeedbackForRecordings 批量查询指定用户对若干 recording MBID 的收藏评分。
func (c *Client) GetUserFeedbackForRecordings(
	ctx context.Context,
	username string,
	recordingMBIDs []string,
) (map[string]int, error) {
	targetUser := cmp.Or(strings.TrimSpace(username), c.username)
	spanCtx, span := startClientSpan(
		ctx,
		"listenbrainz.get_user_feedback",
		"get_user_feedback",
		attribute.Int("listenbrainz.recording_count", len(recordingMBIDs)),
	)
	defer span.End()

	result := make(map[string]int, len(recordingMBIDs))
	if targetUser == "" {
		err := errors.New("listenbrainz username 不能为空")
		markSpanError(span, err)
		return nil, err
	}

	cleaned := make([]string, 0, len(recordingMBIDs))
	for _, id := range recordingMBIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return result, nil
	}

	query := url.Values{}
	query.Set("recordings", strings.Join(cleaned, ","))
	path := fmt.Sprintf("/1/feedback/user/%s/get-feedback-for-recordings?%s", url.PathEscape(targetUser), query.Encode())

	var resp UserFeedbackResponse
	if err := c.doJSON(spanCtx, http.MethodGet, path, nil, &resp); err != nil {
		markSpanError(span, err)
		return nil, err
	}
	for _, item := range resp.Feedback {
		if mbid := strings.TrimSpace(item.RecordingMBID); mbid != "" {
			result[mbid] = item.Score
		}
	}
	return result, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, respOut any) error {
	return c.doJSONWithRetries(ctx, method, path, reqBody, respOut, len(retryBackoffs))
}

func (c *Client) doJSONWithRetries(
	ctx context.Context,
	method, path string,
	reqBody any,
	respOut any,
	maxRetries int,
) error {
	if c == nil || c.httpClient == nil {
		return errors.New("listenbrainz client 未初始化")
	}

	var encoded []byte
	if reqBody != nil {
		var err error
		encoded, err = json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("序列化 ListenBrainz 请求失败: %w", err)
		}
	}

	fullURL := c.baseURL + path
	maxAttempts := maxRetries + 1
	var lastErr error
	for attempt := range maxAttempts {
		retryDelay, err := c.doJSONOnce(ctx, method, fullURL, encoded, respOut)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt == maxAttempts-1 || !isRetryableError(err) {
			return err
		}

		fallback := retryBackoffs[min(attempt, len(retryBackoffs)-1)]
		delay := cmp.Or(retryDelay, fallback)
		delay = min(delay, maxRetryDelay)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

func (c *Client) doJSONOnce(
	ctx context.Context,
	method, fullURL string,
	encoded []byte,
	respOut any,
) (time.Duration, error) {
	var bodyReader io.Reader
	if len(encoded) > 0 {
		bodyReader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return 0, fmt.Errorf("构建 ListenBrainz 请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if len(encoded) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.userToken != "" {
		req.Header.Set("Authorization", "Token "+c.userToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("调用 ListenBrainz 接口失败: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, fmt.Errorf("读取 ListenBrainz 响应失败: %w", err)
	}

	retryAfter := parseRateLimitResetIn(resp.Header.Get("X-RateLimit-Reset-In"))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		apiErr := &APIError{
			HTTPStatus: resp.StatusCode,
			Message:    strings.TrimSpace(string(rawBody)),
			RetryAfter: retryAfter,
		}
		var parsed errorBody
		if json.Unmarshal(rawBody, &parsed) == nil {
			if parsed.Code > 0 {
				apiErr.Code = parsed.Code
			}
			if strings.TrimSpace(parsed.Error) != "" {
				apiErr.Message = strings.TrimSpace(parsed.Error)
			}
		}
		return retryAfter, apiErr
	}

	if respOut != nil {
		if len(bytes.TrimSpace(rawBody)) == 0 {
			return 0, errors.New("ListenBrainz 响应体为空")
		}
		if err := json.Unmarshal(rawBody, respOut); err != nil {
			return 0, fmt.Errorf("解析 ListenBrainz 响应 JSON 失败: %w", err)
		}
	}
	return 0, nil
}

func validateStatusOK(resp StatusResponse) error {
	if !strings.EqualFold(strings.TrimSpace(resp.Status), "ok") {
		return fmt.Errorf("ListenBrainz 响应状态异常: status=%q", resp.Status)
	}
	return nil
}

func parseRateLimitResetIn(raw string) time.Duration {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0
	}
	seconds, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || seconds <= 0 {
		return 0
	}
	return min(time.Duration(seconds*float64(time.Second)), maxRetryDelay)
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

func metadataSpanAttributes(meta TrackMetadata) []attribute.KeyValue {
	hasRec := false
	hasRel := false
	if meta.AdditionalInfo != nil {
		hasRec = strings.TrimSpace(meta.AdditionalInfo.RecordingMBID) != ""
		hasRel = strings.TrimSpace(meta.AdditionalInfo.ReleaseMBID) != ""
	}
	return []attribute.KeyValue{
		attribute.Bool("listenbrainz.has_recording_mbid", hasRec),
		attribute.Bool("listenbrainz.has_release_mbid", hasRel),
	}
}

func startClientSpan(
	ctx context.Context,
	spanName string,
	operation string,
	attrs ...attribute.KeyValue,
) (context.Context, trace.Span) {
	spanCtx, span := telemetry.StartSpanForTracerName(
		ctx,
		tracerName,
		spanName,
		trace.WithSpanKind(trace.SpanKindClient),
	)
	base := []attribute.KeyValue{
		attribute.String("external.system", "listenbrainz"),
		attribute.String("listenbrainz.operation", operation),
	}
	span.SetAttributes(append(base, attrs...)...)
	return spanCtx, span
}

func markSpanError(span trace.Span, err error) {
	if err == nil {
		return
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
}
