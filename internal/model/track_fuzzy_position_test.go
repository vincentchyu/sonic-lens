package model

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestFindTrackByFuzzyIdentityTx_RomanizedTitleByAuthoritativePositionAndDuration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(
		t, db.Exec(
			`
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
			duration INTEGER DEFAULT 0,
			merged_into_track_id INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			track_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			mb_recording_id TEXT DEFAULT ''
		);
		CREATE TABLE album_release_mb (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			album_id INTEGER NOT NULL,
			release_mb_id INTEGER DEFAULT 0,
			mbid TEXT DEFAULT '',
			confirmed INTEGER DEFAULT 0
		);
	`,
		).Error,
	)

	// 已深度归因专辑（sync_status=3）
	require.NoError(
		t, db.Exec(`INSERT INTO album (id, name, artist, sync_status) VALUES (1, 'Ken''s Bar III', '平井堅', 3)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, track_number, disc_number, duration) VALUES (10, '平井堅', 'Ken''s Bar III', '家族になろうよ', 3, 1, 310)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_album (album_id, track_id, track_number, disc_number) VALUES (1, 10, 3, 1)`).Error,
	)

	// 未深度归因专辑（sync_status=1）
	require.NoError(
		t, db.Exec(`INSERT INTO album (id, name, artist, sync_status) VALUES (2, 'Unverified Bar', '平井堅', 1)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track (id, artist, album, track, track_number, disc_number, duration) VALUES (20, '平井堅', 'Unverified Bar', '順子', 4, 1, 237)`).Error,
	)
	require.NoError(
		t,
		db.Exec(`INSERT INTO track_album (album_id, track_id, track_number, disc_number) VALUES (2, 20, 4, 1)`).Error,
	)

	t.Run(
		"权威专辑_物理位置唯一且时长误差<=3s命中", func(t *testing.T) {
			matched, err := findTrackByFuzzyIdentityTx(
				db, TrackIdentity{
					Artist:      "平井堅",
					Album:       "Ken's Bar III",
					Track:       "Kazokuninarouyo",
					TrackNumber: 3,
					DiscNumber:  1,
				}, 311,
			)
			require.NoError(t, err)
			require.NotNil(t, matched)
			require.Equal(t, int64(10), matched.ID)
			require.Equal(t, "家族になろうよ", matched.Track)
		},
	)

	t.Run(
		"时长误差>3s不误命中", func(t *testing.T) {
			matched, err := findTrackByFuzzyIdentityTx(
				db, TrackIdentity{
					Artist:      "平井堅",
					Album:       "Ken's Bar III",
					Track:       "Kazokuninarouyo",
					TrackNumber: 3,
					DiscNumber:  1,
				}, 320,
			)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			require.Nil(t, matched)
		},
	)

	t.Run(
		"非权威专辑不跨标题认领", func(t *testing.T) {
			matched, err := findTrackByFuzzyIdentityTx(
				db, TrackIdentity{
					Artist:      "平井堅",
					Album:       "Unverified Bar",
					Track:       "Jyunko",
					TrackNumber: 4,
					DiscNumber:  1,
				}, 237,
			)
			require.ErrorIs(t, err, gorm.ErrRecordNotFound)
			require.Nil(t, matched)
		},
	)
}

func TestHydrateResolvedTrackNames(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			track TEXT NOT NULL,
			merged_into_track_id INTEGER NOT NULL DEFAULT 0
		);
		INSERT INTO track (id, artist, track) VALUES (6613, '平井堅', 'いとしのエリー');
	`,
		).Error,
	)

	origDB := GlobalDBForMysql
	GlobalDBForMysql = db
	defer func() { GlobalDBForMysql = origDB }()

	ctx := t.Context()

	// Admin 列表模式：保留原始上报值，仅填充 resolved_* 展示字段
	adminRows := []*TrackPlayRecord{
		{ID: 11432, Artist: "平井坚", Track: "Ellie My Love", ResolvedTrackID: 6613},
	}
	hydrateResolvedTrackNames(ctx, adminRows, false)
	require.Equal(t, "Ellie My Love", adminRows[0].Track)
	require.Equal(t, "いとしのエリー", adminRows[0].ResolvedTrack)
	require.Equal(t, "平井堅", adminRows[0].ResolvedArtist)

	// 最近播放模式：直接替换为规范名供客户端展示
	recentRows := []*TrackPlayRecord{
		{ID: 11432, Artist: "平井坚", Track: "Ellie My Love", ResolvedTrackID: 6613},
	}
	hydrateResolvedTrackNames(ctx, recentRows, true)
	require.Equal(t, "いとしのエリー", recentRows[0].Track)
	require.Equal(t, "平井堅", recentRows[0].Artist)
	require.Equal(t, "いとしのエリー", recentRows[0].ResolvedTrack)
}

func TestGetOrCreateCuratedTrackByIdentityTxPreservesOriginalScript(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav INTEGER DEFAULT 0,
			is_last_fm_fav INTEGER DEFAULT 0,
			is_listenbrainz_fav INTEGER DEFAULT 0,
			version INTEGER DEFAULT 1,
			album_artist TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			composer TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			source TEXT DEFAULT '',
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			merged_into_track_id INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL
		);
		CREATE TABLE track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL
		);
	`,
		).Error,
	)

	created, err := GetOrCreateCuratedTrackByIdentityTx(
		db, &Track{
			Artist:      "平井堅",
			AlbumArtist: "平井堅",
			Album:       "THE STILL LIFE",
			Track:       "驚異の凡才",
			TrackNumber: 8,
			DiscNumber:  1,
			Source:      "PendingAlbumWorkItem",
		},
	)
	require.NoError(t, err)
	require.Equal(t, "平井堅", created.Artist)
	require.Equal(t, "平井堅", created.AlbumArtist)
	require.Equal(t, "驚異の凡才", created.Track)

	// 无假名的纯繁体/日文汉字曲名在审核落库时同样原样保留
	created2, err := GetOrCreateCuratedTrackByIdentityTx(
		db, &Track{
			Artist:      "平井堅",
			AlbumArtist: "平井堅",
			Album:       "Ken's Bar III",
			Track:       "順子",
			TrackNumber: 4,
			DiscNumber:  1,
			Source:      "PendingAlbumWorkItem",
		},
	)
	require.NoError(t, err)
	require.Equal(t, "平井堅", created2.Artist)
	require.Equal(t, "順子", created2.Track)
}

