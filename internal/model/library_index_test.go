package model

import (
	"context"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestGetAlbumIndexRowsIncludesCoverFields(t *testing.T) {
	_, mock := newModelTestDB(t)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT a.id, a.name, a.name_subtitle, a.artist, a.release_date, a.original_release_date,\n" +
				"a.cover_art_url, a.cover_art_mime, a.cover_art_object_key,\n" +
				"EXISTS(\n" +
				"    SELECT 1\n" +
				"    FROM album_insight AS ai\n" +
				"    WHERE ai.is_disabled = false\n" +
				"      AND (ai.album_id = a.id OR ((ai.album_id = 0 OR ai.album_id IS NULL) AND ai.artist = a.artist AND ai.album = a.name))\n" +
				") AS has_insight,\n" +
				"a.play_count AS play_count,\n" +
				"a.created_at, a.updated_at FROM album AS a ORDER BY a.id ASC",
		),
	).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id", "name", "name_subtitle", "artist", "release_date", "original_release_date",
					"cover_art_url", "cover_art_mime", "cover_art_object_key",
					"has_insight", "play_count", "created_at", "updated_at",
				},
			).AddRow(
				int64(1001), "Abbey Road", "", "The Beatles", "1969-09-26", "1969-09-26",
				"/api/artwork/v1/originals/beatles-abbey-road.jpg", "image/jpeg", "v1/originals/beatles-abbey-road.jpg",
				true, 37, modelTestNow, modelTestNow,
			),
		)

	rows, err := GetAlbumIndexRows(context.Background(), time.Time{})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "/api/artwork/v1/originals/beatles-abbey-road.jpg", rows[0].CoverArtURL)
	require.Equal(t, "image/jpeg", rows[0].CoverArtMime)
	require.Equal(t, "v1/originals/beatles-abbey-road.jpg", rows[0].CoverArtObjectKey)
	require.True(t, rows[0].HasInsight)
	require.Equal(t, "1969-09-26", rows[0].OriginalReleaseDate)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAlbumIndexRowsByIDsIncludesCoverFields(t *testing.T) {
	_, mock := newModelTestDB(t)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT a.id, a.name, a.name_subtitle, a.artist, a.release_date, a.original_release_date,\n" +
				"a.cover_art_url, a.cover_art_mime, a.cover_art_object_key,\n" +
				"EXISTS(\n" +
				"    SELECT 1\n" +
				"    FROM album_insight AS ai\n" +
				"    WHERE ai.is_disabled = false\n" +
				"      AND (ai.album_id = a.id OR ((ai.album_id = 0 OR ai.album_id IS NULL) AND ai.artist = a.artist AND ai.album = a.name))\n" +
				") AS has_insight,\n" +
				"a.play_count AS play_count,\n" +
				"a.created_at, a.updated_at FROM album AS a WHERE a.id IN (?) ORDER BY a.id ASC",
		),
	).
		WithArgs(int64(77)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id", "name", "name_subtitle", "artist", "release_date", "original_release_date",
					"cover_art_url", "cover_art_mime", "cover_art_object_key",
					"has_insight", "play_count", "created_at", "updated_at",
				},
			).AddRow(
				int64(77), "In Rainbows", "", "Radiohead", "2007-10-10", "2007-10-10",
				"/api/artwork/v1/originals/radiohead-in-rainbows.webp", "image/webp", "v1/originals/radiohead-in-rainbows.webp",
				false, 54, modelTestNow, modelTestNow,
			),
		)

	rows, err := GetAlbumIndexRowsByIDs(t.Context(), []int64{77})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "/api/artwork/v1/originals/radiohead-in-rainbows.webp", rows[0].CoverArtURL)
	require.Equal(t, "image/webp", rows[0].CoverArtMime)
	require.Equal(t, "v1/originals/radiohead-in-rainbows.webp", rows[0].CoverArtObjectKey)
	require.False(t, rows[0].HasInsight)
	require.Equal(t, "2007-10-10", rows[0].OriginalReleaseDate)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetTrackIndexRowsIncludesHasInsight(t *testing.T) {
	_, mock := newModelTestDB(t)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT t.id, t.artist, t.album, t.album_subtitle, t.track, t.play_count, t.track_number, t.disc_number, t.duration,\n" +
				"t.is_apple_music_fav, t.is_last_fm_fav, t.is_listenbrainz_fav,\n" +
				"EXISTS(\n" +
				"    SELECT 1\n" +
				"    FROM track_insight AS ti\n" +
				"    WHERE ti.is_disabled = false\n" +
				"      AND (ti.track_id = t.id OR ((ti.track_id = 0 OR ti.track_id IS NULL) AND ti.artist = t.artist AND ti.album = t.album AND ti.track = t.track))\n" +
				") AS has_insight,\n" +
				"t.created_at, t.updated_at FROM track AS t ORDER BY t.id ASC",
		),
	).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id", "artist", "album", "album_subtitle", "track", "play_count", "track_number", "disc_number",
					"duration", "is_apple_music_fav", "is_last_fm_fav", "is_listenbrainz_fav", "has_insight", "created_at", "updated_at",
				},
			).AddRow(
				int64(201), "Pink Floyd", "Wish You Were Here", "", "Wish You Were Here", 18, 4, 1,
				338, true, false, false, true, modelTestNow, modelTestNow,
			),
		)

	rows, err := GetTrackIndexRows(t.Context(), time.Time{})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, int64(201), rows[0].ID)
	require.True(t, rows[0].HasInsight)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetTrackIndexRowsByIDsIncludesHasInsight(t *testing.T) {
	_, mock := newModelTestDB(t)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT t.id, t.artist, t.album, t.album_subtitle, t.track, t.play_count, t.track_number, t.disc_number, t.duration,\n" +
				"t.is_apple_music_fav, t.is_last_fm_fav, t.is_listenbrainz_fav,\n" +
				"EXISTS(\n" +
				"    SELECT 1\n" +
				"    FROM track_insight AS ti\n" +
				"    WHERE ti.is_disabled = false\n" +
				"      AND (ti.track_id = t.id OR ((ti.track_id = 0 OR ti.track_id IS NULL) AND ti.artist = t.artist AND ti.album = t.album AND ti.track = t.track))\n" +
				") AS has_insight,\n" +
				"t.created_at, t.updated_at FROM track AS t WHERE t.id IN (?) ORDER BY t.id ASC",
		),
	).
		WithArgs(int64(202)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id", "artist", "album", "album_subtitle", "track", "play_count", "track_number", "disc_number",
					"duration", "is_apple_music_fav", "is_last_fm_fav", "is_listenbrainz_fav", "has_insight", "created_at", "updated_at",
				},
			).AddRow(
				int64(202), "Pink Floyd", "Wish You Were Here", "", "Have a Cigar", 10, 3, 1,
				307, false, false, false, false, modelTestNow, modelTestNow,
			),
		)

	rows, err := GetTrackIndexRowsByIDs(t.Context(), []int64{202})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, int64(202), rows[0].ID)
	require.False(t, rows[0].HasInsight)
	require.NoError(t, mock.ExpectationsWereMet())
}
