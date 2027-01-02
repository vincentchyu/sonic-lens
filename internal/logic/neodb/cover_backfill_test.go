package neodb

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

type fakeNeoDBCoverStorage struct {
	uploadedKey  string
	uploadedMime string
	uploadedBody []byte
}

func (f *fakeNeoDBCoverStorage) CheckObjectExists(context.Context, string) (bool, string, error) {
	return false, "", nil
}
func (f *fakeNeoDBCoverStorage) UploadFileToObject(context.Context, string, string, string) error {
	return nil
}
func (f *fakeNeoDBCoverStorage) UploadBytesToObject(
	_ context.Context, objectKey string, payload []byte, contentType string,
) error {
	f.uploadedKey = objectKey
	f.uploadedMime = contentType
	f.uploadedBody = payload
	return nil
}
func (f *fakeNeoDBCoverStorage) DeleteObject(context.Context, string) error    { return nil }
func (f *fakeNeoDBCoverStorage) DeleteObjects(context.Context, []string) error { return nil }
func (f *fakeNeoDBCoverStorage) GetObjectCDNURL(objectKey string) string {
	return "/bucket/" + objectKey
}
func (f *fakeNeoDBCoverStorage) BuildOriginalObjectKey(bucket, seed string) string {
	return bucket + "/orig/" + seed
}

func TestTryBackfillAlbumCoverFromNeoDB(t *testing.T) {
	setupNeoDBServiceTestDB(t)

	storage := &fakeNeoDBCoverStorage{}
	origStorage := objectStorageGet
	objectStorageGet = func() objectstorage.Provider { return storage }
	t.Cleanup(func() { objectStorageGet = origStorage })

	downloadCalls := 0
	origDownload := downloadNeoDBCover
	downloadNeoDBCover = func(_ context.Context, _ string) ([]byte, string, error) {
		downloadCalls++
		return []byte("fake-jpeg"), "image/jpeg", nil
	}
	t.Cleanup(func() { downloadNeoDBCover = origDownload })

	// 准备一张无封面的专辑
	album := &model.Album{
		ID:     4939,
		Name:   "The Things We Do for Love",
		Artist: "王若琳",
	}
	require.NoError(t, model.GetDB().Create(album).Error)

	svc := &serviceImpl{}

	// 1. 已有封面时必须跳过，不下载也不覆盖。
	existingAlbum := &model.Album{ID: 4939, CoverArtURL: "/existing.jpg", CoverArtObjectKey: "album/existing"}
	require.False(t, svc.tryBackfillAlbumCoverFromNeoDB(t.Context(), existingAlbum, "https://neodb.social/m/cover.jpg"))
	require.Equal(t, 0, downloadCalls)

	// 2. 无封面时自动下载转存对象存储并回写 album 表。
	require.True(t, svc.tryBackfillAlbumCoverFromNeoDB(t.Context(), album, "https://neodb.social/m/cover.jpg"))
	require.Equal(t, 1, downloadCalls)
	require.Contains(t, storage.uploadedKey, "album/orig/neodb|4939|")
	require.Equal(t, "image/jpeg", storage.uploadedMime)

	reloaded, err := model.GetAlbum(t.Context(), 4939)
	require.NoError(t, err)
	require.Equal(t, storage.uploadedKey, reloaded.CoverArtObjectKey)
	require.Equal(t, "/bucket/"+storage.uploadedKey, reloaded.CoverArtURL)
	require.Equal(t, "image/jpeg", reloaded.CoverArtMime)

	// 3. 下载失败时优雅降级返回 false，不阻塞主流程。
	downloadNeoDBCover = func(_ context.Context, _ string) ([]byte, string, error) {
		return nil, "", errors.New("timeout")
	}
	noCover := &model.Album{ID: 5000, Name: "No Cover", Artist: "Tester"}
	require.False(t, svc.tryBackfillAlbumCoverFromNeoDB(t.Context(), noCover, "https://neodb.social/m/bad.jpg"))
}

func TestExtractCoverImageURLFromRawJSON(t *testing.T) {
	raw := `{"uuid":"abc","cover_image_url":" https://neodb.social/m/item/1.jpg "}`
	require.Equal(t, "https://neodb.social/m/item/1.jpg", extractCoverImageURLFromRawJSON(raw))
	require.Equal(t, "", extractCoverImageURLFromRawJSON("not-json"))
	require.Equal(t, "", extractCoverImageURLFromRawJSON(""))
}
