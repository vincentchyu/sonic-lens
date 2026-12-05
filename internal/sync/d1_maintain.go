package d1sync

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

const (
	d1DefaultDedupBatchSize    = 500
	d1DefaultMaxDeleteRows     = 15000
	d1DefaultRebuildBatchLimit = 500
)

// D1MaintainAuditReport 汇总 D1 当前索引膨胀与播放流水重复状态。
type D1MaintainAuditReport struct {
	RedundantTracksIndexes      []string
	RedundantPlayRecordIndexes  []string
	D1PlayRecordsTotal          int64
	D1PlayRecordsDuplicateCount int64
	D1PlayRecordsMaxID          int64
	LocalPlayRecordsTotal       int64
	LocalPlayRecordsMaxID       int64
	EstimatedDedupWrites        int64
	EstimatedRebuildWrites      int64
}

func (c *D1Client) queryRowInt64WithRetry(ctx context.Context, query string, args ...any) (int64, error) {
	var lastErr error
	for attempt := 1; attempt <= d1ExecMaxRetries; attempt++ {
		var value sql.NullInt64
		err := c.db.QueryRowContext(ctx, query, args...).Scan(&value)
		if err == nil {
			return value.Int64, nil
		}
		lastErr = err
		if !isRetryableD1Error(err) || attempt == d1ExecMaxRetries {
			break
		}

		backoff := time.Duration(attempt) * time.Second
		log.Warn(
			ctx, "D1 数值查询失败，准备重试",
			zap.Int("attempt", attempt),
			zap.Duration("backoff", backoff),
			zap.Error(err),
		)

		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(backoff):
		}
	}
	return 0, lastErr
}

// InspectD1Maintenance 只读检查 D1 冗余索引、重复流水数及写入成本预估。
func (c *D1Client) InspectD1Maintenance(ctx context.Context, includeLocal bool) (*D1MaintainAuditReport, error) {
	report := &D1MaintainAuditReport{}

	tracksIdx, err := c.listTableIndexes(ctx, "tracks")
	if err != nil {
		return nil, fmt.Errorf("查询 tracks 索引失败: %w", err)
	}
	for _, name := range d1RedundantTracksIndexes {
		if _, ok := tracksIdx[name]; ok {
			report.RedundantTracksIndexes = append(report.RedundantTracksIndexes, name)
		}
	}
	slices.Sort(report.RedundantTracksIndexes)

	playIdx, err := c.listTableIndexes(ctx, "track_play_records")
	if err != nil {
		return nil, fmt.Errorf("查询 track_play_records 索引失败: %w", err)
	}
	for _, name := range d1RedundantPlayRecordIndexes {
		if _, ok := playIdx[name]; ok {
			report.RedundantPlayRecordIndexes = append(report.RedundantPlayRecordIndexes, name)
		}
	}
	slices.Sort(report.RedundantPlayRecordIndexes)

	exists, err := c.tableExists(ctx, "track_play_records")
	if err != nil {
		return nil, fmt.Errorf("检查 track_play_records 表是否存在失败: %w", err)
	}
	if exists {
		total, err := c.queryRowInt64WithRetry(ctx, "SELECT COUNT(*) FROM track_play_records")
		if err != nil {
			return nil, fmt.Errorf("统计 D1 track_play_records 总行数失败: %w", err)
		}
		report.D1PlayRecordsTotal = total

		maxID, err := c.queryRowInt64WithRetry(ctx, "SELECT COALESCE(MAX(id), 0) FROM track_play_records")
		if err != nil {
			return nil, fmt.Errorf("查询 D1 track_play_records 最大 ID 失败: %w", err)
		}
		report.D1PlayRecordsMaxID = maxID

		dupCount, err := c.queryRowInt64WithRetry(
			ctx,
			`SELECT COALESCE(SUM(cnt - 1), 0) FROM (
				SELECT COUNT(*) AS cnt
				FROM track_play_records
				GROUP BY artist, album, track, play_time, source
				HAVING cnt > 1
			)`,
		)
		if err != nil {
			return nil, fmt.Errorf("统计 D1 track_play_records 重复行数失败: %w", err)
		}
		report.D1PlayRecordsDuplicateCount = dupCount
	}

	if includeLocal {
		localTotal, localMaxID, err := model.GetPlayRecordStats(ctx)
		if err != nil {
			return nil, fmt.Errorf("统计本地 track_play_records 失败: %w", err)
		}
		report.LocalPlayRecordsTotal = localTotal
		report.LocalPlayRecordsMaxID = localMaxID
	}

	// 估算清理死索引后去重写入成本：仅保留 play_time 索引时，每删 1 行 ≈ 2 rows_written。
	report.EstimatedDedupWrites = report.D1PlayRecordsDuplicateCount * 2
	// 估算重建对齐成本：先写表(1×) + 后建 play_time 索引(1×) ≈ 2× 本地总行数。
	baseRebuildRows := report.LocalPlayRecordsTotal
	if baseRebuildRows == 0 && report.D1PlayRecordsTotal > report.D1PlayRecordsDuplicateCount {
		baseRebuildRows = report.D1PlayRecordsTotal - report.D1PlayRecordsDuplicateCount
	}
	report.EstimatedRebuildWrites = baseRebuildRows * 2

	return report, nil
}

