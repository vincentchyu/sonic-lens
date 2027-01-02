package scrobbler

import (
	"cmp"
	"strings"

	"github.com/vincentchyu/sonic-lens/common"
)

func preferredAlbumArtist(albumArtist, artist string) string {
	return cmp.Or(common.NormalizeAlbumArtist(albumArtist), common.NormalizeAlbumArtist(artist))
}

// resolveDisplayAlbumForPlayerInfo 仅用于 NowPlaying 展示、封面解析与曲库查询；
// 绝不改写落库到 track_play_records.album 的原始上报快照。
func resolveDisplayAlbumForPlayerInfo(playerInfo common.PlayerInfoHandler) (canonicalAlbum string, aliasAlbumID int64) {
	if playerInfo == nil {
		return "", 0
	}
	rawAlbum := strings.TrimSpace(playerInfo.GetAlbum())
	if rawAlbum == "" {
		return "", 0
	}
	owner := preferredAlbumArtist(playerInfo.GetAlbumArtist(), playerInfo.GetArtist())
	if owner == "" {
		return rawAlbum, 0
	}
	if res, ok := common.ResolveAlbumAlias(owner, rawAlbum); ok && res.CanonicalTitle != "" {
		return res.CanonicalTitle, res.AlbumID
	}
	return rawAlbum, 0
}
