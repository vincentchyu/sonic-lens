import SwiftUI
import NukeUI
#if os(macOS)
import AppKit
#elseif os(iOS)
import UIKit
#endif

enum MacNowPlayingTab: String, CaseIterable {
    case lyrics = "歌词"
    case insights = "音眸"
}

private struct NowPlayingStageTransitionKey: Equatable {
    let stageMode: MacNowPlayingStageMode
}

struct MacNowPlayingInsightActionState: Equatable {
    let generationState: InsightGenerationState
    let statusMessage: String?
    let activeModelLabel: String?
    let isEnabled: Bool
    let activeJob: InsightAnalysisJob?

    init(
        generationState: InsightGenerationState,
        statusMessage: String?,
        activeModelLabel: String?,
        isEnabled: Bool,
        activeJob: InsightAnalysisJob? = nil
    ) {
        self.generationState = generationState
        self.statusMessage = statusMessage
        self.activeModelLabel = activeModelLabel
        self.isEnabled = isEnabled
        self.activeJob = activeJob
    }

    static let idle = MacNowPlayingInsightActionState(
        generationState: .idle,
        statusMessage: nil,
        activeModelLabel: nil,
        isEnabled: false,
        activeJob: nil
    )

    var isBusy: Bool {
        generationState == .loadingModels || generationState == .generating
    }
}

