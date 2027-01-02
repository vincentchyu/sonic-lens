import SwiftUI

#if os(iOS)
private enum PhoneNowPlayingTab: String, CaseIterable {
    case lyrics = "歌词"
    case insights = "音眸"
}

private enum PhoneImmersiveMode {
    case artworkFocused
    case lyricsFocused
}

struct PhoneNowPlayingView: View {
    @EnvironmentObject private var store: AppStore
    @Environment(FavoriteActionStore.self) private var favoriteActionStore
    @Environment(PlaybackStore.self) private var playbackStore
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @StateObject private var viewModel = PlayerViewModel()
    @State private var palette: LiquidPalette = .fallback
    @State private var lastArtworkURL: String?
    @State private var selectedTab: PhoneNowPlayingTab = .lyrics
    @State private var immersiveMode: PhoneImmersiveMode = .artworkFocused
    @State private var lyricsFollowMode = true
    @State private var lyricsScrollRequestToken = 0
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
            ZStack {
                liquidBackground
                content(geo: geo)
            }
            .overlay(alignment: .bottom) {
                progressDock(bottomInset: max(geo.safeAreaInsets.bottom, 8))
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
            animate = !performanceModeEnabled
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
            withAnimation(.interactiveSpring(response: 0.34, dampingFraction: 0.86)) {
                immersiveMode = .artworkFocused
                lyricsFollowMode = true
            }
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

    private var favoriteStatusTagTone: NowPlayingArtworkStatusTagTone {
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
            return .neutral
        }
    }

    private var liquidBackground: some View {
        NowPlayingLiquidBackground(
            palette: palette,
            animate: .constant(animate && scenePhase == .active),
            isWindowFullscreen: false
        )
    }

    @ViewBuilder
    private func content(geo: GeometryProxy) -> some View {
        let current = displayNowPlaying
        let topInset: CGFloat = 25
        let progressDockHeight = max(geo.safeAreaInsets.bottom, 8) + 46
        let expandedLyricsHeight = max(geo.size.height - topInset - 220 - progressDockHeight, 360)

        VStack(spacing: 18) {
            PhoneNowPlayingTopBar(
                statusBannerText: viewModel.playbackState.bannerText,
                favoriteActionLoading: favoriteActionLoading,
                favoriteActionNotice: favoriteActionNotice
            )
                .padding(.top, topInset)

            if immersiveMode == .artworkFocused {
                ScrollView(.vertical, showsIndicators: false) {
                    VStack(spacing: 18) {
                        artworkSection(current: current)
                        metadataSection(current: current)
                        tabPicker
                        tabPanel(
                            lyricsHeight: 430,
                            lyricsInteractive: false,
                            lyricsBottomInset: 24
                        )
                        .environment(\.sonicPerformanceModeEnabled, performanceModeEnabled)
                    }
                    .padding(.horizontal, 20)
                    .padding(.bottom, 28 + progressDockHeight)
                }
            } else {
                VStack(spacing: 16) {
                    compactArtworkHeader(current: current)
                    tabPicker
                    tabPanel(
                        lyricsHeight: expandedLyricsHeight,
                        lyricsInteractive: true,
                        lyricsBottomInset: progressDockHeight + 18
                    )
                    .environment(\.sonicPerformanceModeEnabled, performanceModeEnabled)
                }
                .padding(.horizontal, 20)
                .padding(.bottom, 8)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            }
        }
        .padding(.horizontal, 16)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
    }

    @ViewBuilder
    private func artworkSection(current: NowPlaying) -> some View {
        NowPlayingArtwork(
            artworkURL: current.artwork,
            fallbackTitle: current.album ?? current.track,
            badgeText: current.sampleRateDisplayText,
            genreText: current.genre,
            statusTagText: favoriteStatusTagText,
            statusTagTone: favoriteStatusTagText == nil ? nil : favoriteStatusTagTone
        )
            .frame(maxWidth: 286)
            .contentShape(Rectangle())
            .highPriorityGesture(dismissGesture)
            .onTapGesture {
                withAnimation(.interactiveSpring(response: 0.34, dampingFraction: 0.86)) {
                    immersiveMode = .artworkFocused
                }
            }
    }

