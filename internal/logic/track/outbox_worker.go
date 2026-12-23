package track

import (
	"context"
	"encoding/json"
	"errors"
	"hash/fnv"
	"math/rand/v2"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/scrobbleprovider"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	outboxPollInterval   = 60 * time.Second
	outboxBatchLimit     = 100
	outboxMaxRetryCount  = 20
	outboxMaxAgeDuration = 7 * 24 * time.Hour
)

var outboxBackoffSchedule = []time.Duration{
	1 * time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	1 * time.Hour,
	6 * time.Hour,
}

type outboxFavoriteMeta struct {
	Artist        string              `json:"artist"`
	Album         string              `json:"album"`
	Track         string              `json:"track"`
	TrackMetadata model.TrackMetadata `json:"track_metadata"`
}

type scrobbleOutboxPayload struct {
	Track     scrobbleprovider.TrackPayload `json:"track"`
	Favorited bool                          `json:"favorited,omitzero"`
	SetParams *outboxFavoriteMeta           `json:"set_params,omitempty"`
}

// StartScrobbleOutboxWorker 启动后台 60 秒 Outbox 补推协程（支持熔断跳过、指数退避与单端批量 import）。
func StartScrobbleOutboxWorker(ctx context.Context, stop <-chan struct{}) {
	telemetry.GoOnlySafe(ctx, func(workerCtx context.Context) {
		ticker := time.NewTicker(outboxPollInterval)
		defer ticker.Stop()

		for {
			select {
			case <-stop:
				return
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				if processed := ProcessDueScrobbleOutbox(workerCtx); processed > 0 {
					log.Info(workerCtx, "Outbox 后台补推批次执行完成", zap.Int("processed", processed))
				}
			}
		}
	})
}

func computeOutboxNextRetry(now time.Time, retryCount int) time.Time {
	idx := min(max(retryCount-1, 0), len(outboxBackoffSchedule)-1)
	base := outboxBackoffSchedule[idx]
	// 添加 ±10% 随机抖动，防止远端恢复瞬间产生请求风暴。
	jitterFactor := 0.9 + rand.Float64()*0.2
	return now.Add(time.Duration(float64(base) * jitterFactor))
}

func enqueueScrobbleOutbox(
	ctx context.Context,
	provider scrobbleprovider.ProviderName,
	opType string,
	refID int64,
	payload scrobbleOutboxPayload,
	causeErr error,
) {
	if model.GetDB() == nil || refID <= 0 {
		return
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		log.Warn(ctx, "序列化 scrobble_outbox 载荷失败", zap.Error(err))
		return
	}
	now := timeNow()
	lastErr := ""
	if causeErr != nil {
		lastErr = causeErr.Error()
		if len(lastErr) > 500 {
			lastErr = lastErr[:500]
		}
	}
	item := &model.ScrobbleOutbox{
		Provider:    string(provider),
		OpType:      opType,
		RefID:       refID,
		PayloadJSON: string(encoded),
		Status:      model.ScrobbleOutboxStatusPending,
		RetryCount:  0,
		NextRetryAt: computeOutboxNextRetry(now, 1),
		LastError:   lastErr,
	}
	if err := model.UpsertScrobbleOutbox(ctx, item); err != nil {
		log.Warn(ctx, "写入 scrobble_outbox 失败", zap.String("provider", string(provider)), zap.String("op_type", opType), zap.Int64("ref_id", refID), zap.Error(err))
	}
}

// favoriteOutboxRefID 为缺少单条事件 ID 的收藏意图生成稳定的正整数引用键（限制在 53 位 JS 安全整数范围内），实现同曲目幂等覆盖且不丢失前端精度。
func favoriteOutboxRefID(artist, album, trackName string, trackNumber, discNumber int8) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(artist))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(album))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(trackName))
	_, _ = h.Write([]byte{byte(discNumber), byte(trackNumber)})
	return int64(h.Sum64() & 0x001fffffffffffff)
}

// ProcessDueScrobbleOutbox 单次扫描并处理到期的 Outbox 外发记录，返回本次已完结记录数。
func ProcessDueScrobbleOutbox(ctx context.Context) int {
	if model.GetDB() == nil {
		return 0
	}
	now := timeNow()
	items, err := model.ListDueScrobbleOutbox(ctx, now, outboxBatchLimit)
	if err != nil || len(items) == 0 {
		if err != nil {
			log.Warn(ctx, "扫描 scrobble_outbox 到期任务失败", zap.Error(err))
		}
		return 0
	}

	dispatcher := scrobbleprovider.DefaultDispatcher()
	type groupKey struct {
		provider scrobbleprovider.ProviderName
		opType   string
	}
	grouped := make(map[groupKey][]*model.ScrobbleOutbox)
	for _, item := range items {
		k := groupKey{provider: scrobbleprovider.ProviderName(item.Provider), opType: item.OpType}
		grouped[k] = append(grouped[k], item)
	}

	doneTotal := 0
	for key, batch := range grouped {
		if dispatcher.IsCircuitOpen(key.provider) {
			continue
		}
		switch key.opType {
		case model.ScrobbleOutboxOpScrobble:
			doneTotal += processOutboxScrobbleBatch(ctx, dispatcher, key.provider, batch, now)
		case model.ScrobbleOutboxOpFavorite:
			doneTotal += processOutboxFavoriteBatch(ctx, dispatcher, key.provider, batch, now)
		}
	}
	return doneTotal
}

