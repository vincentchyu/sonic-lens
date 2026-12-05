import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class TrendHeatmapSnapshotTests: XCTestCase {
    func testTrendFixtureAndHeightContract() {
        let trend = UIVerificationFixtures.trendData(days: 90, kind: .dense)
        XCTAssertEqual(trend.points.count, 90, "90 天趋势窗口必须严格返回 90 条每日数据")
        XCTAssertEqual(trend.hourlyData.count, 90, "90 天小时分布必须严格返回 90 条数据")
        XCTAssertEqual(trend.points.first?.date, "2026-08-23")
        XCTAssertEqual(trend.points.last?.date, "2026-11-20")
        XCTAssertFalse(trend.points.contains(where: { $0.date == "2026-11-21" }), "不应包含未来日期 2026-11-21")

        let macHeight = TrendHeatmapView.preferredHeight(
            fallbackHeight: 276,
            layout: .fixedWidthScrollable(cellWidth: 8),
            axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
        )
        // 无滚动提示条时仅包含 X 轴 + 网格 + 内边距（38 + 2 + 20 + 238 = 298）
        XCTAssertEqual(macHeight, 298, accuracy: 0.01)

        let macHeightWithHint = TrendHeatmapView.preferredHeight(
            fallbackHeight: 276,
            layout: .fixedWidthScrollable(cellWidth: 8),
            axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42),
            includeScrollHint: true
        )
        XCTAssertEqual(macHeightWithHint, 316, accuracy: 0.01)

        let padHeight = TrendHeatmapView.preferredHeight(
            fallbackHeight: 276,
            layout: .fixedWidthScrollable(cellWidth: 7),
            axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
        )
        XCTAssertEqual(padHeight, 274, accuracy: 0.01)
    }

    func testTimelineGapCollapseAndFullWidthLayout() {
        let dense = UIVerificationFixtures.trendData(days: 90, kind: .dense)
        let denseModel = TrendHeatmapView.RenderModel(
            hourlyData: dense.hourlyData,
            axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
        )
        XCTAssertEqual(denseModel.slots.count, 90, "最大连续空档不足 5 天时不应折叠")
        XCTAssertTrue(denseModel.slots.allSatisfy(\.isDay))

        let gapTrend = UIVerificationFixtures.trendDataWithLongGap(days: 90)
        let gapModel = TrendHeatmapView.RenderModel(
            hourlyData: gapTrend.hourlyData,
            axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
        )
        let collapsedGaps = gapModel.slots.compactMap { slot -> TrendHeatmapView.CollapsedGap? in
            if case let .gap(gap) = slot { return gap }
            return nil
        }
        XCTAssertEqual(collapsedGaps.count, 1, "连续 41 天空档应合并为 1 个断轴槽位")
        XCTAssertEqual(collapsedGaps.first?.dayCount, 41)
        XCTAssertEqual(gapModel.slots.count, 50, "90 - 41 + 1 = 50 个槽位")

        let empty = UIVerificationFixtures.trendData(days: 90, kind: .empty)
        let emptyModel = TrendHeatmapView.RenderModel(
            hourlyData: empty.hourlyData,
            axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
        )
        XCTAssertTrue(emptyModel.slots.isEmpty)

        // 全零 14 天样本：应保留全部日期格子而不折叠成单个断轴
        let allZero14 = (0..<14).map { idx in
            HourlyData(date: String(format: "2026-11-%02d", idx + 1), hourly: [:])
        }
        let allZeroModel = TrendHeatmapView.RenderModel(
            hourlyData: allZero14,
            axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
        )
        XCTAssertEqual(allZeroModel.slots.count, 14)
        XCTAssertTrue(allZeroModel.slots.allSatisfy(\.isDay))

        // 1. 宽视口（1000pt）含 41 天空档时：方格应封顶为 11x11 正方形，余宽弹性分配给断轴带并 100% 铺满
        let wideGapLayout = TrendTimelineLayout.compute(
            slotGapDays: gapModel.slotGapDays,
            availableGridWidth: 1000,
            minCellSize: 8,
            maxCellSize: 11,
            cellSpacing: 2,
            minGapWidth: 30
        )
        XCTAssertEqual(wideGapLayout.resolvedCellSize, 11, accuracy: 0.01)
        XCTAssertEqual(wideGapLayout.contentWidth, 1000, accuracy: 0.01)
        let expandedGapFrame = zip(gapModel.slots, wideGapLayout.slotFrames).first { slot, _ in
            if case .gap = slot { return true }
            return false
        }?.1
        XCTAssertNotNil(expandedGapFrame)
        XCTAssertGreaterThan(expandedGapFrame?.width ?? 0, 64, "宽视口下断轴应进入宽态弹性展示")

        // 2. 宽视口（1000pt）90 天密集无空档时：方格在 (8, 11) 区间等比正方形并严格 100% 铺满
        let wideDenseLayout = TrendTimelineLayout.compute(
            slotGapDays: denseModel.slotGapDays,
            availableGridWidth: 1000,
            minCellSize: 8,
            maxCellSize: 11,
            cellSpacing: 2,
            minGapWidth: 30
        )
        XCTAssertGreaterThan(wideDenseLayout.resolvedCellSize, 8)
        XCTAssertLessThan(wideDenseLayout.resolvedCellSize, 11)
        XCTAssertEqual(wideDenseLayout.contentWidth, 1000, accuracy: 0.01)

        // 3. 窄视口（420pt）时：保持 minCellSize = 8 并超出触发横向滚动
        let narrowLayout = TrendTimelineLayout.compute(
            slotGapDays: denseModel.slotGapDays,
            availableGridWidth: 420,
            minCellSize: 8,
            maxCellSize: 11,
            cellSpacing: 2,
            minGapWidth: 30
        )
        XCTAssertEqual(narrowLayout.resolvedCellSize, 8, accuracy: 0.01)
        XCTAssertGreaterThan(narrowLayout.contentWidth, 420)
    }

    func testRenderTrendHeatmapSnapshots() throws {
        let trend90 = UIVerificationFixtures.trendData(days: 90, kind: .dense)
        let trendGap = UIVerificationFixtures.trendDataWithLongGap(days: 90)
        let trend30 = UIVerificationFixtures.trendData(days: 30, kind: .dense)
        let emptyTrend = UIVerificationFixtures.trendData(days: 90, kind: .empty)
        let subtitle = "按日期展开 24 小时播放分布，自动折叠连续空档，完整呈现近 90 天活跃时段。"

        let macLightURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trend90.points,
                    hourlyData: trend90.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
                )
            },
            named: "trend_macos_light.png",
            size: CGSize(width: 880, height: 470),
            appearance: .light
        )
        assertValidPNG(at: macLightURL)

        let macWideFitLightURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trend90.points,
                    hourlyData: trend90.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
                )
            },
            named: "trend_macos_wide_fit_light.png",
            size: CGSize(width: 1100, height: 540),
            appearance: .light
        )
        assertValidPNG(at: macWideFitLightURL)

        let macGapLightURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trendGap.points,
                    hourlyData: trendGap.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
                )
            },
            named: "trend_macos_gap_light.png",
            size: CGSize(width: 1100, height: 540),
            appearance: .light
        )
        assertValidPNG(at: macGapLightURL)

        let macGapDarkURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trendGap.points,
                    hourlyData: trendGap.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
                )
            },
            named: "trend_macos_gap_dark.png",
            size: CGSize(width: 1100, height: 540),
            appearance: .dark
        )
        assertValidPNG(at: macGapDarkURL)

        let macGapNarrowDarkURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trendGap.points,
                    hourlyData: trendGap.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
                )
            },
            named: "trend_macos_gap_narrow_dark.png",
            size: CGSize(width: 720, height: 470),
            appearance: .dark
        )
        assertValidPNG(at: macGapNarrowDarkURL)

        let macGapHoverLightURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trendGap.points,
                    hourlyData: trendGap.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42),
                    previewHoveredGapIndex: 0
                )
            },
            named: "trend_macos_gap_hover_light.png",
            size: CGSize(width: 1100, height: 540),
            appearance: .light
        )
        assertValidPNG(at: macGapHoverLightURL)

        let macDarkURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trend90.points,
                    hourlyData: trend90.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
                )
            },
            named: "trend_macos_dark.png",
            size: CGSize(width: 880, height: 470),
            appearance: .dark
        )
        assertValidPNG(at: macDarkURL)

        // 峰值日 2026-10-24（按日期降序索引为 27），05:00（hourIndex = 18）
        let macHoverLightURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trend90.points,
                    hourlyData: trend90.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42),
                    previewHoveredCell: (dayIndex: 27, hourIndex: 18)
                )
            },
            named: "trend_macos_hover_light.png",
            size: CGSize(width: 880, height: 470),
            appearance: .light
        )
        assertValidPNG(at: macHoverLightURL)

        // 最左上角边界测试：dayIndex = 0（11/20），hourIndex = 0（23:00），验证向下翻转且左边缘不裁切
        let macHoverEdgeDarkURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: trend90.points,
                    hourlyData: trend90.hourlyData,
                    subtitle: subtitle,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42),
                    previewHoveredCell: (dayIndex: 0, hourIndex: 0)
                )
            },
            named: "trend_macos_hover_edge_dark.png",
            size: CGSize(width: 880, height: 470),
            appearance: .dark
        )
        assertValidPNG(at: macHoverEdgeDarkURL)

        let phoneLightURL = try SnapshotRenderer.render(
            snapshotContainer(padding: 12) {
                DashboardTrendSection(
                    points: trend30.points,
                    hourlyData: trend30.hourlyData,
                    title: "聆听趋势",
                    subtitle: "聚焦最近 30 天，保留更清晰的日期列和时段密度。",
                    heatmapHeight: 264,
                    heatmapLayout: .fitted(minCellWidth: 6),
                    axisLabelStyle: .dayStride(step: 4, rotationDegrees: 35)
                )
            },
            named: "trend_phone_light.png",
            size: CGSize(width: 360, height: 440),
            appearance: .light
        )
        assertValidPNG(at: phoneLightURL)

        let emptyDarkURL = try SnapshotRenderer.render(
            snapshotContainer {
                DashboardTrendSection(
                    points: emptyTrend.points,
                    hourlyData: emptyTrend.hourlyData,
                    subtitle: "空数据边界渲染自检。",
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
                )
            },
            named: "trend_empty_dark.png",
            size: CGSize(width: 880, height: 470),
            appearance: .dark
        )
        assertValidPNG(at: emptyDarkURL)

        let pausedNowPlaying = NowPlaying(
            artist: "钟立风",
            album: "三里屯音乐之我的祖国",
            track: "大海啊，故乡",
            duration: 166,
            position: 40,
            positionMs: 40_000,
            sampleRate: 44_100,
            artwork: nil,
            isAppleMusicFav: nil,
            isLastFmFav: nil,
            appleMusicState: nil,
            lastfmState: nil,
            favoriteState: nil,
            trackNumber: 1,
            discNumber: 1,
            receivedAt: Date().addingTimeInterval(-15)
        )
        let playbackModel = PlaybackBarContentModel()
        playbackModel.update(nowPlaying: pausedNowPlaying, performanceModeEnabled: false)

        let homeCompactURL = try SnapshotRenderer.render(
            snapshotContainer(padding: 20) {
                VStack(alignment: .leading, spacing: 14) {
                    HomeHeroSection()

                    DashboardTrendSection(
                        points: trend90.points,
                        hourlyData: trend90.hourlyData,
                        subtitle: subtitle,
                        heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                        axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42)
                    )

                    Spacer(minLength: 8)

                    PlaybackBarSurface(
                        style: .regular,
                        height: PlaybackBarView.regularHeight,
                        performanceModeEnabled: false
                    ) {
                        PlaybackBarContentView(
                            model: playbackModel,
                            style: .regular,
                            onActivate: {}
                        )
                    }
                }
            },
            named: "home_macos_top_compact.png",
            size: CGSize(width: 1080, height: 680),
            appearance: .dark
        )
        assertValidPNG(at: homeCompactURL)

        print("UI_SNAPSHOT_OUTPUT_DIR=\(SnapshotRenderer.outputDirectory().path)")
    }

    @ViewBuilder
    private func snapshotContainer<Content: View>(
        padding: CGFloat = 20,
        @ViewBuilder content: () -> Content
    ) -> some View {
        ZStack(alignment: .topLeading) {
            SonicTheme.background
            content()
                .padding(padding)
        }
    }

    private func assertValidPNG(at url: URL, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path), "快照文件不存在: \(url.path)", file: file, line: line)
        let data = try? Data(contentsOf: url)
        XCTAssertGreaterThan(data?.count ?? 0, 2048, "快照文件大小异常偏小: \(url.path)", file: file, line: line)
        print("UI_SNAPSHOT_FILE=\(url.path)")
    }
}