struct NowPlayingView: View {
    @EnvironmentObject private var store: AppStore
    @EnvironmentObject private var insightCoordinator: InsightAnalysisCoordinator
    @Environment(FavoriteActionStore.self) private var favoriteActionStore
    @Environment(PlaybackStore.self) private var playbackStore
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @StateObject private var viewModel = PlayerViewModel()
    @State private var animate = false
    @State private var palette: LiquidPalette = .fallback
    @State private var lastArtworkURL: String?
    @State private var lyricsFollowMode = true
    @State private var isWindowFullscreen = false
    @State private var selectedTab: MacNowPlayingTab = .lyrics
    @State private var isInsightPaneExpanded = false
    @State private var hasManualInsightToggleForCurrentTrack = false
    @State private var hasMountedSideLyrics = false
    @State private var hasMountedPrimaryInsight = false
    @State private var isChromeDimmed = false
    @State private var isTopBarHovered = false
    @State private var topBarHeight: CGFloat = 0
    @State private var favoriteNoticeDismissTask: Task<Void, Never>?
    @State private var playbackControlNotice: String?
    @State private var playbackControlNoticeTask: Task<Void, Never>?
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
            nowPlayingCanvas(geo: geo)
        }
        .background {
            // 将高频 WS 心跳与进度同步隔离在零视觉桥接视图中，避免主画布随 position 心跳整页重绘
            NowPlayingPlaybackSyncBridge(
                fallbackReceivedAt: displayNowPlaying.receivedAt,
                onSyncProgress: { position, positionMs, receivedAt in
                    viewModel.syncProgress(
                        position: position,
                        positionMs: positionMs,
                        receivedAt: receivedAt,
                        isPaused: playbackStore.nowPlaying?.isPaused ?? false
                    )
                },
                onSyncPlayback: { position, positionMs, receivedAt, isPaused in
                    viewModel.syncProgress(
                        position: position,
                        positionMs: positionMs,
                        receivedAt: receivedAt,
                        isPaused: isPaused
                    )
                },
                onDisplayChange: { updated in
                    displayNowPlaying = updated
                },
                onClose: onClose
            )
        }
        .task {
            if let latest = playbackStore.nowPlaying,
               NowPlayingDisplaySnapshot(nowPlaying: latest) != NowPlayingDisplaySnapshot(nowPlaying: displayNowPlaying) {
                displayNowPlaying = latest
            }
            await refreshNowPlaying(forcePaletteRefresh: true)
            await syncMatchingInsightJob(forceRefresh: true, reconcileCoordinator: true)
        }
        .task(id: insightJobTaskToken) {
            await syncMatchingInsightJob(forceRefresh: false, reconcileCoordinator: false)
        }
        .task(id: artistLookupKey) {
            await resolveArtistAvailability()
        }
        .onChange(of: trackIdentity) { _, _ in
            hasManualInsightToggleForCurrentTrack = false
            isInsightPaneExpanded = false
            hasMountedSideLyrics = false
            hasMountedPrimaryInsight = false
            isChromeDimmed = false
            Task {
                await refreshNowPlaying(forcePaletteRefresh: true)
                await syncMatchingInsightJob(forceRefresh: true, reconcileCoordinator: true)
            }
        }
        .onChange(of: viewModel.selectedAIPlatform) { _, newValue in
            guard viewModel.isModelPickerPresented,
                  let server = store.currentServer,
                  !newValue.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
                return
            }
            Task {
                try? await viewModel.selectAIPlatform(newValue, using: server)
            }
        }
        .onChange(of: selectedTab) { _, tab in
            if tab == .insights {
                hasMountedSideLyrics = true
                hasMountedPrimaryInsight = true
            }
        }
        .onChange(of: viewModel.insights) { _, insights in
            guard !hasManualInsightToggleForCurrentTrack else { return }
            isInsightPaneExpanded = !insights.isEmpty
        }
        .onChange(of: displayNowPlaying.artwork) { _, artwork in
            Task { await updatePalette(for: artwork) }
        }
        .onChange(of: favoriteActionStore.state) { _, state in
            handleFavoriteActionStateChange(state)
        }
        .onChange(of: isWindowFullscreen) { _, fullscreen in
            if !fullscreen {
                isChromeDimmed = false
            }
        }
        .onChange(of: performanceModeEnabled) { _, enabled in
            if enabled {
                isChromeDimmed = false
            }
        }
        .onDisappear {
            animate = false
            viewModel.stopProgress()
            favoriteNoticeDismissTask?.cancel()
            favoriteNoticeDismissTask = nil
            playbackControlNoticeTask?.cancel()
            playbackControlNoticeTask = nil
        }
        .onAppear {
            animate = true
            refreshFullscreenState()
        }
        .modifier(FullscreenStateObserver(onChange: refreshFullscreenState))
        .modifier(
            QuietChromeActivityObserver(
                isEnabled: isWindowFullscreen && !performanceModeEnabled,
                isPaused: isTopBarHovered || favoriteActionLoading || favoriteActionNotice != nil || viewModel.playbackState.bannerText != nil || viewModel.isModelPickerPresented,
                isChromeDimmed: $isChromeDimmed
            )
        )
        .sheet(isPresented: modelPickerPresentedBinding) {
            InsightModelPickerContent(
                subjectLabel: "曲目",
                selectedAIPlatform: $viewModel.selectedAIPlatform,
                selectedAIModel: $viewModel.selectedAIModel,
                availableAIPlatforms: viewModel.availableAIPlatforms,
                availableAIModels: viewModel.availableAIModels,
                isConfirmDisabled: isModelPickerConfirmDisabled,
                onCancel: { viewModel.dismissModelPicker() },
                onConfirm: { confirmInsightGeneration() }
            )
            .padding(22)
            .frame(width: 380)
            .preferredColorScheme(.dark)
        }
        .background(
            Group {
                Button("") { onClose() }.keyboardShortcut("j", modifiers: .command)
                Button("") { onClose() }.keyboardShortcut(.escape, modifiers: [])
                Button("") { toggleInsightShortcut() }.keyboardShortcut("i", modifiers: .command)
            }
            .opacity(0)
            .allowsHitTesting(false)
        )
    }

    private func toggleInsightShortcut() {
        if isWindowFullscreen || lastKnownWideCanvas {
            withAnimation(performanceModeEnabled ? nil : .easeInOut(duration: 0.22)) {
                hasManualInsightToggleForCurrentTrack = true
                isInsightPaneExpanded.toggle()
            }
        } else {
            withAnimation(performanceModeEnabled ? nil : .easeOut(duration: 0.16)) {
                selectedTab = selectedTab == .lyrics ? .insights : .lyrics
            }
        }
    }

    private var lastKnownWideCanvas: Bool {
        #if os(macOS)
        let width = (NSApp.keyWindow ?? NSApp.mainWindow)?.frame.width ?? 0
        return width >= MacNowPlayingLayoutMetrics.wideCanvasThreshold
        #else
        return false
        #endif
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

    private var activeTrackSnapshot: Track {
        PlayerViewModel.trackSnapshot(from: displayNowPlaying)
    }

    private var matchingInsightJob: InsightAnalysisJob? {
        guard let activeJob = insightCoordinator.activeJob,
              activeJob.matches(track: activeTrackSnapshot) else {
            return nil
        }
        return activeJob
    }

    private var insightJobTaskToken: String {
        guard let job = matchingInsightJob else { return "none::\(trackIdentity)" }
        return "\(trackIdentity)::\(job.progressSyncToken)"
    }

    private var insightActionState: MacNowPlayingInsightActionState {
        MacNowPlayingInsightActionState(
            generationState: viewModel.insightGenerationState,
            statusMessage: viewModel.generationStatusMessage,
            activeModelLabel: viewModel.activeInsightModelLabel,
            isEnabled: store.currentServer != nil,
            activeJob: viewModel.activeInsightJob
        )
    }

    private var modelPickerPresentedBinding: Binding<Bool> {
        Binding(
            get: { viewModel.isModelPickerPresented },
            set: { presented in
                if !presented {
                    viewModel.dismissModelPicker()
                } else {
                    viewModel.isModelPickerPresented = true
                }
            }
        )
    }

    private var isModelPickerConfirmDisabled: Bool {
        viewModel.selectedAIPlatform.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || viewModel.availableAIModels.isEmpty
            || viewModel.insightGenerationState == .loadingModels
            || viewModel.insightGenerationState == .generating
            || viewModel.selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private func triggerInsightGeneration() {
        guard let server = store.currentServer else { return }
        isChromeDimmed = false
        Task {
            await viewModel.beginInsightGeneration(using: server)
        }
    }

    private func confirmInsightGeneration() {
        guard let server = store.currentServer else { return }
        let snapshot = displayNowPlaying
        Task {
            await viewModel.confirmInsightGeneration(
                using: server,
                coordinator: insightCoordinator,
                nowPlaying: snapshot
            )
        }
    }

    private func syncMatchingInsightJob(forceRefresh: Bool, reconcileCoordinator: Bool) async {
        guard let server = store.currentServer else { return }
        await viewModel.syncInsightJob(
            insightCoordinator.activeJob,
            using: server,
            nowPlaying: displayNowPlaying,
            coordinator: insightCoordinator,
            forceRefresh: forceRefresh
        )
        if reconcileCoordinator {
            await insightCoordinator.reconcileIfNeeded(using: server)
        }
    }

    private var duration: TimeInterval {
        TimeInterval(displayNowPlaying.duration ?? 0)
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

    private func refreshNowPlaying(forcePaletteRefresh: Bool) async {
        guard let server = store.currentServer else { return }
        let active = displayNowPlaying

        viewModel.startProgress(
            position: active.position,
            positionMs: active.positionMs,
            receivedAt: active.receivedAt,
            isPaused: active.isPaused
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

    private func refreshFullscreenState() {
        #if os(macOS)
        let window = NSApp.keyWindow ?? NSApp.mainWindow
        isWindowFullscreen = window?.styleMask.contains(.fullScreen) ?? false
        #else
        isWindowFullscreen = false
        #endif
    }

    private func togglePlaybackFromTopBar() {
        isChromeDimmed = false
        Task { @MainActor in
            let outcome = await store.controlPlayback(action: .togglePlayPause)
            if case .failed(let message) = outcome {
                playbackControlNoticeTask?.cancel()
                withAnimation(.easeInOut(duration: 0.2)) {
                    playbackControlNotice = message
                }
                playbackControlNoticeTask = Task { @MainActor in
                    try? await Task.sleep(nanoseconds: 2_800_000_000)
                    guard !Task.isCancelled else { return }
                    withAnimation(.easeInOut(duration: 0.2)) {
                        playbackControlNotice = nil
                    }
                }
            }
        }
    }

    private func handleFavoriteActionStateChange(_ state: FavoriteActionState) {
        favoriteNoticeDismissTask?.cancel()
        favoriteNoticeDismissTask = nil

        guard state.notice(matching: displayNowPlaying) != nil else { return }
        favoriteNoticeDismissTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 3_500_000_000)
            guard !Task.isCancelled else { return }
            withAnimation(.easeInOut(duration: 0.2)) {
                favoriteActionStore.clear()
            }
        }
    }

    private func adaptivePanelViewportHeight(
        for windowHeight: CGFloat,
        topPadding: CGFloat,
        bottomPadding: CGFloat
    ) -> CGFloat {
        let topSpacing: CGFloat = 22
        let reservedHeight = topBarHeight + topSpacing + topPadding + bottomPadding
        return max(0, windowHeight - reservedHeight)
    }

    @ViewBuilder
    private func nowPlayingCanvas(geo: GeometryProxy) -> some View {
        let hasLyrics = !viewModel.lyricLines.isEmpty || viewModel.isLoadingLyrics
        let hasInsights = !viewModel.insights.isEmpty
        let metrics = MacNowPlayingLayoutMetrics.resolve(
            canvasSize: geo.size,
            isWindowFullscreen: isWindowFullscreen,
            hasLyrics: hasLyrics,
            hasInsights: hasInsights,
            isInsightPaneExpanded: isInsightPaneExpanded
        )
        let showsArtworkColumn = !(metrics.stageMode == .compactDual && selectedTab == .insights)
        let overlayProgressClearance: CGFloat = showsArtworkColumn ? 0 : 34
        let effectiveBottomPadding = metrics.bottomPadding + overlayProgressClearance
        let panelViewportHeight = adaptivePanelViewportHeight(
            for: geo.size.height,
            topPadding: metrics.topPadding,
            bottomPadding: effectiveBottomPadding
        )

        ZStack {
            NowPlayingLiquidBackground(
                palette: palette,
                animate: .constant(animate && scenePhase == .active),
                isWindowFullscreen: isWindowFullscreen
            )

            nowPlayingMainContent(
                displayNowPlaying: displayNowPlaying,
                metrics: metrics,
                hasLyrics: hasLyrics,
                hasInsights: hasInsights,
                showsArtworkColumn: showsArtworkColumn,
                panelViewportHeight: panelViewportHeight,
                bottomPaddingOverride: effectiveBottomPadding
            )

            if !showsArtworkColumn {
                nowPlayingProgressOverlay
                    .transition(.opacity)
            }
        }
        .clipped()
    }

    @ViewBuilder
    private func nowPlayingMainContent(
        displayNowPlaying: NowPlaying,
        metrics: MacNowPlayingLayoutMetrics,
        hasLyrics: Bool,
        hasInsights: Bool,
        showsArtworkColumn: Bool,
        panelViewportHeight: CGFloat,
        bottomPaddingOverride: CGFloat? = nil
    ) -> some View {
        let effectiveBottomPadding = bottomPaddingOverride ?? metrics.bottomPadding
        let primaryContentLeadingInset = metrics.lyricsStyle.horizontalPadding
        let showsLyricsInPrimary = metrics.stageMode == .wideTheaterTriple
            || metrics.stageMode == .wideTheaterDual
            || (metrics.stageMode == .compactDual && selectedTab == .lyrics)
        let shouldKeepSideLyricsAlive = metrics.stageMode == .compactDual && (hasMountedSideLyrics || !showsArtworkColumn)
        let shouldKeepPrimaryLyricsAlive = metrics.stageMode != .wideInsightFocus
        let shouldKeepPrimaryInsightAlive = !showsLyricsInPrimary || (metrics.stageMode == .compactDual && hasMountedPrimaryInsight)
        let effectiveChromeDimmed = metrics.allowsQuietChrome
            && isChromeDimmed
            && !performanceModeEnabled
            && !isTopBarHovered
            && !favoriteActionLoading
            && favoriteActionNotice == nil
            && viewModel.playbackState.bannerText == nil
        let stageTransitionKey = NowPlayingStageTransitionKey(
            stageMode: metrics.stageMode
        )

        let tabBinding = Binding<MacNowPlayingTab>(
            get: { selectedTab },
            set: { newValue in
                withAnimation(performanceModeEnabled ? nil : .easeOut(duration: 0.16)) {
                    selectedTab = newValue
                }
            }
        )

        let insightExpandBinding = Binding<Bool>(
            get: { isInsightPaneExpanded },
            set: { newValue in
                withAnimation(performanceModeEnabled ? nil : .easeInOut(duration: 0.24)) {
                    hasManualInsightToggleForCurrentTrack = true
                    isInsightPaneExpanded = newValue
                }
            }
        )

        let stageHeight = metrics.preferredStageMaxHeight.map { min(panelViewportHeight, $0) } ?? panelViewportHeight

        VStack(spacing: 22) {
            NowPlayingTopBar(
                favoriteStatus: favoriteStatus,
                favoriteActionLoading: favoriteActionLoading,
                favoriteActionNotice: favoriteActionNotice,
                lyricsFollowMode: $lyricsFollowMode,
                selectedTab: tabBinding,
                stageMode: metrics.stageMode,
                hasLyrics: hasLyrics,
                hasInsights: hasInsights,
                isGeneratingInsight: insightActionState.generationState == .generating,
                isInsightPaneExpanded: insightExpandBinding,
                hidesLeadingTitle: metrics.hidesLeadingTitle,
                statusBannerText: viewModel.playbackState.bannerText,
                isPaused: viewModel.playbackState.isPaused,
                isPlaybackControlLoading: playbackStore.isPlaybackControlInFlight,
                playbackControlNotice: playbackControlNotice,
                leftColumnWidth: metrics.leftColumnWidth,
                columnSpacing: metrics.columnSpacing,
                primaryContentLeadingInset: primaryContentLeadingInset,
                onTogglePlayPause: togglePlaybackFromTopBar,
                onFavorite: {
                    Task {
                        await store.favoriteActiveNowPlaying()
                    }
                },
                onClose: onClose
            )
            .opacity(effectiveChromeDimmed ? 0.18 : 1.0)
            .animation(performanceModeEnabled ? nil : .easeInOut(duration: 0.25), value: effectiveChromeDimmed)
            .onHover { hovering in
                isTopBarHovered = hovering
                if hovering {
                    isChromeDimmed = false
                }
            }
            .frame(maxWidth: metrics.contentMaxWidth, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .center)
            .readHeight {
                if abs(topBarHeight - $0) > 0.5 {
                    topBarHeight = $0
                }
            }

            VStack(spacing: 0) {
                Spacer(minLength: 0)

                HStack(alignment: .top, spacing: metrics.columnSpacing) {
                    // 左侧锚点 / 辅助歌词区 (Anchor / Secondary Slot)：窄窗切换按需懒挂载并保活，避免反复销毁重建
                    ZStack(alignment: .topLeading) {
                        if metrics.stageMode == .compactDual || showsArtworkColumn {
                            NowPlayingLeftPanel(
                                nowPlaying: displayNowPlaying,
                                artworkSize: metrics.artworkSize,
                                artworkCornerRadius: metrics.artworkCornerRadius,
                                titleFontSize: metrics.stageMode == .wideTheaterDual ? 32 : 28,
                                subtitleFontSize: metrics.stageMode == .wideTheaterDual ? 17 : 15,
                                favoriteStatusTagText: favoriteStatusTagText,
                                favoriteStatusTagTone: favoriteStatusTagTone,
                                progressState: viewModel.progressState,
                                duration: duration,
                                compactInsightHint: metrics.stageMode == .compactDual ? viewModel.insights.primaryInsight?.teaserText : nil,
                                onTapInsightHint: {
                                    withAnimation(performanceModeEnabled ? nil : .easeOut(duration: 0.16)) {
                                        selectedTab = .insights
                                    }
                                },
                                availableHeight: stageHeight,
                                verticallyCentered: false,
                                artistEnabled: resolvedArtistName != nil,
                                onOpenArtist: { _ in
                                    guard let targetName = resolvedArtistName else { return }
                                    onOpenArtist?(targetName)
                                },
                                onOpenAlbum: onOpenAlbum
                            )
                            .opacity(showsArtworkColumn ? 1 : 0)
                            .allowsHitTesting(showsArtworkColumn)
                            .zIndex(showsArtworkColumn ? 1 : 0)
                            .accessibilityIdentifier(UIAccessibilityID.nowPlayingArtworkColumn)
                        }

                        if shouldKeepSideLyricsAlive {
                            NowPlayingSideLyricsPanel(
                                lines: viewModel.lyricLines,
                                currentLineID: viewModel.currentLineID,
                                highlightedIndex: viewModel.currentLineIndex,
                                followMode: $lyricsFollowMode,
                                timelineAnchor: viewModel.lyricTimelineAnchor,
                                isLoading: viewModel.isLoadingLyrics,
                                isActiveVisibility: !showsArtworkColumn,
                                trackHeader: displayNowPlaying,
                                onExpandToMain: {
                                    withAnimation(performanceModeEnabled ? nil : .easeOut(duration: 0.16)) {
                                        selectedTab = .lyrics
                                    }
                                }
                            )
                            .padding(.bottom, 4)
                            .opacity(showsArtworkColumn ? 0 : 1)
                            .allowsHitTesting(!showsArtworkColumn)
                            .zIndex(showsArtworkColumn ? 0 : 1)
                        }
                    }
                    .frame(width: metrics.leftColumnWidth, alignment: .topLeading)
                    .frame(height: stageHeight, alignment: .topLeading)

                    if !showsArtworkColumn {
                        Rectangle()
                            .fill(Color.white.opacity(0.10))
                            .frame(width: 1)
                            .padding(.vertical, 6)
                    }

                    // 中央主展示区 (Primary Slot)：歌词与音眸面板按需懒挂载并保活，切换时只做轻量淡切
                    ZStack(alignment: .topLeading) {
                        if shouldKeepPrimaryLyricsAlive {
                            NowPlayingLyricsPanel(
                                lines: viewModel.lyricLines,
                                currentLineID: viewModel.currentLineID,
                                highlightedIndex: viewModel.currentLineIndex,
                                followMode: $lyricsFollowMode,
                                style: metrics.lyricsStyle,
                                timelineAnchor: viewModel.lyricTimelineAnchor,
                                isLoading: viewModel.isLoadingLyrics,
                                viewportHeight: stageHeight,
                                isActiveVisibility: showsLyricsInPrimary,
                                onUserScroll: {
                                    guard lyricsFollowMode else { return }
                                    lyricsFollowMode = false
                                }
                            )
                            .frame(maxWidth: metrics.primaryMaxReadableWidth, maxHeight: .infinity, alignment: .topLeading)
                            .opacity(showsLyricsInPrimary ? 1 : 0)
                            .allowsHitTesting(showsLyricsInPrimary)
                            .zIndex(showsLyricsInPrimary ? 1 : 0)
                            .accessibilityIdentifier(UIAccessibilityID.nowPlayingLyricsColumn)
                        }

                        if shouldKeepPrimaryInsightAlive {
                            MacNowPlayingInsightPanel(
                                items: viewModel.insights,
                                selectedInsightIndex: $viewModel.selectedInsightIndex,
                                insightViewMode: $viewModel.insightViewMode,
                                actionState: insightActionState,
                                isCompactStage: metrics.stageMode == .compactDual,
                                onGenerateInsight: triggerInsightGeneration
                            )
                            .frame(maxWidth: metrics.insightMaxReadableWidth, maxHeight: .infinity, alignment: .topLeading)
                            .opacity(showsLyricsInPrimary ? 0 : 1)
                            .allowsHitTesting(!showsLyricsInPrimary)
                            .zIndex(showsLyricsInPrimary ? 0 : 1)
                            .accessibilityIdentifier(UIAccessibilityID.nowPlayingInsightColumn)
                        }
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)

                    // 宽屏三栏右翼：去框化 1px 竖线分隔 + 编辑部音眸伴读栏
                    if metrics.stageMode == .wideTheaterTriple, let rightWidth = metrics.rightColumnWidth {
                        HStack(alignment: .top, spacing: 20) {
                            Rectangle()
                                .fill(Color.white.opacity(0.10))
                                .frame(width: 1)
                                .padding(.vertical, 6)

                            MacNowPlayingTheaterInsightColumn(
                                items: viewModel.insights,
                                selectedInsightIndex: $viewModel.selectedInsightIndex,
                                insightViewMode: $viewModel.insightViewMode,
                                actionState: insightActionState,
                                onGenerateInsight: triggerInsightGeneration,
                                onCollapse: {
                                    insightExpandBinding.wrappedValue = false
                                }
                            )
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                        }
                        .frame(width: rightWidth, height: stageHeight, alignment: .topLeading)
                        .accessibilityIdentifier(UIAccessibilityID.nowPlayingInsightColumn)
                        .transition(
                            .asymmetric(
                                insertion: .move(edge: .trailing).combined(with: .opacity),
                                removal: .move(edge: .trailing).combined(with: .opacity)
                            )
                        )
                    }
                }
                .animation(performanceModeEnabled ? nil : .easeInOut(duration: 0.24), value: stageTransitionKey)
                .frame(height: stageHeight, alignment: .topLeading)
                .frame(maxWidth: metrics.contentMaxWidth, alignment: .topLeading)
                .frame(maxWidth: .infinity, alignment: .center)
                .accessibilityIdentifier(UIAccessibilityID.nowPlayingStage)

                Spacer(minLength: 0)
            }
            .frame(maxWidth: .infinity, maxHeight: panelViewportHeight, alignment: .center)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .padding(.horizontal, metrics.horizontalPadding)
        .padding(.top, metrics.topPadding)
        .padding(.bottom, effectiveBottomPadding)
    }

    private var nowPlayingProgressOverlay: some View {
        VStack {
            Spacer()
            NowPlayingLiveProgressBar(
                progressState: viewModel.progressState,
                duration: duration
            )
            .padding(.horizontal, 22)
            .padding(.bottom, 10)
        }
    }
}

/// 隔离高频 `currentTime` 订阅，仅重绘底部进度条而不触发主画布刷新。
private struct NowPlayingLiveProgressBar: View {
    let progressState: PlayerProgressState
    let duration: TimeInterval

    private var progress: Double {
        guard duration > 0 else { return 0 }
        return min(max(progressState.currentTime / duration, 0), 1.0)
    }

    var body: some View {
        NowPlayingBottomProgressBar(
            currentTime: progressState.currentTime,
            duration: duration,
            progress: progress
        )
    }
}

/// 非进度展示字段快照，用于过滤高频 WS `position` / `positionMs` / `receivedAt` 心跳。
struct NowPlayingDisplaySnapshot: Equatable {
    let artist: String
    let album: String?
    let albumID: Int64?
    let albumSubtitle: String?
    let track: String
    let duration: Int?
    let sampleRate: Int?
    let artwork: String?
    let favoriteProjection: TrackFavoriteProjection
    let trackNumber: Int?
    let discNumber: Int?
    let genre: String?
    let isPaused: Bool

    init(nowPlaying: NowPlaying) {
        self.artist = nowPlaying.artist
        self.album = nowPlaying.album
        self.albumID = nowPlaying.albumID
        self.albumSubtitle = nowPlaying.albumSubtitle
        self.track = nowPlaying.track
        self.duration = nowPlaying.duration
        self.sampleRate = nowPlaying.sampleRate
        self.artwork = nowPlaying.artwork
        self.favoriteProjection = nowPlaying.favoriteProjection
        self.trackNumber = nowPlaying.trackNumber
        self.discNumber = nowPlaying.discNumber
        self.genre = nowPlaying.genre
        self.isPaused = nowPlaying.isPaused
    }
}

/// 零视觉同步桥接视图：收口 `PlaybackStore.nowPlaying` 观察，避免主视图随心跳全量重算。
struct NowPlayingPlaybackSyncBridge: View {
    @Environment(PlaybackStore.self) private var playbackStore

    let fallbackReceivedAt: Date
    let onSyncProgress: (Int?, Int?, Date) -> Void
    var onSyncPlayback: ((Int?, Int?, Date, Bool) -> Void)? = nil
    let onDisplayChange: (NowPlaying) -> Void
    let onClose: (() -> Void)?

    private var playbackSyncToken: PlaybackProgressSyncToken {
        PlaybackProgressSyncToken(nowPlaying: playbackStore.nowPlaying)
    }

    private var displaySnapshot: NowPlayingDisplaySnapshot? {
        playbackStore.nowPlaying.map(NowPlayingDisplaySnapshot.init(nowPlaying:))
    }

    var body: some View {
        Color.clear
            .frame(width: 0, height: 0)
            .allowsHitTesting(false)
            .accessibilityHidden(true)
            .onChange(of: playbackSyncToken) { _, token in
                let resolvedDate = token.receivedAt ?? fallbackReceivedAt
                if let onSyncPlayback {
                    onSyncPlayback(token.position, token.positionMs, resolvedDate, token.isPaused)
                } else {
                    onSyncProgress(token.position, token.positionMs, resolvedDate)
                }
            }
            .onChange(of: displaySnapshot) { _, newSnapshot in
                guard newSnapshot != nil, let updated = playbackStore.nowPlaying else { return }
                onDisplayChange(updated)
            }
            .onChange(of: playbackStore.hasActiveNowPlaying) { _, hasActive in
                if !hasActive {
                    onClose?()
                }
            }
    }
}

private struct FullscreenStateObserver: ViewModifier {
    let onChange: () -> Void

    func body(content: Content) -> some View {
        #if os(macOS)
        content
            .onReceive(NotificationCenter.default.publisher(for: NSWindow.willEnterFullScreenNotification)) { _ in
                onChange()
            }
            .onReceive(NotificationCenter.default.publisher(for: NSWindow.didEnterFullScreenNotification)) { _ in
                onChange()
            }
            .onReceive(NotificationCenter.default.publisher(for: NSWindow.willExitFullScreenNotification)) { _ in
                onChange()
            }
            .onReceive(NotificationCenter.default.publisher(for: NSWindow.didExitFullScreenNotification)) { _ in
                onChange()
            }
        #else
        content
        #endif
    }
}

/// 仅在 macOS 原生全屏且非性能模式下，监测鼠标/键盘活跃度以柔淡控制栏，实现 Quiet Chrome。
private struct QuietChromeActivityObserver: ViewModifier {
    let isEnabled: Bool
    let isPaused: Bool
    @Binding var isChromeDimmed: Bool

    #if os(macOS)
    @State private var eventMonitor: Any?
    @State private var idleTask: Task<Void, Never>?
    @State private var lastActivityAt: TimeInterval = 0
    #endif

    func body(content: Content) -> some View {
        #if os(macOS)
        content
            .onAppear {
                updateMonitoringState()
            }
            .onChange(of: isEnabled) { _, _ in
                updateMonitoringState()
            }
            .onChange(of: isPaused) { _, paused in
                if paused {
                    idleTask?.cancel()
                    idleTask = nil
                    if isChromeDimmed {
                        isChromeDimmed = false
                    }
                } else if isEnabled {
                    scheduleIdleDimming()
                }
            }
            .onDisappear {
                teardown()
            }
        #else
        content
        #endif
    }

    #if os(macOS)
    private func updateMonitoringState() {
        if isEnabled {
            installMonitorIfNeeded()
            if !isPaused {
                scheduleIdleDimming()
            } else if isChromeDimmed {
                isChromeDimmed = false
            }
        } else {
            teardown()
            if isChromeDimmed {
                isChromeDimmed = false
            }
        }
    }

    private func installMonitorIfNeeded() {
        guard eventMonitor == nil else { return }
        eventMonitor = NSEvent.addLocalMonitorForEvents(matching: [.mouseMoved, .keyDown, .leftMouseDown]) { event in
            let now = ProcessInfo.processInfo.systemUptime
            if now - lastActivityAt >= 0.25 {
                lastActivityAt = now
                Task { @MainActor in
                    guard isEnabled else { return }
                    if isChromeDimmed {
                        isChromeDimmed = false
                    }
                    if !isPaused {
                        scheduleIdleDimming()
                    }
                }
            }
            return event
        }
    }

    private func scheduleIdleDimming() {
        idleTask?.cancel()
        guard isEnabled, !isPaused else { return }
        idleTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 3_500_000_000)
            guard !Task.isCancelled, isEnabled, !isPaused else { return }
            isChromeDimmed = true
        }
    }

    private func teardown() {
        idleTask?.cancel()
        idleTask = nil
        if let eventMonitor {
            NSEvent.removeMonitor(eventMonitor)
            self.eventMonitor = nil
        }
    }
    #endif
}

private struct HeightReporter: ViewModifier {
    let onChange: (CGFloat) -> Void

    func body(content: Content) -> some View {
        content.background(
            GeometryReader { proxy in
                Color.clear
                    .preference(key: MeasuredHeightKey.self, value: proxy.size.height)
            }
        )
        .onPreferenceChange(MeasuredHeightKey.self, perform: onChange)
    }
}

private struct MeasuredHeightKey: PreferenceKey {
    static let defaultValue: CGFloat = 0

    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = max(value, nextValue())
    }
}

