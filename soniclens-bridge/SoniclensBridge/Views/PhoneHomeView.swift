import SwiftUI

#if os(iOS)
struct PhoneHomeView: View {
    @EnvironmentObject private var store: AppStore
    @StateObject private var viewModel = HomeViewModel(defaultTrendRange: 30)
    @State private var selectedRecentTrack: Track?
    @State private var selectedAlbumID: Int64?
    @State private var selectedInsight: InsightSummary?
    @State private var selectedProfileDetail: ListeningProfileDetailMode?
    @State private var isShowingTrendDetail = false
    @State private var showAllTracks = false

    private let profilePreviewCount = 3
    private let profileExpandedCount = 10

    let onOpenNowPlaying: () -> Void

    var body: some View {
        ZStack {
            SonicTheme.background
                .ignoresSafeArea()

            ScrollView {
                VStack(alignment: .leading, spacing: 20) {
                    if store.currentServer == nil && store.isOfflineBrowsing {
                        OfflineModeBanner()
                    }

                    if let message = viewModel.errorMessage {
                        ErrorBanner(message: message)
                    }

                    let hotPresentation = viewModel.hotModulePresentation
                    let pulseSnapshot = viewModel.journalPulseSnapshot
                    let artworkLookup = SonicJournalInsightMagazineSection.buildArtworkLookup(
                        albums: hotPresentation.albums,
                        recentPlays: viewModel.recentPlays
                    )

                    SonicJournalMasthead(
                        narrative: viewModel.journalNarrative,
                        selectedPeriod: viewModel.topAlbumsDays,
                        compact: true,
                        onSelectPeriod: { days in
                            Task {
                                await viewModel.selectJournalPeriod(days, using: store.currentServer)
                            }
                        }
                    )
                    .equatable()

                    PhoneHomeHeroNowPlayingSlot(onOpenNowPlaying: onOpenNowPlaying)

                    MobileScrobbleStatusCard()

                    SonicJournalAlbumStage(
                        items: Array(hotPresentation.albums.prefix(6)),
                        artworkBaseURL: store.currentServer?.artworkBaseURL,
                        apiBaseURL: store.currentServer?.baseURL,
                        totalAlbumsCount: hotPresentation.totalAlbumsCount,
                        periodDays: viewModel.topAlbumsDays,
                        compact: true,
                        onAlbumTap: { selectedAlbumID = $0 }
                    )
                    .equatable()

                    Divider()
                        .opacity(0.28)

                    SonicJournalCompactPulseStrip(
                        points: pulseSnapshot.points,
                        hourlyData: pulseSnapshot.hourlyData,
                        periodDays: viewModel.topAlbumsDays,
                        onExpand: { isShowingTrendDetail = true }
                    )
                    .equatable()

                    Divider()
                        .opacity(0.28)

                    RecentPlaysSection(
                        items: Array(viewModel.recentPlays.prefix(6)),
                        artworkURLs: viewModel.recentPlayArtworkURLs,
                        totalPlaysCount: hotPresentation.totalPlaysCount,
                        accentKey: hotPresentation.primaryAccentKey,
                        isEditorialStyle: true,
                        maxEditorialItems: 5,
                        compactTrailingTimestamp: true,
                        onTrackTap: { selectedRecentTrack = $0 }
                    )
                    .equatable()

                    // MARK: - 第二画布：SONIC ARCHIVE 个人声音档案
                    Divider()
                        .opacity(0.32)
                        .padding(.top, 4)

                    HStack(spacing: 6) {
                        Circle()
                            .fill(SonicTheme.amberAccent)
                            .frame(width: 5, height: 5)
                        Text("SONIC ARCHIVE · 个人声音档案")
                            .font(SonicTypography.metaLabel(compact: true))
                            .tracking(0.8)
                            .foregroundStyle(SonicTheme.textSecondary)
                    }

                    if !viewModel.featuredInsights.isEmpty {
                        SonicJournalInsightMagazineSection(
                            items: viewModel.featuredInsights,
                            artworkBaseURL: store.currentServer?.artworkBaseURL,
                            artworkLookup: artworkLookup,
                            resolvedArtworkURLs: viewModel.featuredInsightArtworkURLs,
                            compact: true,
                            onSelectInsight: { selectedInsight = $0 }
                        )
                        .equatable()

                        Divider()
                            .opacity(0.28)
                    }

                    SonicJournalTrackList(
                        items: Array(showAllTracks ? hotPresentation.tracks.prefix(profileExpandedCount) : hotPresentation.tracks.prefix(5)),
                        artworkBaseURL: store.currentServer?.artworkBaseURL,
                        totalTracksCount: hotPresentation.totalTracksCount,
                        compact: true,
                        actionTitle: showAllTracks ? "收起" : "查看全部",
                        onAction: { showAllTracks.toggle() },
                        onTrackTap: { selectedRecentTrack = $0.bridgeTrack }
                    )
                    .equatable()

                    Divider()
                        .opacity(0.28)

                    SonicJournalArchiveOverviewSection(
                        totalPlaysCount: hotPresentation.totalPlaysCount,
                        totalAlbumsCount: hotPresentation.totalAlbumsCount,
                        totalTracksCount: hotPresentation.totalTracksCount,
                        totalArtistsCount: hotPresentation.totalArtistsCount,
                        clock: viewModel.listeningClock,
                        wideLayout: false,
                        compact: true
                    )
                    .equatable()

                    Divider()
                        .opacity(0.28)

                    SonicJournalArtistStrip(
                        items: Array(hotPresentation.artists.prefix(10)),
                        itemsByTracks: Array(hotPresentation.artistsByTracks.prefix(10)),
                        artworkBaseURL: store.currentServer?.artworkBaseURL,
                        totalArtistsCount: hotPresentation.totalArtistsCount,
                        compact: true
                    )
                    .equatable()

                    Divider()
                        .opacity(0.28)

                    SonicJournalAmberProfileRingsSection(
                        genres: Array(hotPresentation.genres.prefix(profilePreviewCount)),
                        sources: Array(hotPresentation.sources.prefix(profilePreviewCount)),
                        onSelect: { selectedProfileDetail = $0 }
                    )
                    .equatable()
                }
                .padding(.horizontal, 16)
                .padding(.top, 10)
                .padding(.bottom, 32)
            }
        }
        .overlay {
            if viewModel.isLoading && viewModel.stats == nil {
                LoadingOverlay()
            }
        }
        .task {
            if let server = store.currentServer {
                await viewModel.load(using: server)
            } else {
                viewModel.loadOfflineCache()
            }
        }
        .onChange(of: store.currentServer) { _, server in
            guard let server else { return }
            Task { await viewModel.load(using: server) }
        }
        .onReceive(NotificationCenter.default.publisher(for: .recentPlaysDidUpdate)) { _ in
            guard let server = store.currentServer else { return }
            Task { await viewModel.refreshRecentPlays(using: server) }
        }
        .navigationDestination(item: $selectedRecentTrack) { track in
            TrackDetailView(track: track)
        }
        .navigationDestination(item: $selectedAlbumID) { albumID in
            albumDetailDestination(albumID: albumID)
        }
        .navigationDestination(item: $selectedInsight) { summary in
            InsightDetailLoaderView(summary: summary)
        }
        .navigationDestination(isPresented: $isShowingTrendDetail) {
            PhoneTrendDetailView(rangeDays: max(viewModel.topAlbumsDays, 90))
        }
        .sheet(item: $selectedProfileDetail) { mode in
            ListeningProfileDetailSheet(
                mode: mode,
                summaryText: viewModel.hotModulePresentation.combinedSummaryText,
                footnoteText: viewModel.hotModulePresentation.profileFootnoteText,
                genres: Array(viewModel.hotModulePresentation.genres),
                sources: Array(viewModel.hotModulePresentation.sources),
                accentKey: viewModel.hotModulePresentation.primaryAccentKey
            )
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
        }
    }
}

