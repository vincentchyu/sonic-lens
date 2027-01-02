package cache

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func TestAlbumAliasCacheResolve(t *testing.T) {
	c := NewAlbumAliasCache()
	c.ReplaceSnapshot(
		[]model.AlbumAlias{
			{
				AlbumID:              4930,
				AliasTitle:           "他的歷史:昨日、今日、明日 第一輯 (套裝)",
				NormalizedArtistKey:  "michael jackson",
				NormalizedAliasTitle: common.NormalizeAlbumAliasTitleKey("他的歷史:昨日、今日、明日 第一輯 (套裝)"),
				CanonicalTitle:       "HIStory: Past, Present and Future, Book I",
				Status:               model.AlbumAliasStatusConfirmed,
			},
			{
				AlbumID:              9999,
				AliasTitle:           "待确认专辑",
				NormalizedArtistKey:  "michael jackson",
				NormalizedAliasTitle: "待确认专辑",
				Status:               model.AlbumAliasStatusPending,
			},
		},
	)

	common.RegisterAlbumAliasResolver(c.Resolve)
	t.Cleanup(
		func() {
			common.RegisterAlbumAliasResolver(globalAlbumAliasCache.Resolve)
		},
	)

	res, ok := common.ResolveAlbumAlias("Michael Jackson", "他的历史:昨日、今日、明日 第一辑 (套装)")
	require.True(t, ok)
	require.Equal(t, int64(4930), res.AlbumID)
	require.Equal(t, "HIStory: Past, Present and Future, Book I", res.CanonicalTitle)

	_, ok = common.ResolveAlbumAlias("Michael Jackson", "待确认专辑")
	require.False(t, ok)
}