private extension View {
    func readHeight(_ onChange: @escaping (CGFloat) -> Void) -> some View {
        modifier(HeightReporter(onChange: onChange))
    }
}

struct NowPlayingTopBar: View {
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    let favoriteStatus: NowPlayingFavoriteStatus
    let favoriteActionLoading: Bool
    let favoriteActionNotice: FavoriteActionNotice?
    @Binding var lyricsFollowMode: Bool
    @Binding var selectedTab: MacNowPlayingTab
    var stageMode: MacNowPlayingStageMode = .compactDual
    var hasLyrics: Bool = true
    var hasInsights: Bool = false
    var isGeneratingInsight: Bool = false
    @Binding var isInsightPaneExpanded: Bool
    var hidesLeadingTitle: Bool = false
    let statusBannerText: String?
    var isPaused: Bool = false
    var isPlaybackControlLoading: Bool = false
    var playbackControlNotice: String? = nil
    var leftColumnWidth: CGFloat = 370
    var columnSpacing: CGFloat = 48
    var primaryContentLeadingInset: CGFloat = LyricsPresentationStyle.immersiveMain.horizontalPadding
    var onTogglePlayPause: (() -> Void)? = nil
    let onFavorite: () -> Void
    let onClose: () -> Void

    init(
        favoriteStatus: NowPlayingFavoriteStatus,
        favoriteActionLoading: Bool,
        favoriteActionNotice: FavoriteActionNotice?,
        lyricsFollowMode: Binding<Bool>,
        selectedTab: Binding<MacNowPlayingTab>,
        stageMode: MacNowPlayingStageMode = .compactDual,
        hasLyrics: Bool = true,
        hasInsights: Bool = false,
        isGeneratingInsight: Bool = false,
        isInsightPaneExpanded: Binding<Bool> = .constant(false),
        hidesLeadingTitle: Bool = false,
        statusBannerText: String?,
        isPaused: Bool = false,
        isPlaybackControlLoading: Bool = false,
        playbackControlNotice: String? = nil,
        leftColumnWidth: CGFloat = 370,
        columnSpacing: CGFloat = 48,
        primaryContentLeadingInset: CGFloat = LyricsPresentationStyle.immersiveMain.horizontalPadding,
        onTogglePlayPause: (() -> Void)? = nil,
        onFavorite: @escaping () -> Void,
        onClose: @escaping () -> Void
    ) {
        self.favoriteStatus = favoriteStatus
        self.favoriteActionLoading = favoriteActionLoading
        self.favoriteActionNotice = favoriteActionNotice
        _lyricsFollowMode = lyricsFollowMode
        _selectedTab = selectedTab
        self.stageMode = stageMode
        self.hasLyrics = hasLyrics
        self.hasInsights = hasInsights
        self.isGeneratingInsight = isGeneratingInsight
        _isInsightPaneExpanded = isInsightPaneExpanded
        self.hidesLeadingTitle = hidesLeadingTitle
        self.statusBannerText = statusBannerText
        self.isPaused = isPaused
        self.isPlaybackControlLoading = isPlaybackControlLoading
        self.playbackControlNotice = playbackControlNotice
        self.leftColumnWidth = leftColumnWidth
        self.columnSpacing = columnSpacing
        self.primaryContentLeadingInset = primaryContentLeadingInset
        self.onTogglePlayPause = onTogglePlayPause
        self.onFavorite = onFavorite
        self.onClose = onClose
    }

