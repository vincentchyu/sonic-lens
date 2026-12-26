import SwiftUI
#if os(macOS)
import AppKit
import QuartzCore
#endif

struct HomeView: View {
    @EnvironmentObject var store: AppStore
    @EnvironmentObject var navigationCoordinator: NavigationCoordinator
    @StateObject private var viewModel = HomeViewModel()
    @State private var selectedRecentTrack: Track?
    @State private var selectedAlbumID: Int64?
    @State private var selectedGenreItem: HomeHotGenrePresentationItem?
    @State private var rankingSearchText: String = ""

    var body: some View {
        HomeContentView(
            viewModel: viewModel,
            currentServer: store.currentServer,
            selectedRecentTrack: $selectedRecentTrack,
            selectedAlbumID: $selectedAlbumID,
            selectedGenreItem: $selectedGenreItem,
            rankingSearchText: $rankingSearchText,
            onSelectAlbum: { albumID in
                navigationCoordinator.push(.albumDetail(albumID: albumID))
            },
            onSelectTrack: { track in
                navigationCoordinator.push(.trackDetail(track: track))
            },
            onSelectInsight: { summary in
                navigationCoordinator.push(.insightSummary(summary: summary))
            },
            onOpenSonicLens: {
                navigationCoordinator.selectTab(.sonicLens)
            }
        )
    }
}

struct HomeContentView: View {
    @ObservedObject var viewModel: HomeViewModel
    let currentServer: ServerConfig?
    @Binding var selectedRecentTrack: Track?
    @Binding var selectedAlbumID: Int64?
    @Binding var selectedGenreItem: HomeHotGenrePresentationItem?
    @Binding var rankingSearchText: String
    let onSelectAlbum: (Int64) -> Void
    let onSelectTrack: (Track) -> Void
    var onSelectInsight: ((InsightSummary) -> Void)? = nil
    var onOpenSonicLens: (() -> Void)? = nil
    @State private var layoutModes = HomeLayoutModes()
    @State private var activeListeningProfileDetailMode: ListeningProfileDetailMode? = nil
    @State private var showTrendDetailSheet: Bool = false

    var body: some View {
        ViewportScrollView { viewportWidth in
                let contentWidth = max(viewportWidth - 64, 0)
                let activeLayoutModes = HomeLayoutModes.resolved(for: contentWidth)
                VStack(alignment: .leading, spacing: 26) {
                    if let message = viewModel.errorMessage {
                        ErrorBanner(message: message)
                    }

                    let hotPresentation = viewModel.hotModulePresentation
                    let pulseSnapshot = viewModel.journalPulseSnapshot
                    let pulseDays = pulseSnapshot.rangeDays > 0 ? pulseSnapshot.rangeDays : viewModel.topAlbumsDays
                    let selectedAccent = hotPresentation.primaryAccentKey

                    SonicJournalMasthead(
                        narrative: viewModel.journalNarrative,
                        selectedPeriod: viewModel.topAlbumsDays,
                        compact: false,
                        onSelectPeriod: { days in
                            Task {
                                await viewModel.selectJournalPeriod(days, using: currentServer)
                            }
                        }
                    )
                    .equatable()

                    if activeLayoutModes.wideInsights {
                        let columnSpacing: CGFloat = 28
                        let halfColumnWidth = max((contentWidth - columnSpacing * 2 - 1) * 0.5, 320)
                        let maxCompanions = SonicJournalAlbumStage.recommendedMaxCompanions(forAvailableWidth: halfColumnWidth)

                        HStack(alignment: .top, spacing: columnSpacing) {
                            SonicJournalAlbumStage(
                                items: Array(hotPresentation.albums.prefix(1 + maxCompanions)),
                                artworkBaseURL: currentServer?.artworkBaseURL,
                                apiBaseURL: currentServer?.baseURL,
                                totalAlbumsCount: hotPresentation.totalAlbumsCount,
                                periodDays: viewModel.topAlbumsDays,
                                maxCompanions: maxCompanions,
                                compact: false,
                                onAlbumTap: onSelectAlbum
                            )
                            .equatable()
                            .frame(maxWidth: .infinity, alignment: .topLeading)

                            Rectangle()
                                .fill(Color.primary.opacity(0.08))
                                .frame(width: 1)
                                .padding(.vertical, 4)

                            SonicJournalPulsePanel(
                                rangeDays: pulseDays,
                                points: pulseSnapshot.points,
                                hourlyData: pulseSnapshot.hourlyData,
                                genres: hotPresentation.genres,
                                sources: hotPresentation.sources,
                                availableWidth: halfColumnWidth,
                                onSelectGenre: { item in
                                    selectedGenreItem = item
                                },
                                onOpenDetailMode: { mode in
                                    activeListeningProfileDetailMode = mode
                                },
                                onOpenTrendDetail: {
                                    showTrendDetailSheet = true
                                }
                            )
                            .equatable()
                            .frame(maxWidth: .infinity, alignment: .topLeading)
                        }
                    } else {
                        let maxCompanions = SonicJournalAlbumStage.recommendedMaxCompanions(forAvailableWidth: contentWidth)

                        SonicJournalAlbumStage(
                            items: Array(hotPresentation.albums.prefix(1 + maxCompanions)),
                            artworkBaseURL: currentServer?.artworkBaseURL,
                            apiBaseURL: currentServer?.baseURL,
                            totalAlbumsCount: hotPresentation.totalAlbumsCount,
                            periodDays: viewModel.topAlbumsDays,
                            maxCompanions: maxCompanions,
                            compact: false,
                            onAlbumTap: onSelectAlbum
                        )
                        .equatable()

                        Divider()
                            .opacity(0.28)

                        SonicJournalPulsePanel(
                            rangeDays: pulseDays,
                            points: pulseSnapshot.points,
                            hourlyData: pulseSnapshot.hourlyData,
                            genres: hotPresentation.genres,
                            sources: hotPresentation.sources,
                            availableWidth: contentWidth,
                            onSelectGenre: { item in
                                selectedGenreItem = item
                            },
                            onOpenDetailMode: { mode in
                                activeListeningProfileDetailMode = mode
                            },
                            onOpenTrendDetail: {
                                showTrendDetailSheet = true
                            }
                        )
                        .equatable()
                        .frame(maxWidth: .infinity, alignment: .topLeading)
                    }

                    Divider()
                        .opacity(0.28)

                    if activeLayoutModes.wideRankings {
                        HStack(alignment: .top, spacing: 28) {
                            SonicJournalTrackList(
                                items: Array(hotPresentation.tracks.prefix(5)),
                                artworkBaseURL: currentServer?.artworkBaseURL,
                                totalTracksCount: hotPresentation.totalTracksCount,
                                compact: false,
                                onTrackTap: { onSelectTrack($0.bridgeTrack) }
                            )
                            .equatable()
                            .frame(maxWidth: .infinity, alignment: .topLeading)

                            Rectangle()
                                .fill(Color.primary.opacity(0.08))
                                .frame(width: 1)
                                .padding(.vertical, 4)

                            RecentPlaysSection(
                                items: viewModel.recentPlays,
                                artworkURLs: viewModel.recentPlayArtworkURLs,
                                totalPlaysCount: hotPresentation.totalPlaysCount,
                                accentKey: selectedAccent,
                                isEditorialStyle: true,
                                maxEditorialItems: 4,
                                onTrackTap: onSelectTrack
                            )
                            .equatable()
                            .frame(maxWidth: .infinity, alignment: .topLeading)
                        }
                    } else {
                        SonicJournalTrackList(
                            items: Array(hotPresentation.tracks.prefix(5)),
                            artworkBaseURL: currentServer?.artworkBaseURL,
                            totalTracksCount: hotPresentation.totalTracksCount,
                            compact: false,
                            onTrackTap: { onSelectTrack($0.bridgeTrack) }
                        )
                        .equatable()

                        Divider()
                            .opacity(0.28)

                        RecentPlaysSection(
                            items: viewModel.recentPlays,
                            artworkURLs: viewModel.recentPlayArtworkURLs,
                            totalPlaysCount: hotPresentation.totalPlaysCount,
                            accentKey: selectedAccent,
                            isEditorialStyle: true,
                            maxEditorialItems: 4,
                            onTrackTap: onSelectTrack
                        )
                        .equatable()
                    }

                    // 第二画布 · 个人声音档案（SONIC ARCHIVE）：音眸卷首专栏 + 全站档案刻度 | 90天生物钟 + 常听创作者双视角自适应
                    Divider()
                        .opacity(0.24)
                        .padding(.top, 44)

                    HStack(spacing: 6) {
                        Circle()
                            .fill(SonicTheme.amberAccent)
                            .frame(width: 5, height: 5)
                        Text("SONIC ARCHIVE · 个人声音档案")
                            .font(.system(size: 11, weight: .semibold, design: .monospaced))
                            .tracking(0.8)
                            .foregroundStyle(SonicTheme.textSecondary)
                    }

                    let archiveArtworkLookup = SonicJournalInsightMagazineSection.buildArtworkLookup(
                        albums: hotPresentation.albums,
                        recentPlays: viewModel.recentPlays
                    )

                    if !viewModel.featuredInsights.isEmpty {
                        SonicJournalInsightMagazineSection(
                            items: viewModel.featuredInsights,
                            artworkBaseURL: currentServer?.artworkBaseURL,
                            artworkLookup: archiveArtworkLookup,
                            resolvedArtworkURLs: viewModel.featuredInsightArtworkURLs,
                            compact: false,
                            onSelectInsight: { summary in
                                onSelectInsight?(summary)
                            },
                            onOpenAll: onOpenSonicLens
                        )
                        .equatable()

                        Divider()
                            .opacity(0.24)
                    }

                    SonicJournalArchiveOverviewSection(
                        totalPlaysCount: hotPresentation.totalPlaysCount,
                        totalAlbumsCount: hotPresentation.totalAlbumsCount,
                        totalTracksCount: hotPresentation.totalTracksCount,
                        totalArtistsCount: hotPresentation.totalArtistsCount,
                        clock: viewModel.listeningClock,
                        wideLayout: activeLayoutModes.wideRankings,
                        compact: false
                    )
                    .equatable()

                    Divider()
                        .opacity(0.24)

                    SonicJournalArtistStrip(
                        items: hotPresentation.artists,
                        itemsByTracks: hotPresentation.artistsByTracks,
                        artworkBaseURL: currentServer?.artworkBaseURL,
                        totalArtistsCount: hotPresentation.totalArtistsCount,
                        availableWidth: contentWidth,
                        compact: false
                    )
                    .equatable()
                }
                .padding(.horizontal, 32)
                .padding(.top, 24)
                .padding(.bottom, 48)
            }
            .accessibilityIdentifier(UIAccessibilityID.homeScrollView)
            .background(SonicTheme.background)
        .overlay {
            if viewModel.isLoading && viewModel.stats == nil {
                LoadingOverlay()
            }
        }
        .task {
            if let server = currentServer {
                await viewModel.load(using: server)
            }
        }
        .onChange(of: currentServer) { _, server in
            guard let server else { return }
            Task { await viewModel.load(using: server) }
        }
        .onReceive(NotificationCenter.default.publisher(for: .recentPlaysDidUpdate)) { _ in
            guard let server = currentServer else { return }
            Task { await viewModel.refreshRecentPlays(using: server) }
        }
        .sheet(item: $selectedGenreItem) { genreItem in
            GenreAlbumsSheet(
                item: genreItem,
                onSelectAlbum: onSelectAlbum
            )
        }
        .sheet(item: $activeListeningProfileDetailMode) { mode in
            ListeningProfileDetailSheet(
                mode: mode,
                summaryText: viewModel.hotModulePresentation.combinedSummaryText,
                footnoteText: viewModel.hotModulePresentation.profileFootnoteText,
                genres: viewModel.hotModulePresentation.genres,
                sources: viewModel.hotModulePresentation.sources,
                accentKey: viewModel.hotModulePresentation.primaryAccentKey,
                onSelectGenre: { genreItem in
                    activeListeningProfileDetailMode = nil
                    selectedGenreItem = genreItem
                }
            )
        }
        .sheet(isPresented: $showTrendDetailSheet) {
            let pulse = viewModel.journalPulseSnapshot
            TrendDetailModalSheet(
                rangeDays: pulse.rangeDays > 0 ? pulse.rangeDays : viewModel.topAlbumsDays,
                points: pulse.points,
                hourlyData: pulse.hourlyData
            )
        }
    }
}

private struct HomeLayoutModes: Equatable {
    var wideInsights = false
    var wideRankings = false

    static func resolved(for contentWidth: CGFloat) -> HomeLayoutModes {
        HomeLayoutModes(
            wideInsights: contentWidth >= 920,
            wideRankings: contentWidth >= 820
        )
    }
}

struct HomeHeroSection: View, Equatable {
    static func == (lhs: HomeHeroSection, rhs: HomeHeroSection) -> Bool {
        true
    }

    var body: some View {
        GlassPanel(cornerRadius: 20, padding: 0) {
            ZStack(alignment: .leading) {
                ZStack {
                    LinearGradient(
                        colors: [
                            SonicTheme.dynamicColor(light: .sonicRGBA(0.99, 0.98, 0.95, 1), dark: .sonicRGBA(0.10, 0.10, 0.12, 1)),
                            SonicTheme.dynamicColor(light: .sonicRGBA(0.96, 0.95, 0.91, 1), dark: .sonicRGBA(0.07, 0.08, 0.10, 1))
                        ],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    )
                    RadialGradient(
                        colors: [
                            TrendHeatmapView.levelFour.opacity(0.14),
                            Color.clear
                        ],
                        center: .topLeading,
                        startRadius: 0,
                        endRadius: 280
                    )
                    RadialGradient(
                        colors: [
                            SonicTheme.primary.opacity(0.035),
                            Color.clear
                        ],
                        center: .bottomTrailing,
                        startRadius: 0,
                        endRadius: 220
                    )
                }
                .clipShape(RoundedRectangle(cornerRadius: 20, style: .continuous))
                .drawingGroup(opaque: false)

                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .center, spacing: 20) {
                        VStack(alignment: .leading, spacing: 3) {
                            Text("SonicLens Bridge for Mac")
                                .font(.system(size: 11, weight: .semibold, design: .rounded))
                                .foregroundStyle(TrendHeatmapView.levelFour)
                            Text("声之透镜 · 深度解析 · 聆听之印记")
                                .font(.system(size: 21, weight: .bold, design: .rounded))
                                .foregroundStyle(SonicTheme.textPrimary)
                                .fixedSize(horizontal: true, vertical: false)
                        }

                        Spacer(minLength: 16)

                        Text("音乐不仅是流动的空气，更是我们生命中不曾停歇的数字资产")
                            .font(.system(size: 12.5, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                    }
                    .padding(.horizontal, 20)
                    .padding(.vertical, 10)

                    VStack(alignment: .leading, spacing: 4) {
                        Text("SonicLens Bridge for Mac")
                            .font(.system(size: 11, weight: .semibold, design: .rounded))
                            .foregroundStyle(TrendHeatmapView.levelFour)
                        Text("声之透镜 · 深度解析 · 聆听之印记")
                            .font(.system(size: 21, weight: .bold, design: .rounded))
                            .foregroundStyle(SonicTheme.textPrimary)
                        Text("音乐不仅是流动的空气，更是我们生命中不曾停歇的数字资产")
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.horizontal, 18)
                    .padding(.vertical, 10)
                }
            }
        }
        .accessibilityIdentifier(UIAccessibilityID.homeHero)
    }
}

struct DashboardStatsSection: View {
    let stats: DashboardStats?

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: "仪表盘")

            let columns = [GridItem(.adaptive(minimum: 160), spacing: 14)]

            LazyVGrid(columns: columns, spacing: 14) {
                HomeStatCard(title: "播放", value: stats?.totalPlays ?? 0, tint: Color.red)
                HomeStatCard(title: "曲目", value: stats?.totalTracks ?? 0, tint: Color.blue)
                HomeStatCard(title: "艺术家", value: stats?.totalArtists ?? 0, tint: Color.green)
                HomeStatCard(title: "专辑", value: stats?.totalAlbums ?? 0, tint: Color.purple)
            }
        }
    }
}

struct HomeStatCard: View {
    let title: String
    let value: Int64
    let tint: Color

    var body: some View {
        GlassPanel(cornerRadius: 16, padding: 14) {
            VStack(alignment: .leading, spacing: 10) {
                HStack {
                    Text(title)
                        .font(.caption)
                        .foregroundColor(SonicTheme.textSecondary)
                    Spacer()
                    Circle()
                        .fill(tint.opacity(0.18))
                        .frame(width: 28, height: 28)
                        .overlay(Circle().stroke(tint.opacity(0.4), lineWidth: 1))
                }
                Text("\(value)")
                    .font(.system(size: 22, weight: .bold))
                    .foregroundColor(SonicTheme.textPrimary)
            }
            .frame(maxWidth: .infinity, minHeight: 80, alignment: .leading)
        }
    }
}

struct DashboardTrendSection: View, Equatable {
    let points: [TrendPoint]
    let hourlyData: [HourlyData]
    var title: String = "聆听趋势"
    var subtitle: String = "按日期展开 24 小时播放分布，深色表示更高频的聆听时段"
    var heatmapHeight: CGFloat = 276
    var heatmapLayout: TrendHeatmapLayout = .fitted(minCellWidth: 2)
    var axisLabelStyle: TrendAxisLabelStyle = .monthBoundaries
    var actionPlacement: TrendActionPlacement = .header
    var actionTitle: String? = nil
    var onAction: (() -> Void)? = nil
    var useEditorialShell: Bool = false
    var previewHoveredCell: (dayIndex: Int, hourIndex: Int)? = nil
    var previewHoveredGapIndex: Int? = nil

