import SwiftUI

#if os(iOS)
private enum PadNowPlayingTab: String, CaseIterable {
    case lyrics = "歌词"
    case insights = "音眸"
}

struct PadNowPlayingView: View {
    @EnvironmentObject private var store: AppStore
    @Environment(FavoriteActionStore.self) private var favoriteActionStore
    @Environment(PlaybackStore.self) private var playbackStore
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @StateObject private var viewModel = PlayerViewModel()
    @State private var palette: LiquidPalette = .fallback
    @State private var lastArtworkURL: String?
    @State private var lyricsFollowMode = true
    @State private var selectedTab: PadNowPlayingTab = .lyrics
    @State private var animate = false
    @State private var favoriteNoticeDismissTask: Task<Void, Never>?
    @State private var displayNowPlaying: NowPlaying
    @State private var resolvedArtistName: String?

    let nowPlaying: NowPlaying
    let onClose: () -> Void
    var onOpenArtist: ((String) -> Void)? = nil
    var onOpenAlbum: ((Int64) -> Void)? = nil

    init(
        nowPlaying: NowPlaying,
        onClose: @escaping () -> Void,
        onOpenArtist: ((String) -> Void)? = nil,
        onOpenAlbum: ((Int64) -> Void)? = nil
    ) {
        self.nowPlaying = nowPlaying
        self.onClose = onClose
        self.onOpenArtist = onOpenArtist
        self.onOpenAlbum = onOpenAlbum
        _displayNowPlaying = State(initialValue: nowPlaying)
    }