    var body: some View {
        VStack(alignment: .trailing, spacing: 10) {
            HStack(alignment: .center, spacing: columnSpacing) {
                HStack(spacing: 10) {
                    if !hidesLeadingTitle {
                        HStack(spacing: 7) {
                            Circle()
                                .fill(SonicTheme.amberAccent)
                                .frame(width: 6, height: 6)
                            Text("NOW PLAYING")
                                .font(.system(size: 11.5, weight: .semibold))
                                .tracking(1.2)
                                .foregroundStyle(.white.opacity(0.68))
                        }
                    }

                    if let statusBannerText {
                        PlaybackStatusBanner(text: statusBannerText)
                    }
                }
                .frame(width: leftColumnWidth, alignment: .leading)

                HStack(alignment: .center, spacing: 10) {
                    if stageMode == .compactDual {
                        tabSwitcher
                            .padding(.leading, primaryContentLeadingInset)
                    }

                    Spacer(minLength: stageMode == .compactDual ? 8 : 12)

                    HStack(spacing: 6) {
                        HStack(spacing: 2) {
                            if stageMode != .compactDual {
                                NowPlayingTopBarTextButton(
                                    isActive: isInsightPaneExpanded,
                                    accessibilityID: UIAccessibilityID.nowPlayingInsightToggle,
                                    helpText: "展开或收起音眸伴读（⌘I）",
                                    action: { isInsightPaneExpanded.toggle() }
                                ) {
                                    HStack(spacing: 5) {
                                        Image(systemName: "sparkles")
                                            .font(.system(size: 10.5, weight: .semibold))
                                        Text("音眸")
                                            .font(.system(size: 11, weight: .semibold))
                                            .lineLimit(1)
                                        if !hasInsights && isGeneratingInsight {
                                            ProgressView()
                                                .controlSize(.mini)
                                                .tint(.white.opacity(0.75))
                                            Text("· 生成中")
                                                .font(.system(size: 10, weight: .medium))
                                                .foregroundStyle(.white.opacity(0.72))
                                                .lineLimit(1)
                                        } else if !hasInsights && !isInsightPaneExpanded {
                                            Text("· 暂无")
                                                .font(.system(size: 10, weight: .medium))
                                                .foregroundStyle(.white.opacity(0.56))
                                                .lineLimit(1)
                                        }
                                    }
                                }
                            }

                            if hasLyrics {
                                if stageMode != .compactDual {
                                    NowPlayingTopBarDivider()
                                }
                                NowPlayingTopBarTextButton(
                                    isActive: lyricsFollowMode,
                                    accessibilityID: UIAccessibilityID.nowPlayingFollowButton,
                                    helpText: lyricsFollowMode ? "切换为自由浏览歌词" : "恢复跟随播放滚动",
                                    action: {
                                        withAnimation(.easeInOut(duration: 0.16)) {
                                            lyricsFollowMode.toggle()
                                        }
                                    }
                                ) {
                                    HStack(spacing: 5) {
                                        Image(systemName: lyricsFollowMode ? "dot.radiowaves.left.and.right" : "hand.draw")
                                            .font(.system(size: 10.5, weight: .semibold))
                                        Text(lyricsFollowMode ? "跟随播放" : "自由浏览")
                                            .font(.system(size: 11, weight: .semibold))
                                            .lineLimit(1)
                                    }
                                }
                            }

                            if let onTogglePlayPause {
                                if stageMode != .compactDual || hasLyrics {
                                    NowPlayingTopBarDivider()
                                }
                                NowPlayingPlayPauseButton(
                                    isPaused: isPaused,
                                    isLoading: isPlaybackControlLoading,
                                    compactToolbarStyle: true,
                                    action: onTogglePlayPause
                                )
                            }

                            if stageMode != .compactDual || hasLyrics || onTogglePlayPause != nil {
                                NowPlayingTopBarDivider()
                            }
                            NowPlayingFavoriteButton(
                                status: favoriteStatus,
                                isLoading: favoriteActionLoading,
                                compactToolbarStyle: true,
                                action: onFavorite
                            )
                        }
                        .padding(3)
                        .frame(height: 28)
                        .modifier(NowPlayingTopBarSurfaceModifier())

                        NowPlayingTopBarCloseButton(action: onClose)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }

            if favoriteActionLoading {
                MacFavoriteActionToast(
                    tone: .loading,
                    title: "收藏处理中",
                    message: "正在同步 Apple Music / Last.fm"
                )
                .transition(.move(edge: .top).combined(with: .opacity).combined(with: .scale(scale: 0.96)))
            } else if let favoriteActionNotice {
                MacFavoriteActionToast(
                    tone: favoriteActionNotice.style == .success ? .success : .failure,
                    title: favoriteActionNotice.style == .success ? "收藏成功" : "收藏失败",
                    message: favoriteActionNotice.message
                )
                .transition(.move(edge: .top).combined(with: .opacity).combined(with: .scale(scale: 0.96)))
            } else if let playbackControlNotice {
                MacFavoriteActionToast(
                    tone: .failure,
                    title: "播放控制提示",
                    message: playbackControlNotice
                )
                .transition(.move(edge: .top).combined(with: .opacity).combined(with: .scale(scale: 0.96)))
            }
        }
    }

    private var tabSwitcher: some View {
        HStack(spacing: 2) {
            ForEach(MacNowPlayingTab.allCases, id: \.self) { tab in
                let isSelected = selectedTab == tab
                Button {
                    selectedTab = tab
                } label: {
                    Text(tab.rawValue)
                        .font(.system(size: 11.5, weight: isSelected ? .semibold : .medium))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .foregroundStyle(.white.opacity(isSelected ? 0.96 : 0.64))
                        .padding(.horizontal, 14)
                        .frame(height: 22)
                        .background(
                            RoundedRectangle(cornerRadius: 6, style: .continuous)
                                .fill(isSelected ? Color.white.opacity(0.14) : Color.clear)
                        )
                        .contentShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                }
                .buttonStyle(.plain)
                .contentShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
            }
        }
        .padding(3)
        .frame(height: 28)
        .modifier(NowPlayingTopBarSurfaceModifier())
    }
}

private struct NowPlayingTopBarSurfaceModifier: ViewModifier {
    func body(content: Content) -> some View {
        content
            .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(Color.white.opacity(0.06))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(Color.white.opacity(0.10), lineWidth: 0.75)
            )
    }
}

private struct NowPlayingTopBarDivider: View {
    var body: some View {
        Rectangle()
            .fill(Color.white.opacity(0.12))
            .frame(width: 1, height: 13)
    }
}

private struct NowPlayingTopBarTextButton<LabelContent: View>: View {
    let isActive: Bool
    let accessibilityID: String
    let helpText: String
    let action: () -> Void
    @ViewBuilder let label: () -> LabelContent

    @State private var isHovered = false

    var body: some View {
        Button(action: action) {
            label()
                .fixedSize(horizontal: true, vertical: false)
                .foregroundStyle(isActive ? SonicTheme.amberAccent : .white.opacity(isHovered ? 0.96 : 0.76))
                .padding(.horizontal, 9)
                .frame(height: 22)
                .background(
                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                        .fill(isHovered ? Color.white.opacity(0.10) : Color.clear)
                )
                .contentShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
        }
        .buttonStyle(.plain)
        .contentShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .accessibilityIdentifier(accessibilityID)
        .help(helpText)
    }
}

private struct NowPlayingTopBarCloseButton: View {
    let action: () -> Void
    @State private var isHovered = false

    var body: some View {
        Button(action: action) {
            Image(systemName: "xmark")
                .font(.system(size: 11.5, weight: .semibold))
                .foregroundStyle(.white.opacity(isHovered ? 0.96 : 0.66))
                .frame(width: 28, height: 28)
                .background(
                    RoundedRectangle(cornerRadius: 7, style: .continuous)
                        .fill(isHovered ? Color.white.opacity(0.10) : Color.clear)
                )
                .contentShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        }
        .buttonStyle(.plain)
        .contentShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .keyboardShortcut("j", modifiers: .command)
        .accessibilityIdentifier(UIAccessibilityID.nowPlayingCloseButton)
        .help("收起正在播放（⌘J）")
    }
}

private struct MacFavoriteActionToast: View {
    enum Tone {
        case loading
        case success
        case failure
    }

    let tone: Tone
    let title: String
    let message: String

    var body: some View {
        HStack(spacing: 10) {
            Group {
                switch tone {
                case .loading:
                    ProgressView()
                        .controlSize(.small)
                case .success:
                    Image(systemName: "checkmark.circle.fill")
                case .failure:
                    Image(systemName: "xmark.octagon.fill")
                }
            }
            .font(.system(size: 12, weight: .bold))
            .foregroundStyle(foregroundColor)

            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.system(size: 12, weight: .bold))
                    .foregroundStyle(foregroundColor)

                Text(message)
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(foregroundColor.opacity(0.8))
                    .lineLimit(1)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .frame(minWidth: 240, alignment: .leading)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(backgroundColor)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(borderColor, lineWidth: 1)
        )
        .shadow(color: shadowColor, radius: 16, x: 0, y: 6)
    }

    private var foregroundColor: Color {
        switch tone {
        case .loading:
            return Color.orange.opacity(0.97)
        case .success:
            return Color.green.opacity(0.97)
        case .failure:
            return Color.red.opacity(0.97)
        }
    }

    private var backgroundColor: Color {
        switch tone {
        case .loading:
            return Color.orange.opacity(0.18)
        case .success:
            return Color.green.opacity(0.16)
        case .failure:
            return Color.red.opacity(0.16)
        }
    }

    private var borderColor: Color {
        switch tone {
        case .loading:
            return Color.orange.opacity(0.3)
        case .success:
            return Color.green.opacity(0.28)
        case .failure:
            return Color.red.opacity(0.28)
        }
    }

    private var shadowColor: Color {
        switch tone {
        case .loading:
            return Color.orange.opacity(0.15)
        case .success:
            return Color.green.opacity(0.12)
        case .failure:
            return Color.red.opacity(0.12)
        }
    }
}

struct MacNowPlayingInsightPanel: View {
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    let items: [Insight]
    @Binding var selectedInsightIndex: Int
    @Binding var insightViewMode: InsightViewMode
    var actionState: MacNowPlayingInsightActionState = .idle
    var isCompactStage: Bool = false
    var onGenerateInsight: (() -> Void)? = nil

