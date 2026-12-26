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
	"github.com/vincentchyu/sonic-lens/internal/logic/genre"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

func init() {
	model.SetGenreCacheResolver(func(tag string) (string, string, bool) {
		return globalGenreCache.ResolveCanonicalGenreDetail(tag)
	})
}

// genreData 存储 GenreCache 的核心数据，用于原子替换 (COW)
type genreData struct {
	c2E           map[string]string // 中文 -> 英文
	e2C           map[string]string // 英文 -> 中文
	e2cNormalized map[string]string // 小写英文 -> 认证的 Title Case 英文标准名
	lastUpdate    time.Time
}

// GenreCache represents a cache for genre c2E
type GenreCache struct {
	data atomic.Pointer[genreData]

	ticker *time.Ticker
	cancel context.CancelFunc

	genreService genre.GenreService
}

// NewGenreCache creates a new genre cache
func NewGenreCache() *GenreCache {
	gc := &GenreCache{
		genreService: genre.NewGenreService(),
	}
	// 初始化一个空数据对象，避免 Load() 返回 nil
	gc.data.Store(&genreData{
		c2E:           make(map[string]string),
		e2C:           make(map[string]string),
		e2cNormalized: make(map[string]string),
	})
	return gc
}

// GetC2E retrieves the English genre name for a Chinese genre name
func (gc *GenreCache) GetC2E(chineseGenre string) (string, bool) {
	d := gc.data.Load()
	if d == nil {
		return "", false
	}
	englishGenre, exists := d.c2E[chineseGenre]
	return englishGenre, exists
}

func (gc *GenreCache) GetE2C(englishGenre string) (string, bool) {
	d := gc.data.Load()
	if d == nil {
		return "", false
	}
	chineseGenre, exists := d.e2C[englishGenre]
	return chineseGenre, exists
}

// ResolveCanonicalGenre 在已认证的物理表流派缓存中解析标准英文 Title Case 名：
// 1. 若为中文，查 c2E 缓存；
// 2. 若为英文，忽略大小写查 e2cNormalized 缓存（如 "folk" -> "Folk", "chinese rock" -> "Chinese Rock"）
func (gc *GenreCache) ResolveCanonicalGenre(tag string) (string, bool) {
	eng, _, ok := gc.ResolveCanonicalGenreDetail(tag)
	return eng, ok
}

// ResolveCanonicalGenreDetail 在已认证的物理表流派缓存中解析标准英文 Title Case 名与对应中文名：
// 统一应用 GenreCustomFit 与 NormalizeChineseGenre，彻底拉齐全站流派匹配能力
func (gc *GenreCache) ResolveCanonicalGenreDetail(tag string) (eng string, zh string, matched bool) {
	d := gc.data.Load()
	if d == nil {
		return "", "", false
	}
	clean := strings.TrimSpace(tag)
	if clean == "" {
		return "", "", false
	}

	// 1. 前置应用人工干预与特定平台差异适配 (如 "Rock & Roll" -> "Rock", "韓國流行樂" -> "韩语流行乐")
	clean = common.GenreCustomFit(clean)

	// 2. 若包含中文：支持直接匹配及去末尾“乐”字规范化匹配 (如 "爵士乐" -> "爵士" -> "Jazz")
	if common.IsExistsChineseSimplified(clean) {
		simplified := common.ConversionSimplifiedFx(clean)
		if english, ok := d.c2E[simplified]; ok && english != "" {
			zhName := simplified
			if canonicalZh := d.e2C[english]; canonicalZh != "" {
				zhName = canonicalZh
			}
			return english, zhName, true
		}

		normalizedZh := common.NormalizeChineseGenre(simplified)
		if english, ok := d.c2E[normalizedZh]; ok && english != "" {
			zhName := normalizedZh
			if canonicalZh := d.e2C[english]; canonicalZh != "" {
				zhName = canonicalZh
			}
			return english, zhName, true
		}

		return "", simplified, false
	}

	// 3. 若为纯英文：忽略大小写匹配 Title Case 标准名
	lower := strings.ToLower(clean)
	if canonical, ok := d.e2cNormalized[lower]; ok && canonical != "" {
		zhName := d.e2C[canonical]
		return canonical, zhName, true
	}

	return "", "", false
}

// SetAll updates the cache with all genre mappings
func (gc *GenreCache) SetAll(c2EMap, e2CMap map[string]string) {
	gc.SetAllWithNormalized(c2EMap, e2CMap, make(map[string]string))
}

// SetAllWithNormalized updates the cache with all genre mappings and lower case index
func (gc *GenreCache) SetAllWithNormalized(c2EMap, e2CMap, e2cNormMap map[string]string) {
	newData := &genreData{
		c2E:           c2EMap,
		e2C:           e2CMap,
		e2cNormalized: e2cNormMap,
		lastUpdate:    time.Now(),
	}
	gc.data.Store(newData)

	// 记录日志，说明更新成功及条目数
	log.Info(context.Background(), "Genre 映射缓存已原子更新",
		zap.Int("c2e_count", len(c2EMap)),
		zap.Int("e2c_count", len(e2CMap)),
		zap.Int("e2c_norm_count", len(e2cNormMap)),
		zap.Time("last_update", newData.lastUpdate))
}

// GetAll returns all genre mappings (copy for safety)
func (gc *GenreCache) GetAll() map[string]string {
	d := gc.data.Load()
	if d == nil {
		return make(map[string]string)
	}

	// Create a copy to avoid race conditions
	result := make(map[string]string, len(d.c2E))
	for k, v := range d.c2E {
		result[k] = v
	}
	return result
}

