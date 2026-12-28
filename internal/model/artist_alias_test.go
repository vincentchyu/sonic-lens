package model

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupArtistAliasTestDB(t *testing.T) (*gorm.DB, func()) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`
		CREATE TABLE artist_alias (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			alias_name TEXT NOT NULL,
			normalized_alias_key TEXT NOT NULL UNIQUE,
			canonical_name TEXT NOT NULL,
			scope TEXT NOT NULL DEFAULT 'both',
			artist_mbid TEXT DEFAULT '',
			source TEXT NOT NULL DEFAULT 'manual',
			status TEXT NOT NULL DEFAULT 'confirmed',
			sample_album TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			artist TEXT NOT NULL,
			sync_status INTEGER DEFAULT 0
		);
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			merged_into_track_id INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			track_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1
		);
	`).Error)

	origDB := GlobalDBForMysql
	GlobalDBForMysql = db
	return db, func() { GlobalDBForMysql = origDB }
}

func TestArtistAliasCRUDAndSeed(t *testing.T) {
	_, cleanup := setupArtistAliasTestDB(t)
	defer cleanup()
	ctx := t.Context()

	// 1. 幂等种子写入
	require.NoError(t, SeedArtistAliasesIfAbsent(ctx, []ArtistAlias{
		{AliasName: "艾芙琳·布荷许", CanonicalName: "Évelyne Brochu", Scope: ArtistAliasScopeBoth},
	}))
	// 二次种子不覆盖用户已改动的规则
	created, err := UpsertArtistAlias(ctx, &ArtistAlias{
		AliasName:     "艾芙琳·布荷許", // 繁体与简体归一化后同一键
		CanonicalName: "Evelyne Brochu Custom",
		Scope:         ArtistAliasScopeBoth,
		Status:        ArtistAliasStatusConfirmed,
	})
	require.NoError(t, err)
	require.NoError(t, SeedArtistAliasesIfAbsent(ctx, []ArtistAlias{
		{AliasName: "艾芙琳·布荷许", CanonicalName: "Évelyne Brochu", Scope: ArtistAliasScopeBoth},
	}))
	items, total, err := ListArtistAliases(ctx, "", "", 20, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "Evelyne Brochu Custom", items[0].CanonicalName)

	// 2. 更新与删除
	updated, err := UpdateArtistAlias(ctx, created.ID, map[string]any{
		"canonical_name": "Évelyne Brochu",
		"scope":          ArtistAliasScopeArtist,
	})
	require.NoError(t, err)
	require.Equal(t, "Évelyne Brochu", updated.CanonicalName)
	require.Equal(t, ArtistAliasScopeArtist, updated.Scope)

	require.NoError(t, DeleteArtistAlias(ctx, created.ID))
	_, total, err = ListArtistAliases(ctx, "", "", 20, 0)
	require.NoError(t, err)
	require.Equal(t, int64(0), total)
}

func TestUpsertPendingArtistAliasHintRespectsManualDecision(t *testing.T) {
	_, cleanup := setupArtistAliasTestDB(t)
	defer cleanup()
	ctx := t.Context()

	// 1. 首次写入 pending 候选
	require.NoError(t, UpsertPendingArtistAliasHint(ctx, "艾芙琳·布荷許", "Évelyne Brochu", "Objets perdus"))
	cnt, err := CountPendingArtistAliases(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(1), cnt)

	// 2. 人工忽略后，再次触发 hint 不得覆盖为 pending
	items, _, err := ListArtistAliases(ctx, ArtistAliasStatusPending, "", 10, 0)
	require.NoError(t, err)
	require.Len(t, items, 1)
	_, err = UpdateArtistAlias(ctx, items[0].ID, map[string]any{"status": ArtistAliasStatusIgnored})
	require.NoError(t, err)

	require.NoError(t, UpsertPendingArtistAliasHint(ctx, "艾芙琳·布荷许", "Évelyne Brochu", "Another Album"))
	cnt, err = CountPendingArtistAliases(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(0), cnt)
}

func TestFindUniqueAuthoritativeTrackByAlbumAndTrackTx(t *testing.T) {
	db, cleanup := setupArtistAliasTestDB(t)
	defer cleanup()

	// 专辑 1：已深度归因 (sync_status=3)，唯一命中
	require.NoError(t, db.Exec(`INSERT INTO album (id, name, artist, sync_status) VALUES (1, 'Objets perdus', 'Évelyne Brochu', 3)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO track (id, artist, album, track, track_number, disc_number) VALUES (10, 'Évelyne Brochu', 'Objets perdus', 'Maintenant ou jamais', 1, 1)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO track_album (album_id, track_id, track_number, disc_number) VALUES (1, 10, 1, 1)`).Error)

	matched, err := FindUniqueAuthoritativeTrackByAlbumAndTrackTx(db, "Objets perdus", "Maintenant ou jamais", 1, 1)
	require.NoError(t, err)
	require.NotNil(t, matched)
	require.Equal(t, int64(10), matched.ID)
	require.Equal(t, "Évelyne Brochu", matched.Artist)

	// 专辑 2：未深度归因 (sync_status=1)，不应命中
	require.NoError(t, db.Exec(`INSERT INTO album (id, name, artist, sync_status) VALUES (2, 'Unverified Album', 'Someone', 1)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO track (id, artist, album, track, track_number, disc_number) VALUES (20, 'Someone', 'Unverified Album', 'Song A', 1, 1)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO track_album (album_id, track_id, track_number, disc_number) VALUES (2, 20, 1, 1)`).Error)

	matched, err = FindUniqueAuthoritativeTrackByAlbumAndTrackTx(db, "Unverified Album", "Song A", 1, 1)
	require.NoError(t, err)
	require.Nil(t, matched)

	// 专辑 3 & 4：同名已归因专辑多条命中，应返回 nil 防止误判
	require.NoError(t, db.Exec(`INSERT INTO album (id, name, artist, sync_status) VALUES (3, 'Greatest Hits', 'Artist A', 3), (4, 'Greatest Hits', 'Artist B', 3)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO track (id, artist, album, track, track_number, disc_number) VALUES (30, 'Artist A', 'Greatest Hits', 'Intro', 1, 1), (40, 'Artist B', 'Greatest Hits', 'Intro', 1, 1)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO track_album (album_id, track_id, track_number, disc_number) VALUES (3, 30, 1, 1), (4, 40, 1, 1)`).Error)

	matched, err = FindUniqueAuthoritativeTrackByAlbumAndTrackTx(db, "Greatest Hits", "Intro", 1, 1)
	require.NoError(t, err)
	require.Nil(t, matched)
}