    private var currentInsight: Insight? {
        guard !items.isEmpty else { return nil }
        if selectedInsightIndex < items.count {
            return items[selectedInsightIndex]
        }
        return items.first
    }

    private var workbenchCards: [InsightWorkbenchVersionCard] {
        items.enumerated().map { index, item in
            InsightWorkbenchVersionCard(
                id: item.id,
                selection: index == 0 ? .primary : .history(item.id),
                title: index == 0 ? "当前推荐" : "历史版本",
                provider: item.llmProvider,
                createdAt: item.createdAt,
                score: item.totalScore,
                feedbackStatusText: "",
                analysisSummary: item.analysisSummary,
                badges: index == 0 ? ["当前推荐"] : []
            )
        }
    }

    private var selectedWorkbenchSelection: InsightWorkbenchSelection {
        guard items.indices.contains(selectedInsightIndex), selectedInsightIndex > 0 else {
            return .primary
        }
        return .history(items[selectedInsightIndex].id)
    }

    private var versionCountText: String {
        items.count > 1 ? "共 \(items.count) 个版本" : "1 个版本"
    }

    private var showsHeaderRow: Bool {
        !items.isEmpty && (items.count > 1 || onGenerateInsight != nil)
    }

    var body: some View {
        let baseStyle: InsightRenderStyle = isCompactStage ? .compactImmersive : .immersive

        VStack(alignment: .leading, spacing: 6) {
            if showsHeaderRow {
                InsightWorkbenchHeaderBar(
                    versionCountText: versionCountText,
                    cards: workbenchCards,
                    selectedSelection: selectedWorkbenchSelection,
                    isCompact: isCompactStage,
                    isRailExpanded: insightViewMode == .history,
                    isImmersiveDark: true,
                    activeProviderLine: currentInsight?.providerLine,
                    regenerateTitle: onGenerateInsight != nil
                        ? (actionState.isBusy ? "生成中" : "重新生成")
                        : nil,
                    isRegenerateDisabled: !actionState.isEnabled || actionState.isBusy,
                    isRegenerating: actionState.isBusy,
                    onSelectCard: { card in
                        switch card.selection {
                        case .primary:
                            selectedInsightIndex = 0
                        case let .history(id):
                            if let idx = items.firstIndex(where: { $0.id == id }) {
                                selectedInsightIndex = idx
                            }
                        }
                        insightViewMode = .current
                    },
                    onToggleRail: {
                        withAnimation(performanceModeEnabled ? nil : .easeInOut(duration: 0.16)) {
                            insightViewMode = insightViewMode == .history ? .current : .history
                        }
                    },
                    onRegenerate: onGenerateInsight
                )
                .padding(.horizontal, LyricsPresentationStyle.immersiveMain.horizontalPadding)
                .padding(.top, 8)
                .padding(.bottom, 4)
            }

            if !items.isEmpty {
                MacNowPlayingInsightInlineStatusBanner(actionState: actionState)
                    .padding(.horizontal, LyricsPresentationStyle.immersiveMain.horizontalPadding)
            }

            ScrollView(.vertical, showsIndicators: false) {
                if items.isEmpty && (onGenerateInsight != nil || actionState.isBusy) {
                    MacNowPlayingInsightEmptyActionView(
                        compact: false,
                        actionState: actionState,
                        performanceModeEnabled: performanceModeEnabled,
                        onGenerate: onGenerateInsight
                    )
                    .padding(.horizontal, LyricsPresentationStyle.immersiveMain.horizontalPadding)
                    .padding(.top, 22)
                    .padding(.bottom, 24)
                } else if insightViewMode == .history {
                    InsightHistoryList(
                        insights: items,
                        selectedIndex: Binding(
                            get: { selectedInsightIndex },
                            set: {
                                selectedInsightIndex = $0
                                insightViewMode = .current
                            }
                        )
                    )
                    .padding(.horizontal, LyricsPresentationStyle.immersiveMain.horizontalPadding)
                    .padding(.vertical, 14)
                } else {
                    InsightPrimaryContentView(
                        insight: currentInsight,
                        style: showsHeaderRow ? baseStyle.hidingProviderLine() : baseStyle,
                        emptyTitle: "暂无音眸",
                        emptySubtitle: "当前曲目还没有生成洞察内容。"
                    )
                    .padding(.horizontal, LyricsPresentationStyle.immersiveMain.horizontalPadding)
                    .padding(.top, showsHeaderRow ? 8 : 18)
                    .padding(.bottom, 20)
                    .id("insight-\(selectedInsightIndex)")
                }
            }
            .mask(
                LinearGradient(
                    stops: [
                        .init(color: .clear, location: 0.0),
                        .init(color: .black, location: 0.03),
                        .init(color: .black, location: 0.93),
                        .init(color: .clear, location: 1.0)
                    ],
                    startPoint: .top,
                    endPoint: .bottom
                )
            )
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

struct MacNowPlayingTheaterInsightColumn: View {
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    let items: [Insight]
    @Binding var selectedInsightIndex: Int
    @Binding var insightViewMode: InsightViewMode
    var actionState: MacNowPlayingInsightActionState = .idle
    var onGenerateInsight: (() -> Void)? = nil
    let onCollapse: () -> Void

    private var currentInsight: Insight? {
        guard !items.isEmpty else { return nil }
        if selectedInsightIndex < items.count {
            return items[selectedInsightIndex]
        }
        return items.first
    }

    private var workbenchCards: [InsightWorkbenchVersionCard] {
        items.enumerated().map { index, item in
            InsightWorkbenchVersionCard(
                id: item.id,
                selection: index == 0 ? .primary : .history(item.id),
                title: index == 0 ? "当前推荐" : "历史版本",
                provider: item.llmProvider,
                createdAt: item.createdAt,
                score: item.totalScore,
                feedbackStatusText: "",
                analysisSummary: item.analysisSummary,
                badges: index == 0 ? ["当前推荐"] : []
            )
        }
    }

    private var selectedWorkbenchSelection: InsightWorkbenchSelection {
        guard items.indices.contains(selectedInsightIndex), selectedInsightIndex > 0 else {
            return .primary
        }
        return .history(items[selectedInsightIndex].id)
    }

    private var showsHeaderToolbar: Bool {
        !items.isEmpty && (items.count > 1 || onGenerateInsight != nil)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                HStack(spacing: 6) {
                    Image(systemName: "sparkles")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(SonicTheme.amberAccent)
                    Text("音眸伴读")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(.white.opacity(0.90))
                }

                Spacer(minLength: 8)

                Button(action: onCollapse) {
                    Image(systemName: "sidebar.right")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(.white.opacity(0.72))
                        .frame(width: 26, height: 26)
                        .background(Color.white.opacity(0.06), in: Circle())
                }
                .buttonStyle(.plain)
                .help("收起音眸伴读（⌘I）")
            }

            if showsHeaderToolbar {
                InsightWorkbenchHeaderBar(
                    versionCountText: items.count > 1 ? "共 \(items.count) 个版本" : "1 个版本",
                    cards: workbenchCards,
                    selectedSelection: selectedWorkbenchSelection,
                    isCompact: true,
                    isRailExpanded: insightViewMode == .history,
                    isImmersiveDark: true,
                    activeProviderLine: currentInsight?.providerLine,
                    regenerateTitle: onGenerateInsight != nil
                        ? (actionState.isBusy ? "生成中" : "重新生成")
                        : nil,
                    isRegenerateDisabled: !actionState.isEnabled || actionState.isBusy,
                    isRegenerating: actionState.isBusy,
                    onSelectCard: { card in
                        switch card.selection {
                        case .primary:
                            selectedInsightIndex = 0
                        case let .history(id):
                            if let idx = items.firstIndex(where: { $0.id == id }) {
                                selectedInsightIndex = idx
                            }
                        }
                        insightViewMode = .current
                    },
                    onToggleRail: {
                        withAnimation(performanceModeEnabled ? nil : .easeInOut(duration: 0.16)) {
                            insightViewMode = insightViewMode == .history ? .current : .history
                        }
                    },
                    onRegenerate: onGenerateInsight
                )
            }

            Rectangle()
                .fill(Color.white.opacity(0.10))
                .frame(height: 1)

            if !items.isEmpty {
                MacNowPlayingInsightInlineStatusBanner(actionState: actionState)
            }

            ScrollView(.vertical, showsIndicators: false) {
                if items.isEmpty && (onGenerateInsight != nil || actionState.isBusy) {
                    MacNowPlayingInsightEmptyActionView(
                        compact: true,
                        actionState: actionState,
                        performanceModeEnabled: performanceModeEnabled,
                        onGenerate: onGenerateInsight
                    )
                    .padding(.top, 8)
                    .padding(.bottom, 18)
                } else if insightViewMode == .history {
                    InsightHistoryList(
                        insights: items,
                        selectedIndex: Binding(
                            get: { selectedInsightIndex },
                            set: {
                                selectedInsightIndex = $0
                                insightViewMode = .current
                            }
                        )
                    )
                    .padding(.vertical, 8)
                } else {
                    InsightPrimaryContentView(
                        insight: currentInsight,
                        style: showsHeaderToolbar
                            ? InsightRenderStyle.theaterCompanion.hidingProviderLine()
                            : .theaterCompanion,
                        emptyTitle: "暂无音眸",
                        emptySubtitle: "当前曲目还没有生成洞察内容。"
                    )
                    .padding(.top, 6)
                    .padding(.bottom, 18)
                    .id("theater-insight-\(selectedInsightIndex)")
                }
            }
            .mask(
                LinearGradient(
                    stops: [
                        .init(color: .clear, location: 0.0),
                        .init(color: .black, location: 0.03),
                        .init(color: .black, location: 0.93),
                        .init(color: .clear, location: 1.0)
                    ],
                    startPoint: .top,
                    endPoint: .bottom
                )
            )
        }
        .padding(.top, 6)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

private struct MacNowPlayingInsightInlineStatusBanner: View {
    let actionState: MacNowPlayingInsightActionState

    var body: some View {
        if actionState.generationState == .generating {
            if let activeJob = actionState.activeJob, activeJob.progressSummary.hasStructuredProgress {
                InsightJobCompactProgressStrip(job: activeJob, style: .immersiveDark)
            } else {
                HStack(spacing: 8) {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(.white.opacity(0.82))

                    Text(statusText)
                        .font(.system(size: 11.5, weight: .medium))
                        .foregroundStyle(.white.opacity(0.76))
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                .padding(.vertical, 3)
            }
        } else if actionState.generationState == .error,
                  let message = actionState.statusMessage?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !message.isEmpty {
            HStack(spacing: 6) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Color.orange.opacity(0.92))

                Text(message)
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundStyle(Color.orange.opacity(0.92))
                    .lineLimit(2)
            }
            .padding(.vertical, 3)
        }
    }

    private var statusText: String {
        if let label = actionState.activeModelLabel, !label.isEmpty {
            return "正在生成新版本 · \(label)"
        }
        return actionState.statusMessage ?? "正在后台生成音眸…"
    }
}

private struct MacNowPlayingInsightEmptyActionView: View {
    let compact: Bool
    let actionState: MacNowPlayingInsightActionState
    let performanceModeEnabled: Bool
    let onGenerate: (() -> Void)?

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 14 : 18) {
            if actionState.generationState == .generating {
                if let activeJob = actionState.activeJob, activeJob.progressSummary.hasStructuredProgress {
                    InsightJobProgressCardView(job: activeJob, style: .immersiveDark, compact: compact)
                } else {
                    HStack(spacing: 8) {
                        ProgressView()
                            .controlSize(.small)
                            .tint(.white.opacity(0.9))

                        Text("音眸生成中")
                            .font(.system(size: compact ? 11.5 : 12.5, weight: .semibold))
                            .foregroundStyle(.white.opacity(0.72))
                    }

                    VStack(alignment: .leading, spacing: 8) {
                        Text(actionState.activeModelLabel ?? "正在构建曲目洞察")
                            .font(.system(size: compact ? 18 : 23, weight: .bold, design: .serif))
                            .foregroundStyle(.white.opacity(0.96))
                            .fixedSize(horizontal: false, vertical: true)

                        Text(actionState.statusMessage ?? "正在后台生成音眸，可先切回歌词继续聆听，完成后将自动呈现。")
                            .font(.system(size: compact ? 13 : 14.5, weight: .regular))
                            .foregroundStyle(.white.opacity(0.64))
                            .lineSpacing(4)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            } else {
                HStack(spacing: 6) {
                    Circle()
                        .fill(SonicTheme.amberAccent)
                        .frame(width: 6, height: 6)
                    Text("SONIC INSIGHT")
                        .font(.system(size: 11, weight: .semibold))
                        .tracking(1.1)
                }
                .foregroundStyle(.white.opacity(0.62))

                VStack(alignment: .leading, spacing: 8) {
                    Text("暂无音眸")
                        .font(.system(size: compact ? 20 : 26, weight: .bold, design: .serif))
                        .foregroundStyle(.white.opacity(0.96))

                    Text("基于歌词与曲目语境，生成创作背景、段落赏析与双语对照。")
                        .font(.system(size: compact ? 13 : 14.5, weight: .regular))
                        .foregroundStyle(.white.opacity(0.62))
                        .lineSpacing(4)
                        .fixedSize(horizontal: false, vertical: true)
                }

                if actionState.generationState == .error,
                   let message = actionState.statusMessage?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !message.isEmpty {
                    HStack(spacing: 6) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Color.orange.opacity(0.92))

                        Text(message)
                            .font(.system(size: compact ? 12 : 13, weight: .medium))
                            .foregroundStyle(Color.orange.opacity(0.92))
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }

                if let onGenerate {
                    InsightActionButton(
                        title: buttonTitle,
                        systemImage: "sparkles",
                        role: .primary,
                        surface: .immersiveDark,
                        isLoading: actionState.generationState == .loadingModels,
                        isDisabled: !actionState.isEnabled || actionState.isBusy,
                        compact: compact,
                        action: onGenerate
                    )
                    .accessibilityIdentifier(UIAccessibilityID.nowPlayingInsightGenerateButton)
                }
            }
        }
        .frame(maxWidth: compact ? .infinity : 460, alignment: .leading)
    }

    private var buttonTitle: String {
        if actionState.generationState == .loadingModels {
            return "读取模型中…"
        }
        return actionState.generationState == .error ? "重新生成音眸" : "生成音眸"
    }
}

struct NowPlayingLeftPanel: View {
    let nowPlaying: NowPlaying
    var artworkSize: CGFloat = 340
    var artworkCornerRadius: CGFloat = 18
    var titleFontSize: CGFloat = 28
    var subtitleFontSize: CGFloat = 15
    var insightSummary: String? = nil
    var favoriteStatusTagText: String? = nil
    var favoriteStatusTagTone: NowPlayingArtworkStatusTagTone? = nil
    var progressState: PlayerProgressState? = nil
    var duration: TimeInterval = 0
    var staticProgress: (current: TimeInterval, duration: TimeInterval)? = nil
    var compactInsightHint: String? = nil
    var onTapInsightHint: (() -> Void)? = nil
    var availableHeight: CGFloat? = nil
    var verticallyCentered: Bool = false
    var artistEnabled: Bool = false
    var onOpenArtist: ((String) -> Void)? = nil
    var onOpenAlbum: ((Int64) -> Void)? = nil

