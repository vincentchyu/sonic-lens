package scrobbler

import (
	"cmp"

	"github.com/vincentchyu/sonic-lens/common"
)

func preferredAlbumArtist(albumArtist, artist string) string {
	return cmp.Or(common.NormalizeAlbumArtist(albumArtist), common.NormalizeAlbumArtist(artist))
}