func processOutboxScrobbleBatch(
	ctx context.Context,
	dispatcher *scrobbleprovider.Dispatcher,
	provider scrobbleprovider.ProviderName,
	batch []*model.ScrobbleOutbox,
	now time.Time,
) int {
	payloads := make([]scrobbleprovider.TrackPayload, 0, len(batch))
	validItems := make([]*model.ScrobbleOutbox, 0, len(batch))
	for _, item := range batch {
		var p scrobbleOutboxPayload
		if err := json.Unmarshal([]byte(item.PayloadJSON), &p); err != nil {
			_ = model.MarkScrobbleOutboxRetry(ctx, item.ID, outboxMaxRetryCount, now, "payload 解析失败: "+err.Error(), true)
			continue
		}
		payloads = append(payloads, p.Track)
		validItems = append(validItems, item)
	}
	if len(validItems) == 0 {
		return 0
	}

	if err := dispatcher.ScrobbleBatchToProvider(ctx, provider, payloads); err != nil {
		// 熔断开启属于保护性短路，不应消耗重试次数或将任务推迟至数小时后。
		if errors.Is(err, scrobbleprovider.ErrCircuitOpen) {
			return 0
		}
		for _, item := range validItems {
			nextRetry := item.RetryCount + 1
			dead := nextRetry >= outboxMaxRetryCount || now.Sub(item.CreatedAt) > outboxMaxAgeDuration
			_ = model.MarkScrobbleOutboxRetry(ctx, item.ID, nextRetry, computeOutboxNextRetry(now, nextRetry), err.Error(), dead)
		}
		return 0
	}

	ids := make([]int64, 0, len(validItems))
	for _, item := range validItems {
		ids = append(ids, item.ID)
	}
	if err := model.MarkScrobbleOutboxDone(ctx, ids); err != nil {
		log.Warn(ctx, "批量标记 scrobble_outbox done 失败", zap.Error(err))
		return 0
	}

	for _, item := range validItems {
		hasPending, err := model.HasPendingScrobbleOutboxForRef(ctx, model.ScrobbleOutboxOpScrobble, item.RefID)
		if err == nil && !hasPending && item.RefID > 0 {
			_ = modelBatchUpdateScrobbledStatus(ctx, []int64{item.RefID}, true)
		}
	}
	return len(ids)
}

func processOutboxFavoriteBatch(
	ctx context.Context,
	dispatcher *scrobbleprovider.Dispatcher,
	provider scrobbleprovider.ProviderName,
	batch []*model.ScrobbleOutbox,
	now time.Time,
) int {
	doneCount := 0
	for _, item := range batch {
		var p scrobbleOutboxPayload
		if err := json.Unmarshal([]byte(item.PayloadJSON), &p); err != nil {
			_ = model.MarkScrobbleOutboxRetry(ctx, item.ID, outboxMaxRetryCount, now, "payload 解析失败: "+err.Error(), true)
			continue
		}
		res := dispatcher.SetFavoriteToProvider(ctx, provider, p.Track, p.Favorited)
		if res.Succeeded {
			if p.SetParams != nil {
				params := model.SetFavoriteParams{
					Ctx:           ctx,
					Artist:        p.SetParams.Artist,
					Album:         p.SetParams.Album,
					Track:         p.SetParams.Track,
					IsFavorite:    p.Favorited,
					TrackMetadata: p.SetParams.TrackMetadata,
				}
				switch provider {
				case scrobbleprovider.ProviderListenBrainz:
					_ = modelSetListenBrainzFavorite(params)
				case scrobbleprovider.ProviderLastFM:
					_ = modelSetLastFmFavorite(params)
				}
			}
			_ = model.MarkScrobbleOutboxDone(ctx, []int64{item.ID})
			doneCount++
			continue
		}
		if res.Degraded {
			_ = model.MarkScrobbleOutboxDone(ctx, []int64{item.ID})
			doneCount++
			continue
		}
		// 熔断开启属于保护性短路，跳过本轮不消耗重试次数或指数退避。
		if errors.Is(res.Err, scrobbleprovider.ErrCircuitOpen) {
			continue
		}
		nextRetry := item.RetryCount + 1
		dead := nextRetry >= outboxMaxRetryCount || now.Sub(item.CreatedAt) > outboxMaxAgeDuration
		errMsg := ""
		if res.Err != nil {
			errMsg = res.Err.Error()
		}
		_ = model.MarkScrobbleOutboxRetry(ctx, item.ID, nextRetry, computeOutboxNextRetry(now, nextRetry), errMsg, dead)
	}
	return doneCount
}
