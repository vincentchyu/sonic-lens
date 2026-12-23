package d1sync

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

var (
	schedulerOnce     sync.Once
	d1ClientMu        sync.Mutex
	d1Client          *D1Client
	d1StatusMu        sync.RWMutex
	lastSyncAttemptAt time.Time
	lastSyncErr       string
)

func recordD1SchedulerStatus(attemptAt time.Time, err error) {
	d1StatusMu.Lock()
	defer d1StatusMu.Unlock()
	lastSyncAttemptAt = attemptAt
	if err != nil {
		lastSyncErr = err.Error()
	} else {
		lastSyncErr = ""
	}
}

func getD1SchedulerLastStatus() (time.Time, string) {
	d1StatusMu.RLock()
	defer d1StatusMu.RUnlock()
	return lastSyncAttemptAt, lastSyncErr
}

const (
	d1DefaultSyncInterval   = 24 * time.Hour
	d1InitRetryBackoff      = 5 * time.Minute
	d1DailyResetBuffer      = 5 * time.Minute
	d1MinDailyResetWaitTime = time.Minute
)

// StartD1SyncScheduler 启动 D1 同步定时器（具备初始化自愈与日限额自动恢复能力）。
func StartD1SyncScheduler(ctx context.Context) {
	schedulerOnce.Do(
		func() {
			cfg := config.ConfigObj.Cloudflare
			if !cfg.SyncEnabled {
				log.Info(ctx, "D1 同步已在配置中禁用")
				return
			}
			if cfg.AccountID == "" || cfg.APIToken == "" || cfg.D1DatabaseID == "" {
				log.Warn(ctx, "D1 同步配置不完整，跳过启动调度器")
				return
			}

			telemetry.GoOnlySafe(
				ctx, func(asyncCtx context.Context) {
					defer closeGlobalD1Client(asyncCtx)
					runSyncLoop(asyncCtx, &cfg)
				},
			)
		},
	)
}

func closeGlobalD1Client(ctx context.Context) {
	d1ClientMu.Lock()
	client := d1Client
	d1Client = nil
	d1ClientMu.Unlock()

	if client != nil {
		if err := client.Close(); err != nil {
			log.Error(ctx, "关闭 D1 客户端失败", zap.Error(err))
		}
	}
}

func ensureD1Client(ctx context.Context, cfg *config.CloudflareConfig) (*D1Client, error) {
	d1ClientMu.Lock()
	defer d1ClientMu.Unlock()

	if d1Client != nil {
		return d1Client, nil
	}
	if cfg == nil {
		return nil, fmt.Errorf("cloudflare config is nil")
	}
	client, err := NewD1Client(cfg)
	if err != nil {
		return nil, err
	}
	d1Client = client
	return d1Client, nil
}

// durationUntilNextD1Reset 计算距离下一次 Cloudflare D1 日限额重置（次日 00:05 UTC）的等待时长。
func durationUntilNextD1Reset(now time.Time) time.Duration {
	utcNow := now.UTC()
	nextReset := time.Date(utcNow.Year(), utcNow.Month(), utcNow.Day()+1, 0, 0, 0, 0, time.UTC).
		Add(d1DailyResetBuffer)
	wait := nextReset.Sub(utcNow)
	return max(wait, d1MinDailyResetWaitTime)
}

func resolveNextWaitDuration(err error, syncInterval time.Duration, now time.Time) time.Duration {
	if err == nil {
		return syncInterval
	}
	if isD1DailyLimitError(err) {
		return durationUntilNextD1Reset(now)
	}
	// 初始化尚未成功时按较短周期重试，防止偶发网络抖动需要干等整轮周期。
	d1ClientMu.Lock()
	hasClient := d1Client != nil
	d1ClientMu.Unlock()
	if !hasClient {
		return min(d1InitRetryBackoff, syncInterval)
	}
	return syncInterval
}

func runSyncOnce(ctx context.Context, cfg *config.CloudflareConfig) error {
	client, err := ensureD1Client(ctx, cfg)
	if err != nil {
		return fmt.Errorf("初始化 D1 客户端失败: %w", err)
	}
	if err := client.SyncAll(ctx, true); err != nil {
		if errors.Is(err, ErrD1SyncAlreadyRunning) {
			log.Warn(ctx, "已有 D1 同步任务正在运行，跳过本轮调度")
			return nil
		}
		return err
	}
	return nil
}

// runSyncLoop 运行 D1 定时同步主循环。
func runSyncLoop(ctx context.Context, cfg *config.CloudflareConfig) {
	syncInterval := d1DefaultSyncInterval
	if cfg != nil && cfg.SyncInterval > 0 {
		syncInterval = time.Duration(cfg.SyncInterval) * time.Hour
	}

	log.Info(ctx, "D1 同步调度器已启动", zap.Duration("interval", syncInterval))

	for {
		log.Info(ctx, "开始执行 D1 增量同步")
		err := runSyncOnce(ctx, cfg)
		recordD1SchedulerStatus(time.Now(), err)
		if err != nil {
			if isD1DailyLimitError(err) {
				wait := durationUntilNextD1Reset(time.Now())
				log.Warn(
					ctx, "D1 每日写入限额已耗尽，调度器进入长退避等待次日 UTC 重置",
					zap.Duration("wait_duration", wait),
					zap.Time("resume_at", time.Now().Add(wait)),
					zap.Error(err),
				)
			} else {
				log.Error(ctx, "D1 定时同步失败", zap.Error(err))
			}
		} else {
			log.Info(ctx, "D1 增量同步完成")
		}

		waitDuration := resolveNextWaitDuration(err, syncInterval, time.Now())
		timer := time.NewTimer(waitDuration)
		select {
		case <-timer.C:
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			log.Info(ctx, "D1 同步调度器已停止")
			return
		}
	}
}

// TriggerManualSync 手动触发同步（用于测试或管理）。
func TriggerManualSync(ctx context.Context, fullSync bool) error {
	d1ClientMu.Lock()
	client := d1Client
	d1ClientMu.Unlock()

	if client == nil {
		return ErrD1ClientNotInitialized
	}

	log.Info(ctx, "手动触发 D1 同步", zap.Bool("full_sync", fullSync))
	return client.SyncAll(ctx, !fullSync)
}

var ErrD1ClientNotInitialized = fmt.Errorf("D1 client not initialized")
