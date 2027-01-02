package artistprofile

import (
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// PublicCatalogItem 描述面向客户端艺术家画廊的精简列表项，
// 仅保留展示与导航所需的最小字段，不包含简介、溯源 JSON 或对象存储内部 Key。
type PublicCatalogItem struct {
	ID                  int64  `json:"id"`
	ArtistName          string `json:"artist_name"`
	NormalizedArtistKey string `json:"normalized_artist_key"`
	ArtistMBID          string `json:"artist_mbid,omitempty"`
	AvatarURL           string `json:"avatar_url,omitempty"`
}

// PublicCatalog 描述面向三端客户端的艺术家轻量目录快照响应。
type PublicCatalog struct {
	Version     string              `json:"version"`
	Total       int64               `json:"total"`
	AvatarCount int64               `json:"avatar_count"`
	Items       []PublicCatalogItem `json:"items"`
}

// buildArtistCatalogVersion 根据聚合指纹生成稳定、定长的 ETag 版本号。
func buildArtistCatalogVersion(digest model.ArtistCatalogDigest) string {
	raw := fmt.Sprintf(
		"v1|%d|%d|%d|%s", digest.Total, digest.SumID, digest.AvatarCount, strings.TrimSpace(digest.MaxUpdatedAt),
	)
	sum := sha1.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// GetPublicCatalogDigest 仅返回当前艺术家目录快照的变更指纹，供 API 层快速响应 304。
func (s *service) GetPublicCatalogDigest(ctx context.Context) (string, error) {
	digest, err := model.GetArtistCatalogDigest(ctx)
	if err != nil {
		return "", err
	}
	return buildArtistCatalogVersion(digest), nil
}

// GetPublicCatalog 构建供客户端快照缓存消费的完整精简艺术家目录。
func (s *service) GetPublicCatalog(ctx context.Context) (*PublicCatalog, error) {
	digest, err := model.GetArtistCatalogDigest(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := model.ListArtistCatalogItems(ctx)
	if err != nil {
		return nil, err
	}

	items := make([]PublicCatalogItem, 0, len(rows))
	var avatarCount int64
	provider := objectStorageGet()

	for _, row := range rows {
		avatarURL := strings.TrimSpace(row.AvatarURL)
		if avatarURL == "" && strings.TrimSpace(row.AvatarObjectKey) != "" && provider != nil {
			avatarURL = strings.TrimSpace(provider.GetObjectCDNURL(row.AvatarObjectKey))
		}
		avatarURL = objectstorage.BuildPublicURL(avatarURL)
		if avatarURL != "" {
			avatarCount++
		}

		items = append(
			items, PublicCatalogItem{
				ID:                  row.ID,
				ArtistName:          strings.TrimSpace(row.ArtistName),
				NormalizedArtistKey: strings.TrimSpace(row.NormalizedArtistKey),
				ArtistMBID:          strings.TrimSpace(row.ArtistMBID),
				AvatarURL:           avatarURL,
			},
		)
	}

	slices.SortFunc(
		items, func(a, b PublicCatalogItem) int {
			aHasAvatar := a.AvatarURL != ""
			bHasAvatar := b.AvatarURL != ""
			if aHasAvatar != bHasAvatar {
				if aHasAvatar {
					return -1
				}
				return 1
			}
			return cmp.Or(
				cmp.Compare(strings.ToLower(a.ArtistName), strings.ToLower(b.ArtistName)),
				cmp.Compare(a.ArtistName, b.ArtistName),
				cmp.Compare(a.ID, b.ID),
			)
		},
	)

	return &PublicCatalog{
		Version:     buildArtistCatalogVersion(digest),
		Total:       int64(len(items)),
		AvatarCount: avatarCount,
		Items:       items,
	}, nil
}