    var body: some View {
        GeometryReader { geo in
            let landscape = geo.size.width > geo.size.height
            let current = displayNowPlaying
            let topInset = max(geo.safeAreaInsets.top + 10, 34)

            ZStack {
                NowPlayingLiquidBackground(
                    palette: palette,
                    animate: .constant(animate && scenePhase == .active),
                    isWindowFullscreen: landscape
                )

                VStack(spacing: landscape ? 28 : 0) {
                    PadNowPlayingTopBar(
                        favoriteStatus: favoriteStatus,
                        favoriteActionLoading: favoriteActionLoading,
                        favoriteActionNotice: favoriteActionNotice,
                        lyricsFollowMode: $lyricsFollowMode,
                        selectedTab: $selectedTab,
                        statusBannerText: viewModel.playbackState.bannerText,
                        onFavorite: toggleFavorite,
                        onClose: onClose
                    )
                    .padding(.horizontal, 24)
                    .padding(.top, topInset)

                    if landscape {
                        HStack(alignment: .center, spacing: 28) {
                            PadNowPlayingArtworkColumn(
                                nowPlaying: current,
                                insightTeaser: viewModel.insights.primaryInsight?.teaserText,
                                favoriteStatusTagText: favoriteStatusTagText,
                                favoriteStatusTagTone: favoriteStatusTagTone,
                                artistEnabled: resolvedArtistName != nil,
                                onOpenArtist: { _ in
                                    guard let targetName = resolvedArtistName else { return }
                                    onOpenArtist?(targetName)
                                },
                                onOpenAlbum: onOpenAlbum
                            )
                            .frame(maxWidth: 420)

                            Rectangle()
                                .fill(Color.white.opacity(0.10))
                                .frame(width: 1)
                                .padding(.vertical, 24)

                            PadNowPlayingContentColumn(
                                viewModel: viewModel,
                                selectedTab: selectedTab,
                                lyricsFollowMode: $lyricsFollowMode,
                                performanceModeEnabled: performanceModeEnabled
                            )
                            .padding(.bottom, 60)
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
                        .padding(.horizontal, 44)
                        
                    } else {
                        ScrollView(.vertical, showsIndicators: false) {
                            VStack(spacing: 24) {
                                PadNowPlayingArtworkColumn(
                                    nowPlaying: current,
                                    insightTeaser: viewModel.insights.primaryInsight?.teaserText,
                                    favoriteStatusTagText: favoriteStatusTagText,
                                    favoriteStatusTagTone: favoriteStatusTagTone,
                                    artistEnabled: resolvedArtistName != nil,
                                    onOpenArtist: { _ in
                                        guard let targetName = resolvedArtistName else { return }
                                        onOpenArtist?(targetName)
                                    },
                                    onOpenAlbum: onOpenAlbum
                                )
                                PadNowPlayingContentColumn(
                                    viewModel: viewModel,
                                    selectedTab: selectedTab,
                                    lyricsFollowMode: $lyricsFollowMode,
                                    performanceModeEnabled: performanceModeEnabled
                                )
                            }
                            .padding(.horizontal, 20)
                            .padding(.top, 16)
                            .padding(.bottom, 24)
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
                    }
                }
                .padding(.bottom, landscape ? 54 : max(geo.safeAreaInsets.bottom + 74, 92))

                VStack {
                    Spacer()

                    PadNowPlayingLiveProgressSection(
                        progressState: viewModel.progressState,
                        duration: TimeInterval(current.duration ?? 0)
                    )
                    .padding(.horizontal, landscape ? 28 : 20)
                    .padding(.bottom, max(geo.safeAreaInsets.bottom, 12))
                }
            }
        }
        .ignoresSafeArea()
        .background {
            // 将高频 WS 心跳与进度同步隔离在零视觉桥接视图中
            NowPlayingPlaybackSyncBridge(
                fallbackReceivedAt: displayNowPlaying.receivedAt,
                onSyncProgress: { position, positionMs, receivedAt in
                    viewModel.syncProgress(
                        position: position,
                        positionMs: positionMs,
                        receivedAt: receivedAt
                    )
                },
                onDisplayChange: { updated in
                    displayNowPlaying = updated
                },
                onClose: onClose
            )
        }
        .task {
            animate = true
            if let latest = playbackStore.nowPlaying,
               NowPlayingDisplaySnapshot(nowPlaying: latest) != NowPlayingDisplaySnapshot(nowPlaying: displayNowPlaying) {
                displayNowPlaying = latest
            }
            await refreshNowPlaying(forcePaletteRefresh: true)
        }
        .task(id: artistLookupKey) {
            await resolveArtistAvailability()
        }
        .onChange(of: trackIdentity) { _, _ in
            Task { await refreshNowPlaying(forcePaletteRefresh: true) }
        }
        .onChange(of: displayNowPlaying.artwork) { _, artwork in
            Task { await updatePalette(for: artwork) }
        }
        .onChange(of: favoriteActionStore.state) { _, state in
            handleFavoriteActionStateChange(state)
        }
        .onDisappear {
            viewModel.stopProgress()
            favoriteNoticeDismissTask?.cancel()
            favoriteNoticeDismissTask = nil
        }
        .background(
            Button("") {
                toggleFavorite()
            }
            .keyboardShortcut(".", modifiers: [])
            .opacity(0)
            .allowsHitTesting(false)
        )
    }

    private var trackIdentity: String {
        "\(displayNowPlaying.artist)::\(displayNowPlaying.album ?? "")::\(displayNowPlaying.track)"
    }

    private var artistLookupKey: String {
        "\(store.currentServer?.id.uuidString ?? "none")::\(displayNowPlaying.artist)"
    }

    @MainActor
    private func resolveArtistAvailability() async {
        resolvedArtistName = nil
        guard let server = store.currentServer else { return }
        let targetArtist = displayNowPlaying.artist
        let detail = await ArtistDetailResolver.fetchExistingDetail(
            artistName: targetArtist,
            server: server
        )
        guard !Task.isCancelled else { return }
        resolvedArtistName = detail?.artistName
    }

    private var favoriteStatus: NowPlayingFavoriteStatus {
        .init(projection: displayNowPlaying.favoriteProjection)
    }

    private var favoriteActionLoading: Bool {
        favoriteActionStore.state.isLoading(matching: displayNowPlaying)
    }

    private var favoriteActionNotice: FavoriteActionNotice? {
        favoriteActionStore.state.notice(matching: displayNowPlaying)
    }

    private var favoriteStatusTagText: String? {
        if favoriteActionLoading {
            return "收藏处理中"
        }
        return favoriteStatus.badgeTitle
    }

    private var favoriteStatusTagTone: NowPlayingArtworkStatusTagTone? {
        if favoriteActionLoading {
            return .loading
        }
        switch favoriteStatus {
        case .full:
            return .success
        case .partial:
            return .warning
        case .pending, .unfavoritePending:
            return .pending
        case .none:
            return nil
        }
    }

    private func toggleFavorite() {
        Task {
            await store.favoriteActiveNowPlaying()
        }
    }

    private func refreshNowPlaying(forcePaletteRefresh: Bool) async {
        guard let server = store.currentServer else { return }
        let active = displayNowPlaying

        viewModel.startProgress(
            position: active.position,
            positionMs: active.positionMs,
            receivedAt: active.receivedAt
        )
        await Task.yield()

        let shouldUpdatePalette = forcePaletteRefresh || lastArtworkURL != active.artwork
        if shouldUpdatePalette {
            lastArtworkURL = active.artwork
        }

        async let payloadTask: Void = viewModel.load(
            using: server,
            artist: active.artist,
            album: active.album,
            track: active.track,
            trackNumber: active.trackNumber,
            discNumber: active.discNumber
        )

        if shouldUpdatePalette {
            await updatePalette(for: active.artwork)
        }
        await payloadTask
    }

    private func updatePalette(for artworkURL: String?) async {
        guard let artworkURL, !artworkURL.isEmpty else {
            withAnimation(.easeInOut(duration: 0.35)) {
                palette = .fallback
            }
            return
        }

        if let extracted = await ArtworkPaletteExtractor.palette(for: artworkURL) {
            withAnimation(.easeInOut(duration: 0.45)) {
                palette = extracted
            }
        }
    }

    private func handleFavoriteActionStateChange(_ state: FavoriteActionState) {
        favoriteNoticeDismissTask?.cancel()
        favoriteNoticeDismissTask = nil

        guard state.notice(matching: displayNowPlaying) != nil else { return }
        favoriteNoticeDismissTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 2_000_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeInOut(duration: 0.2)) {
                favoriteActionStore.clear()
            }
        }
    }
}
#endif

