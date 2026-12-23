package model

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

const (
	// ScrobbleOutboxOpScrobble 表示达标听歌上报外发任务。
	ScrobbleOutboxOpScrobble = "scrobble"
	// ScrobbleOutboxOpFavorite 表示远端收藏同步外发任务。
	ScrobbleOutboxOpFavorite = "favorite"

	// ScrobbleOutboxStatusPending 表示待后台补推。
	ScrobbleOutboxStatusPending = "pending"
	// ScrobbleOutboxStatusDone 表示已投递完成或已按策略降级完结。
	ScrobbleOutboxStatusDone = "done"
	// ScrobbleOutboxStatusDead 表示超过重试阈值或过期，需人工介入。
	ScrobbleOutboxStatusDead = "dead"
)

// ScrobbleOutbox 是按上报端独立记账的通用异步外发表，用于吸收外部服务抖动并支持批量聚合补推。
type ScrobbleOutbox struct {
	ID          int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Provider    string    `gorm:"column:provider;type:varchar(32);not null;uniqueIndex:uidx_so_provider_op_ref" json:"provider"`
	OpType      string    `gorm:"column:op_type;type:varchar(32);not null;uniqueIndex:uidx_so_provider_op_ref" json:"op_type"`
	RefID       int64     `gorm:"column:ref_id;type:bigint;not null;uniqueIndex:uidx_so_provider_op_ref" json:"ref_id"`
	PayloadJSON string    `gorm:"column:payload_json;type:longtext;not null" json:"payload_json"`
	Status      string    `gorm:"column:status;type:varchar(16);not null;default:'pending';index:idx_so_status_retry" json:"status"`
	RetryCount  int       `gorm:"column:retry_count;type:int;not null;default:0" json:"retry_count"`
	NextRetryAt time.Time `gorm:"column:next_retry_at;type:timestamp;not null;index:idx_so_status_retry" json:"next_retry_at"`
	LastError   string    `gorm:"column:last_error;type:varchar(512)" json:"last_error"`
	CreatedAt   time.Time `gorm:"column:created_at;type:timestamp;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;type:timestamp;default:CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP" json:"updated_at"`
}

// TableName 指定 GORM 映射表名为 scrobble_outbox。
func (ScrobbleOutbox) TableName() string {
	return "scrobble_outbox"
}

// ScrobbleOutboxStat 描述单个上报端的 Outbox 积压统计。
type ScrobbleOutboxStat struct {
	Pending int64 `json:"pending"`
	Dead    int64 `json:"dead"`
}

// UpsertScrobbleOutbox 按 (provider, op_type, ref_id) 幂等写入或刷新待补推任务（兼容 MySQL 与 SQLite）。
func UpsertScrobbleOutbox(ctx context.Context, item *ScrobbleOutbox) error {
	if item == nil {
		return errors.New("scrobble outbox item is nil")
	}
	if item.Status == "" {
		item.Status = ScrobbleOutboxStatusPending
	}
	if item.NextRetryAt.IsZero() {
		item.NextRetryAt = time.Now()
	}
	return InTx(ctx, func(tx *gorm.DB) error {
		var existing ScrobbleOutbox
		err := tx.Where(
			"provider = ? AND op_type = ? AND ref_id = ?",
			item.Provider, item.OpType, item.RefID,
		).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(item).Error
		}
		if err != nil {
			return err
		}
		return tx.Model(&existing).Updates(map[string]any{
			"payload_json":  item.PayloadJSON,
			"status":        item.Status,
			"retry_count":   item.RetryCount,
			"next_retry_at": item.NextRetryAt,
			"last_error":    item.LastError,
		}).Error
	})
}

// ListDueScrobbleOutbox 查询已到重试时间的待投递外发任务。
func ListDueScrobbleOutbox(ctx context.Context, now time.Time, limit int) ([]*ScrobbleOutbox, error) {
	if limit <= 0 {
		limit = 100
	}
	var items []*ScrobbleOutbox
	err := GetDB().WithContext(ctx).
		Where("status = ? AND next_retry_at <= ?", ScrobbleOutboxStatusPending, now).
		Order("provider ASC, op_type ASC, id ASC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

// MarkScrobbleOutboxDone 批量将指定 Outbox 记录标记为完成。
func MarkScrobbleOutboxDone(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	return GetDB().WithContext(ctx).
		Model(&ScrobbleOutbox{}).
		Where("id IN ?", ids).
		Updates(map[string]any{
			"status":     ScrobbleOutboxStatusDone,
			"last_error": "",
		}).Error
}

// MarkScrobbleOutboxRetry 更新单条 Outbox 记录的重试次数、下次调度时间与死信状态。
func MarkScrobbleOutboxRetry(
	ctx context.Context,
	id int64,
	retryCount int,
	nextRetryAt time.Time,
	lastErr string,
	dead bool,
) error {
	status := ScrobbleOutboxStatusPending
	if dead {
		status = ScrobbleOutboxStatusDead
	}
	if len(lastErr) > 500 {
		lastErr = lastErr[:500]
	}
	return GetDB().WithContext(ctx).
		Model(&ScrobbleOutbox{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":        status,
			"retry_count":   retryCount,
			"next_retry_at": nextRetryAt,
			"last_error":    lastErr,
		}).Error
}

// HasPendingScrobbleOutboxForRef 判断指定业务引用 ID 是否仍存在未完成的 pending 外发任务。
func HasPendingScrobbleOutboxForRef(ctx context.Context, opType string, refID int64) (bool, error) {
	var count int64
	err := GetDB().WithContext(ctx).
		Model(&ScrobbleOutbox{}).
		Where("op_type = ? AND ref_id = ? AND status = ?", opType, refID, ScrobbleOutboxStatusPending).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// GetScrobbleOutboxStats 汇总各上报端当前的 pending 与 dead 任务数，供 /health 暴露。
func GetScrobbleOutboxStats(ctx context.Context) (map[string]ScrobbleOutboxStat, error) {
	type statRow struct {
		Provider string
		Status   string
		Cnt      int64
	}
	var rows []statRow
	err := GetDB().WithContext(ctx).
		Model(&ScrobbleOutbox{}).
		Select("provider, status, COUNT(*) AS cnt").
		Where("status IN ?", []string{ScrobbleOutboxStatusPending, ScrobbleOutboxStatusDead}).
		Group("provider, status").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make(map[string]ScrobbleOutboxStat)
	for _, r := range rows {
		st := result[r.Provider]
		switch r.Status {
		case ScrobbleOutboxStatusPending:
			st.Pending = r.Cnt
		case ScrobbleOutboxStatusDead:
			st.Dead = r.Cnt
		}
		result[r.Provider] = st
	}
	return result, nil
}