// PruneRedundantIndexes 删除 tracks 与 track_play_records 上的冗余死索引，并补齐必要核心索引。
func (c *D1Client) PruneRedundantIndexes(ctx context.Context) ([]string, error) {
	tracksIdx, err := c.listTableIndexes(ctx, "tracks")
	if err != nil {
		return nil, fmt.Errorf("查询 tracks 索引失败: %w", err)
	}
	playIdx, err := c.listTableIndexes(ctx, "track_play_records")
	if err != nil {
		return nil, fmt.Errorf("查询 track_play_records 索引失败: %w", err)
	}

	var dropped []string
	dropIndex := func(name string) error {
		stmt := fmt.Sprintf("DROP INDEX IF EXISTS %s", name)
		if _, err := c.execWithRetry(ctx, stmt); err != nil {
			return fmt.Errorf("删除索引 %s 失败: %w", name, err)
		}
		dropped = append(dropped, name)
		return nil
	}

	for _, name := range d1RedundantTracksIndexes {
		if _, ok := tracksIdx[name]; ok {
			if err := dropIndex(name); err != nil {
				return dropped, err
			}
		}
	}
	for _, name := range d1RedundantPlayRecordIndexes {
		if _, ok := playIdx[name]; ok {
			if err := dropIndex(name); err != nil {
				return dropped, err
			}
		}
	}

	if exists, err := c.tableExists(ctx, "tracks"); err != nil {
		return dropped, err
	} else if exists {
		if err := c.ensureTracksIndexes(ctx); err != nil {
			return dropped, err
		}
	}

	if exists, err := c.tableExists(ctx, "track_play_records"); err != nil {
		return dropped, err
	} else if exists {
		if err := c.ensureTrackPlayRecordsIndexes(ctx); err != nil {
			return dropped, err
		}
	}

	return dropped, nil
}

// DeduplicatePlayRecords 先清理冗余索引，再按批次安全删除 D1 中重复的播放记录（每组保留最新 id）。
func (c *D1Client) DeduplicatePlayRecords(ctx context.Context, batchSize, maxDelete int) (int64, error) {
	if batchSize <= 0 {
		batchSize = d1DefaultDedupBatchSize
	}
	if maxDelete <= 0 {
		maxDelete = d1DefaultMaxDeleteRows
	}

	// 必须先删死索引再删行，避免 9× 写放大。
	if _, err := c.PruneRedundantIndexes(ctx); err != nil {
		return 0, fmt.Errorf("前置清理冗余索引失败: %w", err)
	}

	var totalDeleted int64
	for totalDeleted < int64(maxDelete) {
		remaining := min(batchSize, maxDelete-int(totalDeleted))
		res, err := c.execWithRetry(
			ctx,
			`DELETE FROM track_play_records
			WHERE id IN (
				SELECT id FROM (
					SELECT id,
						ROW_NUMBER() OVER (
							PARTITION BY artist, album, track, play_time, source
							ORDER BY id DESC
						) AS rn
					FROM track_play_records
				)
				WHERE rn > 1
				LIMIT ?
			)`,
			remaining,
		)
		if err != nil {
			return totalDeleted, fmt.Errorf("分批去重删除失败(已删除 %d 行): %w", totalDeleted, err)
		}

		affected, err := res.RowsAffected()
		if err != nil {
			// 若驱动未能返回 RowsAffected，则通过剩余重复数兜底判断。
			dupLeft, qErr := c.queryRowInt64WithRetry(
				ctx,
				`SELECT COALESCE(SUM(cnt - 1), 0) FROM (
					SELECT COUNT(*) AS cnt
					FROM track_play_records
					GROUP BY artist, album, track, play_time, source
					HAVING cnt > 1
				)`,
			)
			if qErr != nil {
				return totalDeleted, fmt.Errorf("确认去重删除行数失败: %w", qErr)
			}
			if dupLeft == 0 {
				break
			}
			affected = int64(remaining)
		}
		if affected == 0 {
			break
		}
		totalDeleted += affected
		log.Info(ctx, "D1 track_play_records 去重进度", zap.Int64("batch_deleted", affected), zap.Int64("total_deleted", totalDeleted))
	}

	return totalDeleted, nil
}

