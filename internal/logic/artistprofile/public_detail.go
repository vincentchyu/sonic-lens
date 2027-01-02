package artistprofile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/core/wikipedia"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const publicDetailTopTracksLimit = 20

// PublicDetailStats 描述面向客户端展示的艺术家关键汇总统计。
type PublicDetailStats struct {
	AlbumCount         int64 `json:"album_count"`
	TrackCount         int64 `json:"track_count"`
	PlayCount          int64 `json:"play_count"`
	FavoriteTrackCount int64 `json:"favorite_track_count"`
}

// PublicDetailAlbum 描述面向客户端展示的艺术家关联专辑摘要。
type PublicDetailAlbum struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	NameSubtitle        string `json:"name_subtitle,omitempty"`
	Artist              string `json:"artist"`
	ReleaseDate         string `json:"release_date,omitempty"`
	OriginalReleaseDate string `json:"original_release_date,omitempty"`
	Genre               string `json:"genre,omitempty"`
	ReleaseType         string `json:"release_type,omitempty"`
	PlayCount           int64  `json:"play_count"`
	CoverArtURL         string `json:"cover_art_url,omitempty"`
}

// PublicDetailTrack 描述面向客户端展示的艺术家热门曲目摘要。
type PublicDetailTrack struct {
	ID                int64  `json:"id"`
	Artist            string `json:"artist"`
	Album             string `json:"album"`
	AlbumSubtitle     string `json:"album_subtitle,omitempty"`
	Track             string `json:"track"`
	Duration          int64  `json:"duration"`
	PlayCount         int    `json:"play_count"`
	TrackNumber       int8   `json:"track_number"`
	DiscNumber        int8   `json:"disc_number"`
	Genre             string `json:"genre,omitempty"`
	IsAppleMusicFav   bool   `json:"is_apple_music_fav"`
	IsLastFmFav       bool   `json:"is_last_fm_fav"`
	IsListenBrainzFav bool   `json:"is_listenbrainz_fav"`
}

// PublicDetail 描述面向三端客户端（macOS / iPadOS / iOS）的轻量艺术家详情视图。
// 仅保留关键展示数据，不暴露后台溯源 JSON、播放流水明细、对象存储内部 Key 等信息。
type PublicDetail struct {
	ArtistName   string                   `json:"artist_name"`
	HasProfile   bool                     `json:"has_profile"`
	ProfileID    int64                    `json:"profile_id,omitempty"`
	ArtistMBID   string                   `json:"artist_mbid,omitempty"`
	AvatarURL    string                   `json:"avatar_url,omitempty"`
	Bio          string                   `json:"bio,omitempty"`
	BioSource    string                   `json:"bio_source,omitempty"`
	BioSourceURL string                   `json:"bio_source_url,omitempty"`
	BioMeta      *wikipedia.ArtistInfobox `json:"bio_meta,omitempty"`
	Stats        PublicDetailStats        `json:"stats"`
	Aliases      []string                 `json:"aliases"`
	Albums       []PublicDetailAlbum      `json:"albums"`
	TopTracks    []PublicDetailTrack      `json:"top_tracks"`
}

