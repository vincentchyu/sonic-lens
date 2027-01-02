package scrobbler

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/applemusic"
	"github.com/vincentchyu/sonic-lens/core/audirvana"
	"github.com/vincentchyu/sonic-lens/core/exec"
)

func TestAppleMusicTrackInfoWrapperGetAlbumArtistPrefersAlbumArtist(t *testing.T) {
	wrapper := &AppleMusicTrackInfoWrapper{
		TrackInfo: &applemusic.TrackInfo{
			TrackBase: applemusic.TrackBase{
				Artist:      "Track Artist",
				AlbumArtist: "Album Artist",
			},
		},
	}

	require.Equal(t, "Album Artist", wrapper.GetAlbumArtist())
}

func TestAppleMusicTrackInfoWrapperGetAlbumArtistFallsBackToArtist(t *testing.T) {
	wrapper := &AppleMusicTrackInfoWrapper{
		TrackInfo: &applemusic.TrackInfo{
			TrackBase: applemusic.TrackBase{
				Artist:      "Track Artist",
				AlbumArtist: "",
			},
		},
	}

	require.Equal(t, "Track Artist", wrapper.GetAlbumArtist())
}

func TestAudirvanaTrackInfoWrapperGetAlbumArtistPrefersMetadataAlbumArtist(t *testing.T) {
	wrapper := &AudirvanaTrackInfoWrapper{
		TrackInfo: &audirvana.TrackInfo{
			TrackBase: audirvana.TrackBase{
				Artist: "Track Artist",
			},
		},
	}
	wrapper.MataDataHandle = exec.ExiftoolInfo{
		"Artist":      "Track Artist",
		"AlbumArtist": "Album Artist",
	}

	require.Equal(t, "Album Artist", wrapper.GetAlbumArtist())
}

func TestAudirvanaTrackInfoWrapperGetAlbumArtistFallsBackToTrackArtist(t *testing.T) {
	wrapper := &AudirvanaTrackInfoWrapper{
		TrackInfo: &audirvana.TrackInfo{
			TrackBase: audirvana.TrackBase{
				Artist: "Track Artist",
			},
		},
	}
	wrapper.MataDataHandle = exec.ExiftoolInfo{
		"Artist": "Track Artist",
	}

	require.Equal(t, "Track Artist", wrapper.GetAlbumArtist())
}

func TestAudirvanaTrackInfoWrapperGetBundleID(t *testing.T) {
	t.Run(
		"Audirvana Studio 默认 BundleID", func(t *testing.T) {
			wrapper := &AudirvanaTrackInfoWrapper{
				TrackInfo: &audirvana.TrackInfo{
					TrackBase: audirvana.TrackBase{
						AppName: common.AppAudirvanaStudio,
					},
				},
			}
			require.Equal(t, common.BundleIDAudirvanaStudio, wrapper.GetBundleID())
		},
	)

	t.Run(
		"Audirvana Origin 默认 BundleID", func(t *testing.T) {
			wrapper := &AudirvanaTrackInfoWrapper{
				TrackInfo: &audirvana.TrackInfo{
					TrackBase: audirvana.TrackBase{
						AppName: common.AppAudirvanaOrigin,
					},
				},
			}
			require.Equal(t, common.BundleIDAudirvanaOrigin, wrapper.GetBundleID())
		},
	)

	t.Run(
		"元数据自带 BundleID 优先", func(t *testing.T) {
			wrapper := &AudirvanaTrackInfoWrapper{
				TrackInfo: &audirvana.TrackInfo{
					TrackBase: audirvana.TrackBase{
						AppName: common.AppAudirvanaStudio,
					},
				},
			}
			wrapper.MataDataHandle = exec.ExiftoolInfo{
				"BundleID": "com.custom.bundle",
			}
			require.Equal(t, "com.custom.bundle", wrapper.GetBundleID())
		},
	)
}

