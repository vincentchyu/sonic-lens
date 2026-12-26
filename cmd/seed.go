package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// NewSeedCommand 返回用于管理「开发者 Top 10 唱片演示数据」的 CLI 子命令组。
func NewSeedCommand() *cobra.Command {
	seedCmd := &cobra.Command{
		Use:   "seed",
		Short: "管理开发者 Top 10 唱片演示数据（import / status / clear）",
	}
	seedCmd.AddCommand(newSeedImportCommand())
	seedCmd.AddCommand(newSeedStatusCommand())
	seedCmd.AddCommand(newSeedClearCommand())
	return seedCmd
}

func newSeedImportCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "import",
		Short: "仅在空库时导入开发者 Top 10 唱片演示数据",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := model.InitDB(nil); err != nil {
				return fmt.Errorf("初始化数据库失败: %w", err)
			}
			imported, err := model.SeedDeveloperTop10IfEmpty(cmd.Context(), model.GetDB(), nil)
			if err != nil {
				return fmt.Errorf("导入演示数据失败: %w", err)
			}
			if !imported {
				fmt.Fprintln(cmd.OutOrStdout(), "数据库已有数据，已安全跳过开发者 Top 10 演示数据导入。")
				return nil
			}
			fmt.Fprintln(cmd.OutOrStdout(), "已导入开发者精选的 Top 10 唱片演示数据，希望你会喜欢这些声音！")
			return nil
		},
	}
}

func newSeedStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "查看当前库是否包含开发者 Top 10 演示数据",
		RunE: func(cmd *cobra.Command, args []string) error {
			// 状态查询必须保持纯只读，不能触发自动导入演示数据。
			config.ConfigObj.Dev.SeedDemoData = false
			if err := model.InitDB(nil); err != nil {
				return fmt.Errorf("初始化数据库失败: %w", err)
			}
			status, err := model.GetDeveloperDemoSeedStatus(cmd.Context())
			if err != nil {
				return fmt.Errorf("查询演示数据状态失败: %w", err)
			}
			if !status.Active {
				fmt.Fprintln(cmd.OutOrStdout(), "当前库不包含开发者 Top 10 演示数据。")
				return nil
			}
			fmt.Fprintf(
				cmd.OutOrStdout(),
				"已启用演示数据：来源=%s，专辑=%d，播放流水=%d\n%s\n",
				status.Source, status.Albums, status.PlayRecords, status.Message,
			)
			return nil
		},
	}
}

func newSeedClearCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "clear",
		Short: "一键清空开发者 Top 10 演示数据（保留真实播放记录）",
		RunE: func(cmd *cobra.Command, args []string) error {
			// 清理命令不能触发空库自动导入，否则在配置了 seedDemoData: true 时后续命令会立刻重导。
			config.ConfigObj.Dev.SeedDemoData = false
			if err := model.InitDB(nil); err != nil {
				return fmt.Errorf("初始化数据库失败: %w", err)
			}
			report, err := model.ClearDeveloperDemoData(cmd.Context(), model.GetDB())
			if err != nil {
				return fmt.Errorf("清理演示数据失败: %w", err)
			}
			fmt.Fprintf(
				cmd.OutOrStdout(),
				"清理完成：删除演示流水=%d，删除演示专辑=%d，删除演示曲目=%d\n",
				report.PlayRecordsDeleted, report.AlbumsDeleted, report.TracksDeleted,
			)
			return nil
		},
	}
}
