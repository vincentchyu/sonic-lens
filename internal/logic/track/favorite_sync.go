package track

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// FavoriteSyncStatus 定义单个外部平台收藏同步的结构化状态。
const (
	FavoriteSyncStatusSynced       = "synced"
	FavoriteSyncStatusQueuedOutbox = "queued_outbox"
	FavoriteSyncStatusDegraded     = "degraded"
	FavoriteSyncStatusUnsupported  = "unsupported"
)

// FavoriteProviderSyncResult 描述单平台外部收藏同步执行结果。
type FavoriteProviderSyncResult struct {
	Provider string `json:"provider"`
	EventID  int64  `json:"event_id,omitempty"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

// TrackFavoriteSyncInput 描述面向指定曲目与目标平台的外部收藏同步请求。
type TrackFavoriteSyncInput struct {
	Track      *model.Track
	Providers  []string
	IsFavorite bool
}

// SyncTrackFavoriteToProviders 按指定平台发起外部收藏同步：
// 先写入 track_favorite_event 意图留痕，再经由统一 Dispatcher 调度；
// 成功则回写本地 track 表并将事件标记 applied=true，失败/熔断则复用 scrobble_outbox 自动补推。
func SyncTrackFavoriteToProviders(ctx context.Context, input TrackFavoriteSyncInput) ([]FavoriteProviderSyncResult, error) {
	if input.Track == nil || input.Track.ID <= 0 {
		return nil, fmt.Errorf("曲目信息无效")
	}
	if len(input.Providers) == 0 {
		return nil, fmt.Errorf("请至少选择一个目标平台")
	}

	t := input.Track
	mbids := resolveScrobbleMBIDs(
		ctx,
		t.Artist,
		t.Album,
		t.AlbumSubtitle,
		t.Track,
		t.TrackNumber,
		t.DiscNumber,
		t.MusicBrainzID,
		0,
	)
	meta := model.TrackMetadata{
		AlbumArtist:   t.AlbumArtist,
		AlbumSubtitle: t.AlbumSubtitle,
		TrackNumber:   t.TrackNumber,
		DiscNumber:    t.DiscNumber,
		Duration:      t.Duration,
		Genre:         t.Genre,
		Composer:      t.Composer,
		ReleaseDate:   t.ReleaseDate,
		MusicBrainzID: t.MusicBrainzID,
		PlayerType:    t.Source,
		BundleID:      t.BundleID,
		UniqueID:      t.UniqueID,
	}
	payload := scrobbleprovider.TrackPayload{
		Artist:        t.Artist,
		AlbumArtist:   t.AlbumArtist,
		Album:         t.Album,
		Track:         t.Track,
		TrackNumber:   int64(t.TrackNumber),
		DiscNumber:    int64(t.DiscNumber),
		DurationSec:   t.Duration,
		RecordingMBID: mbids.RecordingMBID,
		ReleaseMBID:   mbids.ReleaseMBID,
		MediaPlayer:   t.Source,
	}
	setParams := model.SetFavoriteParams{
		Ctx:           ctx,
		Artist:        t.Artist,
		Album:         t.Album,
		Track:         t.Track,
		IsFavorite:    input.IsFavorite,
		TrackMetadata: meta,
	}

	results := make([]FavoriteProviderSyncResult, 0, len(input.Providers))
	seen := make(map[string]bool, len(input.Providers))

	for _, rawProvider := range input.Providers {
		p := strings.ToLower(strings.TrimSpace(rawProvider))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true

		switch p {
		case "apple_music", "apple music":
			results = append(results, FavoriteProviderSyncResult{
				Provider: "apple_music",
				Status:   FavoriteSyncStatusUnsupported,
				Message:  "Apple Music 仅支持宿主当前正在播放曲目实时操作，历史曲目请使用基础元数据本地纠偏",
			})
		case string(scrobbleprovider.ProviderLastFM), "last.fm":
			results = append(results, syncSingleRemoteFavorite(
				ctx,
				t,
				scrobbleprovider.ProviderLastFM,
				model.TrackFavoriteEventSourceLastFm,
				payload,
				setParams,
				modelSetLastFmFavorite,
			))
		case string(scrobbleprovider.ProviderListenBrainz):
			results = append(results, syncSingleRemoteFavorite(
				ctx,
				t,
				scrobbleprovider.ProviderListenBrainz,
				model.TrackFavoriteEventSourceListenBrainz,
				payload,
				setParams,
				modelSetListenBrainzFavorite,
			))
		default:
			results = append(results, FavoriteProviderSyncResult{
				Provider: p,
				Status:   FavoriteSyncStatusUnsupported,
				Message:  fmt.Sprintf("不支持的目标平台: %s", rawProvider),
			})
		}
	}

	return results, nil
}

func syncSingleRemoteFavorite(
	ctx context.Context,
	t *model.Track,
	provider scrobbleprovider.ProviderName,
	eventSource string,
	payload scrobbleprovider.TrackPayload,
	setParams model.SetFavoriteParams,
	applyLocal func(model.SetFavoriteParams) error,
) FavoriteProviderSyncResult {
	event := &model.TrackFavoriteEvent{
		Source:           eventSource,
		ProviderFavorite: setParams.IsFavorite,
		Artist:           t.Artist,
		Album:            t.Album,
		AlbumSubtitle:    t.AlbumSubtitle,
		Track:            t.Track,
		AlbumArtist:      t.AlbumArtist,
		TrackNumber:      t.TrackNumber,
		DiscNumber:       t.DiscNumber,
		MusicBrainzID:    t.MusicBrainzID,
		Duration:         t.Duration,
		BundleID:         t.BundleID,
		UniqueID:         t.UniqueID,
		ResolvedTrackID:  t.ID,
		ResolutionStatus: model.TrackFavoriteEventResolutionResolved,
		Applied:          false,
	}
	if err := model.CreateTrackFavoriteEvent(ctx, event); err != nil {
		log.Warn(ctx, "创建后台收藏意图事件失败", zap.String("provider", string(provider)), zap.Int64("track_id", t.ID), zap.Error(err))
	}

	res := scrobbleDispatchSetFavoriteToProvider(ctx, provider, payload, setParams.IsFavorite)
	if res.Succeeded {
		if err := applyLocal(setParams); err != nil {
			log.Warn(ctx, "外部收藏同步成功后回写本地 track 表失败", zap.String("provider", string(provider)), zap.Int64("track_id", t.ID), zap.Error(err))
			return FavoriteProviderSyncResult{
				Provider: string(provider),
				EventID:  event.ID,
				Status:   FavoriteSyncStatusSynced,
				Message:  fmt.Sprintf("远端已同步，但回写本地失败: %v", err),
			}
		}
		if event.ID > 0 {
			_, _ = model.AdminUpdateTrackFavoriteEvent(ctx, event.ID, map[string]any{"applied": true})
		}
		return FavoriteProviderSyncResult{
			Provider: string(provider),
			EventID:  event.ID,
			Status:   FavoriteSyncStatusSynced,
			Message:  "已同步至外部平台并回写本地状态",
		}
	}

	if res.Degraded {
		msg := "远端接口已降级跳过"
		if res.Err != nil {
			msg = fmt.Sprintf("远端接口已降级跳过: %v", res.Err)
		}
		return FavoriteProviderSyncResult{
			Provider: string(provider),
			EventID:  event.ID,
			Status:   FavoriteSyncStatusDegraded,
			Message:  msg,
		}
	}

	if res.Err != nil {
		enqueueScrobbleOutbox(
			ctx,
			provider,
			model.ScrobbleOutboxOpFavorite,
			favoriteOutboxRefID(setParams.Artist, setParams.Album, setParams.Track, setParams.TrackMetadata.TrackNumber, setParams.TrackMetadata.DiscNumber),
			scrobbleOutboxPayload{
				Track:     payload,
				Favorited: setParams.IsFavorite,
				SetParams: &outboxFavoriteMeta{
					Artist:        setParams.Artist,
					Album:         setParams.Album,
					Track:         setParams.Track,
					TrackMetadata: setParams.TrackMetadata,
				},
			},
			res.Err,
		)
		return FavoriteProviderSyncResult{
			Provider: string(provider),
			EventID:  event.ID,
			Status:   FavoriteSyncStatusQueuedOutbox,
			Message:  fmt.Sprintf("实时同步失败，已写入 scrobble_outbox 等待后台补推: %v", res.Err),
		}
	}

	return FavoriteProviderSyncResult{
		Provider: string(provider),
		EventID:  event.ID,
		Status:   FavoriteSyncStatusDegraded,
		Message:  "未启用或未执行远端同步",
	}
}