private struct PadNowPlayingTopBar: View {
    let favoriteStatus: NowPlayingFavoriteStatus
    let favoriteActionLoading: Bool
    let favoriteActionNotice: FavoriteActionNotice?
    @Binding var lyricsFollowMode: Bool
    @Binding var selectedTab: PadNowPlayingTab
    let statusBannerText: String?
    let onFavorite: () -> Void
    let onClose: () -> Void
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ZStack(alignment: .center) {
                HStack(spacing: 12) {
                    HStack(spacing: 10) {
                        HStack(spacing: 7) {
                            Circle()
                                .fill(SonicTheme.amberAccent)
                                .frame(width: 6, height: 6)
                            Text("NOW PLAYING")
                                .font(.system(size: 12, weight: .semibold))
                                .tracking(1.2)
                                .foregroundStyle(.white.opacity(0.68))
                        }

                        if let statusBannerText {
                            PlaybackStatusBanner(text: statusBannerText)
                        }
                    }

                    Spacer(minLength: 16)

                    HStack(spacing: 12) {
                        Button(action: {
                            withAnimation(.easeInOut(duration: 0.16)) {
                                lyricsFollowMode.toggle()
                            }
                        }) {
                            Label(lyricsFollowMode ? "跟随播放" : "自由浏览", systemImage: lyricsFollowMode ? "dot.radiowaves.left.and.right" : "hand.draw")
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(lyricsFollowMode ? SonicTheme.amberAccent : .white.opacity(0.86))
                                .padding(.horizontal, 14)
                                .padding(.vertical, 9)
                                .background(
                                    Color.white.opacity(0.10),
                                    in: Capsule()
                                )
                                .overlay(
                                    Capsule()
                                        .stroke(
                                            Color.white.opacity(0.14),
                                            lineWidth: 0.8
                                        )
                                )
                        }
                        .buttonStyle(.plain)

                        NowPlayingFavoriteButton(
                            status: favoriteStatus,
                            isLoading: favoriteActionLoading,
                            action: onFavorite
                        )

                        Button(action: onClose) {
                            Image(systemName: "xmark")
                                .font(.system(size: 16, weight: .bold))
                                .foregroundStyle(.white.opacity(0.92))
                                .frame(width: 40, height: 40)
                                .background {
                                    if performanceModeEnabled {
                                        Circle()
                                            .fill(Color.white.opacity(0.12))
                                    } else {
                                        Circle()
                                            .fill(.ultraThinMaterial)
                                    }
                                }
                                .overlay(
                                    Circle()
                                        .stroke(Color.white.opacity(0.16), lineWidth: 0.8)
                                )
                        }
                        .buttonStyle(.plain)
                    }
                }

                HStack(spacing: 4) {
                    ForEach(PadNowPlayingTab.allCases, id: \.self) { tab in
                        let isSelected = selectedTab == tab
                        Button {
                            withAnimation(performanceModeEnabled ? nil : .easeInOut(duration: 0.16)) {
                                selectedTab = tab
                            }
                        } label: {
                            Text(tab.rawValue)
                                .font(.system(size: 13.5, weight: isSelected ? .semibold : .medium))
                                .foregroundStyle(isSelected ? SonicTheme.amberAccent : .white.opacity(0.76))
                                .padding(.horizontal, 16)
                                .padding(.vertical, 6)
                                .background {
                                    if isSelected {
                                        Capsule()
                                            .fill(SonicTheme.amberAccent.opacity(0.18))
                                            .overlay(
                                                Capsule()
                                                    .stroke(SonicTheme.amberAccent.opacity(0.32), lineWidth: 0.8)
                                            )
                                    }
                                }
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(3)
                .background(Color.white.opacity(0.08), in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.white.opacity(0.12), lineWidth: 0.8)
                )
            }

            if let favoriteActionNotice {
                FavoriteActionNoticeBanner(notice: favoriteActionNotice)
                    .padding(.leading, 2)
                    .transition(.move(edge: .top).combined(with: .opacity))
            } else if favoriteActionLoading {
                PlaybackStatusBanner(text: "收藏处理中")
            }
        }
    }
}