    static func == (lhs: DashboardTrendSection, rhs: DashboardTrendSection) -> Bool {
        lhs.points == rhs.points &&
        lhs.hourlyData == rhs.hourlyData &&
        lhs.title == rhs.title &&
        lhs.subtitle == rhs.subtitle &&
        lhs.heatmapHeight == rhs.heatmapHeight &&
        lhs.heatmapLayout == rhs.heatmapLayout &&
        lhs.axisLabelStyle == rhs.axisLabelStyle &&
        lhs.actionPlacement == rhs.actionPlacement &&
        lhs.actionTitle == rhs.actionTitle &&
        lhs.useEditorialShell == rhs.useEditorialShell &&
        lhs.previewHoveredCell?.dayIndex == rhs.previewHoveredCell?.dayIndex &&
        lhs.previewHoveredCell?.hourIndex == rhs.previewHoveredCell?.hourIndex &&
        lhs.previewHoveredGapIndex == rhs.previewHoveredGapIndex
    }

    var body: some View {
        let contentBody = DashboardTrendSectionBody(
            points: points,
            hourlyData: hourlyData,
            title: title,
            subtitle: subtitle,
            heatmapHeight: heatmapHeight,
            heatmapLayout: heatmapLayout,
            axisLabelStyle: axisLabelStyle,
            actionPlacement: actionPlacement,
            actionTitle: actionTitle,
            onAction: onAction,
            previewHoveredCell: previewHoveredCell,
            previewHoveredGapIndex: previewHoveredGapIndex
        )

        if useEditorialShell {
            contentBody
                .accessibilityIdentifier(UIAccessibilityID.homeTrendSection)
        } else {
            GlassPanel(cornerRadius: 18, padding: 0) {
                contentBody
            }
            .accessibilityIdentifier(UIAccessibilityID.homeTrendSection)
        }
    }
}

private struct DashboardTrendSectionBody: View, Equatable {
    let points: [TrendPoint]
    let hourlyData: [HourlyData]
    let title: String
    let subtitle: String
    let heatmapHeight: CGFloat
    let heatmapLayout: TrendHeatmapLayout
    let axisLabelStyle: TrendAxisLabelStyle
    let actionPlacement: TrendActionPlacement
    let actionTitle: String?
    let onAction: (() -> Void)?
    let previewHoveredCell: TrendHeatmapHoveredCell?
    let previewHoveredGapIndex: Int?
    private let metricsSnapshot: TrendMetricsSnapshot
    private let heatmapRenderModel: TrendHeatmapView.RenderModel

    init(
        points: [TrendPoint],
        hourlyData: [HourlyData],
        title: String,
        subtitle: String,
        heatmapHeight: CGFloat,
        heatmapLayout: TrendHeatmapLayout,
        axisLabelStyle: TrendAxisLabelStyle,
        actionPlacement: TrendActionPlacement,
        actionTitle: String?,
        onAction: (() -> Void)?,
        previewHoveredCell: (dayIndex: Int, hourIndex: Int)? = nil,
        previewHoveredGapIndex: Int? = nil
    ) {
        self.points = points
        self.hourlyData = hourlyData
        self.title = title
        self.subtitle = subtitle
        self.heatmapHeight = heatmapHeight
        self.heatmapLayout = heatmapLayout
        self.axisLabelStyle = axisLabelStyle
        self.actionPlacement = actionPlacement
        self.actionTitle = actionTitle
        self.onAction = onAction
        self.previewHoveredCell = previewHoveredCell.map {
            TrendHeatmapHoveredCell(dayIndex: $0.dayIndex, hourIndex: $0.hourIndex)
        }
        self.previewHoveredGapIndex = previewHoveredGapIndex
        self.metricsSnapshot = TrendMetricsSnapshot(points: points, hourlyData: hourlyData)
        self.heatmapRenderModel = TrendHeatmapView.RenderModel(hourlyData: hourlyData, axisLabelStyle: axisLabelStyle)
    }

