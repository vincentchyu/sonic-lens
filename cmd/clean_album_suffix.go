package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/internal/model"
)

// NewCleanAlbumSuffixCommand 创建存量专辑发行类型后缀（- EP/- Single/- LP）清洗与对账子命令。
func NewCleanAlbumSuffixCommand() *cobra.Command {
	var apply bool

	cmd := &cobra.Command{
		Use:   "clean-album-suffix",
		Short: "审计并清洗各业务表中残留的 - EP / - Single / - LP 专辑名后缀",
		Long: "扫描全站业务表中残留的 Apple Music 连字符发行类型后缀。\n" +
			"默认只读预演（--dry-run），仅在显式传入 --apply 时才执行落库更新与播放流水对账。",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, _ = log.LogInit(config.ConfigObj.Log.Path, config.ConfigObj.Log.Level, make(chan struct{}))

			if err := model.InitDB(nil); err != nil {
				return fmt.Errorf("初始化数据库失败: %w", err)
			}

			report, err := model.CleanAlbumReleaseTypeSuffixes(cmd.Context(), apply)
			if err != nil {
				return fmt.Errorf("执行专辑后缀清洗失败: %w", err)
			}

			fmt.Fprint(cmd.OutOrStdout(), formatAlbumSuffixCleanupReport(report))
			if !apply {
				fmt.Fprintln(cmd.OutOrStdout(), "\n[Dry-Run] 未传入 --apply，未执行任何修改。确认无误后请追加 --apply 执行。")
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&apply, "apply", false, "实际执行落库清洗与播放流水对账（默认仅只读预演）")
	return cmd
}

func formatAlbumSuffixCleanupReport(report *model.AlbumSuffixCleanupReport) string {
	if report == nil {
		return ""
	}
	var b strings.Builder
	mode := "DRY-RUN（只读预演）"
	if report.Apply {
		mode = "APPLY（已落库）"
	}
	fmt.Fprintf(&b, "=== 专辑发行后缀清洗报告 [%s] ===\n", mode)
	fmt.Fprintf(
		&b,
		"track                  : 扫描=%d 更新=%d 冲突跳过=%d 引用迁移=%d\n",
		report.TrackScanned, report.TrackUpdated, report.TrackConflicts, report.TrackRefsMigrated,
	)
	fmt.Fprintf(
		&b,
		"track_lyrics           : 扫描=%d 更新=%d 合并去重=%d track_id回填=%d\n",
		report.LyricsScanned, report.LyricsUpdated, report.LyricsMerged, report.LyricsTrackIDBackfill,
	)
	fmt.Fprintf(&b, "track_play_records     : 扫描=%d 更新=%d\n", report.PlayRecordsScanned, report.PlayRecordsUpdated)
	fmt.Fprintf(&b, "track_insight          : 扫描=%d 更新=%d\n", report.TrackInsightScanned, report.TrackInsightUpdated)
	fmt.Fprintf(&b, "album_insight          : 扫描=%d 更新=%d\n", report.AlbumInsightScanned, report.AlbumInsightUpdated)
	fmt.Fprintf(&b, "insight_job            : 扫描=%d 更新=%d\n", report.InsightJobScanned, report.InsightJobUpdated)
	fmt.Fprintf(&b, "track_favorite_event   : 扫描=%d 更新=%d\n", report.FavoriteEventScanned, report.FavoriteEventUpdated)
	fmt.Fprintf(&b, "pending_album_work_item: 扫描=%d 更新=%d\n", report.PendingWorkItemScanned, report.PendingWorkItemUpdated)

	if report.PlayRecordsReconciled != nil {
		rec := report.PlayRecordsReconciled
		fmt.Fprintf(
			&b,
			"流水对账补全           : 处理=%d track_id=%d album_id=%d album=%d genre=%d release_type=%d\n",
			rec.TotalProcessed, rec.RepairedTrackID, rec.RepairedAlbumID, rec.RepairedAlbum, rec.RepairedGenre, rec.RepairedReleaseType,
		)
	}

	if len(report.ConflictSamples) > 0 {
		fmt.Fprintf(&b, "\n--- 冲突/合并样本（共展示 %d 条）---\n", len(report.ConflictSamples))
		for _, item := range report.ConflictSamples {
			fmt.Fprintf(
				&b,
				"- [%s] src=%d -> target=%d | %s | %q -> %q | %s (%s)\n",
				item.Table, item.SourceID, item.TargetID, item.Artist, item.DirtyAlbum, item.CleanAlbum, item.Track, item.Reason,
			)
		}
	}
	return b.String()
}