private struct PadNowPlayingArtworkColumn: View {
    let nowPlaying: NowPlaying
    let insightTeaser: String?
    let favoriteStatusTagText: String?
    let favoriteStatusTagTone: NowPlayingArtworkStatusTagTone?
    var artistEnabled: Bool = false
    var onOpenArtist: ((String) -> Void)? = nil
    var onOpenAlbum: ((Int64) -> Void)? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            NowPlayingArtwork(
                artworkURL: nowPlaying.artwork,
                fallbackTitle: nowPlaying.displayAlbumTitle ?? nowPlaying.track,
                badgeText: nowPlaying.sampleRateDisplayText,
                genreText: nowPlaying.genre,
                statusTagText: favoriteStatusTagText,
                statusTagTone: favoriteStatusTagTone
            )
                .frame(maxWidth: .infinity, alignment: .leading)

            VStack(alignment: .leading, spacing: 8) {
                Text(nowPlaying.track)
                    .font(.system(size: 32, weight: .bold, design: .serif))
                    .foregroundStyle(.white)
                    .lineLimit(3)

                ClickableArtistAlbumLine(
                    artist: nowPlaying.artist,
                    album: nowPlaying.displayAlbumTitle,
                    albumID: nowPlaying.albumID,
                    font: .system(size: 17, weight: .medium),
                    artistColor: .white.opacity(0.78),
                    albumLinkColor: SonicTheme.primary,
                    lineLimit: 2,
                    artistEnabled: artistEnabled,
                    onOpenArtist: onOpenArtist,
                    onOpenAlbum: onOpenAlbum
                )

                DiscTrackBadgeRow(discNumber: nowPlaying.discNumber, trackNumber: nowPlaying.trackNumber)
            }
            .padding(.top, 0)

