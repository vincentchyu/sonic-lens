package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAdminGetArtistProfileDetailAndFindByName(t *testing.T) {
	cleanup := setupAdminTestSchema(t)
	defer cleanup()
	ctx := t.Context()

	db := GetDB()
	require.NoError(t, db.Exec(`
		CREATE TABLE IF NOT EXISTS artist_profile (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist_name TEXT NOT NULL UNIQUE,
			normalized_artist_key TEXT NOT NULL UNIQUE,
			artist_mbid TEXT DEFAULT '',
			avatar_url TEXT DEFAULT '',
			avatar_mime TEXT DEFAULT '',
			avatar_object_key TEXT DEFAULT '',
			avatar_source_meta TEXT DEFAULT '',
			bio TEXT DEFAULT '',
			bio_source TEXT DEFAULT '',
			bio_source_url TEXT DEFAULT '',
			bio_updated_at DATETIME DEFAULT NULL,
			bio_meta TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS artist_alias (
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
	`).Error)
	profile := &ArtistProfile{
		ArtistName:          "万能青年旅店",
		NormalizedArtistKey: NormalizeArtistProfileKey("万能青年旅店"),
		ArtistMBID:          "mb-wanqing",
		AvatarURL:           "/artist/v1/originals/abc",
		AvatarMime:          "image/jpeg",
		AvatarObjectKey:     "artist/v1/originals/abc",
		AvatarSourceMeta:    `{"source":"deezer"}`,
	}
	require.NoError(t, db.Create(profile).Error)

	// 已确认别名 & 待确认别名
	require.NoError(t, db.Create(&ArtistAlias{
		AliasName:          "Omnipotent Youth Society",
		NormalizedAliasKey: NormalizeArtistAliasKey("Omnipotent Youth Society"),
		CanonicalName:      "万能青年旅店",
		Scope:              ArtistAliasScopeBoth,
		ArtistMBID:         "mb-wanqing",
		Source:             ArtistAliasSourceMusicBrainz,
		Status:             ArtistAliasStatusConfirmed,
	}).Error)
	require.NoError(t, db.Create(&ArtistAlias{
		AliasName:          "萬能青年旅店",
		NormalizedAliasKey: NormalizeArtistAliasKey("萬能青年旅店"),
		CanonicalName:      "万能青年旅店",
		Scope:              ArtistAliasScopeBoth,
		Source:             ArtistAliasSourceLibraryHint,
		Status:             ArtistAliasStatusPending,
	}).Error)

	// 专辑 & 曲目（分别使用规范名和已确认别名）
	require.NoError(t, db.Create(&Album{Name: "冀西南林路行", Artist: "万能青年旅店", PlayCount: 50}).Error)
	require.NoError(t, db.Create(&Album{Name: "Omnipotent Live", Artist: "Omnipotent Youth Society", PlayCount: 10}).Error)

	require.NoError(t, db.Create(&Track{Artist: "万能青年旅店", Album: "冀西南林路行", Track: "泥河", PlayCount: 30, IsAppleMusicFav: true}).Error)
	require.NoError(t, db.Create(&Track{Artist: "Omnipotent Youth Society", Album: "Omnipotent Live", Track: "秦皇岛", PlayCount: 15}).Error)

	// 播放流水
	now := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, db.Create(&TrackPlayRecord{Artist: "万能青年旅店", Album: "冀西南林路行", Track: "泥河", PlayTime: now}).Error)

	// 按已确认别名反查档案
	found, err := AdminFindArtistProfileByName(ctx, "Omnipotent Youth Society")
	require.NoError(t, err)
	require.Equal(t, profile.ID, found.ID)

	// 全量详情聚合
	detail, err := AdminGetArtistProfileDetail(ctx, profile.ID)
	require.NoError(t, err)
	require.Equal(t, profile.ID, detail.Profile.ID)
	require.Equal(t, int64(2), detail.Stats.AliasCount)
	require.Equal(t, int64(1), detail.Stats.ConfirmedAliases)
	require.Equal(t, int64(2), detail.Stats.AlbumCount)
	require.Equal(t, int64(2), detail.Stats.TrackCount)
	require.Equal(t, int64(45), detail.Stats.PlayCount)
	require.Equal(t, int64(1), detail.Stats.FavoriteTrackCount)
	require.Equal(t, int64(1), detail.Stats.PlayRecordCount)
	require.Len(t, detail.Aliases, 2)
	require.Equal(t, ArtistAliasStatusConfirmed, detail.Aliases[0].Status)
	require.Len(t, detail.Albums, 2)
	require.Len(t, detail.Tracks, 2)
	require.Len(t, detail.PlayRecords, 1)
}