    private var resolvedInsightHint: String? {
        let raw = compactInsightHint ?? insightSummary
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    private var resolvedInsightNoteLineLimit: Int? {
        guard let availableHeight else { return 3 }
        let reservedHeight = artworkSize + 178
        let remaining = availableHeight - reservedHeight
        if remaining < 54 {
            return nil
        }
        if remaining < 78 {
            return 1
        }
        if remaining < 102 {
            return 2
        }
        return 3
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if verticallyCentered {
                Spacer(minLength: 4)
            }

            VStack(alignment: .leading, spacing: 16) {
                NowPlayingArtwork(
                    artworkURL: nowPlaying.artwork,
                    fallbackTitle: nowPlaying.displayAlbumTitle ?? nowPlaying.track,
                    badgeText: nowPlaying.sampleRateDisplayText,
                    genreText: nowPlaying.genre,
                    statusTagText: favoriteStatusTagText,
                    statusTagTone: favoriteStatusTagTone,
                    size: artworkSize,
                    cornerRadius: artworkCornerRadius,
                    showsOverlayTags: false
                )

                VStack(alignment: .leading, spacing: 6) {
                    Text(nowPlaying.track)
                        .font(.system(size: titleFontSize, weight: .bold, design: .serif))
                        .foregroundStyle(.white)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)

                    ClickableArtistAlbumLine(
                        artist: nowPlaying.artist,
                        album: nowPlaying.displayAlbumTitle,
                        albumID: nowPlaying.albumID,
                        font: .system(size: subtitleFontSize, weight: .medium),
                        artistColor: Color.white.opacity(0.76),
                        albumLinkColor: SonicTheme.primary,
                        lineLimit: 2,
                        artistEnabled: artistEnabled,
                        onOpenArtist: onOpenArtist,
                        onOpenAlbum: onOpenAlbum
                    )
                }
                .textSelection(.enabled)

                NowPlayingMetadataStrip(
                    sampleRateText: nowPlaying.sampleRateDisplayText,
                    genreText: nowPlaying.genre,
                    discNumber: nowPlaying.discNumber,
                    trackNumber: nowPlaying.trackNumber
                )

                if let staticProgress {
                    NowPlayingStageProgressTrack(
                        currentTime: staticProgress.current,
                        duration: staticProgress.duration
                    )
                    .padding(.top, 2)
                } else if let progressState {
                    NowPlayingStageLiveProgressBar(
                        progressState: progressState,
                        duration: duration
                    )
                    .padding(.top, 2)
                }

                if let resolvedInsightHint, let onTapInsightHint, let noteLineLimit = resolvedInsightNoteLineLimit {
                    NowPlayingEditorialInsightNote(
                        text: resolvedInsightHint,
                        lineLimit: noteLineLimit,
                        action: onTapInsightHint
                    )
                    .padding(.top, 8)
                }
            }
            .frame(width: artworkSize, alignment: .leading)

            if verticallyCentered {
                Spacer(minLength: 16)
                Color.clear
                    .frame(height: 14)
                    .accessibilityHidden(true)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: verticallyCentered ? .infinity : nil, alignment: .leading)
    }
}

/// 窄窗歌词态进度条下方的无框唱片内页导读，以克制纯文本排版承载核心摘要并直达音眸。
private struct NowPlayingEditorialInsightNote: View {
    let text: String
    var lineLimit: Int = 3
    let action: () -> Void

    @State private var isHovered = false

    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 5) {
                HStack(spacing: 5) {
                    Image(systemName: "sparkles")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(SonicTheme.amberAccent.opacity(isHovered ? 0.95 : 0.72))
                    Text("音眸导读")
                        .font(.system(size: 11, weight: .semibold))
                }
                .foregroundStyle(.white.opacity(isHovered ? 0.78 : 0.44))

                Text(text)
                    .font(.system(size: 12.5, weight: .regular))
                    .lineSpacing(4)
                    .foregroundStyle(.white.opacity(isHovered ? 0.86 : 0.56))
                    .multilineTextAlignment(.leading)
                    .lineLimit(lineLimit)
                    .truncationMode(.tail)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.16)) {
                isHovered = hovering
            }
        }
        .help("点击阅读完整音眸洞察（⌘I）")
    }
}

/// 封面下方极简元数据细条，仅承接采样率、流派与碟号/曲序，收藏态统一收口至顶栏收藏按钮。
struct NowPlayingMetadataStrip: View {
    let sampleRateText: String?
    let genreText: String?
    let discNumber: Int?
    let trackNumber: Int?

    private var discTrackText: String? {
        let hasDisc = (discNumber ?? 0) > 0
        let hasTrack = (trackNumber ?? 0) > 0
        switch (hasDisc, hasTrack) {
        case (true, true):
            return "D\(discNumber ?? 0) · T\(trackNumber ?? 0)"
        case (false, true):
            return "T\(trackNumber ?? 0)"
        case (true, false):
            return "D\(discNumber ?? 0)"
        case (false, false):
            return nil
        }
    }

    private var hasAnyItem: Bool {
        (sampleRateText?.isEmpty == false)
            || (genreText?.isEmpty == false)
            || discTrackText != nil
    }

    var body: some View {
        if hasAnyItem {
            HStack(spacing: 6) {
                if let sampleRateText, !sampleRateText.isEmpty {
                    metadataPill(text: sampleRateText, icon: "waveform", tint: .white.opacity(0.88))
                }
                if let genreText, !genreText.isEmpty {
                    metadataPill(text: genreText, icon: nil, tint: .white.opacity(0.78))
                }
                if let discTrackText {
                    metadataPill(text: discTrackText, icon: nil, tint: .white.opacity(0.74), isMonospaced: true)
                }
            }
            .lineLimit(1)
        }
    }

    @ViewBuilder
    private func metadataPill(
        text: String,
        icon: String?,
        tint: Color,
        isMonospaced: Bool = false
    ) -> some View {
        HStack(spacing: 4) {
            if let icon {
                Image(systemName: icon)
                    .font(.system(size: 9.5, weight: .semibold))
                    .foregroundStyle(tint)
            }
            Text(text)
                .font(.system(size: 11, weight: .semibold, design: isMonospaced ? .monospaced : .default))
                .foregroundStyle(.white.opacity(0.86))
                .lineLimit(1)
        }
        .padding(.horizontal, 9)
        .padding(.vertical, 4)
        .background(
            Capsule(style: .continuous)
                .fill(.white.opacity(0.10))
        )
    }
}

/// 隔离高频 `currentTime` 订阅，仅重绘左舞台内置进度条而不触发封面和元数据重排。
private struct NowPlayingStageLiveProgressBar: View {
    let progressState: PlayerProgressState
    let duration: TimeInterval

    var body: some View {
        NowPlayingStageProgressTrack(
            currentTime: progressState.currentTime,
            duration: duration
        )
    }
}

/// 左舞台与封面等宽的 Apple Music 式内嵌进度条。
struct NowPlayingStageProgressTrack: View {
    let currentTime: TimeInterval
    let duration: TimeInterval

    @State private var isHovered = false

    private var progress: Double {
        guard duration > 0 else { return 0 }
        return min(max(currentTime / duration, 0), 1.0)
    }

    var body: some View {
        VStack(spacing: 7) {
            GeometryReader { geo in
                let width = max(geo.size.width, 1)
                let fillWidth = width * progress
                ZStack(alignment: .leading) {
                    Capsule(style: .continuous)
                        .fill(Color.white.opacity(0.18))
                    Capsule(style: .continuous)
                        .fill(SonicTheme.amberAccent.opacity(isHovered ? 1.0 : 0.88))
                        .frame(width: max(progress > 0 ? 4 : 0, fillWidth))
                }
            }
            .frame(height: isHovered ? 6 : 4)
            .animation(.easeInOut(duration: 0.14), value: isHovered)

            HStack {
                Text(formatTime(currentTime))
                Spacer()
                Text(formatTime(duration))
            }
            .font(.system(size: 11.5, weight: .semibold, design: .monospaced))
            .foregroundStyle(.white.opacity(isHovered ? 0.90 : 0.52))
            .animation(.easeInOut(duration: 0.14), value: isHovered)
        }
        .contentShape(Rectangle())
        .onHover { hovering in
            isHovered = hovering
        }
    }