    static func == (lhs: DashboardTrendSectionBody, rhs: DashboardTrendSectionBody) -> Bool {
        lhs.points == rhs.points &&
        lhs.hourlyData == rhs.hourlyData &&
        lhs.title == rhs.title &&
        lhs.subtitle == rhs.subtitle &&
        lhs.heatmapHeight == rhs.heatmapHeight &&
        lhs.heatmapLayout == rhs.heatmapLayout &&
        lhs.axisLabelStyle == rhs.axisLabelStyle &&
        lhs.actionPlacement == rhs.actionPlacement &&
        lhs.actionTitle == rhs.actionTitle &&
        lhs.previewHoveredCell == rhs.previewHoveredCell &&
        lhs.previewHoveredGapIndex == rhs.previewHoveredGapIndex
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            unifiedHeaderSection
                .padding(.horizontal, 18)
                .padding(.top, 14)

            let heatmap = TrendHeatmapView(
                renderModel: heatmapRenderModel,
                layout: heatmapLayout,
                axisLabelStyle: axisLabelStyle,
                previewHoveredCell: previewHoveredCell,
                previewHoveredGapIndex: previewHoveredGapIndex
            )
            .equatable()
            .accessibilityIdentifier(UIAccessibilityID.homeTrendHeatmap)

            switch heatmapLayout {
            case .fixedWidthScrollable:
                heatmap
                    .padding(.horizontal, 18)
                    .padding(.bottom, 14)
            case .fitted, .scrollable:
                let resolvedHeatmapHeight = TrendHeatmapView.preferredHeight(
                    fallbackHeight: heatmapHeight,
                    layout: heatmapLayout,
                    axisLabelStyle: axisLabelStyle
                )
                heatmap
                    .frame(height: resolvedHeatmapHeight)
                    .padding(.horizontal, 18)
                    .padding(.bottom, 14)
            }
        }
    }

    @ViewBuilder
    private var unifiedHeaderSection: some View {
        ViewThatFits(in: .horizontal) {
            // 方案 1：宽屏单行合并（左侧标题+副标题，右侧 KPI 单行胶囊 + 图例 + 操作按钮）
            HStack(alignment: .center, spacing: 12) {
                headerTextSingleLine

                Spacer(minLength: 12)

                HStack(spacing: 8) {
                    if !points.isEmpty {
                        inlineMetricsRow
                    }
                    TrendLegendView(maxCount: metricsSnapshot.maxHourlyCount)
                    headerAction
                }
            }

            // 方案 2：中等宽度两行（标题+图例同行，单行紧凑 KPI 居下）
            VStack(alignment: .leading, spacing: 10) {
                HStack(alignment: .top, spacing: 12) {
                    headerText
                    Spacer(minLength: 12)
                    HStack(spacing: 10) {
                        TrendLegendView(maxCount: metricsSnapshot.maxHourlyCount)
                        if actionPlacement == .header {
                            headerAction
                        }
                    }
                }

                if !points.isEmpty {
                    HStack(spacing: 8) {
                        inlineMetricsRow
                        if actionPlacement == .metricsTrailing {
                            Spacer(minLength: 8)
                            headerAction
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
            }

            // 方案 3：极窄屏兜底（iPhone 等窄容器纵向折叠，确保零截断）
            VStack(alignment: .leading, spacing: 10) {
                headerText
                HStack(spacing: 10) {
                    TrendLegendView(maxCount: metricsSnapshot.maxHourlyCount)
                    if actionPlacement == .header {
                        Spacer(minLength: 8)
                        headerAction
                    }
                }
                if !points.isEmpty {
                    stackedMetricsRow
                    if actionPlacement == .metricsTrailing {
                        headerAction
                    }
                }
            }
        }
    }

    private var inlineMetricsRow: some View {
        HStack(spacing: 8) {
            TrendMetricPill(title: "总播放", value: "\(metricsSnapshot.totalPlays)", inline: true)
            TrendMetricPill(title: "日均", value: "\(metricsSnapshot.averageDailyPlays)", inline: true)
            TrendMetricPill(
                title: "峰值",
                value: metricsSnapshot.peakDay.map { "\($0.count) · \(TrendHeatmapView.compactDateLabel(for: $0.date))" } ?? "--",
                valueColor: .orange,
                inline: true
            )
        }
        .fixedSize(horizontal: true, vertical: false)
    }

    private var stackedMetricsRow: some View {
        HStack(spacing: 10) {
            TrendMetricPill(title: "总播放", value: "\(metricsSnapshot.totalPlays)")
            TrendMetricPill(title: "日均", value: "\(metricsSnapshot.averageDailyPlays)")
            TrendMetricPill(
                title: "峰值",
                value: metricsSnapshot.peakDay.map { "\($0.count) · \(TrendHeatmapView.compactDateLabel(for: $0.date))" } ?? "--",
                valueColor: .orange
            )
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var headerTextSingleLine: some View {
        VStack(alignment: .leading, spacing: 3) {
            headerTitleBadge
            Text(subtitle)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(SonicTheme.textSecondary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
        }
    }

    private var headerText: some View {
        VStack(alignment: .leading, spacing: 4) {
            headerTitleBadge
            Text(subtitle)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(SonicTheme.textSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    private var headerTitleBadge: some View {
        HStack(spacing: 8) {
            Capsule()
                .fill(
                    LinearGradient(
                        colors: [
                            TrendHeatmapView.levelTwo.opacity(0.92),
                            TrendHeatmapView.levelFour.opacity(0.82)
                        ],
                        startPoint: .leading,
                        endPoint: .trailing
                    )
                )
                .frame(width: 18, height: 6)
            Text(title)
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(SonicTheme.textPrimary)
        }
    }

    @ViewBuilder
    private var headerAction: some View {
        if let actionTitle, let onAction {
            Button(action: onAction) {
                Label(actionTitle, systemImage: "arrow.right")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(SonicTheme.primary)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 7)
                    .background(
                        Capsule()
                            .fill(SonicTheme.primary.opacity(0.10))
                    )
            }
            .buttonStyle(.plain)
        }
    }
}

private struct TrendMetricsSnapshot: Equatable {
    let totalPlays: Int
    let averageDailyPlays: Int
    let peakDay: TrendPoint?
    let maxHourlyCount: Int

    init(points: [TrendPoint], hourlyData: [HourlyData]) {
        let totalPlays = points.map(\.count).reduce(0, +)
        self.totalPlays = totalPlays
        self.averageDailyPlays = points.isEmpty ? 0 : totalPlays / points.count
        self.peakDay = points.max(by: { lhs, rhs in
            if lhs.count == rhs.count {
                return lhs.date < rhs.date
            }
            return lhs.count < rhs.count
        })
        self.maxHourlyCount = hourlyData.reduce(0) { partialResult, day in
            max(partialResult, day.hourly.values.max() ?? 0)
        }
    }
}

private struct WideListeningInsightsSection: View, Equatable {
    let points: [TrendPoint]
    let hourlyData: [HourlyData]
    let trendSubtitle: String
    let summaryText: String
    let footnoteText: String
    let genres: [HomeHotGenrePresentationItem]
    let sources: [HomeHotSourcePresentationItem]
    let accentKey: HomeHotAccentKey?
    var onSelectGenre: ((HomeHotGenrePresentationItem) -> Void)? = nil
    var onOpenDetailMode: ((ListeningProfileDetailMode) -> Void)? = nil

    static func == (lhs: WideListeningInsightsSection, rhs: WideListeningInsightsSection) -> Bool {
        lhs.points == rhs.points &&
        lhs.hourlyData == rhs.hourlyData &&
        lhs.trendSubtitle == rhs.trendSubtitle &&
        lhs.summaryText == rhs.summaryText &&
        lhs.footnoteText == rhs.footnoteText &&
        lhs.genres == rhs.genres &&
        lhs.sources == rhs.sources &&
        lhs.accentKey == rhs.accentKey
    }

    var body: some View {
        GlassPanel(cornerRadius: 18, padding: 0) {
            HStack(alignment: .top, spacing: 0) {
                ListeningProfileSummarySidebar(
                    summaryText: summaryText,
                    footnoteText: footnoteText,
                    genres: genres,
                    sources: sources,
                    accentKey: accentKey,
                    onSelectGenre: onSelectGenre,
                    onOpenDetailMode: onOpenDetailMode
                )
                .padding(18)
                .frame(width: 340, alignment: .topLeading)

                Rectangle()
                    .fill(SonicTheme.glassBorder.opacity(0.9))
                    .frame(width: 1)
                    .padding(.vertical, 18)

                DashboardTrendSectionBody(
                    points: points,
                    hourlyData: hourlyData,
                    title: "聆听趋势",
                    subtitle: trendSubtitle,
                    heatmapHeight: 276,
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: 3, rotationDegrees: 42),
                    actionPlacement: .header,
                    actionTitle: nil,
                    onAction: nil
                )
                .equatable()
                .accessibilityIdentifier(UIAccessibilityID.homeTrendSection)
                .frame(maxWidth: .infinity, alignment: .topLeading)
            }
        }
        .accessibilityIdentifier(UIAccessibilityID.homeProfileCard)
    }
}

enum TrendHeatmapLayout: Equatable {
    case fitted(minCellWidth: CGFloat)
    case fixedWidthScrollable(cellWidth: CGFloat)
    case scrollable(minCellWidth: CGFloat)
}

enum TrendActionPlacement: Equatable {
    case header
    case metricsTrailing
}

enum TrendAxisLabelStyle: Equatable {
    case monthBoundaries
    case dayStride(step: Int, rotationDegrees: Double)

    var axisHeight: CGFloat {
        switch self {
        case .monthBoundaries:
            return 24
        case .dayStride:
            return 38
        }
    }

    var rotationDegrees: Double {
        switch self {
        case .monthBoundaries:
            return 0
        case let .dayStride(_, rotationDegrees):
            return rotationDegrees
        }
    }

    var axisToGridSpacing: CGFloat {
        switch self {
        case .monthBoundaries:
            return 6
        case .dayStride:
            return 2
        }
    }

    var trailingAxisOverflow: CGFloat {
        switch self {
        case .monthBoundaries:
            return 0
        case .dayStride:
            return 8
        }
    }

    var trailingLabelInset: CGFloat {
        switch self {
        case .monthBoundaries:
            return 54
        case .dayStride:
            return 8
        }
    }

    var gapWidth: CGFloat {
        switch self {
        case .monthBoundaries:
            return 24
        case .dayStride:
            return 30
        }
    }

    var labelYOffset: CGFloat {
        switch self {
        case .monthBoundaries:
            return 2
        case .dayStride:
            return 6
        }
    }

    var yAxisColumnWidth: CGFloat {
        switch self {
        case .monthBoundaries:
            return 34
        case .dayStride:
            return 28
        }
    }

    var yAxisTextWidth: CGFloat {
        switch self {
        case .monthBoundaries:
            return 26
        case .dayStride:
            return 20
        }
    }

    var yAxisTextAlignment: Alignment {
        .trailing
    }
}

struct TrendTimelineSlotFrame: Equatable {
    let slotIndex: Int
    let originX: CGFloat
    let width: CGFloat

    var centerX: CGFloat { originX + width / 2 }
    var maxX: CGFloat { originX + width }
}

struct TrendTimelineLayout: Equatable {
    let slotFrames: [TrendTimelineSlotFrame]
    let resolvedCellSize: CGFloat
    let contentWidth: CGFloat

    static func compute(
        slotGapDays: [Int?],
        availableGridWidth: CGFloat,
        minCellSize: CGFloat,
        maxCellSize: CGFloat?,
        cellSpacing: CGFloat,
        minGapWidth: CGFloat
    ) -> TrendTimelineLayout {
        let floorSize = max(minCellSize, 2)
        guard !slotGapDays.isEmpty else {
            return TrendTimelineLayout(
                slotFrames: [],
                resolvedCellSize: floorSize,
                contentWidth: 0
            )
        }

        let dayCount = slotGapDays.reduce(0) { $0 + ($1 == nil ? 1 : 0) }
        let gapCount = slotGapDays.count - dayCount
        let totalGapDays = slotGapDays.reduce(0) { $0 + ($1 ?? 0) }
        let totalSpacing = CGFloat(max(slotGapDays.count - 1, 0)) * cellSpacing

        let idealSize: CGFloat
        if availableGridWidth > 0 && dayCount > 0 {
            idealSize = (availableGridWidth - totalSpacing - CGFloat(gapCount) * minGapWidth) / CGFloat(dayCount)
        } else {
            idealSize = floorSize
        }

        let upperSize = maxCellSize.map { max($0, floorSize) } ?? .greatestFiniteMagnitude
        let resolvedCellSize = min(max(idealSize, floorSize), upperSize)

        let baseWidth = CGFloat(dayCount) * resolvedCellSize + CGFloat(gapCount) * minGapWidth + totalSpacing
        let extraWidth = availableGridWidth > 0 ? max(availableGridWidth - baseWidth, 0) : 0
        let distributeToGaps = gapCount > 0 && extraWidth > 0.5

        var frames: [TrendTimelineSlotFrame] = []
        frames.reserveCapacity(slotGapDays.count)
        var cursorX: CGFloat = 0

        for (index, gapDays) in slotGapDays.enumerated() {
            let width: CGFloat
            if let gapDays {
                if distributeToGaps {
                    let weight = totalGapDays > 0
                        ? CGFloat(gapDays) / CGFloat(totalGapDays)
                        : 1 / CGFloat(gapCount)
                    width = minGapWidth + extraWidth * weight
                } else {
                    width = minGapWidth
                }
            } else {
                width = resolvedCellSize
            }
            frames.append(TrendTimelineSlotFrame(slotIndex: index, originX: cursorX, width: width))
            cursorX += width + cellSpacing
        }

        let contentWidth = max(cursorX - cellSpacing, 0)
        return TrendTimelineLayout(
            slotFrames: frames,
            resolvedCellSize: resolvedCellSize,
            contentWidth: contentWidth
        )
    }
}

private enum FixedScrollHintState: Equatable {
    case none
    case canScrollOlder
    case canReturnRecent
}

@MainActor
private final class TrendScrollOffsetTracker {
    var lastOffsetX: CGFloat = 0
}

@MainActor
private final class TrendHeatmapFixedLayoutCache {
    struct Key: Equatable {
        let model: TrendHeatmapView.RenderModel
        let availableGridWidth: CGFloat
        let minCellWidth: CGFloat
        let axisLabelStyle: TrendAxisLabelStyle
    }

    private var lastKey: Key?
    private var lastResult: (timelineLayout: TrendTimelineLayout, axisItems: [AxisItem])?

    func resolve(
        model: TrendHeatmapView.RenderModel,
        availableGridWidth: CGFloat,
        minCellWidth: CGFloat,
        cellSpacing: CGFloat,
        axisLabelStyle: TrendAxisLabelStyle
    ) -> (timelineLayout: TrendTimelineLayout, axisItems: [AxisItem]) {
        let key = Key(
            model: model,
            availableGridWidth: availableGridWidth,
            minCellWidth: minCellWidth,
            axisLabelStyle: axisLabelStyle
        )
        if lastKey == key, let lastResult {
            return lastResult
        }
        let minCellSize = max(minCellWidth, 2)
        let maxSquareCellSize = min(minCellSize + 3, 11)
        let timelineLayout = TrendTimelineLayout.compute(
            slotGapDays: model.slotGapDays,
            availableGridWidth: availableGridWidth,
            minCellSize: minCellSize,
            maxCellSize: maxSquareCellSize,
            cellSpacing: cellSpacing,
            minGapWidth: axisLabelStyle.gapWidth
        )
        let axisItems = TrendHeatmapView.makeAxisItems(
            slots: model.slots,
            timelineLayout: timelineLayout,
            axisLabelStyle: axisLabelStyle,
            cellSpacing: cellSpacing
        )
        let result = (timelineLayout, axisItems)
        lastKey = key
        lastResult = result
        return result
    }
}

struct TrendHeatmapView: View, Equatable {
    var layout: TrendHeatmapLayout = .fitted(minCellWidth: 2)
    var axisLabelStyle: TrendAxisLabelStyle = .monthBoundaries
    private let previewHoveredCell: TrendHeatmapHoveredCell?
    private let previewHoveredGapIndex: Int?
    @State private var scrollHintState: FixedScrollHintState = .none
    @State private var measuredContainerWidth: CGFloat = 0
    @State private var scrollTracker = TrendScrollOffsetTracker()
    @State private var layoutCache = TrendHeatmapFixedLayoutCache()

    private let model: RenderModel
    static let emptyGapCollapseThreshold = 5
    private static let cellSpacingValue: CGFloat = 2
    private static let gridInsetValue: CGFloat = 10
    private static let fixedScrollHintBarHeight: CGFloat = 18
    private static let labeledHours: [(rowIndex: Int, text: String)] = [
        (0, "23"),
        (5, "18"),
        (11, "12"),
        (17, "06"),
        (23, "00")
    ]

    private var cellSpacing: CGFloat { Self.cellSpacingValue }
    private var gridInset: CGFloat { Self.gridInsetValue }

    init(
        hourlyData: [HourlyData],
        layout: TrendHeatmapLayout = .fitted(minCellWidth: 2),
        axisLabelStyle: TrendAxisLabelStyle = .monthBoundaries,
        previewHoveredCell: (dayIndex: Int, hourIndex: Int)? = nil,
        previewHoveredGapIndex: Int? = nil
    ) {
        self.layout = layout
        self.axisLabelStyle = axisLabelStyle
        self.previewHoveredCell = previewHoveredCell.map {
            TrendHeatmapHoveredCell(dayIndex: $0.dayIndex, hourIndex: $0.hourIndex)
        }
        self.previewHoveredGapIndex = previewHoveredGapIndex
        self.model = RenderModel(hourlyData: hourlyData, axisLabelStyle: axisLabelStyle)
    }

    fileprivate init(
        renderModel: RenderModel,
        layout: TrendHeatmapLayout = .fitted(minCellWidth: 2),
        axisLabelStyle: TrendAxisLabelStyle = .monthBoundaries,
        previewHoveredCell: TrendHeatmapHoveredCell? = nil,
        previewHoveredGapIndex: Int? = nil
    ) {
        self.layout = layout
        self.axisLabelStyle = axisLabelStyle
        self.previewHoveredCell = previewHoveredCell
        self.previewHoveredGapIndex = previewHoveredGapIndex
        self.model = renderModel
    }

    static func preferredHeight(
        fallbackHeight: CGFloat,
        layout: TrendHeatmapLayout,
        axisLabelStyle: TrendAxisLabelStyle,
        includeScrollHint: Bool = false
    ) -> CGFloat {
        switch layout {
        case let .fixedWidthScrollable(cellWidth):
            let cellSize = max(cellWidth, 2)
            let gridHeight = CGFloat(hours.count) * cellSize + CGFloat(hours.count - 1) * cellSpacingValue
            return axisLabelStyle.axisHeight
                + axisLabelStyle.axisToGridSpacing
                + gridInsetValue * 2
                + gridHeight
                + (includeScrollHint ? fixedScrollHintBarHeight : 0)
        case .fitted, .scrollable:
            return fallbackHeight
        }
    }

    private var xAxisHeight: CGFloat {
        axisLabelStyle.axisHeight
    }

    fileprivate static let hours = Array(stride(from: 23, through: 0, by: -1))

    static func == (lhs: TrendHeatmapView, rhs: TrendHeatmapView) -> Bool {
        lhs.layout == rhs.layout &&
        lhs.axisLabelStyle == rhs.axisLabelStyle &&
        lhs.previewHoveredCell == rhs.previewHoveredCell &&
        lhs.previewHoveredGapIndex == rhs.previewHoveredGapIndex &&
        lhs.model == rhs.model
    }

    var body: some View {
        if model.slots.isEmpty {
            emptyStateView
        } else {
            heatmapBody
        }
    }

    private var emptyStateView: some View {
        RoundedRectangle(cornerRadius: 14, style: .continuous)
            .fill(Self.gridBackground)
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(Self.gridBorder, lineWidth: 1)
            )
            .overlay {
                VStack(spacing: 8) {
                    Image(systemName: "chart.bar.xaxis")
                        .font(.system(size: 20, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                    Text("暂无播放趋势数据")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                }
                .padding(.vertical, 24)
            }
            .frame(maxWidth: .infinity)
            .frame(height: 220)
    }

    private var resolvedPreviewHoverTarget: TrendHeatmapHoverTarget? {
        if let gapIndex = previewHoveredGapIndex {
            let gapSlotIndices = model.slots.indices.filter {
                if case .gap = model.slots[$0] { return true }
                return false
            }
            if gapSlotIndices.indices.contains(gapIndex) {
                return .gap(slotIndex: gapSlotIndices[gapIndex])
            }
        }
        if let previewHoveredCell,
           let slotIndex = model.resolvedSlotIndex(forRawDayIndex: previewHoveredCell.dayIndex) {
            switch model.slots[slotIndex] {
            case .day:
                return .cell(slotIndex: slotIndex, hourIndex: previewHoveredCell.hourIndex)
            case .gap:
                return .gap(slotIndex: slotIndex)
            }
        }
        return nil
    }

    private func updateMeasuredWidth(_ width: CGFloat) {
        guard width > 0, abs(width - measuredContainerWidth) >= 1 else { return }
        measuredContainerWidth = width
    }

    @ViewBuilder
    private var heatmapBody: some View {
        switch layout {
        case let .fixedWidthScrollable(cellWidth):
            let availableViewportWidth = measuredContainerWidth > 0
                ? max(measuredContainerWidth - axisLabelStyle.yAxisColumnWidth, 0)
                : 0
            let availableGridWidth = measuredContainerWidth > 0
                ? max(availableViewportWidth - gridInset * 2 - axisLabelStyle.trailingAxisOverflow, 0)
                : 0
            let cachedLayout = layoutCache.resolve(
                model: model,
                availableGridWidth: availableGridWidth,
                minCellWidth: cellWidth,
                cellSpacing: cellSpacing,
                axisLabelStyle: axisLabelStyle
            )
            let timelineLayout = cachedLayout.timelineLayout
            // 严守 1:1 正方形比例：行高与列宽始终相等
            let resolvedCellSize = timelineLayout.resolvedCellSize
            let contentWidth = timelineLayout.contentWidth
            let totalTrackWidth = contentWidth + gridInset * 2 + axisLabelStyle.trailingAxisOverflow
            let maxScrollDistance = measuredContainerWidth > 0
                ? max(totalTrackWidth - availableViewportWidth, 0)
                : 0
            let needsHorizontalScroll = maxScrollDistance > 0.5
            let tracker = scrollTracker
            let inset = gridInset
            let axisItems = cachedLayout.axisItems
            let containerGridWidth: CGFloat? = (!needsHorizontalScroll && availableGridWidth > contentWidth + 0.5)
                ? availableGridWidth
                : nil

            VStack(alignment: .leading, spacing: 0) {
                HStack(alignment: .top, spacing: 0) {
                    hourLabelsColumn(cellHeight: resolvedCellSize)

                    ScrollView(.horizontal, showsIndicators: false) {
                        let columnsView = heatmapColumns(
                            cellHeight: resolvedCellSize,
                            timelineLayout: timelineLayout,
                            axisItems: axisItems,
                            containerGridWidth: containerGridWidth,
                            visibleXRange: {
                                guard needsHorizontalScroll, availableViewportWidth > 0 else {
                                    return 0...contentWidth
                                }
                                let visibleMin = max(0, -tracker.lastOffsetX - inset)
                                let visibleMax = min(contentWidth, visibleMin + max(availableViewportWidth - inset * 2, 0))
                                return visibleMin <= visibleMax ? visibleMin...visibleMax : 0...contentWidth
                            }
                        )
                        .padding(.trailing, axisLabelStyle.trailingAxisOverflow)

                        if #available(macOS 15.0, iOS 18.0, *) {
                            columnsView
                        } else if needsHorizontalScroll {
                            columnsView
                                .background(
                                    GeometryReader { proxy in
                                        Color.clear.preference(
                                            key: TrendFixedScrollOffsetPreferenceKey.self,
                                            value: proxy.frame(in: .named("trend-fixed-scroll")).minX
                                        )
                                    }
                                )
                        } else {
                            columnsView
                        }
                    }
                    .scrollDisabled(!needsHorizontalScroll)
                    .modifier(
                        TrendHorizontalScrollObserverModifier(
                            maxScrollDistance: maxScrollDistance,
                            scrollTracker: scrollTracker,
                            onOffsetChange: { offsetX in
                                updateScrollHintState(offsetX: offsetX, maxScrollDistance: maxScrollDistance)
                            }
                        )
                    )
                }
                .onAppear {
                    updateScrollHintState(offsetX: scrollTracker.lastOffsetX, maxScrollDistance: maxScrollDistance)
                }
                .onChange(of: maxScrollDistance) { _, newMax in
                    updateScrollHintState(offsetX: scrollTracker.lastOffsetX, maxScrollDistance: newMax)
                }

                if scrollHintState != .none {
                    fixedScrollHintBar
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
                GeometryReader { proxy in
                    Color.clear
                        .onAppear { updateMeasuredWidth(proxy.size.width) }
                        .onChange(of: proxy.size.width) { _, newWidth in
                            updateMeasuredWidth(newWidth)
                        }
                }
            )

        case let .fitted(minCellWidth):
            GeometryReader { geometry in
                let rowCount = CGFloat(Self.hours.count)
                let availableHeight = max(geometry.size.height - xAxisHeight, 0)
                let gridHeight = max(availableHeight - axisLabelStyle.axisToGridSpacing - gridInset * 2, 0)
                let resolvedCellHeight = max(
                    4,
                    (gridHeight - (rowCount - 1) * cellSpacing) / rowCount
                )
                let availableWidth = max(geometry.size.width - axisLabelStyle.yAxisColumnWidth, 0)
                let availableGridWidth = max(availableWidth - gridInset * 2 - axisLabelStyle.trailingAxisOverflow, 0)
                let squareMax = max(minCellWidth, resolvedCellHeight)
                let timelineLayout = TrendTimelineLayout.compute(
                    slotGapDays: model.slotGapDays,
                    availableGridWidth: availableGridWidth,
                    minCellSize: minCellWidth,
                    maxCellSize: squareMax,
                    cellSpacing: cellSpacing,
                    minGapWidth: axisLabelStyle.gapWidth
                )
                let contentWidth = timelineLayout.contentWidth
                let containerGridWidth: CGFloat? = availableGridWidth > contentWidth + 0.5
                    ? availableGridWidth
                    : nil
                let axisItems = Self.makeAxisItems(
                    slots: model.slots,
                    timelineLayout: timelineLayout,
                    axisLabelStyle: axisLabelStyle,
                    cellSpacing: cellSpacing
                )

                HStack(alignment: .top, spacing: 0) {
                    hourLabelsColumn(cellHeight: resolvedCellHeight)
                    heatmapColumns(
                        cellHeight: resolvedCellHeight,
                        timelineLayout: timelineLayout,
                        axisItems: axisItems,
                        containerGridWidth: containerGridWidth,
                        visibleXRange: { 0...contentWidth }
                    )
                    .padding(.trailing, axisLabelStyle.trailingAxisOverflow)
                }
            }

        case let .scrollable(minCellWidth):
            GeometryReader { geometry in
                let rowCount = CGFloat(Self.hours.count)
                let availableHeight = max(geometry.size.height - xAxisHeight, 0)
                let gridHeight = max(availableHeight - axisLabelStyle.axisToGridSpacing - gridInset * 2, 0)
                let resolvedCellHeight = max(
                    4,
                    (gridHeight - (rowCount - 1) * cellSpacing) / rowCount
                )
                let availableWidth = max(geometry.size.width - axisLabelStyle.yAxisColumnWidth, 0)
                let availableGridWidth = max(availableWidth - gridInset * 2 - axisLabelStyle.trailingAxisOverflow, 0)
                let squareMax = max(minCellWidth, min(resolvedCellHeight, 11))
                let timelineLayout = TrendTimelineLayout.compute(
                    slotGapDays: model.slotGapDays,
                    availableGridWidth: availableGridWidth,
                    minCellSize: minCellWidth,
                    maxCellSize: squareMax,
                    cellSpacing: cellSpacing,
                    minGapWidth: axisLabelStyle.gapWidth
                )
                let contentWidth = timelineLayout.contentWidth
                let needsHorizontalScroll = contentWidth > availableGridWidth + 0.5
                let containerGridWidth: CGFloat? = (!needsHorizontalScroll && availableGridWidth > contentWidth + 0.5)
                    ? availableGridWidth
                    : nil
                let axisItems = Self.makeAxisItems(
                    slots: model.slots,
                    timelineLayout: timelineLayout,
                    axisLabelStyle: axisLabelStyle,
                    cellSpacing: cellSpacing
                )

                HStack(alignment: .top, spacing: 0) {
                    hourLabelsColumn(cellHeight: resolvedCellHeight)
                    if needsHorizontalScroll {
                        ScrollView(.horizontal, showsIndicators: false) {
                            heatmapColumns(
                                cellHeight: resolvedCellHeight,
                                timelineLayout: timelineLayout,
                                axisItems: axisItems,
                                containerGridWidth: nil,
                                visibleXRange: { 0...contentWidth }
                            )
                            .padding(.trailing, axisLabelStyle.trailingAxisOverflow)
                        }
                    } else {
                        heatmapColumns(
                            cellHeight: resolvedCellHeight,
                            timelineLayout: timelineLayout,
                            axisItems: axisItems,
                            containerGridWidth: containerGridWidth,
                            visibleXRange: { 0...contentWidth }
                        )
                        .padding(.trailing, axisLabelStyle.trailingAxisOverflow)
                    }
                }
            }
        }
    }

    private func hourLabelsColumn(cellHeight: CGFloat) -> some View {
        let totalGridHeight = CGFloat(Self.hours.count) * cellHeight + CGFloat(Self.hours.count - 1) * cellSpacing

        return ZStack(alignment: .topLeading) {
            ForEach(Self.labeledHours, id: \.rowIndex) { item in
                let centerY = CGFloat(item.rowIndex) * (cellHeight + cellSpacing) + cellHeight / 2
                Text(item.text)
                    .font(.system(size: 9, weight: .medium, design: .monospaced))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .frame(
                        width: axisLabelStyle.yAxisTextWidth,
                        height: max(cellHeight, 11),
                        alignment: axisLabelStyle.yAxisTextAlignment
                    )
                    .position(x: axisLabelStyle.yAxisTextWidth / 2, y: centerY)
            }
        }
        .frame(width: axisLabelStyle.yAxisColumnWidth, height: totalGridHeight, alignment: .topLeading)
        .padding(.top, xAxisHeight + axisLabelStyle.axisToGridSpacing + gridInset)
        .padding(.bottom, gridInset)
    }

    private func heatmapColumns(
        cellHeight: CGFloat,
        timelineLayout: TrendTimelineLayout,
        axisItems: [AxisItem],
        containerGridWidth: CGFloat?,
        visibleXRange: @escaping () -> ClosedRange<CGFloat>
    ) -> some View {
        VStack(alignment: .leading, spacing: axisLabelStyle.axisToGridSpacing) {
            xAxisLabels(
                timelineLayout: timelineLayout,
                axisItems: axisItems,
                containerGridWidth: containerGridWidth
            )
            dayColumnsView(
                cellHeight: cellHeight,
                timelineLayout: timelineLayout,
                containerGridWidth: containerGridWidth,
                visibleXRange: visibleXRange
            )
        }
    }

    private func xAxisLabels(
        timelineLayout: TrendTimelineLayout,
        axisItems: [AxisItem],
        containerGridWidth: CGFloat?
    ) -> some View {
        let contentWidth = timelineLayout.contentWidth
        let resolvedBoxWidth = max(contentWidth, containerGridWidth ?? contentWidth)

        return ZStack(alignment: .topLeading) {
            ForEach(axisItems) { item in
                if timelineLayout.slotFrames.indices.contains(item.slotIndex) {
                    let frame = timelineLayout.slotFrames[item.slotIndex]
                    let centerX = frame.centerX

                    switch item {
                    case let .date(_, text):
                        Rectangle()
                            .fill(SonicTheme.textSecondary.opacity(0.35))
                            .frame(width: 1, height: 3)
                            .position(x: centerX, y: xAxisHeight - 1.5)

                        switch axisLabelStyle {
                        case .monthBoundaries:
                            Text(text)
                                .font(.system(size: 10, weight: .medium, design: .monospaced))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .fixedSize()
                                .offset(
                                    x: min(frame.originX, max(contentWidth - axisLabelStyle.trailingLabelInset, 0)),
                                    y: axisLabelStyle.labelYOffset
                                )
                        case let .dayStride(_, rotationDegrees):
                            Color.clear
                                .frame(width: 1, height: 1)
                                .overlay(alignment: .bottomLeading) {
                                    Text(text)
                                        .font(.system(size: 10, weight: .medium, design: .monospaced))
                                        .foregroundStyle(SonicTheme.textSecondary)
                                        .fixedSize()
                                        .rotationEffect(.degrees(-abs(rotationDegrees)), anchor: .bottomLeading)
                                }
                                .position(x: centerX, y: xAxisHeight - 5)
                        }

                    case let .gapChip(_, text):
                        Rectangle()
                            .fill(Self.gapLineColor.opacity(0.65))
                            .frame(width: 1, height: 4)
                            .position(x: centerX, y: xAxisHeight - 2)

                        Text(text)
                            .font(.system(size: 9, weight: .semibold, design: .rounded))
                            .foregroundStyle(Self.gapChipTextColor)
                            .fixedSize()
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(
                                Capsule()
                                    .fill(Self.gapChipBackground)
                            )
                            .overlay(
                                Capsule()
                                    .stroke(Self.gapChipBorder, lineWidth: 0.75)
                            )
                            .position(x: centerX, y: max(xAxisHeight - 14, 11))
                    }
                }
            }
        }
        .frame(width: contentWidth, height: xAxisHeight, alignment: .topLeading)
        .frame(width: resolvedBoxWidth, alignment: .center)
        .padding(.horizontal, gridInset)
    }

    private func dayColumnsView(
        cellHeight: CGFloat,
        timelineLayout: TrendTimelineLayout,
        containerGridWidth: CGFloat?,
        visibleXRange: @escaping () -> ClosedRange<CGFloat>
    ) -> some View {
        let resolvedBoxWidth = max(timelineLayout.contentWidth, containerGridWidth ?? timelineLayout.contentWidth)

        return TrendHeatmapInteractiveGrid(
            slots: model.slots,
            slotFrames: timelineLayout.slotFrames,
            cellWidth: timelineLayout.resolvedCellSize,
            cellHeight: cellHeight,
            cellSpacing: cellSpacing,
            maxCount: model.maxCount,
            contentWidth: timelineLayout.contentWidth,
            previewHoverTarget: resolvedPreviewHoverTarget,
            visibleXRange: visibleXRange
        )
        .frame(width: resolvedBoxWidth, alignment: .center)
        .padding(gridInset)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(Self.gridBackground)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(Self.gridBorder, lineWidth: 1)
        )
    }

    private var fixedScrollHintBar: some View {
        HStack(spacing: 4) {
            Spacer(minLength: 0)
            switch scrollHintState {
            case .none:
                EmptyView()
            case .canScrollOlder:
                HStack(spacing: 4) {
                    Text("可向右查看更早日期")
                    Image(systemName: "arrow.right")
                        .font(.system(size: 9, weight: .semibold))
                }
            case .canReturnRecent:
                HStack(spacing: 4) {
                    Image(systemName: "arrow.left")
                        .font(.system(size: 9, weight: .semibold))
                    Text("可向左返回最近日期")
                }
            }
        }
        .font(.system(size: 10, weight: .semibold))
        .foregroundStyle(SonicTheme.textSecondary.opacity(0.85))
        .padding(.trailing, axisLabelStyle.trailingAxisOverflow)
        .frame(height: Self.fixedScrollHintBarHeight, alignment: .trailing)
        .accessibilityIdentifier(UIAccessibilityID.homeTrendScrollHint)
    }

    private func updateScrollHintState(offsetX: CGFloat, maxScrollDistance: CGFloat) {
        let nextState = resolvedScrollHintState(offsetX: offsetX, maxScrollDistance: maxScrollDistance)
        if nextState != scrollHintState {
            scrollHintState = nextState
        }
    }

    private func resolvedScrollHintState(offsetX: CGFloat, maxScrollDistance: CGFloat) -> FixedScrollHintState {
        guard maxScrollDistance > 24 else { return .none }
        let offset = max(0, -offsetX)
        if offset <= 12 {
            return .canScrollOlder
        }
        if offset >= maxScrollDistance - 12 {
            return .canReturnRecent
        }
        return .none
    }

    private static func parseASCIIYearMonthDay(_ dateString: String) -> (year: Int, month: Int, day: Int)? {
        let bytes = Array(dateString.utf8)
        guard bytes.count == 10, bytes[4] == 0x2D, bytes[7] == 0x2D else {
            return nil
        }

        @inline(__always)
        func digit(_ byte: UInt8) -> Int? {
            guard byte >= 0x30, byte <= 0x39 else { return nil }
            return Int(byte - 0x30)
        }

        guard let y0 = digit(bytes[0]),
              let y1 = digit(bytes[1]),
              let y2 = digit(bytes[2]),
              let y3 = digit(bytes[3]),
              let m0 = digit(bytes[5]),
              let m1 = digit(bytes[6]),
              let d0 = digit(bytes[8]),
              let d1 = digit(bytes[9]) else {
            return nil
        }

        let year = y0 * 1000 + y1 * 100 + y2 * 10 + y3
        let month = m0 * 10 + m1
        let day = d0 * 10 + d1
        guard (1...12).contains(month), (1...31).contains(day) else {
            return nil
        }
        return (year, month, day)
    }

    static func compactDateLabel(for dateString: String) -> String {
        if let parsed = parseASCIIYearMonthDay(dateString) {
            return "\(parsed.month)/\(parsed.day)"
        }
        guard let date = dayFormatter.date(from: dateString) else { return dateString }
        return shortDayFormatter.string(from: date)
    }

    static func yearMonthLabel(for dateString: String) -> String {
        if let parsed = parseASCIIYearMonthDay(dateString) {
            return String(format: "%04d/%02d", parsed.year, parsed.month)
        }
        guard let date = dayFormatter.date(from: dateString) else { return dateString }
        return yearMonthFormatter.string(from: date)
    }

    static func tooltipDateLabel(for dateString: String) -> String {
        guard let date = dayFormatter.date(from: dateString) else { return dateString }
        return tooltipDayFormatter.string(from: date)
    }

    private static func estimatedGapChipHalfWidth(for text: String) -> CGFloat {
        let textWidth = text.reduce(CGFloat(0)) { sum, char in
            sum + (char.isASCII ? 5.6 : 9.5)
        }
        return max(16, (textWidth + 14) / 2)
    }

    fileprivate static func makeAxisItems(
        slots: [TimelineSlot],
        timelineLayout: TrendTimelineLayout,
        axisLabelStyle: TrendAxisLabelStyle,
        cellSpacing: CGFloat
    ) -> [AxisItem] {
        guard !slots.isEmpty, slots.count == timelineLayout.slotFrames.count else { return [] }

        let frames = timelineLayout.slotFrames
        var gapItems: [AxisItem] = []
        var gapBlockedRanges: [ClosedRange<CGFloat>] = []

        for (index, slot) in slots.enumerated() {
            if case let .gap(gap) = slot {
                let text = gap.axisChipText
                gapItems.append(.gapChip(slotIndex: index, text: text))
                let centerX = frames[index].centerX
                let halfWidth = estimatedGapChipHalfWidth(for: text)
                // 右侧预留 8pt 额外净距，杜绝斜标左下角贴近胶囊右边缘
                gapBlockedRanges.append((centerX - halfWidth - 5)...(centerX + halfWidth + 8))
            }
        }

        let dateItems: [AxisItem]
        switch axisLabelStyle {
        case .monthBoundaries:
            dateItems = monthAxisItems(
                slots: slots,
                frames: frames,
                gapBlockedRanges: gapBlockedRanges
            )
        case let .dayStride(step, _):
            dateItems = strideAxisItems(
                slots: slots,
                frames: frames,
                step: step,
                resolvedCellWidth: timelineLayout.resolvedCellSize,
                cellSpacing: cellSpacing,
                gapBlockedRanges: gapBlockedRanges
            )
        }

        return (gapItems + dateItems).sorted { $0.slotIndex < $1.slotIndex }
    }

    private static func monthAxisItems(
        slots: [TimelineSlot],
        frames: [TrendTimelineSlotFrame],
        gapBlockedRanges: [ClosedRange<CGFloat>]
    ) -> [AxisItem] {
        var candidates: [(slotIndex: Int, text: String, x: CGFloat)] = []
        var lastYearMonth: String?

        for (index, slot) in slots.enumerated() {
            guard case let .day(day) = slot else {
                continue
            }
            let yearMonth = day.yearMonthLabel
            if candidates.isEmpty || yearMonth != lastYearMonth {
                candidates.append((index, yearMonth, frames[index].originX))
                lastYearMonth = yearMonth
            }
        }

        if let lastDaySlotIndex = slots.lastIndex(where: {
            if case .day = $0 { return true }
            return false
        }),
           case let .day(lastDay) = slots[lastDaySlotIndex],
           candidates.last?.slotIndex != lastDaySlotIndex {
            candidates.append((lastDaySlotIndex, lastDay.yearMonthLabel, frames[lastDaySlotIndex].originX))
        }

        var selected: [AxisItem] = []
        var seenText = Set<String>()
        var lastSelectedX: CGFloat = -.greatestFiniteMagnitude

        for candidate in candidates {
            guard !seenText.contains(candidate.text) else { continue }
            let occupiedRange = (candidate.x - 2)...(candidate.x + 44)
            let hitsGap = gapBlockedRanges.contains { $0.overlaps(occupiedRange) }
            if hitsGap { continue }
            if candidate.x - lastSelectedX < 52 { continue }

            seenText.insert(candidate.text)
            lastSelectedX = candidate.x
            selected.append(.date(slotIndex: candidate.slotIndex, text: candidate.text))
        }

        return selected
    }

    private static func strideAxisItems(
        slots: [TimelineSlot],
        frames: [TrendTimelineSlotFrame],
        step: Int,
        resolvedCellWidth: CGFloat,
        cellSpacing: CGFloat,
        gapBlockedRanges: [ClosedRange<CGFloat>]
    ) -> [AxisItem] {
        let minDateSpacing = max(26, CGFloat(max(step, 1)) * 9.0)
        let strideX = max(resolvedCellWidth + cellSpacing, 1)
        let effectiveStep = max(1, Int(ceil(minDateSpacing / strideX)))

        // 按断轴将时间轴拆分为连续日期区段，每段独立排布刻度
        var dayRuns: [Range<Int>] = []
        var currentStart: Int?
        for index in slots.indices {
            if case .day = slots[index] {
                if currentStart == nil {
                    currentStart = index
                }
            } else if let start = currentStart {
                dayRuns.append(start..<index)
                currentStart = nil
            }
        }
        if let start = currentStart {
            dayRuns.append(start..<slots.count)
        }

        var selectedIndices: [Int] = []
        for (runOffset, run) in dayRuns.enumerated() {
            guard !run.isEmpty else { continue }
            let firstIdx = run.lowerBound
            let lastIdx = run.upperBound - 1
            var runIndices = Array(stride(from: firstIdx, through: lastIdx, by: effectiveStep))

            // 末尾日期若尚未入选，按像素净距决定直接追加或替换倒数第二个（不覆盖首锚点）
            if runIndices.last != lastIdx {
                if let prev = runIndices.last {
                    let dist = frames[lastIdx].centerX - frames[prev].centerX
                    if dist < minDateSpacing * 0.85 {
                        if runIndices.count >= 2 && (runOffset == dayRuns.count - 1 || run.count >= effectiveStep + 1) {
                            runIndices[runIndices.count - 1] = lastIdx
                        }
                    } else {
                        runIndices.append(lastIdx)
                    }
                } else {
                    runIndices.append(lastIdx)
                }
            }
            selectedIndices.append(contentsOf: runIndices)
        }

        // 过滤：42° 斜标从 centerX 向右上延伸约 [centerX - 4, centerX + 22]，避免与断轴胶囊或相邻斜标撞车
        var result: [AxisItem] = []
        var seenText = Set<String>()
        var lastCenterX: CGFloat = -.greatestFiniteMagnitude

        for idx in selectedIndices {
            guard case let .day(day) = slots[idx] else { continue }
            let text = day.shortDateLabel
            guard !seenText.contains(text) else { continue }

            let centerX = frames[idx].centerX
            let slopedRange = (centerX - 3)...(centerX + 22)
            if gapBlockedRanges.contains(where: { $0.contains(centerX) || $0.overlaps(slopedRange) }) {
                continue
            }
            if centerX - lastCenterX < minDateSpacing * 0.82 {
                continue
            }

            seenText.insert(text)
            lastCenterX = centerX
            result.append(.date(slotIndex: idx, text: text))
        }

        return result
    }

    fileprivate static func colorLevel(for count: Int, maxCount: Int) -> Int {
        if count <= 0 { return 0 }
        let ratio = Double(count) / Double(max(maxCount, 1))
        switch ratio {
        case 0..<0.25: return 1
        case 0.25..<0.5: return 2
        case 0.5..<0.75: return 3
        default: return 4
        }
    }

    fileprivate static func color(forLevel level: Int) -> Color {
        switch level {
        case 0: return emptyCell
        case 1: return levelOne
        case 2: return levelTwo
        case 3: return levelThree
        default: return levelFour
        }
    }

    fileprivate static func color(for count: Int, maxCount: Int) -> Color {
        color(forLevel: colorLevel(for: count, maxCount: maxCount))
    }

    static let emptyCell = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.98, 0.96, 0.91, 1),
        dark: .sonicRGBA(0.12, 0.10, 0.08, 1)
    )
    static let levelOne = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.96, 0.89, 0.70, 1),
        dark: .sonicRGBA(0.34, 0.24, 0.14, 1)
    )
    static let levelTwo = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.90, 0.75, 0.42, 1),
        dark: .sonicRGBA(0.48, 0.35, 0.16, 1)
    )
    static let levelThree = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.84, 0.62, 0.24, 1),
        dark: .sonicRGBA(0.64, 0.47, 0.18, 1)
    )
    static let levelFour = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.74, 0.49, 0.12, 1),
        dark: .sonicRGBA(0.82, 0.63, 0.26, 1)
    )
    fileprivate static let gridBackground = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.99, 0.97, 0.93, 0.82),
        dark: .sonicRGBA(0.10, 0.08, 0.06, 0.92)
    )
    private static let gridBorder = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.76, 0.56, 0.22, 0.10),
        dark: .sonicRGBA(0.88, 0.70, 0.34, 0.14)
    )
    fileprivate static let gapLineColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.66, 0.49, 0.22, 0.42),
        dark: .sonicRGBA(0.84, 0.66, 0.32, 0.45)
    )
    fileprivate static let gapDotColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.62, 0.44, 0.16, 0.78),
        dark: .sonicRGBA(0.90, 0.73, 0.38, 0.82)
    )
    fileprivate static let gapBandFill = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.84, 0.70, 0.42, 0.06),
        dark: .sonicRGBA(0.86, 0.68, 0.34, 0.05)
    )
    private static let gapChipBackground = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.96, 0.90, 0.76, 0.90),
        dark: .sonicRGBA(0.24, 0.18, 0.11, 0.92)
    )
    fileprivate static let gapChipBorder = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.76, 0.56, 0.22, 0.28),
        dark: .sonicRGBA(0.86, 0.68, 0.32, 0.32)
    )
    fileprivate static let gapChipTextColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.54, 0.36, 0.10, 1),
        dark: .sonicRGBA(0.95, 0.80, 0.48, 1)
    )

    private static let dayFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.dateFormat = "yyyy-MM-dd"
        return formatter
    }()

    private static let shortDayFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.dateFormat = "M/d"
        return formatter
    }()

    private static let tooltipDayFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "zh_CN")
        formatter.dateFormat = "M/d EEE"
        return formatter
    }()

    private static let yearMonthFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.dateFormat = "yyyy/MM"
        return formatter
    }()

    struct CollapsedGap: Equatable {
        let newestDate: String
        let oldestDate: String
        let dayCount: Int
        let tooltipRangeLabel: String

        var axisChipText: String {
            "…\(dayCount)天"
        }
    }

    enum TimelineSlot: Equatable {
        case day(DayColumn)
        case gap(CollapsedGap)

        var isDay: Bool {
            if case .day = self { return true }
            return false
        }
    }

    struct RenderModel: Equatable {
        let slots: [TimelineSlot]
        let slotGapDays: [Int?]
        let isDaySlotFlags: [Bool]
        let maxCount: Int
        let rawDayToSlotIndex: [Int]

        init(hourlyData: [HourlyData], axisLabelStyle _: TrendAxisLabelStyle) {
            let sortedData = hourlyData.sorted { $0.date > $1.date }
            var maxCount = 1
            let rawDayColumns = sortedData.map { day in
                var totalCount = 0
                let counts = TrendHeatmapView.hours.map { hour -> Int in
                    let count = day.hourly[hour] ?? 0
                    maxCount = max(maxCount, count)
                    totalCount += count
                    return count
                }
                return DayColumn(
                    date: day.date,
                    shortDateLabel: TrendHeatmapView.compactDateLabel(for: day.date),
                    yearMonthLabel: TrendHeatmapView.yearMonthLabel(for: day.date),
                    tooltipDateLabel: TrendHeatmapView.tooltipDateLabel(for: day.date),
                    counts: counts,
                    totalCount: totalCount
                )
            }

            self.maxCount = maxCount

            guard !rawDayColumns.isEmpty else {
                self.slots = []
                self.slotGapDays = []
                self.isDaySlotFlags = []
                self.rawDayToSlotIndex = []
                return
            }

            // 全零数据保持完整空矩阵，不做断轴折叠
            if rawDayColumns.allSatisfy({ $0.totalCount == 0 }) {
                self.slots = rawDayColumns.map { .day($0) }
                self.slotGapDays = Array(repeating: nil, count: rawDayColumns.count)
                self.isDaySlotFlags = Array(repeating: true, count: rawDayColumns.count)
                self.rawDayToSlotIndex = Array(rawDayColumns.indices)
                return
            }

            var builtSlots: [TimelineSlot] = []
            var mapping = Array(repeating: 0, count: rawDayColumns.count)
            var idx = 0

            while idx < rawDayColumns.count {
                if rawDayColumns[idx].totalCount > 0 {
                    let slotIndex = builtSlots.count
                    builtSlots.append(.day(rawDayColumns[idx]))
                    mapping[idx] = slotIndex
                    idx += 1
                    continue
                }

                // 扫描连续无播放区间 [runStart...runEnd]
                let runStart = idx
                var runEnd = idx
                while runEnd + 1 < rawDayColumns.count, rawDayColumns[runEnd + 1].totalCount == 0 {
                    runEnd += 1
                }

                // 边缘保护：若紧贴最左(0)或最右(last)端点，保留最外端一天作为时间锚点
                let keepLeadingAnchor = (runStart == 0)
                let keepTrailingAnchor = (runEnd == rawDayColumns.count - 1)

                if keepLeadingAnchor {
                    let slotIndex = builtSlots.count
                    builtSlots.append(.day(rawDayColumns[runStart]))
                    mapping[runStart] = slotIndex
                }

                let collapseStart = keepLeadingAnchor ? runStart + 1 : runStart
                let collapseEnd = keepTrailingAnchor ? runEnd - 1 : runEnd
                let collapseCount = collapseEnd >= collapseStart ? (collapseEnd - collapseStart + 1) : 0

                if collapseCount >= TrendHeatmapView.emptyGapCollapseThreshold {
                    let newestDate = rawDayColumns[collapseStart].date
                    let oldestDate = rawDayColumns[collapseEnd].date
                    let rangeLabel = "\(TrendHeatmapView.compactDateLabel(for: oldestDate)) – \(TrendHeatmapView.compactDateLabel(for: newestDate))"
                    let gapSlotIndex = builtSlots.count
                    builtSlots.append(.gap(CollapsedGap(
                        newestDate: newestDate,
                        oldestDate: oldestDate,
                        dayCount: collapseCount,
                        tooltipRangeLabel: rangeLabel
                    )))
                    for rawIdx in collapseStart...collapseEnd {
                        mapping[rawIdx] = gapSlotIndex
                    }
                } else if collapseCount > 0 {
                    for rawIdx in collapseStart...collapseEnd {
                        let slotIndex = builtSlots.count
                        builtSlots.append(.day(rawDayColumns[rawIdx]))
                        mapping[rawIdx] = slotIndex
                    }
                }

                if keepTrailingAnchor {
                    let slotIndex = builtSlots.count
                    builtSlots.append(.day(rawDayColumns[runEnd]))
                    mapping[runEnd] = slotIndex
                }

                idx = runEnd + 1
            }

            self.slots = builtSlots
            self.slotGapDays = builtSlots.map { slot in
                if case let .gap(gap) = slot { return gap.dayCount }
                return nil
            }
            self.isDaySlotFlags = builtSlots.map(\.isDay)
            self.rawDayToSlotIndex = mapping
        }

        func resolvedSlotIndex(forRawDayIndex rawDayIndex: Int) -> Int? {
            guard rawDayToSlotIndex.indices.contains(rawDayIndex) else { return nil }
            return rawDayToSlotIndex[rawDayIndex]
        }
    }

    struct DayColumn: Equatable {
        let date: String
        let shortDateLabel: String
        let yearMonthLabel: String
        let tooltipDateLabel: String
        let counts: [Int]
        let totalCount: Int
    }
}

