package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAdminListAlbumsNeoDBFilter 覆盖 NeoDB 快速筛选三态（bound/unbound/marked）与瞬态回填字段。
// 三种绑定状态各建一张专辑：绑定未标记 / 绑定已标记 / 未绑定，验证 EXISTS 子查询筛选与批量回填互不串扰。
func TestAdminListAlbumsNeoDBFilter(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()
	ctx := t.Context()

	boundAlbum := &Album{Name: "Bound Unmarked", Artist: "Artist A"}
	markedAlbum := &Album{Name: "Bound Marked", Artist: "Artist B"}
	plainAlbum := &Album{Name: "Unbound", Artist: "Artist C"}
	for _, a := range []*Album{boundAlbum, markedAlbum, plainAlbum} {
		require.NoError(t, GetDB().Create(a).Error)
	}
	markedAt := time.Date(2026, 12, 28, 10, 30, 0, 0, time.UTC)
	require.NoError(t, GetDB().Create(&AlbumNeoDB{AlbumID: boundAlbum.ID, NeoDBUUID: "uuid-bound", Title: "Bound Unmarked"}).Error)
	require.NoError(t, GetDB().Create(&AlbumNeoDB{AlbumID: markedAlbum.ID, NeoDBUUID: "uuid-marked", Title: "Bound Marked", ListenedMarkedAt: &markedAt}).Error)

	byID := func(rows []*Album) map[int64]*Album {
		m := make(map[int64]*Album, len(rows))
		for _, r := range rows {
			m[r.ID] = r
		}
		return m
	}

	// 无筛选：三张全返回，瞬态字段三态正确。
	rows, total, err := AdminListAlbums(ctx, AdminAlbumFilter{Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	m := byID(rows)
	assert.True(t, m[boundAlbum.ID].NeoDBBound)
	assert.Nil(t, m[boundAlbum.ID].NeoDBListenedMarkedAt)
	assert.True(t, m[markedAlbum.ID].NeoDBBound)
	require.NotNil(t, m[markedAlbum.ID].NeoDBListenedMarkedAt)
	assert.True(t, m[markedAlbum.ID].NeoDBListenedMarkedAt.Equal(markedAt))
	assert.False(t, m[plainAlbum.ID].NeoDBBound)
	assert.Nil(t, m[plainAlbum.ID].NeoDBListenedMarkedAt)

	// bound：绑定未标记 + 绑定已标记，共 2 张。
	rows, total, err = AdminListAlbums(ctx, AdminAlbumFilter{NeoDBFilter: "bound", Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	assert.Len(t, rows, 2)
	for _, r := range rows {
		assert.True(t, r.NeoDBBound, "筛选 bound 命中的行必须已绑定")
	}

	// unbound：仅未绑定 1 张，且瞬态字段为零值。
	rows, total, err = AdminListAlbums(ctx, AdminAlbumFilter{NeoDBFilter: "unbound", Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, rows, 1)
	assert.Equal(t, plainAlbum.ID, rows[0].ID)
	assert.False(t, rows[0].NeoDBBound)
	assert.Nil(t, rows[0].NeoDBListenedMarkedAt)

	// marked：仅本地 listened_marked_at 非空的 1 张。
	rows, total, err = AdminListAlbums(ctx, AdminAlbumFilter{NeoDBFilter: "marked", Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, rows, 1)
	assert.Equal(t, markedAlbum.ID, rows[0].ID)
	assert.True(t, rows[0].NeoDBBound)
	require.NotNil(t, rows[0].NeoDBListenedMarkedAt)

	// unmarked：仅已绑定但未标记的 1 张（绑定未标记态）。
	rows, total, err = AdminListAlbums(ctx, AdminAlbumFilter{NeoDBFilter: "unmarked", Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, rows, 1)
	assert.Equal(t, boundAlbum.ID, rows[0].ID)
	assert.True(t, rows[0].NeoDBBound)
	assert.Nil(t, rows[0].NeoDBListenedMarkedAt)

	// 非法值忽略筛选，等价于无筛选。
	rows, total, err = AdminListAlbums(ctx, AdminAlbumFilter{NeoDBFilter: "bogus", Limit: 50})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Len(t, rows, 3)
}