// RebuildPlayRecordsFromLocal 重建 D1 的 track_play_records 并从本地 MySQL 按 1:1 主键 ID 幂等灌入（支持 afterID 断点续传）。
func (c *D1Client) RebuildPlayRecordsFromLocal(ctx context.Context, afterID int64, pageSize int) (int64, error) {
	if pageSize <= 0 {
		pageSize = d1DefaultRebuildBatchLimit
	}
	syncStartedAt := time.Now()

	if afterID == 0 {
		if _, err := c.PruneRedundantIndexes(ctx); err != nil {
			return 0, fmt.Errorf("清理冗余索引失败: %w", err)
		}
		if _, err := c.execWithRetry(ctx, "DROP TABLE IF EXISTS track_play_records"); err != nil {
			return 0, fmt.Errorf("重建前删除旧 track_play_records 失败: %w", err)
		}
		// 先建无二级索引的表，批量写入期间每行仅消耗 1 rows_written。
		if err := c.createTrackPlayRecordsTableWithoutIndexes(ctx); err != nil {
			return 0, err
		}
	}

	cursorID := afterID
	var totalWritten int64

	for {
		records, err := model.GetPlayRecordsAfterID(ctx, cursorID, pageSize)
		if err != nil {
			return totalWritten, fmt.Errorf("拉取本地 track_play_records 失败(after_id=%d): %w", cursorID, err)
		}
		if len(records) == 0 {
			break
		}

		if err := c.batchUpsertPlayRecords(ctx, records); err != nil {
			return totalWritten, fmt.Errorf("写入 D1 track_play_records 失败(last_id=%d, total_written=%d): %w", cursorID, totalWritten, err)
		}

		cursorID = records[len(records)-1].ID
		totalWritten += int64(len(records))
		log.Info(
			ctx, "D1 track_play_records 重建灌入进度",
			zap.Int64("last_id", cursorID),
			zap.Int64("total_written", totalWritten),
		)
	}

	// 数据写完后再一次性补建精简核心索引，把写入成本压到最低。
	if err := c.ensureTrackPlayRecordsIndexes(ctx); err != nil {
		return totalWritten, fmt.Errorf("重建后创建核心索引失败: %w", err)
	}
	if err := c.ensureSyncMetadataSchema(ctx); err != nil {
		return totalWritten, err
	}
	if err := c.updateSyncMetadataAt(ctx, "track_play_records", int(totalWritten), syncStartedAt); err != nil {
		return totalWritten, fmt.Errorf("更新 track_play_records 同步水位失败: %w", err)
	}

	return totalWritten, nil
}

// FormatAuditReport 将审计报告格式化为可读文本输出。
func FormatAuditReport(r *D1MaintainAuditReport) string {
	var sb strings.Builder
	sb.WriteString("=== Cloudflare D1 维护审计报告 (只读) ===\n")
	sb.WriteString(fmt.Sprintf("tracks 冗余死索引 (%d): %v\n", len(r.RedundantTracksIndexes), r.RedundantTracksIndexes))
	sb.WriteString(fmt.Sprintf("track_play_records 冗余死索引 (%d): %v\n", len(r.RedundantPlayRecordIndexes), r.RedundantPlayRecordIndexes))
	sb.WriteString(fmt.Sprintf("D1 track_play_records 总行数: %d (最大 id=%d)\n", r.D1PlayRecordsTotal, r.D1PlayRecordsMaxID))
	sb.WriteString(fmt.Sprintf("D1 track_play_records 重复行数: %d\n", r.D1PlayRecordsDuplicateCount))
	if r.LocalPlayRecordsTotal > 0 {
		sb.WriteString(fmt.Sprintf("本地 MySQL track_play_records 总行数: %d (最大 id=%d)\n", r.LocalPlayRecordsTotal, r.LocalPlayRecordsMaxID))
	}
	sb.WriteString(fmt.Sprintf("预计成本 - 仅删索引+去重: ~%d rows_written\n", r.EstimatedDedupWrites))
	sb.WriteString(fmt.Sprintf("预计成本 - 重建并1:1对齐本地ID(推荐): ~%d rows_written\n", r.EstimatedRebuildWrites))
	return sb.String()
}