private struct TrendFixedScrollOffsetPreferenceKey: PreferenceKey {
    static var defaultValue: CGFloat = 0

    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = nextValue()
    }
}

private struct TrendHeatmapHoveredCell: Equatable {
    let dayIndex: Int
    let hourIndex: Int
}

private enum TrendHeatmapHoverTarget: Equatable {
    case cell(slotIndex: Int, hourIndex: Int)
    case gap(slotIndex: Int)
}

#if os(macOS)
@MainActor
private final class HeatmapScrollHoverGate {
    var isScrolling: Bool {
        CACurrentMediaTime() < suppressHoverUntil
    }
    nonisolated(unsafe) private var monitor: Any?
    private var suppressHoverUntil: CFTimeInterval = 0

    func start(onScrollStart: @escaping @MainActor () -> Void) {
        guard monitor == nil else { return }
        monitor = NSEvent.addLocalMonitorForEvents(matching: .scrollWheel) { [weak self] event in
            let isMomentumEnded = event.momentumPhase == .ended || event.momentumPhase == .cancelled
            let inMomentum = event.momentumPhase == .began || event.momentumPhase == .changed
            if Thread.isMainThread {
                MainActor.assumeIsolated {
                    self?.handleScroll(onScrollStart: onScrollStart, inMomentum: inMomentum, momentumEnded: isMomentumEnded)
                }
            } else {
                Task { @MainActor [weak self] in
                    self?.handleScroll(onScrollStart: onScrollStart, inMomentum: inMomentum, momentumEnded: isMomentumEnded)
                }
            }
            return event
        }
    }

