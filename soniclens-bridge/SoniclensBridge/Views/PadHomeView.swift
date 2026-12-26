import SwiftUI

#if os(iOS)
struct PadHomeView: View {
    @EnvironmentObject private var store: AppStore
    @StateObject private var viewModel = HomeViewModel()
    @State private var selectedRecentTrack: Track?
    @State private var selectedAlbumID: Int64?
    @State private var selectedInsightSummary: InsightSummary?
    @State private var showTrendDetailSheet: Bool = false

    let onOpenNowPlaying: () -> Void

    var body: some View {
        ZStack {
            SonicTheme.background
                .ignoresSafeArea()

            ScrollView {
                VStack(alignment: .leading, spacing: 26) {
                    if store.currentServer == nil && store.isOfflineBrowsing {
                        OfflineModeBanner()
                    }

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
                                await viewModel.selectJournalPeriod(days, using: store.currentServer)
                            }
                        }
                    )
                    .equatable()

                    PadHomeHeroNowPlayingSlot(onOpenNowPlaying: onOpenNowPlaying)

                    MobileScrobbleStatusCard()

                    AdaptiveWidthContainer(minWidth: 900) {
                        HStack(alignment: .top, spacing: 28) {
                            SonicJournalAlbumStage(
                                items: Array(hotPresentation.albums.prefix(4)),
                                artworkBaseURL: store.currentServer?.artworkBaseURL,
                                apiBaseURL: store.currentServer?.baseURL,
                                totalAlbumsCount: hotPresentation.totalAlbumsCount,
                                periodDays: viewModel.topAlbumsDays,
                                maxCompanions: 3,
                                compact: false,
                                onAlbumTap: { selectedAlbumID = $0 }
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
                                availableWidth: 440,
                                onOpenTrendDetail: {
                                    showTrendDetailSheet = true
                                }
                            )
                            .equatable()
                            .frame(maxWidth: .infinity, alignment: .topLeading)
                        }
                    } narrowContent: {
                        VStack(alignment: .leading, spacing: 22) {
                            SonicJournalAlbumStage(
                                items: Array(hotPresentation.albums.prefix(4)),
                                artworkBaseURL: store.currentServer?.artworkBaseURL,
                                apiBaseURL: store.currentServer?.baseURL,
                                totalAlbumsCount: hotPresentation.totalAlbumsCount,
                                periodDays: viewModel.topAlbumsDays,
                                maxCompanions: 3,
                                compact: false,
                                onAlbumTap: { selectedAlbumID = $0 }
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
                                availableWidth: 520,
                                onOpenTrendDetail: {
                                    showTrendDetailSheet = true
                                }
                            )
                            .equatable()
                            .frame(maxWidth: .infinity)
                        }
                    }

                    Divider()
                        .opacity(0.28)

                    AdaptiveWidthContainer(minWidth: 820) {
                        HStack(alignment: .top, spacing: 28) {
                            SonicJournalTrackList(
                                items: Array(hotPresentation.tracks.prefix(5)),
                                artworkBaseURL: store.currentServer?.artworkBaseURL,
                                totalTracksCount: hotPresentation.totalTracksCount,
                                compact: false,
                                onTrackTap: { selectedRecentTrack = $0.bridgeTrack }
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
                                onTrackTap: { selectedRecentTrack = $0 }
                            )
                            .equatable()
                            .frame(maxWidth: .infinity, alignment: .topLeading)
                        }
                    } narrowContent: {
                        VStack(alignment: .leading, spacing: 22) {
                            SonicJournalTrackList(
                                items: Array(hotPresentation.tracks.prefix(5)),
                                artworkBaseURL: store.currentServer?.artworkBaseURL,
                                totalTracksCount: hotPresentation.totalTracksCount,
                                compact: false,
                                onTrackTap: { selectedRecentTrack = $0.bridgeTrack }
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
                                onTrackTap: { selectedRecentTrack = $0 }
                            )
                            .equatable()
                        }
                    }

                    Divider()
                        .opacity(0.24)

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
                            artworkBaseURL: store.currentServer?.artworkBaseURL,
                            artworkLookup: archiveArtworkLookup,
                            resolvedArtworkURLs: viewModel.featuredInsightArtworkURLs,
                            compact: false,
                            onSelectInsight: { selectedInsightSummary = $0 }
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
                        wideLayout: true,
                        compact: false
                    )
                    .equatable()

                    Divider()
                        .opacity(0.24)