// GetPublicDetail 按艺术家名称或已确认别名查询客户端轻量详情。
// 即使艺术家尚未建档，也会尽量聚合其曲库中的专辑与热门曲目，不返回 404。
func (s *service) GetPublicDetail(ctx context.Context, rawName string) (*PublicDetail, error) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return nil, fmt.Errorf("artist name is required")
	}

	result := &PublicDetail{
		ArtistName: name,
		Aliases:    make([]string, 0),
		Albums:     make([]PublicDetailAlbum, 0),
		TopTracks:  make([]PublicDetailTrack, 0),
	}

	profile, err := model.AdminFindArtistProfileByName(ctx, name)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if profile != nil && profile.ID > 0 {
		detail, detailErr := model.GetArtistCoreDetailByID(ctx, profile.ID)
		if detailErr != nil {
			return nil, detailErr
		}
		result.HasProfile = true
		result.ProfileID = profile.ID
		result.ArtistName = profile.ArtistName
		result.ArtistMBID = strings.TrimSpace(profile.ArtistMBID)
		avatarURL := strings.TrimSpace(profile.AvatarURL)
		if avatarURL == "" && strings.TrimSpace(profile.AvatarObjectKey) != "" {
			if provider := objectStorageGet(); provider != nil {
				avatarURL = strings.TrimSpace(provider.GetObjectCDNURL(profile.AvatarObjectKey))
			}
		}
		result.AvatarURL = objectstorage.BuildPublicURL(avatarURL)
		result.Bio = strings.TrimSpace(profile.Bio)
		result.BioSource = strings.TrimSpace(profile.BioSource)
		result.BioSourceURL = strings.TrimSpace(profile.BioSourceURL)
		if rawMeta := strings.TrimSpace(profile.BioMeta); rawMeta != "" {
			var box wikipedia.ArtistInfobox
			if err := json.Unmarshal([]byte(rawMeta), &box); err == nil && !box.IsEmpty() {
				result.BioMeta = &box
			}
		}
		result.Stats = PublicDetailStats{
			AlbumCount:         detail.Stats.AlbumCount,
			TrackCount:         detail.Stats.TrackCount,
			PlayCount:          detail.Stats.PlayCount,
			FavoriteTrackCount: detail.Stats.FavoriteTrackCount,
		}
		for _, alias := range detail.Aliases {
			if alias.Status == model.ArtistAliasStatusConfirmed {
				trimmed := strings.TrimSpace(alias.AliasName)
				if trimmed != "" && !strings.EqualFold(trimmed, result.ArtistName) {
					result.Aliases = append(result.Aliases, trimmed)
				}
			}
		}
		for _, album := range detail.Albums {
			if album == nil {
				continue
			}
			result.Albums = append(
				result.Albums, PublicDetailAlbum{
					ID:                  album.ID,
					Name:                album.Name,
					NameSubtitle:        album.NameSubtitle,
					Artist:              album.Artist,
					ReleaseDate:         album.ReleaseDate,
					OriginalReleaseDate: album.OriginalReleaseDate,
					Genre:               album.Genre,
					ReleaseType:         album.ReleaseType,
					PlayCount:           album.PlayCount,
					CoverArtURL:         objectstorage.BuildPublicURL(album.CoverArtURL),
				},
			)
		}
		limit := min(len(detail.Tracks), publicDetailTopTracksLimit)
		for _, track := range detail.Tracks[:limit] {
			if track == nil {
				continue
			}
			result.TopTracks = append(
				result.TopTracks, PublicDetailTrack{
					ID:                track.ID,
					Artist:            track.Artist,
					Album:             track.Album,
					AlbumSubtitle:     track.AlbumSubtitle,
					Track:             track.Track,
					Duration:          track.Duration,
					PlayCount:         track.PlayCount,
					TrackNumber:       track.TrackNumber,
					DiscNumber:        track.DiscNumber,
					Genre:             track.Genre,
					IsAppleMusicFav:   track.IsAppleMusicFav,
					IsLastFmFav:       track.IsLastFmFav,
					IsListenBrainzFav: track.IsListenBrainzFav,
				},
			)
		}
		return result, nil
	}

	// 未建档艺术家：直接从曲库聚合基础专辑与热门曲目。
	albums, tracks, err := model.ListArtistCatalogByName(ctx, name, publicDetailTopTracksLimit)
	if err != nil {
		return nil, err
	}
	result.Stats.AlbumCount = int64(len(albums))
	result.Stats.TrackCount = int64(len(tracks))
	for _, album := range albums {
		if album == nil {
			continue
		}
		result.Albums = append(
			result.Albums, PublicDetailAlbum{
				ID:                  album.ID,
				Name:                album.Name,
				NameSubtitle:        album.NameSubtitle,
				Artist:              album.Artist,
				ReleaseDate:         album.ReleaseDate,
				OriginalReleaseDate: album.OriginalReleaseDate,
				Genre:               album.Genre,
				ReleaseType:         album.ReleaseType,
				PlayCount:           album.PlayCount,
				CoverArtURL:         objectstorage.BuildPublicURL(album.CoverArtURL),
			},
		)
	}
	for _, track := range tracks {
		if track == nil {
			continue
		}
		result.Stats.PlayCount += int64(track.PlayCount)
		if track.IsAppleMusicFav || track.IsLastFmFav || track.IsListenBrainzFav {
			result.Stats.FavoriteTrackCount++
		}
		if len(result.TopTracks) < publicDetailTopTracksLimit {
			result.TopTracks = append(
				result.TopTracks, PublicDetailTrack{
					ID:                track.ID,
					Artist:            track.Artist,
					Album:             track.Album,
					AlbumSubtitle:     track.AlbumSubtitle,
					Track:             track.Track,
					Duration:          track.Duration,
					PlayCount:         track.PlayCount,
					TrackNumber:       track.TrackNumber,
					DiscNumber:        track.DiscNumber,
					Genre:             track.Genre,
					IsAppleMusicFav:   track.IsAppleMusicFav,
					IsLastFmFav:       track.IsLastFmFav,
					IsListenBrainzFav: track.IsListenBrainzFav,
				},
			)
		}
	}
	return result, nil
}
