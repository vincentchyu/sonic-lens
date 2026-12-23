package pendingalbum

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/internal/model"
)

func TestPendingMBCandidatesCacheLifecycle(t *testing.T) {
	ctx := context.Background()
	svc := &serviceImpl{}
	const workItemID int64 = 999001

	InvalidatePendingAlbumMBReleasesCache(ctx, workItemID)
	t.Cleanup(func() {
		InvalidatePendingAlbumMBReleasesCache(ctx, workItemID)
	})

	// 1. 未写入时仅读缓存返回空且 Cached=false
	res, err := svc.GetCachedPendingAlbumMBReleases(ctx, workItemID)
	require.NoError(t, err)
	require.False(t, res.Cached)
	require.Empty(t, res.Candidates)

	// 2. 写入缓存后仅读缓存与 force=false 均能命中缓存且不触发外部调用
	expected := []*model.ReleaseMB{
		{ID: 1, MBID: "mbid-test-1", Name: "Somewhere I Belong", JSONData: `{"title":"Somewhere I Belong"}`},
	}
	setPendingMBCandidatesCache(ctx, workItemID, expected)

	cachedRes, err := svc.GetCachedPendingAlbumMBReleases(ctx, workItemID)
	require.NoError(t, err)
	require.True(t, cachedRes.Cached)
	require.NotNil(t, cachedRes.CachedAt)
	require.Len(t, cachedRes.Candidates, 1)
	require.Equal(t, "mbid-test-1", cachedRes.Candidates[0].MBID)

	reuseRes, err := svc.SearchPendingAlbumMBReleasesWithOptions(ctx, workItemID, false)
	require.NoError(t, err)
	require.True(t, reuseRes.Cached)
	require.Len(t, reuseRes.Candidates, 1)
	require.Equal(t, "Somewhere I Belong", reuseRes.Candidates[0].Name)

	// 3. 清理后再次读取未命中
	InvalidatePendingAlbumMBReleasesCache(ctx, workItemID)
	afterRes, err := svc.GetCachedPendingAlbumMBReleases(ctx, workItemID)
	require.NoError(t, err)
	require.False(t, afterRes.Cached)
	require.Empty(t, afterRes.Candidates)
}
