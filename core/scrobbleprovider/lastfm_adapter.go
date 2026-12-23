package scrobbleprovider

import (
	"context"
	"errors"

	"github.com/vincentchyu/sonic-lens/core/lastfm"
)

var (
	lastfmUpdateNowPlaying = lastfm.TrackUpdateNowPlaying
	lastfmPushScrobble     = lastfm.PushTrackScrobble
	lastfmPushScrobbles    = lastfm.PushTrackScrobbles
	lastfmIsFavorite       = lastfm.IsFavorite
	lastfmSetFavorite      = lastfm.SetFavorite
	lastfmExtendedAvail    = lastfm.IsExtendedAPIAvailable
)

// LastfmAdapter 将现有 core/lastfm 客户端适配为统一的 Provider 接口。
type LastfmAdapter struct{}

// NewLastfmAdapter 创建 Last.fm 适配器实例。
func NewLastfmAdapter() *LastfmAdapter {
	return &LastfmAdapter{}
}

// Name 返回平台标识 lastfm。
func (a *LastfmAdapter) Name() ProviderName {
	return ProviderLastFM
}

// Capabilities 返回 Last.fm 平台能力声明。
func (a *LastfmAdapter) Capabilities() Capabilities {
	return Capabilities{
		NowPlaying:              true,
		Scrobble:                true,
		BatchImport:             true,
		FavoriteRead:            true,
		FavoriteWrite:           true,
		RequiresMBIDForFavorite: false,
	}
}

// IsFavoriteAvailable 判断 Last.fm 收藏扩展接口当前是否未处于 Pro 冷却期。
func (a *LastfmAdapter) IsFavoriteAvailable() bool {
	return lastfmExtendedAvail()
}

// UpdateNowPlaying 向 Last.fm 上报正在播放曲目。
func (a *LastfmAdapter) UpdateNowPlaying(ctx context.Context, req TrackPayload) error {
	lfmReq := &lastfm.TrackUpdateNowPlayingReq{
		Artist:             req.Artist,
		AlbumArtist:        req.FallbackAlbumArtist(),
		Track:              req.Track,
		Album:              req.Album,
		TrackNumber:        req.TrackNumber,
		MusicBrainzTrackID: req.RecordingMBID,
		Duration:           req.DurationSec,
	}
	return lastfmUpdateNowPlaying(ctx, lfmReq)
}

// Scrobble 向 Last.fm 上报单条达标听歌记录。
func (a *LastfmAdapter) Scrobble(ctx context.Context, req TrackPayload) error {
	lfmReq := toLastfmScrobbleReq(req)
	_, err := lastfmPushScrobble(ctx, lfmReq)
	return err
}

// ScrobbleBatch 批量向 Last.fm 上报听歌记录。
func (a *LastfmAdapter) ScrobbleBatch(ctx context.Context, reqs []TrackPayload) error {
	if len(reqs) == 0 {
		return nil
	}
	batch := make([]*lastfm.PushTrackScrobbleReq, 0, len(reqs))
	for _, req := range reqs {
		batch = append(batch, toLastfmScrobbleReq(req))
	}
	_, err := lastfmPushScrobbles(ctx, batch)
	return err
}

// IsFavorite 查询曲目在 Last.fm 上的收藏态；遇到 Pro 限制时返回包装后的 ErrFavoriteUnsupported。
func (a *LastfmAdapter) IsFavorite(ctx context.Context, req TrackPayload) (bool, error) {
	fav, err := lastfmIsFavorite(ctx, req.Artist, req.Track)
	if err != nil {
		if lastfm.IsProRequiredError(err) {
			return false, errors.Join(ErrFavoriteUnsupported, err)
		}
		return false, err
	}
	return fav, nil
}

// SetFavorite 在 Last.fm 上设置收藏状态；遇到 Pro 限制时返回包装后的 ErrFavoriteUnsupported。
func (a *LastfmAdapter) SetFavorite(ctx context.Context, req TrackPayload, favorited bool) error {
	err := lastfmSetFavorite(ctx, req.Artist, req.Track, favorited)
	if err != nil {
		if lastfm.IsProRequiredError(err) {
			return errors.Join(ErrFavoriteUnsupported, err)
		}
		return err
	}
	return nil
}

func toLastfmScrobbleReq(req TrackPayload) *lastfm.PushTrackScrobbleReq {
	return &lastfm.PushTrackScrobbleReq{
		Artist:             req.Artist,
		AlbumArtist:        req.FallbackAlbumArtist(),
		Track:              req.Track,
		Album:              req.Album,
		TrackNumber:        req.TrackNumber,
		Timestamp:          req.PlayedAt.UTC().Unix(),
		MusicBrainzTrackID: req.RecordingMBID,
		Duration:           req.DurationSec,
	}
}
