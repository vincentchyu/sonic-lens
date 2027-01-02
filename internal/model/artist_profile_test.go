package model

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetArtistProfilesByNamesReturnsProfilesByNormalizedKey(t *testing.T) {
	t.Parallel()

	_, mock := newModelTestDB(t)
	mock.ExpectQuery(`SELECT \* FROM ` + "`artist_profile`" + ` WHERE normalized_artist_key IN \(\?\)`).
		WithArgs("pink floyd").
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id", "artist_name", "normalized_artist_key", "avatar_url", "avatar_object_key", "avatar_mime",
					"created_at", "updated_at",
				},
			).AddRow(
				1,
				"Pink Floyd",
				"pink floyd",
				"/artist/pink-floyd.jpg",
				"artist/v1/originals/abc",
				"image/jpeg",
				modelTestNow,
				modelTestNow,
			),
		)

	items, err := GetArtistProfilesByNames(context.Background(), []string{"Pink Floyd"})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "Pink Floyd", items["pink floyd"].ArtistName)
	assert.Equal(t, "artist/v1/originals/abc", items["pink floyd"].AvatarObjectKey)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestNormalizeArtistProfileKey(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "pink floyd", NormalizeArtistProfileKey("  Pink Floyd  "))
	assert.Equal(t, "", NormalizeArtistProfileKey("   "))
}

func TestGetArtistCatalogDigestAndListItems(t *testing.T) {
	_, mock := newModelTestDB(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\) AS total,`).
		WillReturnRows(
			sqlmock.NewRows([]string{"total", "sum_id", "avatar_count", "max_updated_at"}).
				AddRow(3, 12, 2, "2027-01-02 12:00:00"),
		)

	digest, err := GetArtistCatalogDigest(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(3), digest.Total)
	assert.Equal(t, int64(12), digest.SumID)
	assert.Equal(t, int64(2), digest.AvatarCount)
	assert.Equal(t, "2027-01-02 12:00:00", digest.MaxUpdatedAt)

	mock.ExpectQuery(`SELECT id, artist_name, normalized_artist_key, artist_mbid, avatar_url, avatar_object_key FROM ` + "`artist_profile`" + ` ORDER BY artist_name ASC, id ASC`).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id", "artist_name", "normalized_artist_key", "artist_mbid", "avatar_url", "avatar_object_key",
				},
			).
				AddRow(2, "David Gilmour", "david gilmour", "mb-2", "/artist/dg.jpg", "artist/v1/dg").
				AddRow(1, "Pink Floyd", "pink floyd", "mb-1", "", ""),
		)

	items, err := ListArtistCatalogItems(t.Context())
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, "David Gilmour", items[0].ArtistName)
	assert.Equal(t, "Pink Floyd", items[1].ArtistName)
	require.NoError(t, mock.ExpectationsWereMet())
}