    func stop() {
        if let monitor {
            NSEvent.removeMonitor(monitor)
            self.monitor = nil
        }
        suppressHoverUntil = 0
    }

    private func handleScroll(
        onScrollStart: @escaping @MainActor () -> Void,
        inMomentum: Bool,
        momentumEnded: Bool
    ) {
        let now = CACurrentMediaTime()
        if now >= suppressHoverUntil {
            onScrollStart()
        }
        // 惯性阶段期间延长屏蔽时间，直到惯性结束才允许重新响应悬停（零 Task 分配）
        let delay: CFTimeInterval = inMomentum ? 0.55 : (momentumEnded ? 0.20 : 0.30)
        suppressHoverUntil = max(suppressHoverUntil, now + delay)
    }

    deinit {
        if let monitor {
            NSEvent.removeMonitor(monitor)
        }
    }
}
#endif

private struct TrendHeatmapInteractiveGrid: View {
    let slots: [TrendHeatmapView.TimelineSlot]
    let slotFrames: [TrendTimelineSlotFrame]
    let cellWidth: CGFloat
    let cellHeight: CGFloat
    let cellSpacing: CGFloat
    let maxCount: Int
    let contentWidth: CGFloat
    let previewHoverTarget: TrendHeatmapHoverTarget?
    let visibleXRange: () -> ClosedRange<CGFloat>

    @State private var hoveredTarget: TrendHeatmapHoverTarget?
    #if os(macOS)
    @State private var hoverGate = HeatmapScrollHoverGate()
    #endif

    private var gridHeight: CGFloat {
        CGFloat(TrendHeatmapView.hours.count) * cellHeight
            + CGFloat(max(TrendHeatmapView.hours.count - 1, 0)) * cellSpacing
    }

    var body: some View {
        let activeHoverTarget = previewHoverTarget ?? hoveredTarget

        TrendHeatmapCanvas(
            slots: slots,
            slotFrames: slotFrames,
            cellHeight: cellHeight,
            cellSpacing: cellSpacing,
            maxCount: maxCount
        )
        .equatable()
        .accessibilityIdentifier(UIAccessibilityID.homeTrendCanvas)
        .frame(width: contentWidth, height: gridHeight, alignment: .leading)
        .overlay(alignment: .topLeading) {
            wideGapBadgesOverlay
                .allowsHitTesting(false)
        }
        .contentShape(Rectangle())
        .onContinuousHover(coordinateSpace: .local) { phase in
            switch phase {
            case .active(let location):
                #if os(macOS)
                guard !hoverGate.isScrolling else { return }
                #endif
                let strideY = cellHeight + cellSpacing
                guard !slots.isEmpty,
                      slotFrames.count == slots.count,
                      strideY > 0,
                      location.x >= 0, location.x <= contentWidth,
                      location.y >= 0, location.y <= gridHeight,
                      let slotIndex = slotIndex(atX: location.x) else {
                    if hoveredTarget != nil {
                        hoveredTarget = nil
                    }
                    return
                }

                let next: TrendHeatmapHoverTarget
                switch slots[slotIndex] {
                case .day:
                    let hourIndex = min(max(Int(location.y / strideY), 0), TrendHeatmapView.hours.count - 1)
                    next = .cell(slotIndex: slotIndex, hourIndex: hourIndex)
                case .gap:
                    next = .gap(slotIndex: slotIndex)
                }

                if next != hoveredTarget {
                    hoveredTarget = next
                }
            case .ended:
                if hoveredTarget != nil {
                    hoveredTarget = nil
                }
            }
        }
        #if os(macOS)
        .onAppear {
            hoverGate.start {
                if hoveredTarget != nil {
                    hoveredTarget = nil
                }
            }
        }
        .onDisappear {
            hoverGate.stop()
        }
        #endif
        .onChange(of: slots.count) { _, newCount in
            if let hoveredTarget {
                let idx: Int
                switch hoveredTarget {
                case let .cell(slotIndex, _), let .gap(slotIndex):
                    idx = slotIndex
                }
                if idx >= newCount {
                    self.hoveredTarget = nil
                }
            }
        }
        .overlay(alignment: .topLeading) {
            if let activeHoverTarget {
                hoverOverlay(for: activeHoverTarget)
                    .allowsHitTesting(false)
            }
        }
    }

    @ViewBuilder
    private var wideGapBadgesOverlay: some View {
        ForEach(slots.indices, id: \.self) { slotIndex in
            if slotFrames.indices.contains(slotIndex),
               case let .gap(gap) = slots[slotIndex],
               slotFrames[slotIndex].width >= 64 {
                let frame = slotFrames[slotIndex]
                wideGapBadge(gap: gap, width: frame.width)
                    .position(x: frame.centerX, y: gridHeight / 2)
            }
        }
    }

    @ViewBuilder
    private func wideGapBadge(gap: TrendHeatmapView.CollapsedGap, width: CGFloat) -> some View {
        if width >= 150 {
            VStack(spacing: 2) {
                Text("··· 已折叠 \(gap.dayCount) 天无记录 ···")
                    .font(.system(size: 10, weight: .semibold, design: .rounded))
                    .foregroundStyle(TrendHeatmapView.gapChipTextColor)
                    .lineLimit(1)
                Text(gap.tooltipRangeLabel)
                    .font(.system(size: 9, weight: .medium, design: .monospaced))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .lineLimit(1)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(TrendHeatmapView.gridBackground)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke(TrendHeatmapView.gapChipBorder, lineWidth: 0.75)
            )
        } else {
            Text("··· \(gap.dayCount) 天 ···")
                .font(.system(size: 10, weight: .semibold, design: .rounded))
                .foregroundStyle(TrendHeatmapView.gapChipTextColor)
                .lineLimit(1)
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(
                    Capsule()
                        .fill(TrendHeatmapView.gridBackground)
                )
                .overlay(
                    Capsule()
                        .stroke(TrendHeatmapView.gapChipBorder, lineWidth: 0.75)
                )
        }
    }

    private func slotIndex(atX x: CGFloat) -> Int? {
        guard !slotFrames.isEmpty else { return nil }
        for frame in slotFrames {
            if x >= frame.originX && x <= frame.maxX + cellSpacing {
                return frame.slotIndex
            }
        }
        return slotFrames.last?.slotIndex
    }

    @ViewBuilder
    private func hoverOverlay(for target: TrendHeatmapHoverTarget) -> some View {
        switch target {
        case let .cell(slotIndex, hourIndex):
            if slots.indices.contains(slotIndex),
               slotFrames.indices.contains(slotIndex),
               case let .day(day) = slots[slotIndex],
               TrendHeatmapView.hours.indices.contains(hourIndex),
               day.counts.indices.contains(hourIndex) {
                let frame = slotFrames[slotIndex]
                let hour = TrendHeatmapView.hours[hourIndex]
                let count = day.counts[hourIndex]
                let cellOriginY = CGFloat(hourIndex) * (cellHeight + cellSpacing)
                let cellCenterX = frame.centerX
                let cellCenterY = cellOriginY + cellHeight / 2

                let estimatedHalfWidth: CGFloat = 86
                let estimatedHeight: CGFloat = 44
                let tooltipX = clampedTooltipX(centerX: cellCenterX, estimatedHalfWidth: estimatedHalfWidth)
                let placesBelow = cellOriginY < estimatedHeight + 14
                let tooltipY = placesBelow
                    ? cellOriginY + cellHeight + 10 + estimatedHeight / 2
                    : cellOriginY - 10 - estimatedHeight / 2

                ZStack(alignment: .topLeading) {
                    Rectangle()
                        .fill(TrendHeatmapView.levelThree.opacity(0.10))
                        .frame(width: frame.width, height: gridHeight)
                        .position(x: cellCenterX, y: gridHeight / 2)

                    Rectangle()
                        .fill(TrendHeatmapView.levelThree.opacity(0.10))
                        .frame(width: contentWidth, height: cellHeight)
                        .position(x: contentWidth / 2, y: cellCenterY)

                    RoundedRectangle(
                        cornerRadius: min(2.5, min(frame.width, cellHeight) * 0.45 + 0.5),
                        style: .continuous
                    )
                    .stroke(Self.highlightBorderColor, lineWidth: 1.5)
                    .frame(width: frame.width + 2, height: cellHeight + 2)
                    .position(x: cellCenterX, y: cellCenterY)

                    tooltipCard(day: day, hour: hour, count: count)
                        .fixedSize()
                        .accessibilityIdentifier(UIAccessibilityID.homeTrendTooltip)
                        .position(x: tooltipX, y: tooltipY)
                }
                .frame(width: contentWidth, height: gridHeight, alignment: .topLeading)
            }

        case let .gap(slotIndex):
            if slots.indices.contains(slotIndex),
               slotFrames.indices.contains(slotIndex),
               case let .gap(gap) = slots[slotIndex] {
                let frame = slotFrames[slotIndex]
                let isWideGap = frame.width >= 64
                let estimatedHalfWidth: CGFloat = 92
                let tooltipX = clampedTooltipX(centerX: frame.centerX, estimatedHalfWidth: estimatedHalfWidth)
                let tooltipY = isWideGap
                    ? max(min(gridHeight * 0.22, gridHeight / 2 - 54), 30)
                    : max(gridHeight * 0.28, 34)

                ZStack(alignment: .topLeading) {
                    if isWideGap {
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .fill(TrendHeatmapView.levelThree.opacity(0.09))
                            .frame(width: max(frame.width - 8, 24), height: max(gridHeight - 4, 16))
                            .overlay(
                                RoundedRectangle(cornerRadius: 6, style: .continuous)
                                    .stroke(Self.highlightBorderColor.opacity(0.55), lineWidth: 1.25)
                            )
                            .position(x: frame.centerX, y: gridHeight / 2)
                    } else {
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .fill(TrendHeatmapView.levelThree.opacity(0.12))
                            .frame(width: max(frame.width - 4, 14), height: gridHeight)
                            .position(x: frame.centerX, y: gridHeight / 2)

                        Rectangle()
                            .fill(Self.highlightBorderColor.opacity(0.75))
                            .frame(width: 1.5, height: max(gridHeight - 8, 0))
                            .position(x: frame.centerX, y: gridHeight / 2)
                    }

                    gapTooltipCard(gap: gap)
                        .fixedSize()
                        .accessibilityIdentifier(UIAccessibilityID.homeTrendTooltip)
                        .position(x: tooltipX, y: tooltipY)
                }
                .frame(width: contentWidth, height: gridHeight, alignment: .topLeading)
            }
        }
    }

    private func clampedTooltipX(centerX: CGFloat, estimatedHalfWidth: CGFloat) -> CGFloat {
        let range = visibleXRange()
        let minCenterX = range.lowerBound + estimatedHalfWidth + 6
        let maxCenterX = range.upperBound - estimatedHalfWidth - 6
        if minCenterX <= maxCenterX {
            return min(max(centerX, minCenterX), maxCenterX)
        }
        return (range.lowerBound + range.upperBound) / 2
    }