private struct PhoneHomeHero: View {
    let onOpenNowPlaying: () -> Void

    var body: some View {
        GlassPanel(cornerRadius: 24, padding: 0) {
            VStack(alignment: .leading, spacing: 16) {
                VStack(alignment: .leading, spacing: 6) {
                    Text("SonicLens Bridge for iPhone")
                        .font(.system(size: 13, weight: .semibold, design: .rounded))
                        .foregroundStyle(TrendHeatmapView.levelFour)
                    Text("声之透镜 · 深度解析 · 聆听之印记")
                        .font(.system(size: 20, weight: .bold, design: .rounded))
                        .foregroundStyle(SonicTheme.textPrimary)
                    Text("音乐不仅是流动的空气，更是我们生命中不曾停歇的数字资产")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }

                PhoneHomeHeroNowPlayingSlot(onOpenNowPlaying: onOpenNowPlaying)
            }
            .padding(18)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background {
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
                        colors: [TrendHeatmapView.levelFour.opacity(0.14), Color.clear],
                        center: .topLeading,
                        startRadius: 0,
                        endRadius: 260
                    )
                    RadialGradient(
                        colors: [SonicTheme.primary.opacity(0.035), Color.clear],
                        center: .bottomTrailing,
                        startRadius: 0,
                        endRadius: 200
                    )
                }
                .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
            }
        }
    }
}

private struct PhoneHomeHeroNowPlayingSlot: View {
    @Environment(PlaybackStore.self) private var playbackStore
    let onOpenNowPlaying: () -> Void

    var body: some View {
        let nowPlaying = playbackStore.nowPlaying
        PhoneHomeHeroNowPlayingContent(
            track: nowPlaying?.track,
            artist: nowPlaying?.artist,
            albumTitle: nowPlaying?.displayAlbumTitle,
            artwork: nowPlaying?.artwork,
            onOpenNowPlaying: onOpenNowPlaying
        )
        .equatable()
    }
}

private struct PhoneHomeHeroNowPlayingContent: View, Equatable {
    let track: String?
    let artist: String?
    let albumTitle: String?
    let artwork: String?
    let onOpenNowPlaying: () -> Void

