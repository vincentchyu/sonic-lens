package artistprofile

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

func TestGetPublicCatalogEmptyReturnsNonNilSlice(t *testing.T) {
	db := testutil.NewMemoryDB(t, artistProfileTestDDL)
	testutil.SetupTestGlobalMySQL(t, db)

	svc := NewService()
	catalog, err := svc.GetPublicCatalog(t.Context())
	require.NoError(t, err)
	require.NotNil(t, catalog)
	assert.NotEmpty(t, catalog.Version)
	assert.Equal(t, int64(0), catalog.Total)
	assert.Equal(t, int64(0), catalog.AvatarCount)
	assert.NotNil(t, catalog.Items)
	assert.Empty(t, catalog.Items)

	raw, err := json.Marshal(catalog)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"items":[]`)
}

func TestGetPublicCatalogSortingDigestAndStrippedFields(t *testing.T) {
	db := testutil.NewMemoryDB(t, artistProfileTestDDL)
	testutil.SetupTestGlobalMySQL(t, db)

	origStorage := objectStorageGet
	objectStorageGet = func() objectstorage.Provider { return &fakeAvatarStorage{} }
	t.Cleanup(func() { objectStorageGet = origStorage })

	baseTime := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	require.NoError(
		t, model.UpsertArtistProfile(
			t.Context(), &model.ArtistProfile{
				ArtistName:          "Radiohead",
				NormalizedArtistKey: "radiohead",
				ArtistMBID:          "mb-radiohead",
				AvatarURL:           "/artist/radiohead.jpg",
				AvatarObjectKey:     "artist/v1/radiohead",
				AvatarSourceMeta:    `{"secret":"meta"}`,
				Bio:                 "British rock band",
				BioMeta:             `{"origin":"Abingdon"}`,
				CreatedAt:           baseTime,
				UpdatedAt:           baseTime,
			},
		),
	)
	require.NoError(
		t, model.UpsertArtistProfile(
			t.Context(), &model.ArtistProfile{
				ArtistName:          "Aaron",
				NormalizedArtistKey: "aaron",
				CreatedAt:           baseTime,
				UpdatedAt:           baseTime,
			},
		),
	)
	require.NoError(
		t, model.UpsertArtistProfile(
			t.Context(), &model.ArtistProfile{
				ArtistName:          "david gilmour",
				NormalizedArtistKey: "david gilmour",
				AvatarURL:           "/artist/dg.jpg",
				CreatedAt:           baseTime,
				UpdatedAt:           baseTime,
			},
		),
	)

	svc := NewService()
	digest1, err := svc.GetPublicCatalogDigest(t.Context())
	require.NoError(t, err)

	catalog, err := svc.GetPublicCatalog(t.Context())
	require.NoError(t, err)
	assert.Equal(t, digest1, catalog.Version)
	assert.Equal(t, int64(3), catalog.Total)
	assert.Equal(t, int64(2), catalog.AvatarCount)
	require.Len(t, catalog.Items, 3)

	// 有头像优先，再按忽略大小写的名称升序。
	assert.Equal(t, "david gilmour", catalog.Items[0].ArtistName)
	assert.Equal(t, "Radiohead", catalog.Items[1].ArtistName)
	assert.Equal(t, "Aaron", catalog.Items[2].ArtistName)

	// 序列化结果严禁包含后台重字段。
	raw, err := json.Marshal(catalog)
	require.NoError(t, err)
	body := string(raw)
	assert.NotContains(t, body, "bio")
	assert.NotContains(t, body, "bio_meta")
	assert.NotContains(t, body, "avatar_source_meta")
	assert.NotContains(t, body, "avatar_object_key")
	assert.NotContains(t, body, "British rock band")

	// 新增记录后 digest 必须变化。
	require.NoError(
		t, model.UpsertArtistProfile(
			t.Context(), &model.ArtistProfile{
				ArtistName:          "Pink Floyd",
				NormalizedArtistKey: "pink floyd",
				CreatedAt:           baseTime.Add(time.Minute),
				UpdatedAt:           baseTime.Add(time.Minute),
			},
		),
	)
	digest2, err := svc.GetPublicCatalogDigest(t.Context())
	require.NoError(t, err)
	assert.NotEqual(t, digest1, digest2)
}