    private func formatTime(_ seconds: TimeInterval) -> String {
        let total = max(Int(seconds), 0)
        return String(format: "%02d:%02d", total / 60, total % 60)
    }
}

struct NowPlayingSideLyricsPanel: View {
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    let lines: [LyricLine]
    let currentLineID: UUID?
    let highlightedIndex: Int?
    @Binding var followMode: Bool
    var timelineAnchor: LyricTimelineAnchor = .inactive
    var isLoading: Bool = false
    var isActiveVisibility: Bool = true
    var trackHeader: NowPlaying? = nil
    let onExpandToMain: () -> Void

    @State private var isHovered = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let trackHeader {
                HStack(spacing: 10) {
                    ArtworkSquareView(
                        artworkURL: trackHeader.artwork,
                        fallbackTitle: trackHeader.displayAlbumTitle ?? trackHeader.track,
                        size: 38,
                        cornerRadius: 8,
                        style: .vivid
                    )
                    .frame(width: 38, height: 38)
                    .overlay(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(.white.opacity(0.16), lineWidth: 0.75)
                    )

                    VStack(alignment: .leading, spacing: 2) {
                        Text(trackHeader.track)
                            .font(.system(size: 13.5, weight: .semibold))
                            .foregroundStyle(.white.opacity(0.95))
                            .lineLimit(1)

                        Text(trackHeader.artist)
                            .font(.system(size: 11.5, weight: .regular))
                            .foregroundStyle(.white.opacity(0.64))
                            .lineLimit(1)
                    }

                    Spacer(minLength: 6)

                    Button(action: onExpandToMain) {
                        HStack(spacing: 3) {
                            Text("主歌词")
                            Image(systemName: "arrow.up.right")
                                .font(.system(size: 9.5, weight: .semibold))
                        }
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(SonicTheme.amberAccent.opacity(isHovered ? 1.0 : 0.85))
                    }
                    .buttonStyle(.plain)
                }
                .padding(.bottom, 2)

                Rectangle()
                    .fill(Color.white.opacity(0.10))
                    .frame(height: 1)
            } else {
                HStack {
                    Text("实时歌词")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.white.opacity(0.75))
                    Spacer()
                    Button(action: onExpandToMain) {
                        HStack(spacing: 3) {
                            Text("切回主屏")
                            Image(systemName: "arrow.up.right")
                                .font(.system(size: 9.5, weight: .semibold))
                        }
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(SonicTheme.amberAccent)
                    }
                    .buttonStyle(.plain)
                }
            }

            NowPlayingLyricsPanel(
                lines: lines,
                currentLineID: currentLineID,
                highlightedIndex: highlightedIndex,
                followMode: $followMode,
                style: .sideCompanion,
                timelineAnchor: timelineAnchor,
                isLoading: isLoading,
                isActiveVisibility: isActiveVisibility
            )
        }
        .padding(.vertical, 6)
        .padding(.trailing, 4)
        .contentShape(Rectangle())
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.16)) {
                isHovered = hovering
            }
        }
        .onTapGesture {
            onExpandToMain()
        }
    }
}

struct NowPlayingBottomProgressBar: View {
    let currentTime: TimeInterval
    let duration: TimeInterval
    let progress: Double

    @State private var isHovered = false

    var body: some View {
        VStack(spacing: 6) {
            if isHovered {
                HStack {
                    Text(formatTime(currentTime))
                    Spacer()
                    Text(formatTime(duration))
                }
                .font(.system(size: 12, weight: .semibold, design: .monospaced))
                .foregroundStyle(.white.opacity(0.86))
                .transition(.opacity.combined(with: .move(edge: .bottom)))
            }

            ProgressBarView(progress: progress)
                .frame(height: 5)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 6)
        .contentShape(Rectangle())
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.14)) {
                isHovered = hovering
            }
        }
    }

    private func formatTime(_ seconds: TimeInterval) -> String {
        let total = max(Int(seconds), 0)
        let minutes = total / 60
        let secs = total % 60
        return String(format: "%02d:%02d", minutes, secs)
    }
}

struct DiscTrackBadgeRow: View {
    let discNumber: Int?
    let trackNumber: Int?

    private var hasDisc: Bool { (discNumber ?? 0) > 0 }
    private var hasTrack: Bool { (trackNumber ?? 0) > 0 }

    var body: some View {
        HStack(spacing: 8) {
            if hasDisc {
                CapsuleBadge(text: "DISC \(discNumber ?? 0)")
            }
            if hasTrack {
                CapsuleBadge(text: "TRACK \(trackNumber ?? 0)")
            }
        }
        .opacity((hasDisc || hasTrack) ? 1 : 0)
        .frame(height: (hasDisc || hasTrack) ? nil : 0)
    }
}

struct CapsuleBadge: View {
    let text: String

    var body: some View {
        Text(text)
            .font(.system(size: 11, weight: .bold, design: .monospaced))
            .foregroundStyle(.white.opacity(0.94))
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(
                Capsule(style: .continuous)
                    .fill(.white.opacity(0.14))
            )
            .overlay(
                Capsule(style: .continuous)
                    .stroke(.white.opacity(0.26), lineWidth: 1)
            )
    }
}

private struct NowPlayingCompactOrCapsuleModifier: ViewModifier {
    let compactToolbarStyle: Bool
    let isHovered: Bool
    let glassTint: Color?
    let isGlassActive: Bool
    let performanceModeEnabled: Bool

    @ViewBuilder
    func body(content: Content) -> some View {
        if compactToolbarStyle {
            content
                .frame(width: 26, height: 22)
                .background(
                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                        .fill(isHovered ? Color.white.opacity(0.10) : Color.clear)
                )
                .contentShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
        } else {
            content
                .frame(width: 34, height: 34)
                .sonicLiquidGlassCapsule(
                    tint: glassTint,
                    isActive: isGlassActive,
                    performanceModeEnabled: performanceModeEnabled
                )
                .contentShape(Capsule())
        }
    }
}

struct NowPlayingPlayPauseButton: View {
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    let isPaused: Bool
    let isLoading: Bool
    var compactToolbarStyle: Bool = false
    let action: () -> Void
    @State private var isHovered = false

    var body: some View {
        Button(action: action) {
            Group {
                if isLoading {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(.white.opacity(0.92))
                } else {
                    Image(systemName: isPaused ? "play.fill" : "pause.fill")
                        .font(.system(size: compactToolbarStyle ? 11 : 13, weight: .semibold))
                        .foregroundStyle(
                            compactToolbarStyle
                                ? (isPaused ? SonicTheme.amberAccent : .white.opacity(isHovered ? 0.96 : 0.80))
                                : .white.opacity(0.94)
                        )
                        .offset(x: isPaused ? 1 : 0)
                }
            }
            .modifier(
                NowPlayingCompactOrCapsuleModifier(
                    compactToolbarStyle: compactToolbarStyle,
                    isHovered: isHovered,
                    glassTint: isPaused ? SonicTheme.amberAccent : nil,
                    isGlassActive: isPaused || isHovered,
                    performanceModeEnabled: performanceModeEnabled
                )
            )
        }
        .buttonStyle(.plain)
        .buttonStyle(PressableButtonStyle())
        .contentShape(
            compactToolbarStyle
                ? AnyShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                : AnyShape(Capsule())
        )
        .disabled(isLoading)
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .accessibilityIdentifier(UIAccessibilityID.nowPlayingPlayPauseButton)
        .accessibilityLabel(isPaused ? "继续播放" : "暂停播放")
        .help(isPaused ? "继续播放（空格）" : "暂停播放（空格）")
    }
}

struct NowPlayingFavoriteButton: View {
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    let status: NowPlayingFavoriteStatus
    let isLoading: Bool
    var compactToolbarStyle: Bool = false
    let action: () -> Void
    @State private var isHovered = false

    var body: some View {
        Button(action: action) {
            Group {
                if isLoading {
                    ProgressView()
                        .controlSize(.small)
                        .tint(resolvedIconColor)
                } else {
                    Image(systemName: iconName)
                        .font(.system(size: compactToolbarStyle ? 11.5 : 13, weight: .semibold))
                        .foregroundStyle(resolvedIconColor)
                }
            }
            .modifier(
                NowPlayingCompactOrCapsuleModifier(
                    compactToolbarStyle: compactToolbarStyle,
                    isHovered: isHovered,
                    glassTint: glassTint,
                    isGlassActive: status != .none || isHovered,
                    performanceModeEnabled: performanceModeEnabled
                )
            )
        }
        .buttonStyle(.plain)
        .buttonStyle(PressableButtonStyle())
        .contentShape(
            compactToolbarStyle
                ? AnyShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                : AnyShape(Capsule())
        )
        .disabled(!status.allowsFavoriteAction || isLoading)
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .help(helpText)
    }

    private var resolvedIconColor: Color {
        guard compactToolbarStyle else { return iconColor }
        if isLoading {
            return SonicTheme.amberAccent
        }
        switch status {
        case .none:
            return Color.white.opacity(isHovered ? 0.96 : 0.78)
        case .pending, .partial, .full:
            return SonicTheme.amberAccent
        case .unfavoritePending:
            return Color.white.opacity(0.90)
        }
    }

    private var glassTint: Color? {
        if isLoading { return .orange }
        switch status {
        case .full: return .yellow
        case .partial, .pending, .unfavoritePending: return .orange
        case .none: return nil
        }
    }

    private var iconName: String {
        if isLoading {
            return "clock.fill"
        }
        switch status {
        case .full: return "star.fill"
        case .partial: return "star.leadinghalf.filled"
        case .pending: return "clock.fill"
        case .unfavoritePending: return "clock.fill"
        case .none: return "star"
        }
    }

    private var iconColor: Color {
        if isLoading {
            return Color.orange.opacity(0.96)
        }
        switch status {
        case .none:
            return Color.white.opacity(0.95)
        case .pending:
            return Color.orange.opacity(0.96)
        case .unfavoritePending:
            return Color.white.opacity(0.94)
        case .partial, .full:
            return Color.yellow.opacity(0.95)
        }
    }

    private var backgroundOpacity: Color {
        if isLoading {
            return Color.orange.opacity(isHovered ? 0.28 : 0.18)
        }
        switch status {
        case .full:
            return Color.yellow.opacity(isHovered ? 0.34 : 0.26)
        case .partial:
            return Color.yellow.opacity(isHovered ? 0.24 : 0.16)
        case .pending:
            return Color.orange.opacity(isHovered ? 0.28 : 0.18)
        case .unfavoritePending:
            return Color.white.opacity(isHovered ? 0.24 : 0.16)
        case .none:
            return Color.white.opacity(isHovered ? 0.20 : 0.12)
        }
    }

    private var helpText: String {
        if isLoading {
            return "收藏处理中"
        }
        switch status {
        case .full: return "已同步到 Apple Music + Last.fm"
        case .partial: return "已在单平台收藏，点击或按 . 补全双平台收藏"
        case .pending: return "收藏已记录，等待后端归因同步"
        case .unfavoritePending: return "取消收藏已记录，等待后端归因同步"
        case .none: return "收藏到 Apple Music / Last.fm（快捷键 .）"
        }
    }
}

enum NowPlayingFavoriteStatus {
    case none
    case partial
    case full
    case pending
    case unfavoritePending

    init(projection: TrackFavoriteProjection) {
        switch projection.favoriteState {
        case .favoritePending:
            self = .pending
        case .unfavoritePending:
            self = .unfavoritePending
        case .favorited, .notFavorited:
            if projection.appleMusic && projection.lastfm {
                self = .full
            } else if projection.appleMusic || projection.lastfm {
                self = .partial
            } else {
                self = .none
            }
        }
    }

    var allowsFavoriteAction: Bool {
        switch self {
        case .none, .partial:
            return true
        case .full, .pending, .unfavoritePending:
            return false
        }
    }