    private func tooltipCard(day: TrendHeatmapView.DayColumn, hour: Int, count: Int) -> some View {
        HeatmapTooltipCard(
            titleLine: "\(day.tooltipDateLabel) · \(String(format: "%02d:00–%02d:00", hour, hour + 1))",
            swatchColor: TrendHeatmapView.color(for: count, maxCount: maxCount),
            count: count,
            totalSuffix: day.totalCount > 0 ? "· 当日共 \(day.totalCount) 次" : nil,
            backgroundColor: Self.tooltipBackgroundColor,
            borderColor: Self.tooltipBorderColor,
            swatchBorderColor: Self.swatchBorderColor
        )
    }

    private func gapTooltipCard(gap: TrendHeatmapView.CollapsedGap) -> some View {
        let shape = RoundedRectangle(cornerRadius: 8, style: .continuous)

        return VStack(alignment: .leading, spacing: 3) {
            Text(gap.tooltipRangeLabel)
                .font(.system(size: 10, weight: .medium, design: .monospaced))
                .foregroundStyle(SonicTheme.textSecondary)

            HStack(spacing: 6) {
                Image(systemName: "ellipsis")
                    .font(.system(size: 9, weight: .bold))
                    .foregroundStyle(TrendHeatmapView.levelFour)
                    .frame(width: 12, height: 10)

                Text("已折叠 \(gap.dayCount) 天无播放记录")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(SonicTheme.textPrimary)
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .background {
            shape
                .fill(Self.tooltipBackgroundColor)
                .shadow(color: Color.black.opacity(0.16), radius: 8, x: 0, y: 4)
        }
        .overlay {
            shape
                .stroke(Self.tooltipBorderColor, lineWidth: 1)
        }
    }

    private static let highlightBorderColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.58, 0.36, 0.08, 0.95),
        dark: .sonicRGBA(1.0, 0.88, 0.62, 0.95)
    )

    private static let swatchBorderColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.60, 0.42, 0.16, 0.25),
        dark: .sonicRGBA(1.0, 0.90, 0.70, 0.25)
    )

    private static let tooltipBackgroundColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(1.0, 0.99, 0.96, 0.97),
        dark: .sonicRGBA(0.14, 0.12, 0.10, 0.96)
    )

    private static let tooltipBorderColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.76, 0.56, 0.22, 0.22),
        dark: .sonicRGBA(0.88, 0.70, 0.34, 0.26)
    )
}

private struct TrendHorizontalScrollObserverModifier: ViewModifier {
    let maxScrollDistance: CGFloat
    let scrollTracker: TrendScrollOffsetTracker
    let onOffsetChange: (CGFloat) -> Void

    @ViewBuilder
    func body(content: Content) -> some View {
        if #available(macOS 15.0, iOS 18.0, *) {
            content
                .onScrollGeometryChange(for: CGFloat.self, of: { $0.contentOffset.x }) { _, rawOffsetX in
                    let normalized = -rawOffsetX
                    guard abs(normalized - scrollTracker.lastOffsetX) >= 0.5 else { return }
                    scrollTracker.lastOffsetX = normalized
                    onOffsetChange(normalized)
                }
        } else {
            content
                .coordinateSpace(name: "trend-fixed-scroll")
                .onPreferenceChange(TrendFixedScrollOffsetPreferenceKey.self) { value in
                    guard abs(value - scrollTracker.lastOffsetX) >= 0.5 else { return }
                    scrollTracker.lastOffsetX = value
                    onOffsetChange(value)
                }
        }
    }
}

private struct TrendHeatmapCanvas: View, Equatable {
    let slots: [TrendHeatmapView.TimelineSlot]
    let slotFrames: [TrendTimelineSlotFrame]
    let cellHeight: CGFloat
    let cellSpacing: CGFloat
    let maxCount: Int
    private let bucketPaths: [Path]
    private let narrowGapLinePath: Path
    private let narrowGapCenters: [CGPoint]
    private let wideGapBandPaths: [Path]
    private let wideGapEdgeLinePath: Path
    private let wideGapHorizontalLinePath: Path

    init(
        slots: [TrendHeatmapView.TimelineSlot],
        slotFrames: [TrendTimelineSlotFrame],
        cellHeight: CGFloat,
        cellSpacing: CGFloat,
        maxCount: Int
    ) {
        self.slots = slots
        self.slotFrames = slotFrames
        self.cellHeight = cellHeight
        self.cellSpacing = cellSpacing
        self.maxCount = maxCount

        let gridHeight = CGFloat(TrendHeatmapView.hours.count) * cellHeight
            + CGFloat(max(TrendHeatmapView.hours.count - 1, 0)) * cellSpacing
        var paths = Array(repeating: Path(), count: 5)
        var narrowLine = Path()
        var narrowCenters: [CGPoint] = []
        var bandPaths: [Path] = []
        var edgeLines = Path()
        var horizontalLines = Path()

        for (slotIndex, slot) in slots.enumerated() where slotFrames.indices.contains(slotIndex) {
            let frame = slotFrames[slotIndex]
            switch slot {
            case let .day(day):
                let cellWidth = frame.width
                let cornerRadius = min(2.2, min(cellWidth, cellHeight) * 0.24)
                let useRounded = cornerRadius > 0.5
                let cornerSize = CGSize(width: cornerRadius, height: cornerRadius)

                for (hourIndex, count) in day.counts.enumerated() {
                    let originY = CGFloat(hourIndex) * (cellHeight + cellSpacing)
                    let rect = CGRect(x: frame.originX, y: originY, width: cellWidth, height: cellHeight)
                    let level = TrendHeatmapView.colorLevel(for: count, maxCount: maxCount)
                    if useRounded {
                        paths[level].addRoundedRect(in: rect, cornerSize: cornerSize, style: .circular)
                    } else {
                        paths[level].addRect(rect)
                    }
                }
            case .gap:
                if frame.width >= 64 {
                    let bandRect = CGRect(
                        x: frame.originX + 4,
                        y: 2,
                        width: max(frame.width - 8, 8),
                        height: max(gridHeight - 4, 4)
                    )
                    bandPaths.append(Path(roundedRect: bandRect, cornerRadius: 6))

                    let leftEdgeX = frame.originX + 4
                    let rightEdgeX = frame.maxX - 4
                    let lineTopY: CGFloat = 4
                    let lineBottomY = max(gridHeight - 4, 4)

                    edgeLines.move(to: CGPoint(x: leftEdgeX, y: lineTopY))
                    edgeLines.addLine(to: CGPoint(x: leftEdgeX, y: lineBottomY))
                    edgeLines.move(to: CGPoint(x: rightEdgeX, y: lineTopY))
                    edgeLines.addLine(to: CGPoint(x: rightEdgeX, y: lineBottomY))

                    let midY = gridHeight / 2
                    let horizStart = frame.originX + 10
                    let horizEnd = frame.maxX - 10
                    if horizEnd > horizStart {
                        horizontalLines.move(to: CGPoint(x: horizStart, y: midY))
                        horizontalLines.addLine(to: CGPoint(x: horizEnd, y: midY))
                    }
                } else {
                    let centerX = frame.centerX
                    narrowLine.move(to: CGPoint(x: centerX, y: 4))
                    narrowLine.addLine(to: CGPoint(x: centerX, y: max(gridHeight - 4, 4)))
                    narrowCenters.append(CGPoint(x: centerX, y: gridHeight / 2))
                }
            }
        }

        self.bucketPaths = paths
        self.narrowGapLinePath = narrowLine
        self.narrowGapCenters = narrowCenters
        self.wideGapBandPaths = bandPaths
        self.wideGapEdgeLinePath = edgeLines
        self.wideGapHorizontalLinePath = horizontalLines
    }

    static func == (lhs: TrendHeatmapCanvas, rhs: TrendHeatmapCanvas) -> Bool {
        lhs.slots == rhs.slots &&
        lhs.slotFrames == rhs.slotFrames &&
        lhs.cellHeight == rhs.cellHeight &&
        lhs.cellSpacing == rhs.cellSpacing &&
        lhs.maxCount == rhs.maxCount
    }

    var body: some View {
        Canvas(opaque: false, rendersAsynchronously: false) { context, _ in
            for bandPath in wideGapBandPaths {
                context.fill(bandPath, with: .color(TrendHeatmapView.gapBandFill))
            }

            if !wideGapEdgeLinePath.isEmpty {
                context.stroke(
                    wideGapEdgeLinePath,
                    with: .color(TrendHeatmapView.gapLineColor.opacity(0.45)),
                    style: StrokeStyle(lineWidth: 1, lineCap: .round, dash: [3, 3])
                )
            }

            if !wideGapHorizontalLinePath.isEmpty {
                context.stroke(
                    wideGapHorizontalLinePath,
                    with: .color(TrendHeatmapView.gapLineColor.opacity(0.75)),
                    style: StrokeStyle(lineWidth: 1, lineCap: .round, dash: [3, 3])
                )
            }

            for level in 0..<5 where !bucketPaths[level].isEmpty {
                context.fill(
                    bucketPaths[level],
                    with: .color(TrendHeatmapView.color(forLevel: level))
                )
            }

            if !narrowGapLinePath.isEmpty {
                context.stroke(
                    narrowGapLinePath,
                    with: .color(TrendHeatmapView.gapLineColor),
                    style: StrokeStyle(lineWidth: 1, lineCap: .round, dash: [3, 3])
                )

                for center in narrowGapCenters {
                    let badgeRect = CGRect(x: center.x - 8, y: center.y - 5, width: 16, height: 10)
                    context.fill(
                        Path(roundedRect: badgeRect, cornerRadius: 5),
                        with: .color(TrendHeatmapView.gridBackground)
                    )
                    for offset in [-3.5, 0.0, 3.5] {
                        let dotRect = CGRect(x: center.x + offset - 1.1, y: center.y - 1.1, width: 2.2, height: 2.2)
                        context.fill(Path(ellipseIn: dotRect), with: .color(TrendHeatmapView.gapDotColor))
                    }
                }
            }
        }
        .drawingGroup(opaque: false)
        .accessibilityLabel("聆听趋势")
    }
}

private enum AxisItem: Identifiable, Equatable {
    case date(slotIndex: Int, text: String)
    case gapChip(slotIndex: Int, text: String)

    var slotIndex: Int {
        switch self {
        case let .date(slotIndex, _), let .gapChip(slotIndex, _):
            return slotIndex
        }
    }

    var id: String {
        switch self {
        case let .date(slotIndex, text):
            return "d-\(slotIndex)-\(text)"
        case let .gapChip(slotIndex, text):
            return "g-\(slotIndex)-\(text)"
        }
    }
}

struct TrendLegendView: View {
    let maxCount: Int

    var body: some View {
        HStack(spacing: 6) {
            Text("低")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(SonicTheme.textSecondary)
                .frame(width: 12, alignment: .leading)

            HStack(spacing: 4) {
                ForEach(0..<5, id: \.self) { level in
                    RoundedRectangle(cornerRadius: 3, style: .continuous)
                        .fill(color(for: level))
                        .frame(width: 11, height: 11)
                }
            }

            Text(maxCount > 0 ? "高" : "暂无数据")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(SonicTheme.textSecondary)
                .fixedSize(horizontal: true, vertical: false)
                .frame(minWidth: 16, alignment: .leading)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .background(
            Capsule()
                .fill(SonicTheme.dynamicColor(
                    light: .sonicWhite(1, alpha: 0.72),
                    dark: .sonicWhite(0.08, alpha: 0.72)
                ))
        )
        .overlay(
            Capsule()
                .stroke(SonicTheme.glassBorder, lineWidth: 1)
        )
    }

    private func color(for level: Int) -> Color {
        switch level {
        case 0: return TrendHeatmapView.emptyCell
        case 1: return TrendHeatmapView.levelOne
        case 2: return TrendHeatmapView.levelTwo
        case 3: return TrendHeatmapView.levelThree
        default: return TrendHeatmapView.levelFour
        }
    }
}

struct TrendMetricPill: View {
    let title: String
    let value: String
    var titleColor: Color = SonicTheme.textSecondary
    var valueColor: Color = SonicTheme.textPrimary
    var inline: Bool = false

    var body: some View {
        Group {
            if inline {
                HStack(spacing: 6) {
                    Text(title)
                        .font(.system(size: 11, weight: .semibold, design: .rounded))
                        .foregroundStyle(titleColor)
                    Text(value)
                        .font(.system(size: 13, weight: .bold, design: .rounded))
                        .foregroundStyle(valueColor)
                        .monospacedDigit()
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
            } else {
                VStack(alignment: .leading, spacing: 4) {
                    Text(title)
                        .font(.system(size: 11, weight: .semibold, design: .rounded))
                        .foregroundStyle(titleColor)
                    Text(value)
                        .font(.system(size: 14, weight: .bold))
                        .foregroundStyle(valueColor)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 9)
            }
        }
        .background(
            RoundedRectangle(cornerRadius: inline ? 8 : 10, style: .continuous)
                .fill(SonicTheme.dynamicColor(
                    light: .sonicRGBA(0.97, 0.98, 0.99, 0.92),
                    dark: .sonicRGBA(0.09, 0.12, 0.16, 0.88)
                ))
        )
        .overlay(
            RoundedRectangle(cornerRadius: inline ? 8 : 10, style: .continuous)
                .stroke(TrendHeatmapView.levelTwo.opacity(0.18), lineWidth: 1)
        )
    }
}

struct TopArtistsCard: View {
    let topArtists: [TopArtist]

    var body: some View {
        GlassPanel(cornerRadius: 18, padding: 16) {
            VStack(alignment: .leading, spacing: 12) {
                HStack {
                    Image(systemName: "person.2")
                        .foregroundColor(SonicTheme.primary)
                    Text("热门艺术家")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(SonicTheme.textPrimary)
                    Spacer()
                }

                ForEach(topArtists.prefix(6)) { artist in
                    HStack {
                        Text(artist.artist)
                            .font(.subheadline)
                            .foregroundColor(SonicTheme.textPrimary)
                            .lineLimit(1)
                        Spacer()
                        Text("\(artist.playCount ?? 0)")
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                    if artist.id != topArtists.prefix(6).last?.id { Divider() }
                }
            }
        }
    }
}

struct TopAlbumsCard: View {
    let topAlbums: [TopAlbum]
    let onAlbumTap: (Int64) -> Void

    var body: some View {
        GlassPanel(cornerRadius: 18, padding: 16) {
            VStack(alignment: .leading, spacing: 12) {
                HStack {
                    Image(systemName: "rectangle.stack")
                        .foregroundColor(SonicTheme.primary)
                    Text("热门专辑")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(SonicTheme.textPrimary)
                    Spacer()
                }

                ForEach(topAlbums.prefix(6)) { album in
                    GlassPanel(cornerRadius: 12, padding: 10) {
                        HStack {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(album.displayAlbum)
                                    .font(.subheadline)
                                    .foregroundColor(SonicTheme.textPrimary)
                                    .lineLimit(1)
                                    .help(album.displayAlbum)
                                Text(album.displaySubtitle)
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .help(album.displaySubtitle)
                            }
                            Spacer()
                            Text("\(album.playCount)")
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                    .contentShape(Rectangle())
                    .onTapGesture {
                        onAlbumTap(album.albumID)
                    }
                }
            }
        }
    }
}

struct TopGenresCard: View {
    let topGenres: [TopGenre]

    var body: some View {
        GlassPanel(cornerRadius: 18, padding: 16) {
            VStack(alignment: .leading, spacing: 12) {
                HStack {
                    Image(systemName: "guitars")
                        .foregroundColor(SonicTheme.primary)
                    Text("热门流派")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(SonicTheme.textPrimary)
                    Spacer()
                }

                ForEach(topGenres.prefix(6)) { genre in
                    let name = genre.genreNameZh.isEmpty ? genre.trackGenreName : genre.genreNameZh
                    HStack {
                        Text(name)
                            .font(.subheadline)
                            .foregroundColor(SonicTheme.textPrimary)
                        Spacer()
                        Text("\(genre.trackGenreCount)")
                            .font(.caption)
                            .foregroundColor(.secondary)
                    }
                    if genre.id != topGenres.prefix(6).last?.id { Divider() }
                }
            }
        }
    }
}

struct RankingsCard: View {
    let topArtistsByPlays: [TopArtist]
    let topTracks: [Track]
    let onTrackTap: (Track) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text("播放排行")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(SonicTheme.textPrimary)
                Spacer()
            }

            VStack(spacing: 8) {
                ForEach(Array(topTracks.enumerated()), id: \.offset) { index, track in
                    GlassPanel(cornerRadius: 16, padding: 12) {
                        HStack {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(track.track)
                                    .font(.subheadline)
                                    .foregroundColor(SonicTheme.textPrimary)
                                    .lineLimit(1)
                                    .help(track.track)
                                Text("\(track.artist) · \(track.album)")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .lineLimit(1)
                                    .help("\(track.artist) · \(track.album)")
                            }
                            Spacer()
                            Text("\(track.playCount)")
                                .font(.caption)
                                .foregroundColor(.secondary)
                        }
                    }
                    .contentShape(Rectangle())
                    .onTapGesture {
                        onTrackTap(Track(
                            id: track.id,
                            artist: track.artist,
                            album: track.album,
                            track: track.track,
                            playCount: track.playCount,
                            trackNumber: track.trackNumber,
                            discNumber: track.discNumber,
                            duration: track.duration
                        ))
                    }
                }
            }
        }
    }
}

