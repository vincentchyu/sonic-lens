package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/model"
	d1sync "github.com/vincentchyu/sonic-lens/internal/sync"
)

// NewD1MaintainCommand 创建 D1 维护与历史重复流水清理子命令。
func NewD1MaintainCommand() *cobra.Command {
	var (
		apply              bool
		pruneIndexes       bool
		dedupPlayRecords   bool
		rebuildPlayRecords bool
		batchSize          int
		maxDelete          int
		afterID            int64
	)

	cmd := &cobra.Command{
		Use:   "d1-maintain",
		Short: "Cloudflare D1 索引审计、冗余清理与播放流水去重/重建工具",
		Long: "安全维护 Cloudflare D1 数据库。\n" +
			"默认只读审计（--dry-run），仅在显式传入 --apply 时才执行写入或删除操作。",
		RunE: func(cmd *cobra.Command, args []string) error {
			selectedOps := 0
			if pruneIndexes {
				selectedOps++
			}
			if dedupPlayRecords {
				selectedOps++
			}
			if rebuildPlayRecords {
				selectedOps++
			}
			if selectedOps > 1 {
				return fmt.Errorf("--prune-indexes、--dedup-play-records 与 --rebuild-play-records 互斥，每次仅能选择一种操作")
			}

			cfg := config.ConfigObj.Cloudflare
			if cfg.AccountID == "" || cfg.APIToken == "" || cfg.D1DatabaseID == "" {
				return fmt.Errorf("Cloudflare D1 配置不完整，请通过 -c 指定有效的配置文件")
			}

			ctx := cmd.Context()
			_, _ = log.LogInit(config.ConfigObj.Log.Path, config.ConfigObj.Log.Level, make(chan struct{}))

			// 仅只读审计或未传 --apply 时严禁触发任何建表/写操作。
			if !apply || selectedOps == 0 {
				client, err := d1sync.NewD1ClientReadOnly(&cfg)
				if err != nil {
					return fmt.Errorf("连接 D1 失败: %w", err)
				}
				defer client.Close()

				includeLocal := config.ConfigObj.Database.Mysql.Host != "" && config.ConfigObj.Database.Mysql.Database != ""
				if includeLocal {
					if err := model.InitDB(nil); err != nil {
						fmt.Fprintf(cmd.ErrOrStderr(), "提示: 本地数据库初始化失败，将跳过本地行数对比: %v\n", err)
						includeLocal = false
					}
				}

				report, err := client.InspectD1Maintenance(ctx, includeLocal)
				if err != nil {
					return fmt.Errorf("执行 D1 只读审计失败: %w", err)
				}
				fmt.Fprint(cmd.OutOrStdout(), d1sync.FormatAuditReport(report))
				if selectedOps > 0 && !apply {
					fmt.Fprintln(cmd.OutOrStdout(), "\n[Dry-Run] 未传入 --apply，未执行任何修改。确认后请追加 --apply 执行。")
				} else {
					fmt.Fprintln(cmd.OutOrStdout(), "\n推荐命令: sonic-lens d1-maintain -c <config> --rebuild-play-records --apply")
				}
				return nil
			}

			client, err := d1sync.NewD1ClientReadOnly(&cfg)
			if err != nil {
				return fmt.Errorf("连接 D1 失败: %w", err)
			}
			defer client.Close()

			switch {
			case pruneIndexes:
				dropped, err := client.PruneRedundantIndexes(ctx)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "已清理冗余索引 (%d 个): %v\n", len(dropped), dropped)
			case dedupPlayRecords:
				deleted, err := client.DeduplicatePlayRecords(ctx, batchSize, maxDelete)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "已完成 D1 track_play_records 分批去重，累计删除 %d 条重复记录\n", deleted)
			case rebuildPlayRecords:
				if err := model.InitDB(nil); err != nil {
					return fmt.Errorf("初始化本地数据库失败: %w", err)
				}
				written, err := client.RebuildPlayRecordsFromLocal(ctx, afterID, batchSize)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "已完成 D1 track_play_records 重建并 1:1 对齐本地主键，累计写入 %d 条记录\n", written)
			}
			return nil
		},
	}

	flags := cmd.Flags()
	flags.BoolVar(&apply, "apply", false, "实际执行写入/清理操作（默认仅只读审计）")
	flags.BoolVar(&pruneIndexes, "prune-indexes", false, "清理 tracks 与 track_play_records 冗余死索引")
	flags.BoolVar(&dedupPlayRecords, "dedup-play-records", false, "先删冗余索引，再分批删除 D1 重复播放记录")
	flags.BoolVar(&rebuildPlayRecords, "rebuild-play-records", false, "删冗余索引并按本地 MySQL 主键 1:1 重建 track_play_records")
	flags.IntVar(&batchSize, "batch-size", 500, "每批处理行数")
	flags.IntVar(&maxDelete, "max-delete", 15000, "单次执行允许删除的最大重复行数")
	flags.Int64Var(&afterID, "after-id", 0, "从本地大于该 ID 的记录断点续传（用于 --rebuild-play-records）")

	return cmd
}
