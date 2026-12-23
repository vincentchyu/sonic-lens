package track

import (
	"cmp"
	"context"
	"strings"

	"github.com/vincentchyu/sonic-lens/internal/model"
)

// ResolvedMBIDs 保存从播放元数据及深度维护表中补齐的 MusicBrainz ID。
type ResolvedMBIDs struct {
	RecordingMBID string
	ReleaseMBID   string
}

var (
	modelGetTrackAlbumByTrackID      = model.GetTrackAlbumByTrackID
	modelGetAlbumReleaseMBByAlbumID  = model.GetAlbumReleaseMBByAlbumID
	modelGetTrackAlbumByPositionOnly = func(ctx context.Context, albumID int64, trackNumber, discNumber int8) (*model.TrackAlbum, error) {
		return model.FindTrackAlbumByPositionTx(model.GetDB().WithContext(ctx), albumID, trackNumber, discNumber)
	}
)

// resolveScrobbleMBIDs 按优先级补齐 recording_mbid 与 release_mbid，查询失败静默降级返回空字符串。
func resolveScrobbleMBIDs(
	ctx context.Context,
	artist, album, albumSubtitle, trackName string,
	trackNumber, discNumber int8,
	inputMBID string,
	knownAlbumID int64,
) ResolvedMBIDs {
	resolved := ResolvedMBIDs{
		RecordingMBID: strings.TrimSpace(inputMBID),
	}

	albumID := knownAlbumID
	var trackID int64

	if model.GetDB() == nil {
		return resolved
	}

	if currentTrack, err := modelGetTrackByIdentityWithSubtitle(
		ctx, artist, album, albumSubtitle, trackName, trackNumber, discNumber,
	); err == nil && currentTrack != nil {
		trackID = currentTrack.ID
		resolved.RecordingMBID = cmp.Or(resolved.RecordingMBID, strings.TrimSpace(currentTrack.MusicBrainzID))
	}

	if albumID > 0 && trackNumber > 0 {
		if ta, err := modelGetTrackAlbumByPositionOnly(ctx, albumID, trackNumber, discNumber); err == nil && ta != nil {
			resolved.RecordingMBID = cmp.Or(resolved.RecordingMBID, strings.TrimSpace(ta.MusicBrainzRecordingID))
		}
	}

	if (resolved.RecordingMBID == "" || albumID <= 0) && trackID > 0 {
		if ta, err := modelGetTrackAlbumByTrackID(ctx, trackID); err == nil && ta != nil {
			resolved.RecordingMBID = cmp.Or(resolved.RecordingMBID, strings.TrimSpace(ta.MusicBrainzRecordingID))
			if albumID <= 0 {
				albumID = ta.AlbumID
			}
		}
	}

	if albumID > 0 {
		if rel, err := modelGetAlbumReleaseMBByAlbumID(ctx, albumID); err == nil && rel != nil {
			resolved.ReleaseMBID = strings.TrimSpace(rel.MBID)
		}
	}

	return resolved
}