func TestGetTrackByIdentityPreventsCrossDiscCollision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:track_cross_disc_collision?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(
		t, db.Exec(
			`
		CREATE TABLE track (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			track TEXT NOT NULL,
			album_artist TEXT DEFAULT '',
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			duration INTEGER DEFAULT 0,
			genre TEXT DEFAULT '',
			composer TEXT DEFAULT '',
			release_date TEXT DEFAULT '',
			music_brainz_id TEXT DEFAULT '',
			source TEXT DEFAULT '',
			bundle_id TEXT DEFAULT '',
			unique_id TEXT DEFAULT '',
			play_count INTEGER DEFAULT 0,
			is_apple_music_fav BOOLEAN DEFAULT 0,
			is_last_fm_fav BOOLEAN DEFAULT 0,
			is_listenbrainz_fav BOOLEAN DEFAULT 0,
			version INTEGER DEFAULT 1,
			merged_into_track_id INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER NOT NULL,
			album_id INTEGER NOT NULL,
			track_number INTEGER DEFAULT 0,
			disc_number INTEGER DEFAULT 1,
			track TEXT DEFAULT '',
			mb_recording_id TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE album (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			sync_status INTEGER DEFAULT 0
		);
		CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE track_insight (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL
		);
		CREATE TABLE track_lyrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id INTEGER DEFAULT 0,
			artist TEXT NOT NULL,
			album TEXT NOT NULL,
			track TEXT NOT NULL
		);
	`,
		).Error,
	)

	// 插入 Disc 4 Track 5 的同名曲目（已占据明确物理位置）
	existingDisc4 := &Track{
		Artist:        "The Who",
		Album:         "Who's Next : Life House",
		AlbumSubtitle: "Super Deluxe",
		Track:         "Pure and Easy",
		DiscNumber:    4,
		TrackNumber:   5,
		MusicBrainzID: "mb-disc4-pure",
	}
	require.NoError(t, db.Create(existingDisc4).Error)

	// 插入无轨号的历史同名曲目
	legacyNoPos := &Track{
		Artist:        "The Who",
		Album:         "Who's Next : Life House",
		AlbumSubtitle: "Super Deluxe",
		Track:         "Bargain",
		DiscNumber:    1,
		TrackNumber:   0,
	}
	require.NoError(t, db.Create(legacyNoPos).Error)

	// 1. 查询 Disc 5 Track 1 的 Pure and Easy：绝对不能误命中 Disc 4 Track 5
	_, err = GetTrackByIdentityTx(db, "The Who", "Who's Next : Life House", "Super Deluxe", "Pure and Easy", 1, 5)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	// 2. 查询 Disc 1 Track 2 的 Bargain（普通模式允许复用无轨号历史曲目）
	foundLegacy, err := GetTrackByIdentityTx(db, "The Who", "Who's Next : Life House", "Super Deluxe", "Bargain", 2, 1)
	require.NoError(t, err)
	require.Equal(t, legacyNoPos.ID, foundLegacy.ID)

	// 3. 严格模式禁用松散同名兜底：连无轨号历史曲目也不走松散匹配
	_, err = GetTrackByStrictIdentityTx(db, "The Who", "Who's Next : Life House", "Super Deluxe", "Bargain", 2, 1)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	// 4. 严格模式仍可精确命中同位置曲目
	foundExact, err := GetTrackByStrictIdentityTx(
		db, "The Who", "Who's Next : Life House", "Super Deluxe", "Pure and Easy", 5, 4,
	)
	require.NoError(t, err)
	require.Equal(t, existingDisc4.ID, foundExact.ID)
}
