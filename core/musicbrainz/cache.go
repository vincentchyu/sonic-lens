package musicbrainz

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uploadedlobster.com/mbtypes"
	"go.uploadedlobster.com/musicbrainzws2"
	"golang.org/x/sync/singleflight"

	coreredis "github.com/vincentchyu/sonic-lens/core/redis"
)

// ErrCacheMiss 表示在 WithCacheOnly 模式下未命中 Redis 缓存。
var ErrCacheMiss = errors.New("musicbrainz cache miss")

const (
	// CacheTTLEntity 定义基于确定性 MBID 的实体详情/关系缓存时长（7 天）。
	CacheTTLEntity = 7 * 24 * time.Hour
	// CacheTTLSearch 定义基于模糊关键词的检索结果缓存时长（24 小时）。
	CacheTTLSearch = 24 * time.Hour

	cacheKeyPrefix = "mb:v1:"
)

type cacheCtxKey int

const (
	forceRefreshCtxKey cacheCtxKey = iota
	cacheOnlyCtxKey
	cacheObserverCtxKey
)

// WithForceRefresh 标记本次 MusicBrainz 查询跳过缓存直接回源，并在成功后刷新 TTL。
func WithForceRefresh(ctx context.Context) context.Context {
	return context.WithValue(ctx, forceRefreshCtxKey, true)
}

// WithCacheOnly 标记本次 MusicBrainz 查询仅读取缓存，未命中时返回 ErrCacheMiss 而不发起外部请求。
func WithCacheOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, cacheOnlyCtxKey, true)
}

// WithCacheObserver 挂载缓存命中观测指针，供上层接口回填 from_cache 标识。
func WithCacheObserver(ctx context.Context, hit *bool) context.Context {
	if hit == nil {
		return ctx
	}
	return context.WithValue(ctx, cacheObserverCtxKey, hit)
}

func isForceRefresh(ctx context.Context) bool {
	v, _ := ctx.Value(forceRefreshCtxKey).(bool)
	return v
}

func isCacheOnly(ctx context.Context) bool {
	v, _ := ctx.Value(cacheOnlyCtxKey).(bool)
	return v
}

func notifyCacheHit(ctx context.Context, hit bool) {
	if ptr, ok := ctx.Value(cacheObserverCtxKey).(*bool); ok && ptr != nil {
		*ptr = hit
	}
}

type cacheStore interface {
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key string, val string, ttl time.Duration)
}

type redisCacheStore struct{}

func (redisCacheStore) Get(ctx context.Context, key string) (string, bool) {
	client := coreredis.GetRedisClient()
	if client == nil || strings.TrimSpace(key) == "" {
		return "", false
	}
	raw, err := client.Get(ctx, key).Result()
	if err != nil || errors.Is(err, redis.Nil) || strings.TrimSpace(raw) == "" {
		return "", false
	}
	return raw, true
}

func (redisCacheStore) Set(ctx context.Context, key string, val string, ttl time.Duration) {
	client := coreredis.GetRedisClient()
	if client == nil || strings.TrimSpace(key) == "" || strings.TrimSpace(val) == "" {
		return
	}
	_ = client.Set(ctx, key, val, ttl).Err()
}

var (
	// activeCacheStore 允许单元测试替换为内存实现，避免依赖真实 Redis。
	activeCacheStore cacheStore = redisCacheStore{}
	mbFlightGroup    singleflight.Group
)

// cachedFetch 执行读穿缓存 + singleflight 防击穿逻辑；仅在成功时写入缓存，绝不缓存错误或限流响应。
func cachedFetch[T any](
	ctx context.Context,
	key string,
	ttl time.Duration,
	loader func(context.Context) (T, error),
) (T, bool, error) {
	var zero T
	force := isForceRefresh(ctx)
	cacheOnly := isCacheOnly(ctx)

	if !force {
		if raw, ok := activeCacheStore.Get(ctx, key); ok {
			var entry T
			if err := json.Unmarshal([]byte(raw), &entry); err == nil {
				notifyCacheHit(ctx, true)
				return entry, true, nil
			}
		}
		if cacheOnly {
			notifyCacheHit(ctx, false)
			return zero, false, ErrCacheMiss
		}
	}

	var (
		result T
		err    error
	)
	if force {
		result, err = loader(ctx)
	} else {
		val, flightErr, _ := mbFlightGroup.Do(
			key, func() (any, error) {
				// 使用 WithoutCancel 防止首个请求取消时连带中断其他并发等待者。
				loadCtx := context.WithoutCancel(ctx)
				loaded, loadErr := loader(loadCtx)
				if loadErr != nil {
					return zero, loadErr
				}
				if encoded, marshalErr := json.Marshal(loaded); marshalErr == nil {
					activeCacheStore.Set(loadCtx, key, string(encoded), ttl)
				}
				return loaded, nil
			},
		)
		err = flightErr
		if err == nil {
			if typed, ok := val.(T); ok {
				result = typed
			}
		}
	}
	if err != nil {
		notifyCacheHit(ctx, false)
		return zero, false, err
	}

	if force {
		if encoded, marshalErr := json.Marshal(result); marshalErr == nil {
			activeCacheStore.Set(context.WithoutCancel(ctx), key, string(encoded), ttl)
		}
	}
	notifyCacheHit(ctx, false)
	return result, false, nil
}

func buildReleaseLookupKey(id mbtypes.MBID, filter musicbrainzws2.IncludesFilter) string {
	normalized := make([]string, 0, len(filter.Includes))
	for _, inc := range filter.Includes {
		trimmed := strings.ToLower(strings.TrimSpace(inc))
		if trimmed != "" {
			normalized = append(normalized, trimmed)
		}
	}
	slices.Sort(normalized)
	normalized = slices.Compact(normalized)
	sig := "none"
	if len(normalized) > 0 {
		sig = strings.Join(normalized, ",")
	}
	return fmt.Sprintf("%srelease:%s:%s", cacheKeyPrefix, strings.ToLower(strings.TrimSpace(string(id))), sig)
}

func buildReleaseGroupBrowseKey(rgMBID mbtypes.MBID, limit int) string {
	return fmt.Sprintf(
		"%srelease_group_releases:%s:%d", cacheKeyPrefix, strings.ToLower(strings.TrimSpace(string(rgMBID))), limit,
	)
}

func buildArtistAliasesKey(id mbtypes.MBID) string {
	return fmt.Sprintf("%sartist_aliases:%s", cacheKeyPrefix, strings.ToLower(strings.TrimSpace(string(id))))
}

func buildArtistURLRelsKey(id mbtypes.MBID) string {
	return fmt.Sprintf("%sartist_url_rels:%s", cacheKeyPrefix, strings.ToLower(strings.TrimSpace(string(id))))
}

func buildSearchKey(op string, filter musicbrainzws2.SearchFilter, paginator musicbrainzws2.Paginator) string {
	raw := fmt.Sprintf("%s|%d|%d", strings.TrimSpace(filter.Query), paginator.Limit, paginator.Offset)
	sum := sha1.Sum([]byte(raw))
	return fmt.Sprintf("%ssearch:%s:%s", cacheKeyPrefix, op, hex.EncodeToString(sum[:]))
}