    static func == (lhs: PhoneHomeHeroNowPlayingContent, rhs: PhoneHomeHeroNowPlayingContent) -> Bool {
        lhs.track == rhs.track &&
        lhs.artist == rhs.artist &&
        lhs.albumTitle == rhs.albumTitle &&
        lhs.artwork == rhs.artwork
    }

    var body: some View {
        if let track {
            Button(action: onOpenNowPlaying) {
                HStack(spacing: 14) {
                    PlaybackArtworkView(artworkURL: artwork)
                        .frame(width: 56, height: 56)

                    VStack(alignment: .leading, spacing: 3) {
                        Text("正在播放")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(SonicTheme.textSecondary)
                        Text(track)
                            .font(.headline.weight(.semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(1)
                        Text([artist, albumTitle].compactMap { $0 }.joined(separator: " · "))
                            .font(.subheadline)
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }

                    Spacer()

                    Image(systemName: "arrow.up.left.and.arrow.down.right")
                        .font(.headline.weight(.semibold))
                        .foregroundStyle(TrendHeatmapView.levelFour)
                }
                .padding(14)
                .background(
                    SonicTheme.dynamicColor(
                        light: .sonicRGBA(0.99, 0.98, 0.95, 0.82),
                        dark: .sonicWhite(1, alpha: 0.08)
                    ),
                    in: RoundedRectangle(cornerRadius: 18)
                )
            }
            .buttonStyle(.plain)
        }
    }
}

private struct PhoneTrendDetailView: View {
    @EnvironmentObject private var store: AppStore
    let rangeDays: Int
    @StateObject private var viewModel: TrendDetailViewModel

    init(rangeDays: Int = 90) {
        self.rangeDays = rangeDays
        _viewModel = StateObject(wrappedValue: TrendDetailViewModel(rangeDays: rangeDays))
    }

    private var rangeTitle: String {
        rangeDays >= 365 ? "年度聆听趋势" : "最近 \(rangeDays) 天聆听趋势"
    }

    private var rangeSubtitle: String {
        let spanText = rangeDays >= 365 ? "完整一年" : "完整 \(rangeDays) 天"
        return "横向滑动查看\(spanText)时间轴，暖琥珀深色代表更高频的聆听时段。"
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                if let message = viewModel.errorMessage {
                    ErrorBanner(message: message)
                }

                DashboardTrendSection(
                    points: viewModel.trendPoints,
                    hourlyData: viewModel.hourlyData,
                    title: rangeTitle,
                    subtitle: rangeSubtitle,
                    heatmapHeight: 320,
                    heatmapLayout: .scrollable(minCellWidth: 8),
                    axisLabelStyle: .dayStride(step: rangeDays >= 365 ? 10 : 4, rotationDegrees: 38),
                    useEditorialShell: true
                )
                .equatable()

                VStack(alignment: .leading, spacing: 6) {
                    Text("阅读提示")
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                    Text("首页保持单行节律条以便快速浏览，详细时间轴保留每日 24 小时密度（最新日期位于左侧，向右回溯历史）。")
                        .font(.system(size: 12, weight: .regular))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.horizontal, 4)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 16)
        }
        .background(SonicTheme.background.ignoresSafeArea())
        .navigationTitle("聆听节律")
        .navigationBarTitleDisplayMode(.inline)
        .overlay {
            if viewModel.isLoading && viewModel.trendPoints.isEmpty {
                LoadingOverlay()
            }
        }
        .task {
            guard let server = store.currentServer else { return }
            await viewModel.load(using: server)
        }
        .onChange(of: store.currentServer) { _, server in
            guard let server else { return }
            Task { await viewModel.load(using: server, force: true) }
        }
    }
}

@MainActor
private final class TrendDetailViewModel: ObservableObject {
    @Published var trendPoints: [TrendPoint] = []
    @Published var hourlyData: [HourlyData] = []
    @Published var isLoading: Bool = false
    @Published var errorMessage: String?

    private let rangeDays: Int
    private var hasLoaded = false

    init(rangeDays: Int) {
        self.rangeDays = rangeDays
    }

    func load(using server: ServerConfig, force: Bool = false) async {
        if hasLoaded && !force {
            return
        }

        isLoading = true
        errorMessage = nil

        let client = APIClient(baseURL: server.baseURL)
        do {
            let response: TrendResponse = try await client.getJSON(
                path: APIPath.dashboardTrend,
                queryItems: [URLQueryItem(name: "range", value: "\(rangeDays)")]
            )
            let points = response.daily.map { TrendPoint(date: $0.key, count: $0.value) }
            let hourly = response.hourly.map { HourlyData(date: $0.key, hourly: $0.value.hourly) }

            trendPoints = points.sorted { $0.date < $1.date }
            hourlyData = hourly.sorted { $0.date < $1.date }
            hasLoaded = true
            isLoading = false
        } catch {
            errorMessage = "趋势数据加载失败"
            isLoading = false
        }
    }
}
#endif
