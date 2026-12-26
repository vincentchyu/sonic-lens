package artistprofile

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

var objectStorageGet = objectstorage.Get

// Service 定义艺术家资料服务接口。
type Service interface {
	ListProfiles(ctx context.Context, limit, offset int, keyword string) (ListResult, error)
	ListTopArtistSources(ctx context.Context, limit int) ([]string, error)
	ListTopArtistCandidates(ctx context.Context, limit int) ([]TopArtistCandidate, error)
	SearchArtistCandidates(ctx context.Context, keyword string, limit int) ([]TopArtistCandidate, error)
	UploadAvatar(ctx context.Context, artistName, imageData string) (*model.ArtistProfile, error)
	MergeProfilesIntoTopArtists(ctx context.Context, items []map[string]any) ([]map[string]any, error)
}

// TopArtistCandidate 描述带建档/头像/MBID 状态与热度统计的艺术家候选。
type TopArtistCandidate struct {
	ArtistName    string `json:"artist_name"`
	NormalizedKey string `json:"normalized_artist_key"`
	PlayCount     int64  `json:"play_count"`
	TrackCount    int64  `json:"track_count"`
	HasProfile    bool   `json:"has_profile"`
	ProfileID     int64  `json:"profile_id,omitempty"`
	ArtistMBID    string `json:"artist_mbid,omitempty"`
	HasAvatar     bool   `json:"has_avatar"`
	AvatarURL     string `json:"avatar_url,omitempty"`
}

type service struct{}