                    SonicJournalArtistStrip(
                        items: hotPresentation.artists,
                        itemsByTracks: hotPresentation.artistsByTracks,
                        artworkBaseURL: store.currentServer?.artworkBaseURL,
                        totalArtistsCount: hotPresentation.totalArtistsCount,
                        availableWidth: 920,
                        compact: false
                    )
                    .equatable()
                }
                .padding(.horizontal, 24)
                .padding(.top, 20)
                .padding(.bottom, 36)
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
        .navigationDestination(item: $selectedInsightSummary) { summary in
            InsightDetailLoaderView(summary: summary)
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
#endif

private struct PadHomeHero: View {
    let onOpenNowPlaying: () -> Void

    var body: some View {
        GlassPanel(cornerRadius: 28, padding: 0) {
            VStack(alignment: .leading, spacing: 18) {
                VStack(alignment: .leading, spacing: 8) {
                    Text("SonicLens Bridge for iPad")
                        .font(.system(size: 14, weight: .semibold, design: .rounded))
                        .foregroundStyle(TrendHeatmapView.levelFour)
                    Text("声之透镜 · 深度解析 · 聆听之印记")
                        .font(.system(size: 28, weight: .bold, design: .rounded))
                        .foregroundStyle(SonicTheme.textPrimary)
                    Text("音乐不仅是流动的空气，更是我们生命中不曾停歇的数字资产")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }

                PadHomeHeroNowPlayingSlot(onOpenNowPlaying: onOpenNowPlaying)
            }
            .padding(24)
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
                        endRadius: 280
                    )
                    RadialGradient(
                        colors: [SonicTheme.primary.opacity(0.035), Color.clear],
                        center: .bottomTrailing,
                        startRadius: 0,
                        endRadius: 220
                    )
                }
                .clipShape(RoundedRectangle(cornerRadius: 28, style: .continuous))
            }
        }
    }
}

private struct PadHomeHeroNowPlayingSlot: View {
    @Environment(PlaybackStore.self) private var playbackStore
    let onOpenNowPlaying: () -> Void

    var body: some View {
        let nowPlaying = playbackStore.nowPlaying
        PadHomeHeroNowPlayingContent(
            track: nowPlaying?.track,
            artist: nowPlaying?.artist,
            albumTitle: nowPlaying?.displayAlbumTitle,
            artwork: nowPlaying?.artwork,
            onOpenNowPlaying: onOpenNowPlaying
        )
        .equatable()
    }
}

private struct PadHomeHeroNowPlayingContent: View, Equatable {
    let track: String?
    let artist: String?
    let albumTitle: String?
    let artwork: String?
    let onOpenNowPlaying: () -> Void

    static func == (lhs: PadHomeHeroNowPlayingContent, rhs: PadHomeHeroNowPlayingContent) -> Bool {
        lhs.track == rhs.track &&
        lhs.artist == rhs.artist &&
        lhs.albumTitle == rhs.albumTitle &&
        lhs.artwork == rhs.artwork
    }

    var body: some View {
        if let track {
            Button(action: onOpenNowPlaying) {
                HStack(spacing: 16) {
                    PlaybackArtworkView(artworkURL: artwork)
                        .frame(width: 60, height: 60)

                    VStack(alignment: .leading, spacing: 4) {
                        Text("正在播放")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(SonicTheme.textSecondary)
                        Text(track)
                            .font(.title3.weight(.semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(1)
                        Text([artist, albumTitle].compactMap { $0 }.joined(separator: " · "))
                            .font(.subheadline)
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }

                    Spacer()

                    Label("进入沉浸播放中", systemImage: "arrow.up.left.and.arrow.down.right")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(TrendHeatmapView.levelFour)
                        .padding(.horizontal, 14)
                        .padding(.vertical, 10)
                        .background(TrendHeatmapView.levelFour.opacity(0.10), in: Capsule())
                }
                .padding(18)
                .background(
                    SonicTheme.dynamicColor(
                        light: .sonicRGBA(0.99, 0.98, 0.95, 0.82),
                        dark: .sonicWhite(1, alpha: 0.08)
                    ),
                    in: RoundedRectangle(cornerRadius: 22)
                )
            }
            .buttonStyle(.plain)
        }
    }
}

private struct AdaptiveWidthContainer<Content: View, NarrowContent: View>: View {
    let minWidth: CGFloat
    private let content: Content
    private let narrowContent: NarrowContent

    init(
        minWidth: CGFloat,
        @ViewBuilder content: () -> Content,
        @ViewBuilder narrowContent: () -> NarrowContent
    ) {
        self.minWidth = minWidth
        self.content = content()
        self.narrowContent = narrowContent()
    }

    var body: some View {
        ViewThatFits(in: .horizontal) {
            content
                .frame(minWidth: minWidth, alignment: .leading)
            narrowContent
        }
    }
}