// GetLastUpdate returns the last update time of the cache
func (gc *GenreCache) GetLastUpdate() time.Time {
	d := gc.data.Load()
	if d == nil {
		return time.Time{}
	}
	return d.lastUpdate
}

// registerGenreMapping 将单个流派别名（中/英）注册指向权威标准英文名。
func registerGenreMapping(c2e, e2cNormalized map[string]string, alias, canonical string) {
	clean := strings.TrimSpace(alias)
	if clean == "" || canonical == "" {
		return
	}
	if common.IsExistsChineseSimplified(clean) {
		zhClean := strings.TrimSpace(common.ConversionSimplifiedFx(clean))
		c2e[clean] = canonical
		c2e[zhClean] = canonical
		c2e[common.NormalizeChineseGenre(zhClean)] = canonical
		c2e[common.GenreCustomFit(zhClean)] = canonical
	}
	e2cNormalized[strings.ToLower(clean)] = canonical
}

// buildGenreCacheMaps 从流派实体列表构建 C2E、E2C 与小写索引，
// 自动支持 extra.merged_into 重定向与 extra.aliases 多别名解析。
func buildGenreCacheMaps(genres []*model.Genre) (c2e, e2c, e2cNormalized map[string]string) {
	c2e = make(map[string]string, len(genres))
	e2c = make(map[string]string, len(genres))
	e2cNormalized = make(map[string]string, len(genres))
	for _, genreDB := range genres {
		nameClean := strings.TrimSpace(genreDB.Name)
		if nameClean == "" {
			continue
		}
		meta := model.ParseGenreExtra(genreDB.Extra)
		if meta.MergedIntoName != "" {
			// 已合并归档流派仅作为别名重定向至目标标准流派，不再作为独立标准名注册。
			registerGenreMapping(c2e, e2cNormalized, nameClean, meta.MergedIntoName)
			if genreDB.NameZh != "" {
				registerGenreMapping(c2e, e2cNormalized, genreDB.NameZh, meta.MergedIntoName)
			}
			continue
		}
		e2c[nameClean] = genreDB.NameZh
		e2cNormalized[strings.ToLower(nameClean)] = nameClean
		if genreDB.NameZh != "" {
			registerGenreMapping(c2e, e2cNormalized, genreDB.NameZh, nameClean)
		}
		for _, alias := range meta.Aliases {
			registerGenreMapping(c2e, e2cNormalized, alias, nameClean)
		}
	}
	return c2e, e2c, e2cNormalized
}

// RefreshFromDB refreshes the cache with c2E from the database
func (gc *GenreCache) RefreshFromDB(ctx context.Context) error {
	count, err := gc.genreService.GetGenreCount(ctx)
	if err != nil {
		return err
	}
	genres, err := gc.genreService.GetAllGenres(ctx, int(count), 0)
	if err != nil {
		log.Warn(ctx, "从数据库刷新 Genre 失败", zap.Error(err))
		return err
	}
	c2e, e2c, e2cNormalized := buildGenreCacheMaps(genres)
	gc.SetAllWithNormalized(c2e, e2c, e2cNormalized)
	log.Info(ctx, "从数据库刷新 Genre 成功", zap.Int("数量", len(genres)))
	return nil
}

// StartRefreshTimer starts a timer to refresh the genre cache every 6 hours
func (gc *GenreCache) StartRefreshTimer(ctx context.Context) context.CancelFunc {
	// Cancel any existing timer
	if gc.cancel != nil {
		gc.cancel()
	}

	// Create a new context for the timer
	timerCtx, cancel := context.WithCancel(ctx)
	gc.cancel = cancel

	// Create a ticker for 6 hours
	gc.ticker = time.NewTicker(1 * time.Hour)

	telemetry.GoOnlySafe(
		timerCtx, func(asyncCtx context.Context) {
			defer gc.ticker.Stop()

			// Refresh immediately on startup
			if err := gc.RefreshFromDB(asyncCtx); err != nil {
				log.Error(asyncCtx, "Failed to refresh genre cache on startup", zap.Error(err))
			}

			for {
				select {
				case <-gc.ticker.C:
					if err := gc.RefreshFromDB(asyncCtx); err != nil {
						log.Error(asyncCtx, "刷新 Genre 缓存失败", zap.Error(err))
					} else {
						log.Info(asyncCtx, "Genre 缓存定时刷新成功")
					}
				case <-asyncCtx.Done():
					log.Info(asyncCtx, "Genre 缓存刷新任务退出")
					return
				}
			}
		},
	)

	return gc.cancel
}

// StopRefreshTimer stops the refresh timer
func (gc *GenreCache) StopRefreshTimer() {
	if gc.cancel != nil {
		gc.cancel()
		gc.cancel = nil
	}
}

// Global genre cache instance
var globalGenreCache = NewGenreCache()

// InitializeGenreCache initializes the global genre cache with a refresh timer
func InitializeGenreCache(ctx context.Context) context.CancelFunc {
	return globalGenreCache.StartRefreshTimer(ctx)
}

// GetGenreCache returns the global genre cache instance
func GetGenreCache() *GenreCache {
	return globalGenreCache
}

// GetEnglishGenre 从缓存中获取风格对应的英文标准名（全量收口至 ResolveCanonicalGenre 统一抽象）
func GetEnglishGenre(genre string) string {
	if eng, ok := globalGenreCache.ResolveCanonicalGenre(genre); ok && eng != "" {
		return eng
	}
	return genre
}