    @ViewBuilder
    private func compactArtworkHeader(current: NowPlaying) -> some View {
        Button {
            withAnimation(.interactiveSpring(response: 0.34, dampingFraction: 0.86)) {
                immersiveMode = .artworkFocused
            }
        } label: {
            HStack(spacing: 12) {
                compactArtworkThumbnail(
                    urlString: current.artwork,
                    fallbackTitle: current.album ?? current.track
                )

                VStack(alignment: .leading, spacing: 3) {
                    Text(current.track)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(.white)
                        .lineLimit(1)

                    Text("点击封面回到完整专辑区")
                        .font(.caption)
                        .foregroundStyle(.white.opacity(0.66))
                        .lineLimit(1)
                }

                Spacer(minLength: 8)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .background {
                if performanceModeEnabled {
                    RoundedRectangle(cornerRadius: 16, style: .continuous)
                        .fill(SonicTheme.card.opacity(0.92))
                } else {
                    RoundedRectangle(cornerRadius: 16, style: .continuous)
                        .fill(.ultraThinMaterial)
                }
            }
            .overlay(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .stroke(.white.opacity(0.14), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private func compactArtworkThumbnail(urlString: String?, fallbackTitle: String?) -> some View {
        ArtworkSquareView(
            artworkURL: urlString,
            fallbackTitle: fallbackTitle,
            size: 56,
            cornerRadius: 12,
            style: .vivid
        )
        .frame(width: 56, height: 56)
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(.white.opacity(0.16), lineWidth: 1)
        )
    }

    @ViewBuilder
    private func metadataSection(current: NowPlaying) -> some View {
        VStack(alignment: .center, spacing: 8) {
            ZStack(alignment: .trailing) {
                Text(current.track)
                    .font(.system(size: 28, weight: .bold, design: .rounded))
                    .foregroundStyle(.white)
                    .multilineTextAlignment(.center)
                    .lineLimit(1) // 强制只显示一行，不换行
                    .minimumScaleFactor(0.6) //文字放不下时，最小可以缩到原字号的 60%
                    .allowsTightening(true) // 系统会先稍微压紧字符间距，还是不够才继续缩小
                    .frame(maxWidth: .infinity, alignment: .center)
                    .padding(.horizontal, 56)

                NowPlayingFavoriteButton(
                    status: favoriteStatus,
                    isLoading: favoriteActionLoading,
                    action: toggleFavorite
                )
            }

            ClickableArtistAlbumLine(
                artist: current.artist,
                album: current.displayAlbumTitle ?? current.album,
                albumID: current.albumID,
                font: .subheadline.weight(.medium),
                artistColor: Color.white.opacity(0.74),
                albumLinkColor: SonicTheme.primary,
                lineLimit: 2,
                centered: true,
                artistEnabled: resolvedArtistName != nil,
                onOpenArtist: { _ in
                    guard let targetName = resolvedArtistName else { return }
                    onOpenArtist?(targetName)
                },
                onOpenAlbum: onOpenAlbum
            )

            DiscTrackBadgeRow(discNumber: current.discNumber, trackNumber: current.trackNumber)

            if let insightTeaser = viewModel.insights.primaryInsight?.teaserText, !insightTeaser.isEmpty {
                Text(insightTeaser)
                    .font(.footnote)
                    .foregroundStyle(Color.white.opacity(0.7))
                    .lineLimit(2)
                    .multilineTextAlignment(.center)
            }
        }
        .frame(maxWidth: .infinity)
    }

    private var tabPicker: some View {
        Picker("", selection: $selectedTab) {
            ForEach(PhoneNowPlayingTab.allCases, id: \.self) { tab in
                Text(tab.rawValue).tag(tab)
            }
        }
        .pickerStyle(.segmented)
        .padding(.horizontal, 2)
    }

    @ViewBuilder
    private func tabPanel(
        lyricsHeight: CGFloat,
        lyricsInteractive: Bool,
        lyricsBottomInset: CGFloat
    ) -> some View {
        if selectedTab == .lyrics {
            if lyricsInteractive {
                ZStack(alignment: .topTrailing) {
                    NowPlayingLyricsPanel(
                        lines: viewModel.lyricLines,
                        currentLineID: viewModel.currentLineID,
                        highlightedIndex: viewModel.currentLineIndex,
                        followMode: $lyricsFollowMode,
                        style: .immersivePhone,
                        timelineAnchor: viewModel.lyricTimelineAnchor,
                        isLoading: viewModel.isLoadingLyrics,
                        scrollRequestToken: lyricsScrollRequestToken,
                        scrollEnabled: true,
                        viewportHeight: lyricsHeight,
                        bottomContentInset: lyricsBottomInset,
                        onUserScroll: {
                            guard lyricsFollowMode else { return }
                            lyricsFollowMode = false
                        }
                    )
                    .frame(maxWidth: .infinity)
                    .frame(height: lyricsHeight, alignment: .top)

                    if !lyricsFollowMode {
                        Button {
                            withAnimation(.spring(response: 0.42, dampingFraction: 0.85)) {
                                lyricsFollowMode = true
                                lyricsScrollRequestToken += 1
                            }
                        } label: {
                            Label("回到当前行", systemImage: "dot.radiowaves.left.and.right")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.white)
                                .padding(.horizontal, 12)
                                .padding(.vertical, 8)
                                .sonicLiquidGlassCapsule(
                                    tint: .blue,
                                    isActive: true,
                                    performanceModeEnabled: performanceModeEnabled
                                )
                        }
                        .buttonStyle(.plain)
                        .padding(.top, 12)
                        .padding(.trailing, 12)
                    }
                }
            } else {
                PhoneLyricsPreviewPanel(
                    lines: viewModel.lyricLines,
                    currentLineID: viewModel.currentLineID,
                    highlightedIndex: viewModel.currentLineIndex,
                    isLoading: viewModel.isLoadingLyrics,
                    onExpand: {
                        withAnimation(.interactiveSpring(response: 0.34, dampingFraction: 0.86)) {
                            immersiveMode = .lyricsFocused
                        }
                    }
                )
            }
        } else {
            PhoneNowPlayingInsightPanel(items: viewModel.insights)
                .frame(minHeight: max(lyricsHeight, 320))
        }
    }

    private func progressDock(bottomInset: CGFloat) -> some View {
        PhoneNowPlayingLiveProgressDock(
            progressState: viewModel.progressState,
            duration: displayNowPlaying.duration ?? 0,
            bottomInset: bottomInset
        )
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

    private var dismissGesture: some Gesture {
        DragGesture(minimumDistance: 12, coordinateSpace: .global)
            .onEnded { value in
                let translation = value.translation.height
                let predicted = value.predictedEndTranslation.height
                guard translation > 120 || predicted > 180 else { return }
                onClose()
            }
    }
}

/// 隔离高频 `currentTime` 订阅，仅重绘底部进度条停靠区。
private struct PhoneNowPlayingLiveProgressDock: View {
    let progressState: PlayerProgressState
    let duration: Int
    let bottomInset: CGFloat

    var body: some View {
        PlayerProgressBar(
            currentTime: progressState.currentTime,
            duration: duration
        )
        .padding(.horizontal, 20)
        .padding(.top, 8)
        .padding(.bottom, bottomInset)
        .background(
            LinearGradient(
                colors: [.clear, .black.opacity(0.28)],
                startPoint: .top,
                endPoint: .bottom
            )
            .allowsHitTesting(false)
        )
    }
}

private struct PhoneNowPlayingTopBar: View {
    let statusBannerText: String?
    let favoriteActionLoading: Bool
    let favoriteActionNotice: FavoriteActionNotice?

    var body: some View {
        VStack(spacing: 8) {
            HStack {
                Spacer(minLength: 0)

                HStack(spacing: 10) {
                    Text("正在播放")
                        .font(.headline.weight(.semibold))
                        .foregroundStyle(.white)

                    if let statusBannerText {
                        PlaybackStatusBanner(text: statusBannerText)
                    }
                }

                Spacer(minLength: 0)
            }

            if let favoriteActionNotice {
                FavoriteActionNoticeBanner(notice: favoriteActionNotice)
            } else if favoriteActionLoading {
                PlaybackStatusBanner(text: "收藏处理中")
            }
        }
        .frame(maxWidth: .infinity)
    }
}

private struct PhoneNowPlayingInsightPanel: View {
    let items: [Insight]

    var body: some View {
        ImmersiveInsightVersionPanel(
            items: items,
            style: .phoneImmersive,
            isCompact: true,
            horizontalPadding: 4,
            verticalPadding: 8
        )
        .frame(maxWidth: .infinity, minHeight: 320, alignment: .top)
    }
}

private struct PhoneLyricsPreviewPanel: View {
    let lines: [LyricLine]
    let currentLineID: UUID?
    let highlightedIndex: Int?
    var isLoading: Bool = false
    let onExpand: () -> Void

    private let previewLineLimit = 6

    private var previewLines: [LyricLine] {
        let normalized = lines.filter { !$0.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
        guard !normalized.isEmpty else { return [] }

        if let currentLineID,
           let highlightedIndex {
            let normalizedIndex = normalized.firstIndex(where: { $0.id == currentLineID }) ?? highlightedIndex
            let leadingContext = 1
            let start = min(max(normalizedIndex - leadingContext, 0), max(normalized.count - previewLineLimit, 0))
            let end = min(start + previewLineLimit, normalized.count)
            return Array(normalized[start..<end])
        }

        return Array(normalized.prefix(previewLineLimit))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text("歌词预览")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.white.opacity(0.58))
                    .tracking(1.2)

                Spacer()

                Image(systemName: "arrow.up.left.and.arrow.down.right")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(.white.opacity(0.45))
            }

            if previewLines.isEmpty {
                if isLoading {
                    HStack(spacing: 8) {
                        ProgressView()
                            .controlSize(.small)
                            .tint(.white.opacity(0.75))
                        Text("正在加载歌词…")
                            .font(.system(size: 17, weight: .semibold, design: .rounded))
                            .foregroundStyle(.white.opacity(0.72))
                    }
                    .frame(maxWidth: .infinity, minHeight: 180, alignment: .topLeading)
                } else {
                    Text("暂无歌词")
                        .font(.system(size: 17, weight: .semibold, design: .rounded))
                        .foregroundStyle(.white.opacity(0.72))
                        .frame(maxWidth: .infinity, minHeight: 180, alignment: .topLeading)
                }
            } else {
                VStack(alignment: .leading, spacing: 11) {
                    ForEach(Array(previewLines.enumerated()), id: \.element.id) { item in
                        let style = previewTypography(for: item.element)
                        VStack(alignment: .leading, spacing: 3) {
                            Text(item.element.text)
                                .font(.system(size: style.size, weight: style.weight, design: .rounded))
                                .tracking(style.tracking)
                                .multilineTextAlignment(.leading)
                                .foregroundStyle(.white.opacity(style.opacity))

                            if let secondaryText = item.element.secondaryText, !secondaryText.isEmpty {
                                Text(secondaryText)
                                    .font(.system(size: max(12, style.size - 4), weight: .medium, design: .rounded))
                                    .multilineTextAlignment(.leading)
                                    .foregroundStyle(.white.opacity(style.opacity * 0.72))
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
                .frame(maxWidth: .infinity, minHeight: 180, alignment: .topLeading)
            }
        }
        .padding(.horizontal, 12)
        .padding(.top, 2)
        .contentShape(Rectangle())
        .onTapGesture(perform: onExpand)
    }

    private func previewTypography(for line: LyricLine) -> (size: CGFloat, weight: Font.Weight, opacity: Double, tracking: CGFloat) {
        if line.isSectionLabel {
            return (11, .semibold, 0.42, 2.4)
        }

        if line.id == currentLineID {
            return (21, .bold, 1.0, 0)
        }

        return (16, .semibold, 0.52, 0)
    }
}
#endif