    var badgeTitle: String? {
        switch self {
        case .none:
            return nil
        case .partial:
            return "已在单平台收藏"
        case .full:
            return "已双端收藏"
        case .pending:
            return "收藏已记录，等待归因"
        case .unfavoritePending:
            return "取消收藏处理中"
        }
    }
}

struct NowPlayingFavoriteStatusBadge: View {
    let status: NowPlayingFavoriteStatus
    let title: String

    var body: some View {
        Label(title, systemImage: iconName)
            .font(.caption.weight(.semibold))
            .foregroundStyle(foregroundColor)
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(
                Capsule(style: .continuous)
                    .fill(backgroundColor)
            )
            .overlay(
                Capsule(style: .continuous)
                    .stroke(borderColor, lineWidth: 1)
            )
    }

    private var iconName: String {
        switch status {
        case .none:
            return "star"
        case .partial:
            return "star.leadinghalf.filled"
        case .full:
            return "star.fill"
        case .pending, .unfavoritePending:
            return "clock.fill"
        }
    }

    private var foregroundColor: Color {
        switch status {
        case .pending:
            return Color.orange.opacity(0.96)
        case .unfavoritePending:
            return Color.white.opacity(0.92)
        case .none:
            return Color.white.opacity(0.92)
        case .partial, .full:
            return Color.yellow.opacity(0.96)
        }
    }

    private var backgroundColor: Color {
        switch status {
        case .pending:
            return Color.orange.opacity(0.16)
        case .unfavoritePending:
            return Color.white.opacity(0.12)
        case .none:
            return Color.white.opacity(0.12)
        case .partial, .full:
            return Color.yellow.opacity(0.16)
        }
    }

    private var borderColor: Color {
        switch status {
        case .pending:
            return Color.orange.opacity(0.28)
        case .unfavoritePending:
            return Color.white.opacity(0.16)
        case .none:
            return Color.white.opacity(0.16)
        case .partial, .full:
            return Color.yellow.opacity(0.24)
        }
    }
}

struct NowPlayingArtwork: View {
    let artworkURL: String?
    var fallbackTitle: String? = nil
    var badgeText: String? = nil
    var genreText: String? = nil
    var statusTagText: String? = nil
    var statusTagTone: NowPlayingArtworkStatusTagTone? = nil
    var size: CGFloat = 340
    var cornerRadius: CGFloat = 18
    var showsOverlayTags: Bool = true
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    var body: some View {
        ArtworkSquareView(
            artworkURL: artworkURL,
            fallbackTitle: fallbackTitle,
            size: size,
            cornerRadius: cornerRadius,
            style: .vivid
        )
        .frame(width: size, height: size)
        .overlay(
            RoundedRectangle(cornerRadius: cornerRadius)
                .stroke(.white.opacity(0.16), lineWidth: 1)
        )
        .overlay(alignment: .topTrailing) {
            if showsOverlayTags {
                HStack(spacing: 8) {
                    if let badgeText, !badgeText.isEmpty {
                        NowPlayingCornerTag(text: badgeText)
                    }

                    if let statusTagText, !statusTagText.isEmpty, let statusTagTone {
                        NowPlayingArtworkStatusTag(text: statusTagText, tone: statusTagTone)
                    }
                }
                .padding(12)
            }
        }
        .overlay(alignment: .bottomTrailing) {
            if showsOverlayTags, let genreText, !genreText.isEmpty {
                NowPlayingCornerTag(text: genreText)
                    .padding(12)
            }
        }
        .shadow(
            color: .black.opacity(performanceModeEnabled ? 0.18 : 0.28),
            radius: performanceModeEnabled ? 20 : 32,
            x: 0,
            y: performanceModeEnabled ? 14 : 24
        )
    }
}

struct NowPlayingCornerTag: View {
    let text: String

    var body: some View {
        Text(text)
            .font(.system(size: 11, weight: .bold))
            .foregroundStyle(.white.opacity(0.96))
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(
                Capsule(style: .continuous)
                    .fill(Color.black.opacity(0.46))
            )
            .overlay(
                Capsule(style: .continuous)
                    .stroke(.white.opacity(0.18), lineWidth: 1)
            )
            .shadow(color: .black.opacity(0.14), radius: 10, x: 0, y: 4)
    }
}

enum NowPlayingArtworkStatusTagTone {
    case loading
    case pending
    case success
    case warning
    case neutral
}

struct NowPlayingArtworkStatusTag: View {
    let text: String
    let tone: NowPlayingArtworkStatusTagTone

    var body: some View {
        HStack(spacing: 6) {
            Group {
                switch tone {
                case .loading:
                    ProgressView()
                        .controlSize(.mini)
                case .pending:
                    Image(systemName: "clock.fill")
                case .success:
                    Image(systemName: "star.fill")
                case .warning:
                    Image(systemName: "star.leadinghalf.filled")
                case .neutral:
                    Image(systemName: "star")
                }
            }
            .font(.system(size: 11, weight: .bold))
            .foregroundStyle(iconColor)

            Text(text)
                .font(.system(size: 11, weight: .bold))
                .foregroundStyle(.white)
                .lineLimit(1)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .background(
            Capsule(style: .continuous)
                .fill(backgroundColor)
        )
        .overlay(
            Capsule(style: .continuous)
                .stroke(borderColor, lineWidth: 1)
        )
        .shadow(color: shadowColor, radius: 10, x: 0, y: 4)
    }

    private var iconColor: Color {
        switch tone {
        case .loading, .pending:
            return Color.orange.opacity(0.98)
        case .success:
            return Color.green.opacity(0.98)
        case .warning:
            return Color.yellow.opacity(0.98)
        case .neutral:
            return Color.white.opacity(0.9)
        }
    }

    private var backgroundColor: Color {
        switch tone {
        case .loading, .pending:
            return Color.black.opacity(0.58)
        case .success:
            return Color.black.opacity(0.50)
        case .warning:
            return Color.black.opacity(0.52)
        case .neutral:
            return Color.black.opacity(0.52)
        }
    }

    private var borderColor: Color {
        switch tone {
        case .loading, .pending:
            return Color.orange.opacity(0.24)
        case .success:
            return Color.green.opacity(0.26)
        case .warning:
            return Color.yellow.opacity(0.24)
        case .neutral:
            return Color.white.opacity(0.16)
        }
    }

    private var shadowColor: Color {
        switch tone {
        case .loading, .pending:
            return Color.black.opacity(0.18)
        case .success:
            return Color.black.opacity(0.16)
        case .warning:
            return Color.black.opacity(0.16)
        case .neutral:
            return Color.black.opacity(0.16)
        }
    }
}

struct NowPlayingLiquidBackground: View {
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    let palette: LiquidPalette
    @Binding var animate: Bool
    let isWindowFullscreen: Bool

    var body: some View {
        let simplified = performanceModeEnabled || automaticallySimplified
        let primaryPeakOpacity = simplified ? 0.24 : (isWindowFullscreen ? 0.34 : 0.42)
        let primaryMidOpacity = simplified ? 0.09 : (isWindowFullscreen ? 0.13 : 0.17)
        let secondaryPeakOpacity = isWindowFullscreen ? 0.24 : 0.34
        let secondaryMidOpacity = isWindowFullscreen ? 0.09 : 0.13

        GeometryReader { geo in
            let maxSide = max(geo.size.width, geo.size.height, 400)

            ZStack {
                LinearGradient(
                    colors: [palette.base, palette.depth],
                    startPoint: .topLeading,
                    endPoint: .bottomTrailing
                )

                // 主光晕：采用静态 RadialGradient 替代大半径高斯模糊与连续动画，稳态播放 0 唤醒
                RadialGradient(
                    colors: [
                        palette.blobA.opacity(primaryPeakOpacity),
                        palette.blobA.opacity(primaryMidOpacity),
                        .clear
                    ],
                    center: UnitPoint(x: 0.32, y: 0.30),
                    startRadius: 0,
                    endRadius: maxSide * (simplified ? 0.52 : 0.62)
                )

                if !simplified {
                    // 辅光晕：右下色彩纵深，简化/性能模式下自动省略以降低填充层数
                    RadialGradient(
                        colors: [
                            palette.blobB.opacity(secondaryPeakOpacity),
                            palette.blobB.opacity(secondaryMidOpacity),
                            .clear
                        ],
                        center: UnitPoint(x: 0.74, y: 0.74),
                        startRadius: 0,
                        endRadius: maxSide * 0.54
                    )
                }

                LinearGradient(
                    colors: [.black.opacity(0.28), .clear, .black.opacity(0.46)],
                    startPoint: .top,
                    endPoint: .bottom
                )
            }
        }
    }

    private var automaticallySimplified: Bool {
        #if os(iOS)
        UIDevice.current.userInterfaceIdiom == .phone
        #else
        false
        #endif
    }
}

struct LiquidPalette {
    let base: Color
    let depth: Color
    let blobA: Color
    let blobB: Color
    let blobC: Color

    static let fallback = LiquidPalette(
        base: Color(platformColor: .sonicRGBA(0.20, 0.16, 0.12, 1)),
        depth: Color(platformColor: .sonicRGBA(0.07, 0.06, 0.05, 1)),
        blobA: Color(platformColor: .sonicRGBA(0.70, 0.41, 0.18, 1)),
        blobB: Color(platformColor: .sonicRGBA(0.40, 0.25, 0.14, 1)),
        blobC: Color(platformColor: .sonicRGBA(0.53, 0.33, 0.16, 1))
    )

    static func from(averageColor: PlatformColor) -> LiquidPalette {
        let srgb = averageColor.sonicSRGB
        let base = srgb.adjustedSaturation(1.18).adjustedBrightness(0.40)
        let depth = srgb.mixed(with: .black, amount: 0.78).adjustedSaturation(1.08)
        let blobA = srgb.adjustedSaturation(1.32).adjustedBrightness(0.86)
        let blobB = srgb.adjustedSaturation(1.12).adjustedBrightness(0.68)
        let blobC = srgb.mixed(with: .sonicWhite(1, alpha: 1), amount: 0.16)

        return LiquidPalette(
            base: Color(platformColor: base),
            depth: Color(platformColor: depth),
            blobA: Color(platformColor: blobA),
            blobB: Color(platformColor: blobB),
            blobC: Color(platformColor: blobC)
        )
    }
}

actor ArtworkPaletteStore {
    static let shared = ArtworkPaletteStore()

    private var cache: [String: LiquidPalette] = [:]
    private var inFlight: [String: Task<LiquidPalette?, Never>] = [:]
    private let session: URLSession = {
        let config = URLSessionConfiguration.default
        config.requestCachePolicy = .returnCacheDataElseLoad
        config.urlCache = URLCache.shared
        config.timeoutIntervalForRequest = 5
        config.timeoutIntervalForResource = 8
        return URLSession(configuration: config)
    }()

    func palette(for artworkURL: String) async -> LiquidPalette? {
        if let cached = cache[artworkURL] {
            return cached
        }

        if let running = inFlight[artworkURL] {
            return await running.value
        }

        let task = Task<LiquidPalette?, Never> { [session] in
            guard let url = URL(string: artworkURL) else { return nil }
            do {
                let (data, _) = try await session.data(from: url)
                guard let image = PlatformImage(data: data), let average = image.averageSRGBColor() else {
                    return nil
                }
                return LiquidPalette.from(averageColor: average)
            } catch {
                return nil
            }
        }
        inFlight[artworkURL] = task

        let resolved = await task.value
        inFlight.removeValue(forKey: artworkURL)
        if let resolved {
            cache[artworkURL] = resolved
        }
        return resolved
    }
}

enum ArtworkPaletteExtractor {
    static func palette(for artworkURL: String) async -> LiquidPalette? {
        await ArtworkPaletteStore.shared.palette(for: artworkURL)
    }
}