            VStack(alignment: .leading, spacing: 8) {
                Text("沉浸模式")
                    .font(.headline)
                    .foregroundStyle(.white.opacity(0.9))
                Text(insightTeaser ?? "专注当前播放，把封面、歌词和音眸洞察放到同一块大画布里。")
                    .font(.subheadline)
                    .foregroundStyle(.white.opacity(0.56))
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.top, 14)
        }
    }
}

private struct PadNowPlayingContentColumn: View {
    @ObservedObject var viewModel: PlayerViewModel
    let selectedTab: PadNowPlayingTab
    @Binding var lyricsFollowMode: Bool
    let performanceModeEnabled: Bool

    var body: some View {
        Group {
            if selectedTab == .lyrics {
                NowPlayingLyricsPanel(
                    lines: viewModel.lyricLines,
                    currentLineID: viewModel.currentLineID,
                    highlightedIndex: viewModel.currentLineIndex,
                    followMode: $lyricsFollowMode,
                    style: .immersiveMain,
                    timelineAnchor: viewModel.lyricTimelineAnchor,
                    isLoading: viewModel.isLoadingLyrics,
                    onUserScroll: {
                        guard lyricsFollowMode else { return }
                        lyricsFollowMode = false
                    }
                )
                .frame(maxWidth: .infinity, minHeight: 560)
                .frame(maxHeight: .infinity, alignment: .center)
            } else {
                PadNowPlayingInsightPanel(items: viewModel.insights)
                    .frame(maxHeight: .infinity, alignment: .top)
            }
        }
        .padding(.horizontal, 4)
        .padding(.top, 2)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: selectedTab == .lyrics ? .center : .top)
    }
}

private struct PadNowPlayingInsightPanel: View {
    let items: [Insight]

    var body: some View {
        ImmersiveInsightVersionPanel(
            items: items,
            style: .immersive,
            isCompact: false,
            horizontalPadding: 12,
            verticalPadding: 16
        )
    }
}

/// 隔离高频 `currentTime` 订阅，避免 Pad 播放页全量重建。
private struct PadNowPlayingLiveProgressSection: View {
    let progressState: PlayerProgressState
    let duration: TimeInterval

    private var progress: Double {
        guard duration > 0 else { return 0 }
        return min(max(progressState.currentTime / duration, 0), 1)
    }

    var body: some View {
        PadNowPlayingProgressSection(
            currentTime: progressState.currentTime,
            duration: duration,
            progress: progress
        )
    }
}

private struct PadNowPlayingProgressSection: View {
    let currentTime: TimeInterval
    let duration: TimeInterval
    let progress: Double

    var body: some View {
        VStack(spacing: 8) {
            HStack {
                Text(formatTime(currentTime))
                Spacer()
                Text(formatTime(duration))
            }
            .font(.system(size: 13, weight: .semibold, design: .monospaced))
            .foregroundStyle(.white.opacity(0.82))

            ProgressBarView(progress: progress)
                .frame(height: 5)
        }
        .padding(.horizontal, 2)
        .padding(.vertical, 4)
    }

    private func formatTime(_ seconds: TimeInterval) -> String {
        let total = max(Int(seconds), 0)
        return String(format: "%02d:%02d", total / 60, total % 60)
    }
}