// ListItem 描述艺术家资料列表项。
type ListItem struct {
	ID                  int64  `json:"id"`
	ArtistName          string `json:"artist_name"`
	NormalizedArtistKey string `json:"normalized_artist_key"`
	ArtistMBID          string `json:"artist_mbid"`
	AvatarURL           string `json:"avatar_url"`
	AvatarMime          string `json:"avatar_mime"`
	AvatarObjectKey     string `json:"avatar_object_key"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

// ListResult 描述艺术家资料分页结果。
type ListResult struct {
	Items []ListItem `json:"items"`
	Total int64      `json:"total"`
}

// NewService 创建艺术家资料服务。
func NewService() Service {
	return &service{}
}

func (s *service) ListProfiles(ctx context.Context, limit, offset int, keyword string) (ListResult, error) {
	rows, total, err := model.ListArtistProfiles(ctx, limit, offset, keyword)
	if err != nil {
		return ListResult{}, err
	}
	items := make([]ListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, buildListItem(row))
	}
	return ListResult{Items: items, Total: total}, nil
}

func (s *service) ListTopArtistSources(ctx context.Context, limit int) ([]string, error) {
	candidates, err := s.ListTopArtistCandidates(ctx, limit)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(candidates))
	for _, c := range candidates {
		names = append(names, c.ArtistName)
	}
	slices.Sort(names)
	return names, nil
}

// ListTopArtistCandidates 汇总播放榜与收歌榜的热门艺术家候选，并标注是否已上传头像。
func (s *service) ListTopArtistCandidates(ctx context.Context, limit int) ([]TopArtistCandidate, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	rows, err := model.ListArtistCandidatesFromTracks(ctx, limit)
	if err != nil {
		return nil, err
	}

	// 兼容空 track 表或历史数据仅在快照表中的场景
	if len(rows) == 0 {
		plays, playErr := model.GetTopArtistsByPlayCount(ctx, limit)
		if playErr != nil && !isLegacyDashboardSchemaError(playErr) {
			return nil, playErr
		}
		tracks, trackErr := model.GetTopArtistsByTrackCount(ctx, limit)
		if trackErr != nil && !isLegacyDashboardSchemaError(trackErr) {
			return nil, trackErr
		}
		seen := make(map[string]struct{}, len(plays)+len(tracks))
		appendFallback := func(items []map[string]any) {
			for _, item := range items {
				name := strings.TrimSpace(topArtistResponseArtistName(item["artist"]))
				key := model.NormalizeArtistProfileKey(name)
				if key == "" {
					continue
				}
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				rows = append(rows, model.ArtistCandidateRow{ArtistName: name})
				if len(rows) >= limit {
					return
				}
			}
		}
		appendFallback(plays)
		if len(rows) < limit {
			appendFallback(tracks)
		}
	}

	return s.enrichArtistCandidates(ctx, rows, true)
}

// SearchArtistCandidates 按关键字检索全曲库艺术家候选并补齐建档/头像/MBID 状态。
func (s *service) SearchArtistCandidates(ctx context.Context, keyword string, limit int) ([]TopArtistCandidate, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := model.SearchArtistCandidatesFromTracks(ctx, keyword, limit)
	if err != nil {
		return nil, err
	}
	return s.enrichArtistCandidates(ctx, rows, false)
}

func (s *service) enrichArtistCandidates(ctx context.Context, rows []model.ArtistCandidateRow, sortMissingAvatarFirst bool) ([]TopArtistCandidate, error) {
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.ArtistName)
	}
	profiles, err := model.GetArtistProfilesByNames(ctx, names)
	if err != nil && !isLegacyDashboardSchemaError(err) {
		return nil, err
	}

	result := make([]TopArtistCandidate, 0, len(rows))
	for _, r := range rows {
		key := model.NormalizeArtistProfileKey(r.ArtistName)
		cand := TopArtistCandidate{
			ArtistName:    r.ArtistName,
			NormalizedKey: key,
			PlayCount:     r.PlayCount,
			TrackCount:    r.TrackCount,
		}
		if p, ok := profiles[key]; ok {
			cand.HasProfile = true
			cand.ProfileID = p.ID
			cand.ArtistMBID = strings.TrimSpace(p.ArtistMBID)
			avatarURL := strings.TrimSpace(p.AvatarURL)
			objectKey := strings.TrimSpace(p.AvatarObjectKey)
			if avatarURL == "" && objectKey != "" {
				if provider := objectStorageGet(); provider != nil {
					avatarURL = strings.TrimSpace(provider.GetObjectCDNURL(objectKey))
				}
			}
			if avatarURL != "" || objectKey != "" {
				cand.HasAvatar = true
				cand.AvatarURL = objectstorage.BuildPublicURL(avatarURL)
			}
		}
		result = append(result, cand)
	}

	if sortMissingAvatarFirst {
		// 未上传头像的艺人排在前面，同组内按播放数与曲目数降序排列。
		slices.SortFunc(result, func(a, b TopArtistCandidate) int {
			if a.HasAvatar != b.HasAvatar {
				if !a.HasAvatar {
					return -1
				}
				return 1
			}
			if a.PlayCount != b.PlayCount {
				if a.PlayCount > b.PlayCount {
					return -1
				}
				return 1
			}
			if a.TrackCount != b.TrackCount {
				if a.TrackCount > b.TrackCount {
					return -1
				}
				return 1
			}
			return strings.Compare(a.ArtistName, b.ArtistName)
		})
	}
	return result, nil
}

func (s *service) UploadAvatar(ctx context.Context, artistName, imageData string) (*model.ArtistProfile, error) {
	artistName = strings.TrimSpace(artistName)
	if artistName == "" {
		return nil, fmt.Errorf("artist name is required")
	}
	provider := objectStorageGet()
	if provider == nil {
		return nil, fmt.Errorf("object storage is not enabled")
	}
	payload, mimeType, err := decodeImageData(imageData)
	if err != nil {
		return nil, err
	}
	objectKey := buildAvatarObjectKey(artistName, payload)
	if objectKey == "" {
		return nil, fmt.Errorf("build artist avatar object key failed")
	}
	if err := provider.UploadBytesToObject(ctx, objectKey, payload, mimeType); err != nil {
		return nil, err
	}
	profile := &model.ArtistProfile{
		ArtistName:          artistName,
		NormalizedArtistKey: model.NormalizeArtistProfileKey(artistName),
		AvatarMime:          mimeType,
		AvatarObjectKey:     objectKey,
		AvatarURL:           strings.TrimSpace(provider.GetObjectCDNURL(objectKey)),
	}
	if err := model.UpsertArtistProfile(ctx, profile); err != nil {
		return nil, err
	}
	return profile, nil
}

func (s *service) MergeProfilesIntoTopArtists(
	ctx context.Context, items []map[string]any,
) ([]map[string]any, error) {
	if len(items) == 0 {
		return items, nil
	}
	profiles, err := model.GetArtistProfilesByNames(ctx, collectTopArtistNames(items))
	if err != nil {
		if isLegacyDashboardSchemaError(err) {
			return items, nil
		}
		return nil, err
	}
	for _, item := range items {
		item["avatar_url"] = ""
		item["avatar_mime"] = ""
		item["avatar_object_key"] = ""
		artistName := topArtistResponseArtistName(item["artist"])
		profile, ok := profiles[model.NormalizeArtistProfileKey(artistName)]
		if !ok {
			continue
		}
		avatarURL := strings.TrimSpace(profile.AvatarURL)
		if avatarURL == "" && strings.TrimSpace(profile.AvatarObjectKey) != "" {
			if provider := objectStorageGet(); provider != nil {
				avatarURL = provider.GetObjectCDNURL(profile.AvatarObjectKey)
			}
		}
		item["avatar_url"] = avatarURL
		item["avatar_mime"] = profile.AvatarMime
		item["avatar_object_key"] = profile.AvatarObjectKey
	}
	return items, nil
}

func buildListItem(profile model.ArtistProfile) ListItem {
	avatarURL := strings.TrimSpace(profile.AvatarURL)
	if avatarURL == "" && strings.TrimSpace(profile.AvatarObjectKey) != "" {
		if provider := objectStorageGet(); provider != nil {
			avatarURL = strings.TrimSpace(provider.GetObjectCDNURL(profile.AvatarObjectKey))
		}
	}
	// /album/artist/v1/originals/e03ba558251e6b77ec0781d62bf18e6c9e17d134
	// artist/v1/originals/e03ba558251e6b77ec0781d62bf18e6c9e17d134
	return ListItem{
		ID:                  profile.ID,
		ArtistName:          profile.ArtistName,
		NormalizedArtistKey: profile.NormalizedArtistKey,
		ArtistMBID:          profile.ArtistMBID,
		AvatarURL:           objectstorage.BuildPublicURL(avatarURL),
		AvatarMime:          profile.AvatarMime,
		AvatarObjectKey:     profile.AvatarObjectKey,
		CreatedAt:           profile.CreatedAt.Format(timeLayout),
		UpdatedAt:           profile.UpdatedAt.Format(timeLayout),
	}
}

const timeLayout = "2006-01-02 15:04:05"

func collectTopArtistNames(items []map[string]any) []string {
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		artistName := topArtistResponseArtistName(item["artist"])
		key := model.NormalizeArtistProfileKey(artistName)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, artistName)
	}
	return result
}

func topArtistResponseArtistName(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	default:
		return ""
	}
}

func decodeImageData(raw string) ([]byte, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, "", fmt.Errorf("image data is required")
	}
	payload := raw
	mimeType := ""
	if strings.HasPrefix(raw, "data:") {
		commaIdx := strings.Index(raw, ",")
		if commaIdx <= 5 || commaIdx >= len(raw)-1 {
			return nil, "", fmt.Errorf("invalid image data url")
		}
		header := raw[5:commaIdx]
		payload = raw[commaIdx+1:]
		parts := strings.Split(header, ";")
		mimeType = strings.TrimSpace(parts[0])
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(payload)
		if err != nil {
			return nil, "", fmt.Errorf("decode image data failed: %w", err)
		}
	}
	if len(decoded) == 0 {
		return nil, "", fmt.Errorf("image data is empty")
	}
	if mimeType == "" || mimeType == "application/octet-stream" {
		mimeType = strings.TrimSpace(http.DetectContentType(decoded))
	}
	if !strings.HasPrefix(mimeType, "image/") {
		return nil, "", fmt.Errorf("unsupported image mime type: %s", mimeType)
	}
	return decoded, mimeType, nil
}

func buildAvatarObjectKey(artistName string, payload []byte) string {
	normalizedKey := model.NormalizeArtistProfileKey(artistName)
	if normalizedKey == "" || len(payload) == 0 {
		return ""
	}
	sum := sha1.Sum(append([]byte(normalizedKey+":"), payload...))
	return objectstorage.JoinObjectKey("artist", "v1", "originals", hex.EncodeToString(sum[:]))
}

func isLegacyDashboardSchemaError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "artist_profile") && (strings.Contains(msg, "no such table") || strings.Contains(
		msg, "doesn't exist",
	) || strings.Contains(msg, "unknown column"))
}
