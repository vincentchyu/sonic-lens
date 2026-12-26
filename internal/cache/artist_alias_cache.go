package cache

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func init() {
	common.RegisterArtistAliasResolver(func(normalizedKey string, isAlbumArtist bool) (string, bool) {
		return globalArtistAliasCache.Resolve(normalizedKey, isAlbumArtist)
	})
}

// artistAliasData 存储艺术家别名缓存的不可变快照，用于无锁 COW 原子替换。
type artistAliasData struct {
	artistMap      map[string]string // scope in (both, artist)
	albumArtistMap map[string]string // scope in (both, album_artist)
	lastUpdate     time.Time
}

// ArtistAliasCache 承载已确认的艺术家别名规则内存缓存，保证采集热路径零 DB 开销。
type ArtistAliasCache struct {
	data   atomic.Pointer[artistAliasData]
	ticker *time.Ticker
	cancel context.CancelFunc
}

var globalArtistAliasCache = NewArtistAliasCache()

// NewArtistAliasCache 创建空的艺术家别名内存缓存。
func NewArtistAliasCache() *ArtistAliasCache {
	c := &ArtistAliasCache{}
	c.data.Store(&artistAliasData{
		artistMap:      make(map[string]string),
		albumArtistMap: make(map[string]string),
	})
	return c
}

// GetArtistAliasCache 返回全局艺术家别名缓存单例。
func GetArtistAliasCache() *ArtistAliasCache {
	return globalArtistAliasCache
}

// Resolve 按归一化键解析权威艺术家名称，未命中时返回 false。
func (c *ArtistAliasCache) Resolve(normalizedKey string, isAlbumArtist bool) (string, bool) {
	if c == nil {
		return "", false
	}
	d := c.data.Load()
	if d == nil {
		return "", false
	}
	key := strings.TrimSpace(strings.ToLower(normalizedKey))
	if key == "" {
		return "", false
	}
	if isAlbumArtist {
		val, ok := d.albumArtistMap[key]
		return val, ok
	}
	val, ok := d.artistMap[key]
	return val, ok
}

// ReplaceSnapshot 直接用给定已确认规则替换缓存快照（便于单元测试复用）。
func (c *ArtistAliasCache) ReplaceSnapshot(rows []model.ArtistAlias) {
	artistMap := make(map[string]string, len(rows))
	albumArtistMap := make(map[string]string, len(rows))
	for _, row := range rows {
		if row.Status != model.ArtistAliasStatusConfirmed {
			continue
		}
		key := model.NormalizeArtistAliasKey(row.AliasName)
		canonical := strings.TrimSpace(row.CanonicalName)
		if key == "" || canonical == "" {
			continue
		}
		switch row.Scope {
		case model.ArtistAliasScopeArtist:
			artistMap[key] = canonical
		case model.ArtistAliasScopeAlbumArtist:
			albumArtistMap[key] = canonical
		default:
			artistMap[key] = canonical
			albumArtistMap[key] = canonical
		}
	}
	c.data.Store(&artistAliasData{
		artistMap:      artistMap,
		albumArtistMap: albumArtistMap,
		lastUpdate:     time.Now(),
	})
}

// RefreshFromDB 从数据库重新加载全量已确认别名规则并原子替换内存快照。
func (c *ArtistAliasCache) RefreshFromDB(ctx context.Context) error {
	rows, err := model.ListConfirmedArtistAliases(ctx)
	if err != nil {
		return err
	}
	c.ReplaceSnapshot(rows)
	log.Info(
		ctx,
		"艺术家别名缓存已刷新",
		zap.Int("confirmed_count", len(rows)),
	)
	return nil
}

// buildBuiltInArtistAliasSeeds 将 common 中的内置静态映射表合并去重为初始 DB 种子。
func buildBuiltInArtistAliasSeeds() []model.ArtistAlias {
	artistMap, albumArtistMap := common.ExportBuiltInArtistSeeds()
	seeds := make([]model.ArtistAlias, 0, len(artistMap)+len(albumArtistMap))
	seen := make(map[string]struct{}, len(artistMap)+len(albumArtistMap))

	for alias, canonical := range artistMap {
		key := model.NormalizeArtistAliasKey(alias)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		scope := model.ArtistAliasScopeArtist
		if albumCanonical, ok := albumArtistMap[alias]; ok && strings.TrimSpace(albumCanonical) == strings.TrimSpace(canonical) {
			scope = model.ArtistAliasScopeBoth
		}
		seen[key] = struct{}{}
		seeds = append(seeds, model.ArtistAlias{
			AliasName:          alias,
			NormalizedAliasKey: key,
			CanonicalName:      canonical,
			Scope:              scope,
			Source:             model.ArtistAliasSourceSeed,
			Status:             model.ArtistAliasStatusConfirmed,
		})
	}

	for alias, canonical := range albumArtistMap {
		key := model.NormalizeArtistAliasKey(alias)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		seeds = append(seeds, model.ArtistAlias{
			AliasName:          alias,
			NormalizedAliasKey: key,
			CanonicalName:      canonical,
			Scope:              model.ArtistAliasScopeAlbumArtist,
			Source:             model.ArtistAliasSourceSeed,
			Status:             model.ArtistAliasStatusConfirmed,
		})
	}
	return seeds
}

// InitializeArtistAliasCache 幂等写入内置种子、加载缓存快照并启动低频兜底刷新协程。
func InitializeArtistAliasCache(ctx context.Context) context.CancelFunc {
	if err := model.SeedArtistAliasesIfAbsent(ctx, buildBuiltInArtistAliasSeeds()); err != nil {
		log.Warn(ctx, "初始化艺术家别名内置种子失败，将继续尝试加载现有规则", zap.Error(err))
	}
	if err := globalArtistAliasCache.RefreshFromDB(ctx); err != nil {
		log.Warn(ctx, "首次加载艺术家别名缓存失败，将暂时回退内置静态映射表", zap.Error(err))
	}

	refreshCtx, cancel := context.WithCancel(ctx)
	ticker := time.NewTicker(10 * time.Minute)
	globalArtistAliasCache.ticker = ticker
	globalArtistAliasCache.cancel = cancel

	telemetry.GoSafe(refreshCtx, "artist_alias_cache_refresh", func(asyncCtx context.Context) {
		defer ticker.Stop()
		for {
			select {
			case <-asyncCtx.Done():
				return
			case <-ticker.C:
				if err := globalArtistAliasCache.RefreshFromDB(asyncCtx); err != nil {
					log.Warn(asyncCtx, "定时刷新艺术家别名缓存失败", zap.Error(err))
				}
			}
		}
	})
	return cancel
}
