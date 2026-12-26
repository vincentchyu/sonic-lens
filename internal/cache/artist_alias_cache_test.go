package cache

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func TestArtistAliasCacheHotResolveAndScope(t *testing.T) {
	c := GetArtistAliasCache()
	defer c.ReplaceSnapshot(nil)

	c.ReplaceSnapshot([]model.ArtistAlias{
		{
			AliasName:     "艾芙琳·布荷许",
			CanonicalName: "Évelyne Brochu",
			Scope:         model.ArtistAliasScopeBoth,
			Status:        model.ArtistAliasStatusConfirmed,
		},
		{
			AliasName:     "Hikaru Utada",
			CanonicalName: "宇多田ヒカル",
			Scope:         model.ArtistAliasScopeBoth,
			Status:        model.ArtistAliasStatusConfirmed,
		},
		{
			AliasName:     "Solo Album Artist",
			CanonicalName: "Main Artist",
			Scope:         model.ArtistAliasScopeAlbumArtist,
			Status:        model.ArtistAliasStatusConfirmed,
		},
		{
			AliasName:     "Pending Alias",
			CanonicalName: "Should Not Apply",
			Scope:         model.ArtistAliasScopeBoth,
			Status:        model.ArtistAliasStatusPending,
		},
		{
			AliasName:     "平井坚",
			CanonicalName: "平井堅",
			Scope:         model.ArtistAliasScopeBoth,
			Status:        model.ArtistAliasStatusConfirmed,
		},
	})

	// 繁体输入自动命中简体键
	require.Equal(t, "Évelyne Brochu", common.NormalizeArtist("艾芙琳·布荷許"))
	require.Equal(t, "Évelyne Brochu", common.NormalizeAlbumArtist("艾芙琳·布荷許"))

	// 大小写不敏感匹配
	require.Equal(t, "宇多田ヒカル", common.NormalizeArtist("hikaru utada"))

	// 命中规范名后保留日文汉字原样，不再二次转简体
	require.Equal(t, "平井堅", common.NormalizeArtist("平井坚"))
	require.Equal(t, "平井堅", common.NormalizeAlbumArtist("平井坚"))

	// album_artist 作用域隔离
	require.Equal(t, "Solo Album Artist", common.NormalizeArtist("Solo Album Artist"))
	require.Equal(t, "Main Artist", common.NormalizeAlbumArtist("Solo Album Artist"))

	// pending 状态不生效
	require.Equal(t, "Pending Alias", common.NormalizeArtist("Pending Alias"))
}
