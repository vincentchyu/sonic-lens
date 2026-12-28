package admin

import (
	"context"
	"sync"
	"time"

	artistprofilelogic "github.com/vincentchyu/sonic-lens/internal/logic/artistprofile"
	"github.com/vincentchyu/sonic-lens/internal/logic/genre"
	"github.com/vincentchyu/sonic-lens/internal/logic/insight"
	musicbrainzlogic "github.com/vincentchyu/sonic-lens/internal/logic/musicbrainz"
	neodblogic "github.com/vincentchyu/sonic-lens/internal/logic/neodb"
	pendingalbumlogic "github.com/vincentchyu/sonic-lens/internal/logic/pendingalbum"
	"github.com/vincentchyu/sonic-lens/internal/logic/track"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// CacheInvalidator 抽象写操作完成后的 Redis 缓存清理回调，避免 logic 层反向依赖 api 层。
type CacheInvalidator func(ctx context.Context, patterns ...string)

// Dependencies 汇集管理后台所需的底层业务服务依赖。
type Dependencies struct {
	TrackService         track.TrackService
	GenreService         genre.GenreService
	InsightService       insight.Service
	PendingAlbumService  pendingalbumlogic.Service
	MusicBrainzService   musicbrainzlogic.Service
	NeoDBService         neodblogic.Service
	ArtistProfileService artistprofilelogic.Service
	InvalidateCache      CacheInvalidator
}

// Service 是管理后台所有子域的统一编排中枢。
type Service struct {
	deps             Dependencies
	overviewMu       sync.RWMutex
	overviewCache    *OverviewResponse
	overviewCachedAt time.Time
}

// overviewCacheTTL 控制总览聚合数据的进程内短缓存时长，避免频繁刷新冲击数据库。
const overviewCacheTTL = 30 * time.Second

// NewService 创建管理后台编排服务实例。
func NewService(deps Dependencies) *Service {
	return &Service{deps: deps}
}

// ArtistProfileService 暴露艺术家资料子域服务，供 API 层直接编排 Last.fm 头像补齐等跨子域操作。
func (s *Service) ArtistProfileService() artistprofilelogic.Service {
	if s == nil {
		return nil
	}
	return s.deps.ArtistProfileService
}

func (s *Service) clearOverviewCache() {
	if s == nil {
		return
	}
	s.overviewMu.Lock()
	s.overviewCache = nil
	s.overviewCachedAt = time.Time{}
	s.overviewMu.Unlock()
}

func (s *Service) invalidateCache(ctx context.Context, patterns ...string) {
	if s == nil {
		return
	}
	s.clearOverviewCache()
	if s.deps.InvalidateCache == nil || len(patterns) == 0 {
		return
	}
	s.deps.InvalidateCache(ctx, patterns...)
}

// OverviewResponse 描述管理后台总览接口的聚合返回。
type OverviewResponse struct {
	Tables          []model.AdminTableMeta     `json:"tables"`
	Alerts          *model.AdminOverviewAlerts `json:"alerts"`
	DemoSeed        *model.DemoSeedStatus      `json:"demo_seed,omitempty"`
	TotalTables     int                        `json:"total_tables"`
	TotalRows       int64                      `json:"total_rows"`
	LatestChangeVer int64                      `json:"latest_change_version"`
	MediaBaseURL    string                     `json:"media_base_url,omitempty"`
}