struct RecentPlaysSection: View, Equatable {
    static let homeMinimumWidth: CGFloat = 340

    let items: [RecentPlayRecord]
    let artworkURLs: [Int64: String]
    let totalPlaysCount: Int64?
    let accentKey: HomeHotAccentKey?
    var isEditorialStyle: Bool = false
    var maxEditorialItems: Int = 4
    var compactTrailingTimestamp: Bool = false
    let onTrackTap: (Track) -> Void

    static func == (lhs: RecentPlaysSection, rhs: RecentPlaysSection) -> Bool {
        lhs.totalPlaysCount == rhs.totalPlaysCount &&
        lhs.accentKey == rhs.accentKey &&
        lhs.isEditorialStyle == rhs.isEditorialStyle &&
        lhs.maxEditorialItems == rhs.maxEditorialItems &&
        lhs.compactTrailingTimestamp == rhs.compactTrailingTimestamp &&
        lhs.artworkURLs == rhs.artworkURLs &&
        lhs.items.count == rhs.items.count &&
        zip(lhs.items, rhs.items).allSatisfy {
            $0.id == $1.id &&
            $0.playTime == $1.playTime &&
            $0.track == $1.track &&
            $0.artist == $1.artist &&
            $0.album == $1.album
        }
    }

    var body: some View {
        if isEditorialStyle {
            editorialBody
        } else {
            GlassPanel(cornerRadius: 20, padding: 18) {
                VStack(alignment: .leading, spacing: 14) {
                    HotModuleSectionHeader(
                        title: "最近播放",
                        subtitle: "按时间倒序展示最近 10 次播放记录，优先突出封面和曲目信息。",
                        metricTag: totalPlaysCount.map { "总：\(compactCount($0))" },
                        accentKey: accentKey
                    )

                    if items.isEmpty {
                        HotModuleEmptyState(
                            title: "还没有最近播放",
                            message: "等播放记录同步进来，这里会变成一条更轻的播放流。"
                        )
                    } else {
                        VStack(spacing: 0) {
                            ForEach(Array(items.prefix(10).enumerated()), id: \.element.id) { index, item in
                                recentPlayRow(
                                    item: item,
                                    rank: index + 1,
                                    isLast: index == min(items.count, 10) - 1
                                )
                            }
                        }
                        .background(
                            RoundedRectangle(cornerRadius: 16, style: .continuous)
                                .fill(SonicTheme.dynamicColor(light: .sonicWhite(1, alpha: 0.55), dark: .sonicWhite(1, alpha: 0.04)))
                        )
                        .overlay(
                            RoundedRectangle(cornerRadius: 16, style: .continuous)
                                .stroke(SonicTheme.glassBorder, lineWidth: 1)
                        )
                    }
                }
            }
        }
    }

    private var editorialBody: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center, spacing: 8) {
                HStack(spacing: 6) {
                    if !compactTrailingTimestamp {
                        Image(systemName: "clock")
                            .font(.system(size: 12.5, weight: .semibold))
                            .foregroundStyle(SonicTheme.amberAccent)
                    }
                    Text(compactTrailingTimestamp ? "近期足迹" : "近期聆听足迹")
                        .font(.system(size: compactTrailingTimestamp ? 15 : 13.5, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                }

                Spacer()
            }

            if items.isEmpty {
                Text("播放记录同步后，这里会按时间轴记录你的每一次聆听足迹。")
                    .font(SonicTypography.listSecondary())
                    .foregroundStyle(SonicTheme.textSecondary)
                    .padding(.vertical, 12)
            } else {
                LazyVStack(spacing: 0) {
                    let visible = Array(items.prefix(maxEditorialItems))
                    ForEach(Array(visible.enumerated()), id: \.element.id) { index, item in
                        editorialTimelineRow(item: item, isFirst: index == 0, isLast: index == visible.count - 1)
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
    }

    private func editorialTimelineRow(item: RecentPlayRecord, isFirst: Bool, isLast: Bool) -> some View {
        Button {
            onTrackTap(item.bridgeTrack)
        } label: {
            if compactTrailingTimestamp {
                HStack(alignment: .center, spacing: 12) {
                    RecentPlayArtworkView(
                        item: item,
                        artworkURL: artworkURLs[item.id],
                        size: 40,
                        cornerRadius: 8
                    )

                    VStack(alignment: .leading, spacing: 2) {
                        Text(item.track)
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(1)

                        Text(item.artist)
                            .font(.system(size: 12, weight: .regular))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }

                    Spacer(minLength: 8)

                    Text(formatEditorialPlayTime(item.playTime))
                        .font(.system(size: 11.5, weight: isFirst ? .medium : .regular))
                        .monospacedDigit()
                        .foregroundStyle(isFirst ? SonicTheme.amberAccent : SonicTheme.textSecondary)
                        .lineLimit(1)
                }
                .padding(.vertical, 9)
                .contentShape(Rectangle())
            } else {
                HStack(alignment: .center, spacing: 12) {
                    Text(formatEditorialPlayTime(item.playTime))
                        .font(.system(size: 11.5, weight: isFirst ? .medium : .regular))
                        .monospacedDigit()
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .foregroundStyle(isFirst ? SonicTheme.amberAccent : SonicTheme.textSecondary)
                        .frame(width: 72, alignment: .trailing)

                    GeometryReader { proxy in
                        let midX = proxy.size.width * 0.5
                        let midY = proxy.size.height * 0.5
                        ZStack {
                            if !isFirst {
                                Path { path in
                                    path.move(to: CGPoint(x: midX, y: 0))
                                    path.addLine(to: CGPoint(x: midX, y: midY))
                                }
                                .stroke(Color.primary.opacity(0.14), lineWidth: 1)
                            }
                            if !isLast {
                                Path { path in
                                    path.move(to: CGPoint(x: midX, y: midY))
                                    path.addLine(to: CGPoint(x: midX, y: proxy.size.height))
                                }
                                .stroke(Color.primary.opacity(0.14), lineWidth: 1)
                            }
                            Circle()
                                .fill(isFirst ? SonicTheme.amberAccent : SonicTheme.textSecondary.opacity(0.45))
                                .frame(width: 6, height: 6)
                                .position(x: midX, y: midY)
                        }
                    }
                    .frame(width: 12)

                    RecentPlayArtworkView(
                        item: item,
                        artworkURL: artworkURLs[item.id],
                        size: 36,
                        cornerRadius: 7
                    )

                    VStack(alignment: .leading, spacing: 2) {
                        Text(item.track)
                            .font(.system(size: 13.5, weight: .medium))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(1)

                        Text("\(item.artist) · \(item.displayAlbum)")
                            .font(.system(size: 11.5, weight: .regular))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }

                    Spacer(minLength: 4)
                }
                .padding(.vertical, 11)
                .contentShape(Rectangle())
            }
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func recentPlayRow(item: RecentPlayRecord, rank: Int, isLast: Bool) -> some View {
        Button {
            onTrackTap(item.bridgeTrack)
        } label: {
            HStack(alignment: .center, spacing: 14) {
                RecentPlayArtworkView(
                    item: item,
                    artworkURL: artworkURLs[item.id],
                    size: 42,
                    cornerRadius: 12
                )

                VStack(alignment: .leading, spacing: 4) {
                    Text(item.track)
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(1)
                        .help(item.track)

                    Text("\(item.artist) · \(item.album)")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                        .help("\(item.artist) · \(item.album)")
                }

                Spacer(minLength: 12)

                Text(formatRecentPlayTime(item.playTime))
                    .font(.system(size: 12, weight: .semibold, design: .rounded))
                    .foregroundStyle(SonicTheme.textPrimary)
                    .lineLimit(1)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(
                        Capsule()
                            .fill(SonicTheme.dynamicColor(light: .sonicWhite(1, alpha: 0.58), dark: .sonicWhite(1, alpha: 0.06)))
                    )
                    .overlay(
                        Capsule()
                            .stroke(SonicTheme.glassBorder, lineWidth: 1)
                    )
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .background(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(rank == 1 ? SonicTheme.primary.opacity(0.06) : Color.clear)
            )
        }
        .buttonStyle(.plain)
        .contentShape(Rectangle())
        .overlay(alignment: .bottom) {
            if isLast == false {
                Rectangle()
                    .fill(SonicTheme.glassBorder)
                    .frame(height: 1)
                    .padding(.leading, 60)
            }
        }
    }

    private func formatEditorialPlayTime(_ timeString: String) -> String {
        guard let date = Self.parsedDate(from: timeString) else {
            return timeString
        }
        let interval = Date().timeIntervalSince(date)
        switch interval {
        case ..<60:
            return "刚刚"
        case ..<3600:
            return "\(max(1, Int(interval / 60))) 分钟前"
        case ..<86400:
            return "\(max(1, Int(interval / 3600))) 小时前"
        case ..<604800:
            return "\(max(1, Int(interval / 86400))) 天前"
        default:
            return Self.editorialTimeDisplayFormatter.string(from: date)
        }
    }

    private func formatRecentPlayTime(_ timeString: String) -> String {
        guard let date = Self.parsedDate(from: timeString) else {
            return timeString
        }
        let interval = Date().timeIntervalSince(date)
        switch interval {
        case ..<60:
            return "刚刚"
        case ..<3600:
            return "\(max(1, Int(interval / 60)))m前"
        case ..<86400:
            return "\(max(1, Int(interval / 3600)))h前"
        case ..<604800:
            return "\(max(1, Int(interval / 86400)))d前"
        default:
            return Self.editorialTimeDisplayFormatter.string(from: date)
        }
    }

    private static func parsedDate(from timeString: String) -> Date? {
        if let cached = parsedDateCache[timeString] {
            return cached
        }
        guard let date = isoFormatter.date(from: timeString) ?? sqlDateTimeFormatter.date(from: timeString) else {
            return nil
        }
        if parsedDateCache.count >= 256 {
            parsedDateCache.removeAll(keepingCapacity: true)
        }
        parsedDateCache[timeString] = date
        return date
    }

    @MainActor private static var parsedDateCache: [String: Date] = [:]

    private static let isoFormatter: ISO8601DateFormatter = {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime]
        return formatter
    }()

    private static let sqlDateTimeFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd HH:mm:ss"
        return formatter
    }()

    private static let editorialTimeDisplayFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "MM/dd HH:mm"
        return formatter
    }()

    private static let playTimeDisplayFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.dateFormat = "MM/dd"
        return formatter
    }()
}

private struct RecentPlayArtworkView: View {
    let item: RecentPlayRecord
    let artworkURL: String?
    let size: CGFloat
    let cornerRadius: CGFloat

    var body: some View {
        ArtworkSquareView(
            artworkURL: artworkURL,
            fallbackTitle: item.track,
            size: size,
            cornerRadius: cornerRadius,
            style: .subtle
        )
        .equatable()
    }
}

private func compactCount(_ value: Int64) -> String {
    switch value {
    case 1_000_000...:
        return String(format: "%.1fm", Double(value) / 1_000_000)
    case 1_000...:
        return String(format: "%.1fk", Double(value) / 1_000)
    default:
        return "\(value)"
    }
}

/// 抽象复用的热力图 Hover 悬浮提示气泡（供首屏声景脉冲矩阵与 90 天详表共用）
struct HeatmapTooltipCard: View {
    let titleLine: String
    let swatchColor: Color
    let count: Int
    let totalSuffix: String?
    let backgroundColor: Color
    let borderColor: Color
    let swatchBorderColor: Color

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 8, style: .continuous)

        VStack(alignment: .leading, spacing: 3) {
            Text(titleLine)
                .font(.system(size: 10, weight: .medium, design: .monospaced))
                .foregroundStyle(SonicTheme.textSecondary)

            HStack(spacing: 6) {
                RoundedRectangle(cornerRadius: 2, style: .continuous)
                    .fill(swatchColor)
                    .frame(width: 7, height: 7)
                    .overlay(
                        RoundedRectangle(cornerRadius: 2, style: .continuous)
                            .stroke(swatchBorderColor, lineWidth: 0.5)
                    )

                if count > 0 {
                    Text("\(count) 次播放")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                } else {
                    Text("无播放记录")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                }

                if let totalSuffix, !totalSuffix.isEmpty {
                    Text(totalSuffix)
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                }
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .background {
            shape
                .fill(backgroundColor)
                .shadow(color: Color.black.opacity(0.16), radius: 8, x: 0, y: 4)
        }
        .overlay {
            shape
                .stroke(borderColor, lineWidth: 1)
        }
    }
}

struct PulseCellCoordinate: Equatable {
    let row: Int
    let col: Int
}

/// 个人声音志右栏面板：X 轴日期 × Y 轴全天 4 个 6 小时时段密度脉冲矩阵 + Hover 气泡 + 单色暖金品味圆环
struct SonicJournalPulsePanel: View, Equatable {
    let rangeDays: Int
    let points: [TrendPoint]
    let hourlyData: [HourlyData]
    let genres: [HomeHotGenrePresentationItem]
    var sources: [HomeHotSourcePresentationItem] = []
    var availableWidth: CGFloat = 460
    var previewHoveredCell: PulseCellCoordinate? = nil
    var onSelectGenre: ((HomeHotGenrePresentationItem) -> Void)? = nil
    var onOpenDetailMode: ((ListeningProfileDetailMode) -> Void)? = nil
    var onOpenTrendDetail: (() -> Void)? = nil

    @State private var hoveredCell: PulseCellCoordinate?

    static func == (lhs: SonicJournalPulsePanel, rhs: SonicJournalPulsePanel) -> Bool {
        lhs.rangeDays == rhs.rangeDays &&
        lhs.points == rhs.points &&
        lhs.hourlyData == rhs.hourlyData &&
        lhs.genres == rhs.genres &&
        lhs.sources == rhs.sources &&
        abs(lhs.availableWidth - rhs.availableWidth) < 1 &&
        lhs.previewHoveredCell == rhs.previewHoveredCell
    }

    private static let maxPreferredCellSize: CGFloat = 13.5
    private static let minPreferredCellSize: CGFloat = 11
    private static let cellSpacing: CGFloat = 4
    private static let yAxisWidth: CGFloat = 20
    private static let yAxisLeadingTotal: CGFloat = 24 // yAxisWidth + cellSpacing

    private var columnsCount: Int {
        let gridBudget = max(availableWidth - Self.yAxisLeadingTotal, 180)
        let maxColsByWidth = max(7, Int((gridBudget + Self.cellSpacing) / (Self.minPreferredCellSize + Self.cellSpacing)))
        if rangeDays <= 7 {
            return 7
        }
        if rangeDays <= 31 {
            return min(rangeDays, maxColsByWidth)
        }
        return min(max(18, maxColsByWidth), min(rangeDays, 48))
    }

    private func preferredMatrixWidth(for columns: Int) -> CGFloat {
        let rawWidth = Self.yAxisLeadingTotal
            + CGFloat(columns) * Self.maxPreferredCellSize
            + CGFloat(max(columns - 1, 0)) * Self.cellSpacing
        return min(availableWidth, rawWidth)
    }

    private let rowsCount = 4
    private static let rowStartLabels = ["00", "06", "12", "18"]
    private static let rowRangeLabels = ["00:00–06:00", "06:00–12:00", "12:00–18:00", "18:00–24:00"]

    private struct PulseColumnBucket {
        let startDateLabel: String
        let endDateLabel: String
        let columnTotal: Int
        var counts: [Int]
        var levels: [Int]

        var dateRangeDisplay: String {
            if startDateLabel == endDateLabel {
                return startDateLabel
            }
            return "\(startDateLabel)–\(endDateLabel)"
        }
    }

    private enum RingDockPlacement {
        case sideBySideHorizontal
        case sideBySideStacked
        case below
    }

    private func resolvedRingPlacement(matrixWidth: CGFloat) -> RingDockPlacement {
        let remaining = availableWidth - matrixWidth - 24
        if remaining >= 420 && !sources.isEmpty {
            return .sideBySideHorizontal
        }
        if remaining >= 180 {
            return .sideBySideStacked
        }
        return .below
    }

    var body: some View {
        let cols = columnsCount
        let matrixWidth = preferredMatrixWidth(for: cols)
        let placement = resolvedRingPlacement(matrixWidth: matrixWidth)

        Group {
            switch placement {
            case .sideBySideHorizontal, .sideBySideStacked:
                HStack(alignment: .top, spacing: 24) {
                    pulseMatrixSection(cols: cols, matrixWidth: matrixWidth)
                        .frame(width: matrixWidth, alignment: .topLeading)
                        .accessibilityElement(children: .contain)
                        .accessibilityIdentifier(UIAccessibilityID.homeTrendSection)

                    Rectangle()
                        .fill(Color.primary.opacity(0.08))
                        .frame(width: 1)
                        .padding(.vertical, 4)

                    genreRingSection(
                        layout: placement == .sideBySideHorizontal ? .horizontalDual : .stackedCompact
                    )
                    .frame(maxWidth: .infinity, alignment: .topLeading)
                    .accessibilityElement(children: .contain)
                    .accessibilityIdentifier(UIAccessibilityID.homeProfileCard)
                }
            case .below:
                VStack(alignment: .leading, spacing: 20) {
                    pulseMatrixSection(cols: cols, matrixWidth: matrixWidth)
                        .accessibilityElement(children: .contain)
                        .accessibilityIdentifier(UIAccessibilityID.homeTrendSection)

                    genreRingSection(layout: .autoByAvailableWidth)
                        .accessibilityElement(children: .contain)
                        .accessibilityIdentifier(UIAccessibilityID.homeProfileCard)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
    }

    private func pulseMatrixSection(cols: Int, matrixWidth: CGFloat) -> some View {
        let buckets = aggregatedBuckets(columnsCount: cols)
        let activeHover = previewHoveredCell ?? hoveredCell

        return VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .center, spacing: 8) {
                Text(rangeDays >= 365 ? "年度声景脉冲" : "\(rangeDays) 天声景脉冲")
                    .font(.system(size: 13.5, weight: .semibold))
                    .foregroundStyle(SonicTheme.textSecondary)

                Spacer()

                if let onOpenTrendDetail {
                    Button(action: onOpenTrendDetail) {
                        HStack(spacing: 3) {
                            Text("详图")
                            Image(systemName: "arrow.up.right")
                                .font(.system(size: 10, weight: .semibold))
                        }
                        .font(.system(size: 11.5, weight: .medium))
                        .foregroundStyle(SonicTheme.amberAccent)
                    }
                    .buttonStyle(.plain)
                }
            }

            VStack(alignment: .leading, spacing: 6) {
                // Y 轴标签与密度矩阵共处同一 Grid，确保行高与垂直居中完全一致
                Grid(alignment: .leading, horizontalSpacing: Self.cellSpacing, verticalSpacing: Self.cellSpacing) {
                    ForEach(0..<rowsCount, id: \.self) { row in
                        let isRowHighlighted = activeHover?.row == row
                        GridRow {
                            Text(Self.rowStartLabels[row])
                                .font(.system(size: 10, weight: isRowHighlighted ? .semibold : .regular, design: .monospaced))
                                .foregroundStyle(isRowHighlighted ? SonicTheme.amberAccent : SonicTheme.textSecondary.opacity(0.75))
                                .frame(width: Self.yAxisWidth, alignment: .leading)

                            ForEach(0..<cols, id: \.self) { col in
                                let bucket = buckets[col]
                                let level = bucket.levels[row]
                                let coord = PulseCellCoordinate(row: row, col: col)
                                let isHovered = activeHover == coord
                                let isAxisMatch = activeHover != nil && (activeHover?.row == row || activeHover?.col == col)

                                RoundedRectangle(cornerRadius: 3.5, style: .continuous)
                                    .fill(Self.cellColor(level: level))
                                    .aspectRatio(1, contentMode: .fit)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 3.5, style: .continuous)
                                            .fill(isAxisMatch && !isHovered ? SonicTheme.amberAccent.opacity(0.10) : Color.clear)
                                    )
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 3.5, style: .continuous)
                                            .stroke(isHovered ? Self.hoverBorderColor : Color.clear, lineWidth: 1.5)
                                    )
                                    .contentShape(Rectangle())
                                    .onHover { hovering in
                                        if hovering {
                                            hoveredCell = coord
                                        } else if hoveredCell == coord {
                                            hoveredCell = nil
                                        }
                                    }
                            }
                        }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .overlay(alignment: .top) {
                    if let activeHover,
                       (0..<rowsCount).contains(activeHover.row),
                       (0..<buckets.count).contains(activeHover.col) {
                        let bucket = buckets[activeHover.col]
                        let count = bucket.counts[activeHover.row]
                        let level = bucket.levels[activeHover.row]
                        let unitLabel = bucket.startDateLabel == bucket.endDateLabel ? "当日" : "该段"
                        HeatmapTooltipCard(
                            titleLine: "\(bucket.dateRangeDisplay) · \(Self.rowRangeLabels[activeHover.row])",
                            swatchColor: Self.cellColor(level: level),
                            count: count,
                            totalSuffix: bucket.columnTotal > 0 ? "· \(unitLabel)共 \(bucket.columnTotal) 次" : nil,
                            backgroundColor: Self.tooltipBackgroundColor,
                            borderColor: Self.tooltipBorderColor,
                            swatchBorderColor: Self.swatchBorderColor
                        )
                        .fixedSize()
                        .offset(y: -48)
                        .allowsHitTesting(false)
                    }
                }

                // X 轴：真实日期跨度刻度（20pt 标签宽 + 4pt 间距 = 24pt 左缩进）
                HStack {
                    Text(buckets.first?.startDateLabel ?? "--")
                    Spacer()
                    if buckets.count >= 10 {
                        Text(buckets[buckets.count / 2].startDateLabel)
                        Spacer()
                    }
                    Text(buckets.last?.endDateLabel ?? "--")
                }
                .font(.system(size: 10, weight: .regular, design: .monospaced))
                .foregroundStyle(SonicTheme.textSecondary.opacity(0.75))
                .padding(.leading, Self.yAxisLeadingTotal)
            }
            .frame(maxWidth: matrixWidth, alignment: .leading)
        }
    }

    private enum RingSectionLayout {
        case autoByAvailableWidth
        case horizontalDual
        case stackedCompact
    }

    private func genreRingSection(layout: RingSectionLayout) -> some View {
        let topGenres = Array(genres.prefix(4))
        let topSources = Array(sources.prefix(4))

        return Group {
            switch layout {
            case .horizontalDual:
                dualHorizontalRings(topGenres: topGenres, topSources: topSources)
            case .stackedCompact:
                VStack(alignment: .leading, spacing: 10) {
                    genreBreakdownBlock(topGenres, ringSize: 46, compactLegend: true)
                    if !topSources.isEmpty {
                        sourceBreakdownBlock(topSources, ringSize: 46, compactLegend: true)
                    }
                }
            case .autoByAvailableWidth:
                let showsDualRings = availableWidth >= 420 && !topSources.isEmpty
                if showsDualRings {
                    dualHorizontalRings(topGenres: topGenres, topSources: topSources)
                } else {
                    genreBreakdownBlock(topGenres)
                }
            }
        }
        .padding(.top, 4)
    }

    private func dualHorizontalRings(
        topGenres: [HomeHotGenrePresentationItem],
        topSources: [HomeHotSourcePresentationItem]
    ) -> some View {
        HStack(alignment: .center, spacing: 20) {
            genreBreakdownBlock(topGenres)
                .frame(maxWidth: .infinity, alignment: .leading)

            Rectangle()
                .fill(Color.primary.opacity(0.08))
                .frame(width: 1, height: 56)

            sourceBreakdownBlock(topSources)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private func genreBreakdownBlock(
        _ topGenres: [HomeHotGenrePresentationItem],
        ringSize: CGFloat = 72,
        compactLegend: Bool = false
    ) -> some View {
        let totalCount = max(topGenres.reduce(0) { $0 + max($1.count, 0) }, 1)

        return HStack(alignment: .center, spacing: compactLegend ? 10 : 14) {
            Button {
                onOpenDetailMode?(.genre)
            } label: {
                AmberMonochromeDonutRing(counts: topGenres.map(\.count), totalCount: totalCount)
                    .frame(width: ringSize, height: ringSize)
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)

            if topGenres.isEmpty {
                Text("完成流派梳理后，这里会呈现你的声音风味权重。")
                    .font(SonicTypography.listSecondary())
                    .foregroundStyle(SonicTheme.textSecondary)
            } else {
                VStack(alignment: .leading, spacing: compactLegend ? 2 : 6) {
                    ForEach(Array(topGenres.enumerated()), id: \.element.id) { index, item in
                        let percentage = Int((Double(max(item.count, 0)) / Double(totalCount) * 100).rounded())
                        Button {
                            if let onSelectGenre {
                                onSelectGenre(item)
                            } else {
                                onOpenDetailMode?(.genre)
                            }
                        } label: {
                            ringLegendRow(
                                color: Self.amberRingShades[min(index, Self.amberRingShades.count - 1)],
                                title: item.title,
                                percentage: percentage,
                                compact: compactLegend
                            )
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
    }

    private func sourceBreakdownBlock(
        _ topSources: [HomeHotSourcePresentationItem],
        ringSize: CGFloat = 72,
        compactLegend: Bool = false
    ) -> some View {
        let totalCount = max(topSources.reduce(0) { $0 + max($1.count, 0) }, 1)

        return HStack(alignment: .center, spacing: compactLegend ? 10 : 14) {
            Button {
                onOpenDetailMode?(.source)
            } label: {
                AmberMonochromeDonutRing(counts: topSources.map(\.count), totalCount: totalCount)
                    .frame(width: ringSize, height: ringSize)
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)

            VStack(alignment: .leading, spacing: compactLegend ? 2 : 6) {
                ForEach(Array(topSources.enumerated()), id: \.element.id) { index, item in
                    let percentage = Int((Double(max(item.count, 0)) / Double(totalCount) * 100).rounded())
                    Button {
                        onOpenDetailMode?(.source)
                    } label: {
                        ringLegendRow(
                            color: Self.amberRingShades[min(index, Self.amberRingShades.count - 1)],
                            title: item.title,
                            percentage: percentage,
                            compact: compactLegend
                        )
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private func ringLegendRow(color: Color, title: String, percentage: Int, compact: Bool = false) -> some View {
        HStack(spacing: compact ? 5 : 7) {
            Circle()
                .fill(color)
                .frame(width: compact ? 5 : 6, height: compact ? 5 : 6)

            Text(title)
                .font(.system(size: compact ? 11 : 12, weight: .regular))
                .foregroundStyle(SonicTheme.textSecondary)
                .lineLimit(1)

            Text("\(percentage)%")
                .font(.system(size: compact ? 11 : 12, weight: .medium))
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textPrimary.opacity(0.88))
        }
        .contentShape(Rectangle())
    }

    private func aggregatedBuckets(columnsCount: Int) -> [PulseColumnBucket] {
        var bucketCounts = Array(
            repeating: Array(repeating: 0, count: rowsCount),
            count: columnsCount
        )
        var bucketStartDates = Array<String?>(repeating: nil, count: columnsCount)
        var bucketEndDates = Array<String?>(repeating: nil, count: columnsCount)

        if !hourlyData.isEmpty {
            // 按最新日期在左、越往右越早排列，与详图 X 轴方向一致
            let sorted = hourlyData.sorted { $0.date > $1.date }
            let totalDays = sorted.count
            for (dayIndex, entry) in sorted.enumerated() {
                let col: Int
                if totalDays >= columnsCount {
                    col = min(columnsCount - 1, dayIndex * columnsCount / totalDays)
                } else {
                    col = min(columnsCount - 1, dayIndex)
                }
                let shortDate = Self.shortMonthDay(entry.date)
                if bucketStartDates[col] == nil {
                    bucketStartDates[col] = shortDate
                }
                bucketEndDates[col] = shortDate
                for hour in 0..<24 {
                    let row = min(rowsCount - 1, hour / 6)
                    bucketCounts[col][row] += max(0, entry.countForHour(hour))
                }
            }
        } else if !points.isEmpty {
            let sorted = points.sorted { $0.date > $1.date }
            let totalDays = sorted.count
            for (dayIndex, point) in sorted.enumerated() {
                let col = totalDays >= columnsCount
                    ? min(columnsCount - 1, dayIndex * columnsCount / totalDays)
                    : min(columnsCount - 1, dayIndex)
                let shortDate = Self.shortMonthDay(point.date)
                if bucketStartDates[col] == nil {
                    bucketStartDates[col] = shortDate
                }
                bucketEndDates[col] = shortDate
                let count = max(0, point.count)
                let weights = [0.22, 0.14, 0.26, 0.38]
                for row in 0..<rowsCount {
                    bucketCounts[col][row] += Int((Double(count) * weights[row]).rounded())
                }
            }
        }

        let peak = bucketCounts.flatMap { $0 }.max() ?? 0
        return (0..<columnsCount).map { col in
            let rowCounts = bucketCounts[col]
            let rowLevels: [Int] = rowCounts.map { value in
                guard peak > 0, value > 0 else { return 0 }
                let ratio = Double(value) / Double(peak)
                switch ratio {
                case 0.72...:
                    return 4
                case 0.45...:
                    return 3
                case 0.22...:
                    return 2
                default:
                    return 1
                }
            }
            let startLabel = bucketStartDates[col] ?? "--"
            let endLabel = bucketEndDates[col] ?? startLabel
            return PulseColumnBucket(
                startDateLabel: startLabel,
                endDateLabel: endLabel,
                columnTotal: rowCounts.reduce(0, +),
                counts: rowCounts,
                levels: rowLevels
            )
        }
    }

    private static func shortMonthDay(_ raw: String) -> String {
        let parts = raw.split(separator: "-")
        if parts.count == 3 {
            return "\(parts[1])/\(parts[2])"
        }
        return raw
    }

    private static let hoverBorderColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.58, 0.36, 0.08, 0.95),
        dark: .sonicRGBA(1.0, 0.88, 0.62, 0.95)
    )

    private static let swatchBorderColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.60, 0.42, 0.16, 0.25),
        dark: .sonicRGBA(1.0, 0.90, 0.70, 0.25)
    )

    private static let tooltipBackgroundColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(1.0, 0.99, 0.96, 0.97),
        dark: .sonicRGBA(0.14, 0.12, 0.10, 0.96)
    )

    private static let tooltipBorderColor = SonicTheme.dynamicColor(
        light: .sonicRGBA(0.76, 0.56, 0.22, 0.22),
        dark: .sonicRGBA(0.88, 0.70, 0.34, 0.26)
    )

    static func cellColor(level: Int) -> Color {
        switch level {
        case 4:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.72, 0.49, 0.12, 1),
                dark: .sonicRGBA(0.94, 0.70, 0.28, 1)
            )
        case 3:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.80, 0.57, 0.20, 0.85),
                dark: .sonicRGBA(0.73, 0.51, 0.18, 0.92)
            )
        case 2:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.85, 0.68, 0.38, 0.65),
                dark: .sonicRGBA(0.46, 0.33, 0.14, 0.90)
            )
        case 1:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.89, 0.80, 0.63, 0.55),
                dark: .sonicRGBA(0.24, 0.19, 0.12, 0.95)
            )
        default:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.90, 0.88, 0.84, 0.75),
                dark: .sonicRGBA(0.13, 0.12, 0.11, 0.96)
            )
        }
    }

    static let amberRingShades: [Color] = [
        SonicTheme.dynamicColor(light: .sonicRGBA(0.72, 0.49, 0.12, 1), dark: .sonicRGBA(0.88, 0.64, 0.24, 1)),
        SonicTheme.dynamicColor(light: .sonicRGBA(0.82, 0.60, 0.22, 1), dark: .sonicRGBA(0.71, 0.49, 0.16, 1)),
        SonicTheme.dynamicColor(light: .sonicRGBA(0.86, 0.70, 0.38, 1), dark: .sonicRGBA(0.47, 0.33, 0.13, 1)),
        SonicTheme.dynamicColor(light: .sonicRGBA(0.89, 0.81, 0.63, 1), dark: .sonicRGBA(0.27, 0.21, 0.11, 1))
    ]
}

