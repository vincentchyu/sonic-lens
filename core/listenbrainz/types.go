package listenbrainz

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultBaseURL 是 ListenBrainz 官方 API 根地址。
	DefaultBaseURL = "https://api.listenbrainz.org"
	// DefaultUserAgent 遵循 MetaBrainz 规范，包含应用名、版本与联系地址。
	DefaultUserAgent = "SonicLens/2.0 (https://github.com/vincentchyu/sonic-lens)"

	// ListenTypeSingle 表示单条已完成播放的听歌上报。
	ListenTypeSingle = "single"
	// ListenTypePlayingNow 表示实时正在播放上报（禁止携带 listened_at）。
	ListenTypePlayingNow = "playing_now"
	// ListenTypeImport 表示批量导入历史听歌记录。
	ListenTypeImport = "import"

	// FeedbackScoreLove 表示喜欢（红心）。
	FeedbackScoreLove = 1
	// FeedbackScoreNeutral 表示取消评价/移除收藏。
	FeedbackScoreNeutral = 0
	// FeedbackScoreHate 表示不喜欢。
	FeedbackScoreHate = -1
)

// SubmitListensRequest 表示 POST /1/submit-listens 请求体。
type SubmitListensRequest struct {
	ListenType string          `json:"listen_type"`
	Payload    []ListenPayload `json:"payload"`
}

// ListenPayload 表示单条 listen 记录；playing_now 时 ListenedAt 必须为 0 以便省略。
type ListenPayload struct {
	ListenedAt    int64         `json:"listened_at,omitzero"`
	TrackMetadata TrackMetadata `json:"track_metadata"`
}

// TrackMetadata 表示 listen 携带的曲目元数据。
type TrackMetadata struct {
	ArtistName     string          `json:"artist_name"`
	TrackName      string          `json:"track_name"`
	ReleaseName    string          `json:"release_name,omitempty"`
	AdditionalInfo *AdditionalInfo `json:"additional_info,omitempty"`
}

// AdditionalInfo 表示 ListenBrainz 推荐携带的扩展字段与 MusicBrainz ID。
type AdditionalInfo struct {
	RecordingMBID           string   `json:"recording_mbid,omitempty"`
	ReleaseMBID             string   `json:"release_mbid,omitempty"`
	ReleaseGroupMBID        string   `json:"release_group_mbid,omitempty"`
	ArtistMBIDs             []string `json:"artist_mbids,omitempty"`
	TrackNumber             int64    `json:"tracknumber,omitzero"`
	DiscNumber              int64    `json:"discnumber,omitzero"`
	DurationMs              int64    `json:"duration_ms,omitzero"`
	MediaPlayer             string   `json:"media_player,omitempty"`
	SubmissionClient        string   `json:"submission_client,omitempty"`
	SubmissionClientVersion string   `json:"submission_client_version,omitempty"`
}

// RecordingFeedbackRequest 表示 POST /1/feedback/recording-feedback 请求体。
type RecordingFeedbackRequest struct {
	RecordingMBID string `json:"recording_mbid"`
	Score         int    `json:"score"`
}

// UserFeedbackItem 表示用户对单条 recording 的收藏反馈记录。
type UserFeedbackItem struct {
	RecordingMBID string `json:"recording_mbid"`
	RecordingMSID string `json:"recording_msid"`
	Score         int    `json:"score"`
	Created       int64  `json:"created"`
}

// UserFeedbackResponse 表示 GET /1/feedback/user/{user}/get-feedback-for-recordings 响应体。
type UserFeedbackResponse struct {
	Feedback   []UserFeedbackItem `json:"feedback"`
	Count      int                `json:"count"`
	TotalCount int                `json:"total_count"`
	Offset     int                `json:"offset"`
}

// ValidateTokenResponse 表示 GET /1/validate-token 响应体。
type ValidateTokenResponse struct {
	Code     int    `json:"code"`
	Message  string `json:"message"`
	Valid    bool   `json:"valid"`
	UserName string `json:"user_name"`
}

// MetadataLookupResponse 表示 GET /1/metadata/lookup/ 响应体。
type MetadataLookupResponse struct {
	RecordingMBID string   `json:"recording_mbid"`
	ReleaseMBID   string   `json:"release_mbid"`
	ArtistMBIDs   []string `json:"artist_mbids"`
	ArtistName    string   `json:"artist_credit_name"`
	RecordingName string   `json:"recording_name"`
	ReleaseName   string   `json:"release_name"`
}

// StatusResponse 表示 ListenBrainz 写接口返回的标准状态确认响应（如 {"status": "ok"}）。
type StatusResponse struct {
	Status string `json:"status"`
}

type errorBody struct {
	Code  int    `json:"code"`
	Error string `json:"error"`
}

// APIError 表示 ListenBrainz HTTP 接口返回的结构化错误。
type APIError struct {
	HTTPStatus int
	Code       int
	Message    string
	RetryAfter time.Duration
}

// Error 返回便于日志排查与链路记录的错误描述。
func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	msg := strings.TrimSpace(e.Message)
	if e.Code > 0 {
		return fmt.Sprintf("ListenBrainzError[%d/%d]: %s", e.HTTPStatus, e.Code, msg)
	}
	return fmt.Sprintf("ListenBrainzHTTP[%d]: %s", e.HTTPStatus, msg)
}

// IsRetryable 判断该错误是否属于可受控退避重试的瞬时错误（HTTP 429 或 5xx）。
func (e *APIError) IsRetryable() bool {
	if e == nil {
		return false
	}
	return e.HTTPStatus == http.StatusTooManyRequests || e.HTTPStatus >= http.StatusInternalServerError
}
