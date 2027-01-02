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
	common.RegisterAlbumAliasResolver(
		func(normalizedArtistKey, normalizedAliasTitle string) (common.AlbumAliasResolution, bool) {
			return globalAlbumAliasCache.Resolve(normalizedArtistKey, normalizedAliasTitle)
		},
	)
}

type albumAliasData struct {
	rules      map[string]common.AlbumAliasResolution
	lastUpdate time.Time
}

// AlbumAliasCache 承载已确认的专辑别名规则内存缓存，保证采集与重放热路径零 DB 开销。
type AlbumAliasCache struct {
	data   atomic.Pointer[albumAliasData]
	ticker *time.Ticker
	cancel context.CancelFunc
}

var globalAlbumAliasCache = NewAlbumAliasCache()

// NewAlbumAliasCache 创建空的专辑别名内存缓存。
func NewAlbumAliasCache() *AlbumAliasCache {
	c := &AlbumAliasCache{}
	c.data.Store(
		&albumAliasData{
			rules: make(map[string]common.AlbumAliasResolution),
		},
	)
	return c
}

// GetAlbumAliasCache 返回全局专辑别名缓存单例。
func GetAlbumAliasCache() *AlbumAliasCache {
	return globalAlbumAliasCache
}

func buildAlbumAliasCacheKey(normalizedArtistKey, normalizedAliasTitle string) string {
	return strings.TrimSpace(strings.ToLower(normalizedArtistKey)) + "||" + strings.TrimSpace(strings.ToLower(normalizedAliasTitle))
}

// Resolve 按归一化键解析权威专辑 ID 与规范标题，未命中时返回 false。
func (c *AlbumAliasCache) Resolve(normalizedArtistKey, normalizedAliasTitle string) (
	common.AlbumAliasResolution, bool,
) {
	if c == nil {
		return common.AlbumAliasResolution{}, false
	}
	d := c.data.Load()
	if d == nil {
		return common.AlbumAliasResolution{}, false
	}
	key := buildAlbumAliasCacheKey(normalizedArtistKey, normalizedAliasTitle)
	res, ok := d.rules[key]
	return res, ok
}

// ReplaceSnapshot 直接用给定已确认规则原子替换缓存快照（便于单元测试复用）。
func (c *AlbumAliasCache) ReplaceSnapshot(rows []model.AlbumAlias) {
	rules := make(map[string]common.AlbumAliasResolution, len(rows))
	for _, row := range rows {
		if row.Status != model.AlbumAliasStatusConfirmed || row.AlbumID <= 0 {
			continue
		}
		key := buildAlbumAliasCacheKey(row.NormalizedArtistKey, row.NormalizedAliasTitle)
		if key == "||" {
			continue
		}
		rules[key] = common.AlbumAliasResolution{
			AlbumID:        row.AlbumID,
			CanonicalTitle: strings.TrimSpace(row.CanonicalTitle),
		}
	}
	c.data.Store(
		&albumAliasData{
			rules:      rules,
			lastUpdate: time.Now(),
		},
	)
}

// RefreshFromDB 从数据库重新加载全量已确认专辑别名规则并原子替换内存快照。
func (c *AlbumAliasCache) RefreshFromDB(ctx context.Context) error {
	rows, err := model.ListConfirmedAlbumAliases(ctx)
	if err != nil {
		return err
	}
	c.ReplaceSnapshot(rows)
	log.Info(
		ctx,
		"专辑别名缓存已刷新",
		zap.Int("confirmed_count", len(rows)),
	)
	return nil
}

// InitializeAlbumAliasCache 首次加载缓存快照并启动低频兜底刷新协程。
func InitializeAlbumAliasCache(ctx context.Context) context.CancelFunc {
	if err := globalAlbumAliasCache.RefreshFromDB(ctx); err != nil {
		log.Warn(ctx, "首次加载专辑别名缓存失败，将在下次定时刷新重试", zap.Error(err))
	}

	refreshCtx, cancel := context.WithCancel(ctx)
	ticker := time.NewTicker(10 * time.Minute)
	globalAlbumAliasCache.ticker = ticker
	globalAlbumAliasCache.cancel = cancel

	telemetry.GoSafe(
		refreshCtx, "album_alias_cache_refresh", func(asyncCtx context.Context) {
			defer ticker.Stop()
			for {
				select {
				case <-asyncCtx.Done():
					return
				case <-ticker.C:
					if err := globalAlbumAliasCache.RefreshFromDB(asyncCtx); err != nil {
						log.Warn(asyncCtx, "定时刷新专辑别名缓存失败", zap.Error(err))
					}
				}
			}
		},
	)
	return cancel
}