struct AmberMonochromeDonutRing: View {
    let counts: [Int]
    let totalCount: Int
    var lineWidth: CGFloat = 11

    var body: some View {
        ZStack {
            if counts.isEmpty {
                Circle()
                    .stroke(Color.primary.opacity(0.08), lineWidth: lineWidth)
            } else {
                let slices = normalizedSlices()
                ForEach(Array(slices.enumerated()), id: \.offset) { index, slice in
                    Circle()
                        .trim(from: slice.start, to: slice.end)
                        .stroke(
                            SonicJournalPulsePanel.amberRingShades[min(index, SonicJournalPulsePanel.amberRingShades.count - 1)],
                            style: StrokeStyle(lineWidth: lineWidth, lineCap: .butt)
                        )
                        .rotationEffect(.degrees(-90))
                }
            }
        }
        .padding(lineWidth * 0.55)
    }

    private func normalizedSlices() -> [(start: CGFloat, end: CGFloat)] {
        let gap: CGFloat = counts.count > 1 ? 0.012 : 0
        var cursor: CGFloat = 0
        return counts.map { rawCount in
            let weight = max(CGFloat(max(rawCount, 0)) / CGFloat(max(totalCount, 1)), 0.03)
            let start = cursor + gap * 0.5
            let end = max(start + 0.01, cursor + weight - gap * 0.5)
            cursor += weight
            return (start: min(start, 1), end: min(end, 1))
        }
    }
}

struct TrendDetailModalSheet: View {
    @Environment(\.dismiss) private var dismiss
    let rangeDays: Int
    let points: [TrendPoint]
    let hourlyData: [HourlyData]

    private var modalTitle: String {
        rangeDays >= 365 ? "年度声景脉冲详图" : "\(rangeDays) 天声景脉冲详图"
    }

    private var sectionTitle: String {
        rangeDays >= 365 ? "年度声景脉冲详情" : "\(rangeDays) 天声景脉冲详情"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            HStack(alignment: .center) {
                Text(modalTitle)
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(SonicTheme.textPrimary)

                Spacer()

                Button {
                    dismiss()
                } label: {
                    Image(systemName: "xmark.circle.fill")
                        .font(.system(size: 18))
                        .foregroundStyle(SonicTheme.textSecondary)
                }
                .buttonStyle(.plain)
            }

            ScrollView {
                DashboardTrendSection(
                    points: points,
                    hourlyData: hourlyData,
                    title: sectionTitle,
                    subtitle: "按日期展开 24 小时播放分布，完整呈现活跃时段。",
                    heatmapLayout: .fixedWidthScrollable(cellWidth: 8),
                    axisLabelStyle: .dayStride(step: rangeDays >= 365 ? 10 : 3, rotationDegrees: 42),
                    useEditorialShell: true
                )
                .equatable()
                .frame(maxWidth: .infinity)
            }
        }
        .padding(24)
        .frame(minWidth: 780, idealWidth: 940, minHeight: 460)
        .background(SonicTheme.background)
    }
}
