package musicbrainz

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uploadedlobster.com/mbtypes"
	"go.uploadedlobster.com/musicbrainzws2"
)

type memoryCacheStore struct {
	mu   sync.RWMutex
	data map[string]string
	ttls map[string]time.Duration
}

func newMemoryCacheStore() *memoryCacheStore {
	return &memoryCacheStore{
		data: make(map[string]string),
		ttls: make(map[string]time.Duration),
	}
}

func (m *memoryCacheStore) Get(_ context.Context, key string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	val, ok := m.data[key]
	return val, ok
}

func (m *memoryCacheStore) Set(_ context.Context, key, val string, ttl time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = val
	m.ttls[key] = ttl
}

func useMemoryCache(t *testing.T) *memoryCacheStore {
	t.Helper()
	store := newMemoryCacheStore()
	orig := activeCacheStore
	activeCacheStore = store
	t.Cleanup(func() { activeCacheStore = orig })
	return store
}

func TestCachedFetchHitMissForceRefreshAndCacheOnly(t *testing.T) {
	store := useMemoryCache(t)
	ctx := t.Context()

	var calls int32
	loader := func(context.Context) (musicbrainzws2.Release, error) {
		n := atomic.AddInt32(&calls, 1)
		title := "Honeyed and Killed"
		if n > 1 {
			title = "Honeyed and Killed (Refreshed)"
		}
		return musicbrainzws2.Release{
			ID:    mbtypes.MBID("24954554-fe4e-4397-a3b6-fa50b3fe3678"),
			Title: title,
			Media: []musicbrainzws2.Medium{
				{
					Position: 1,
					Format:   "CD",
					Tracks: []musicbrainzws2.Track{
						{
							Position: 1, Title: "Track 1",
							Recording: musicbrainzws2.Recording{ID: mbtypes.MBID("rec-1"), Title: "Track 1"},
						},
					},
				},
			},
		}, nil
	}

	key := buildReleaseLookupKey(
		"24954554-fe4e-4397-a3b6-fa50b3fe3678",
		musicbrainzws2.IncludesFilter{Includes: []string{"media", "recordings"}},
	)

	// 1. CacheOnly 未命中不触发 loader
	var hit bool
	_, gotHit, err := cachedFetch(WithCacheObserver(WithCacheOnly(ctx), &hit), key, CacheTTLEntity, loader)
	require.ErrorIs(t, err, ErrCacheMiss)
	require.False(t, gotHit)
	require.False(t, hit)
	require.Equal(t, int32(0), atomic.LoadInt32(&calls))

	// 2. 首次正常拉取回源并写缓存（含完整嵌套字段）
	rel, gotHit, err := cachedFetch(WithCacheObserver(ctx, &hit), key, CacheTTLEntity, loader)
	require.NoError(t, err)
	require.False(t, gotHit)
	require.False(t, hit)
	require.Equal(t, int32(1), atomic.LoadInt32(&calls))
	require.Equal(t, CacheTTLEntity, store.ttls[key])
	require.Len(t, rel.Media, 1)
	require.Len(t, rel.Media[0].Tracks, 1)

	// 3. 再次读取直接命中缓存
	cachedRel, gotHit, err := cachedFetch(WithCacheObserver(ctx, &hit), key, CacheTTLEntity, loader)
	require.NoError(t, err)
	require.True(t, gotHit)
	require.True(t, hit)
	require.Equal(t, int32(1), atomic.LoadInt32(&calls))
	require.Equal(t, "Honeyed and Killed", cachedRel.Title)
	require.Len(t, cachedRel.Media[0].Tracks, 1)
	require.Equal(t, "Track 1", cachedRel.Media[0].Tracks[0].Title)
	require.Equal(t, mbtypes.MBID("rec-1"), cachedRel.Media[0].Tracks[0].Recording.ID)

	// 4. CacheOnly 命中时返回缓存结果
	onlyRel, gotHit, err := cachedFetch(WithCacheObserver(WithCacheOnly(ctx), &hit), key, CacheTTLEntity, loader)
	require.NoError(t, err)
	require.True(t, gotHit)
	require.True(t, hit)
	require.Equal(t, "Honeyed and Killed", onlyRel.Title)

	// 5. ForceRefresh 跳过缓存并更新缓存内容
	refreshed, gotHit, err := cachedFetch(WithCacheObserver(WithForceRefresh(ctx), &hit), key, CacheTTLEntity, loader)
	require.NoError(t, err)
	require.False(t, gotHit)
	require.False(t, hit)
	require.Equal(t, int32(2), atomic.LoadInt32(&calls))
	require.Equal(t, "Honeyed and Killed (Refreshed)", refreshed.Title)

	afterRefresh, gotHit, err := cachedFetch(ctx, key, CacheTTLEntity, loader)
	require.NoError(t, err)
	require.True(t, gotHit)
	require.Equal(t, "Honeyed and Killed (Refreshed)", afterRefresh.Title)
}