func TestAudirvanaTrackInfoWrapperPopulateAlbumMetadata(t *testing.T) {
	t.Run(
		"单碟透传完整专辑字段与 disc_infos", func(t *testing.T) {
			wrapper := &AudirvanaTrackInfoWrapper{
				TrackInfo: &audirvana.TrackInfo{
					TrackBase: audirvana.TrackBase{AppName: common.AppAudirvanaStudio},
				},
			}
			wrapper.MataDataHandle = exec.ExiftoolInfo{
				"Releasecountry": "TW",
				"Releasestatus":  "official",
				"Barcode":        float64(4717480920150),
				"Releasetype":    "album",
				"Totaldiscs":     float64(1),
				"Totaltracks":    float64(8),
			}
			checker := &BasePlayerChecker{source: common.PlayerAudirvana}
			metadata := checker.buildTrackMetadata(wrapper)
			require.Equal(t, "TW", metadata.ReleaseCountry)
			require.Equal(t, "official", metadata.ReleaseStatus)
			require.Equal(t, "4717480920150", metadata.Barcode)
			require.Equal(t, "album", metadata.ReleaseType)
			require.Equal(t, 1, metadata.TotalDiscs)
			require.Equal(t, `{"1":8}`, metadata.DiscInfos)
		},
	)

	t.Run(
		"多碟不误写 disc_infos", func(t *testing.T) {
			wrapper := &AudirvanaTrackInfoWrapper{
				TrackInfo: &audirvana.TrackInfo{
					TrackBase: audirvana.TrackBase{AppName: common.AppAudirvanaStudio},
				},
			}
			wrapper.MataDataHandle = exec.ExiftoolInfo{
				"Totaldiscs":  float64(2),
				"Totaltracks": float64(16),
			}
			checker := &BasePlayerChecker{source: common.PlayerAudirvana}
			metadata := checker.buildTrackMetadata(wrapper)
			require.Equal(t, 2, metadata.TotalDiscs)
			require.Empty(t, metadata.DiscInfos)
		},
	)
}

func TestPlayerWrappersNormalizeTraditionalArtistCustomFit(t *testing.T) {
	common.RegisterArtistAliasResolver(
		func(normalizedKey string, isAlbumArtist bool) (string, bool) {
			if normalizedKey == "艾芙琳·布荷许" {
				return "Évelyne Brochu", true
			}
			return "", false
		},
	)
	t.Cleanup(func() { common.RegisterArtistAliasResolver(nil) })

	t.Run(
		"AppleMusic繁体艺术家命中简体映射", func(t *testing.T) {
			wrapper := &AppleMusicTrackInfoWrapper{
				TrackInfo: &applemusic.TrackInfo{
					TrackBase: applemusic.TrackBase{
						Artist: "艾芙琳·布荷許",
					},
				},
			}
			require.Equal(t, "Évelyne Brochu", wrapper.GetArtist())
			require.Equal(t, "Évelyne Brochu", wrapper.GetAlbumArtist())
		},
	)

	t.Run(
		"Audirvana繁体艺术家与专辑艺术家命中简体映射", func(t *testing.T) {
			wrapper := &AudirvanaTrackInfoWrapper{
				TrackInfo: &audirvana.TrackInfo{
					TrackBase: audirvana.TrackBase{
						Artist: "艾芙琳·布荷許",
					},
				},
			}
			wrapper.MataDataHandle = exec.ExiftoolInfo{
				"Artist": "艾芙琳·布荷許",
			}
			require.Equal(t, "Évelyne Brochu", wrapper.GetArtist())
			require.Equal(t, "Évelyne Brochu", wrapper.GetAlbumArtist())
		},
	)

	t.Run(
		"MediaControl逗号多歌手截断后繁体命中简体映射", func(t *testing.T) {
			wrapper := &MediaControlTrackInfoWrapper{
				MediaControlNowPlayingInfo: &exec.MediaControlNowPlayingInfo{
					Artist: "艾芙琳·布荷許, Other Artist",
				},
			}
			require.Equal(t, "Évelyne Brochu", wrapper.GetArtist())
			require.Equal(t, "Évelyne Brochu", wrapper.GetAlbumArtist())
		},
	)
}

func TestAppleMusicWrapperResolvesAlbumAlias(t *testing.T) {
	common.RegisterAlbumAliasResolver(
		func(normalizedArtistKey, normalizedAliasTitle string) (common.AlbumAliasResolution, bool) {
			if normalizedArtistKey == "michael jackson" && normalizedAliasTitle == common.NormalizeAlbumAliasTitleKey("他的歷史:昨日、今日、明日 第一輯 (套裝)") {
				return common.AlbumAliasResolution{
					AlbumID:        4930,
					CanonicalTitle: "HIStory: Past, Present and Future, Book I",
				}, true
			}
			return common.AlbumAliasResolution{}, false
		},
	)
	t.Cleanup(func() { common.RegisterAlbumAliasResolver(nil) })

	wrapper := &AppleMusicTrackInfoWrapper{
		TrackInfo: &applemusic.TrackInfo{
			TrackBase: applemusic.TrackBase{
				Artist: "Michael Jackson",
				Album:  "他的歷史:昨日、今日、明日 第一輯(套裝)",
			},
		},
	}
	// GetAlbum() 保留清洗后的原报，确保 track_play_records.album 忠实记录播放事实源 (SST)。
	require.Equal(t, "他的历史:昨日、今日、明日 第一辑(套装)", wrapper.GetAlbum())

	// NowPlaying 展示、封面解析与曲库查询通过 resolveDisplayAlbumForPlayerInfo 解析为规范英文名。
	displayAlbum, albumID := resolveDisplayAlbumForPlayerInfo(wrapper)
	require.Equal(t, "HIStory: Past, Present and Future, Book I", displayAlbum)
	require.Equal(t, int64(4930), albumID)
}