func TestCachedFetchDoesNotCacheErrors(t *testing.T) {
	store := useMemoryCache(t)
	var calls int32
	_, _, err := cachedFetch(
		t.Context(), "mb:v1:test:err", CacheTTLEntity, func(context.Context) (string, error) {
			atomic.AddInt32(&calls, 1)
			return "", errors.New("503 service unavailable")
		},
	)
	require.Error(t, err)
	require.Equal(t, int32(1), atomic.LoadInt32(&calls))
	_, exists := store.Get(t.Context(), "mb:v1:test:err")
	require.False(t, exists)
}

func TestCachedFetchSingleflightCoalescesConcurrentRequests(t *testing.T) {
	useMemoryCache(t)
	var calls int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	const concurrency = 6
	wg.Add(concurrency)

	for range concurrency {
		go func() {
			defer wg.Done()
			<-start
			res, _, err := cachedFetch(
				t.Context(), "mb:v1:test:sf", CacheTTLEntity, func(context.Context) (string, error) {
					atomic.AddInt32(&calls, 1)
					time.Sleep(30 * time.Millisecond)
					return "ok", nil
				},
			)
			require.NoError(t, err)
			require.Equal(t, "ok", res)
		}()
	}

	close(start)
	wg.Wait()
	require.Equal(t, int32(1), atomic.LoadInt32(&calls))
}

func TestBuildReleaseLookupKeyNormalizesIncludes(t *testing.T) {
	k1 := buildReleaseLookupKey(
		"ABC-123", musicbrainzws2.IncludesFilter{Includes: []string{"media", "recordings", "Media"}},
	)
	k2 := buildReleaseLookupKey("abc-123", musicbrainzws2.IncludesFilter{Includes: []string{"recordings", "media"}})
	kEmpty := buildReleaseLookupKey("abc-123", musicbrainzws2.IncludesFilter{})
	require.Equal(t, k1, k2)
	require.NotEqual(t, k1, kEmpty)
}

func TestMusicBrainzEntityRoundTripSerialization(t *testing.T) {
	store := useMemoryCache(t)
	ctx := t.Context()

	// 验证 BrowseReleasesResult 往返保留核心字段
	browseKey := buildReleaseGroupBrowseKey("rg-1", 50)
	_, _, err := cachedFetch(
		ctx, browseKey, CacheTTLEntity, func(context.Context) (musicbrainzws2.BrowseReleasesResult, error) {
			return musicbrainzws2.BrowseReleasesResult{
				Releases: []musicbrainzws2.Release{
					{ID: mbtypes.MBID("rel-1"), Title: "Album 1", Status: "Official", CountryCode: "HK"},
				},
			}, nil
		},
	)
	require.NoError(t, err)
	gotBrowse, hit, err := cachedFetch(
		ctx, browseKey, CacheTTLEntity, func(context.Context) (musicbrainzws2.BrowseReleasesResult, error) {
			t.Fatal("should hit cache")
			return musicbrainzws2.BrowseReleasesResult{}, nil
		},
	)
	require.NoError(t, err)
	require.True(t, hit)
	require.Len(t, gotBrowse.Releases, 1)
	require.Equal(t, mbtypes.MBID("rel-1"), gotBrowse.Releases[0].ID)
	require.Equal(t, mbtypes.ISO31661Code("HK"), gotBrowse.Releases[0].CountryCode)
	require.Equal(t, CacheTTLEntity, store.ttls[browseKey])

	// 验证 Artist 含 Aliases 往返保留核心字段
	artistKey := buildArtistAliasesKey("art-1")
	_, _, err = cachedFetch(
		ctx, artistKey, CacheTTLEntity, func(context.Context) (musicbrainzws2.Artist, error) {
			return musicbrainzws2.Artist{
				ID:   mbtypes.MBID("art-1"),
				Name: "Hedgehog",
				Aliases: []musicbrainzws2.Alias{
					{Name: "刺猬", Locale: "zh-Hans", Type: "Artist name", IsPrimary: true},
				},
			}, nil
		},
	)
	require.NoError(t, err)
	gotArtist, hit, err := cachedFetch(
		ctx, artistKey, CacheTTLEntity, func(context.Context) (musicbrainzws2.Artist, error) {
			t.Fatal("should hit cache")
			return musicbrainzws2.Artist{}, nil
		},
	)
	require.NoError(t, err)
	require.True(t, hit)
	require.Equal(t, "Hedgehog", gotArtist.Name)
	require.Len(t, gotArtist.Aliases, 1)
	require.Equal(t, "刺猬", gotArtist.Aliases[0].Name)
	require.Equal(t, "zh-Hans", gotArtist.Aliases[0].Locale)
}
