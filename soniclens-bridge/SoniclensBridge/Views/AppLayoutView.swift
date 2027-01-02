import SwiftUI

enum SidebarDestination: String, CaseIterable, Hashable {
    case home
    case artists
    case albums
    case tracks
    case sonicLens
    case unreported

    private var metaDestination: SonicNavigationMeta.Destination {
        switch self {
        case .home:
            return .home
        case .artists:
            return .artists
        case .albums:
            return .albums
        case .tracks:
            return .tracks
        case .sonicLens:
            return .sonicLens
        case .unreported:
            return .unreported
        }
    }

    var title: String {
        SonicNavigationMeta.title(for: metaDestination)
    }

    var systemImage: String {
        SonicNavigationMeta.sidebarSymbol(for: metaDestination)
    }

    var subtitle: String? {
        SonicNavigationMeta.subtitle(for: metaDestination)
    }

    var keyboardShortcutKey: KeyEquivalent {
        switch self {
        case .home:
            return "1"
        case .artists:
            return "2"
        case .albums:
            return "3"
        case .tracks:
            return "4"
        case .unreported:
            return "5"
        case .sonicLens:
            return "6"
        }
    }
}

#if os(macOS)
import AppKit
import OSLog

struct AppLayoutView: View {
    @EnvironmentObject private var store: AppStore
    @State private var selection: SidebarDestination = .home
    @State private var columnVisibility: NavigationSplitViewVisibility = .automatic
    @State private var showNowPlaying = false
    @State private var albumSort: LibrarySort = .recent
    @State private var trackSort: LibrarySort = .recent
    @State private var trackFilter: TrackFilter = .all
    @State private var artistQuery: String = ""
    @State private var albumQuery: String = ""
    @State private var trackQuery: String = ""
    @State private var libraryViewModel = LibraryViewModel()
    @StateObject private var navigationCoordinator = NavigationCoordinator()
    @AppStorage("soniclens.performanceMode") private var performanceModeEnabled: Bool = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var nowPlayingOverlayController = NowPlayingWindowOverlayController()
    @State private var quickFavoriteShortcutMonitor = MacNowPlayingShortcutMonitor()
    @State private var didApplyUIVerificationLaunchConfig = false

    private var sidebarSelectionBinding: Binding<SidebarDestination> {
        Binding(
            get: { navigationCoordinator.selectedTab },
            set: { newTab in
                navigationCoordinator.selectTab(newTab)
            }
        )
    }

    var body: some View {
        NavigationSplitView(columnVisibility: $columnVisibility) {
            SidebarView(
                selection: sidebarSelectionBinding,
                onOpenNowPlaying: {
                    if store.playbackStore.hasActiveNowPlaying {
                        showNowPlaying = true
                    }
                }
            )
        } detail: {
            NavigationStack(path: $navigationCoordinator.path) {
                contentView
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(AppWindowBackground(useMaterial: false))
                    .navigationDestination(for: AppRoute.self) { route in
                        switch route {
                        case .albumDetail(let albumID):
                            albumDetailDestination(albumID: albumID)
                        case .artistDetail(let artistName):
                            ArtistDetailView(artistName: artistName)
                        case .trackDetail(let track):
                            TrackDetailView(track: track)
                        case .insightDetail(let insight):
                            InsightDetailView(insight: insight)
                        case .insightSummary(let summary):
                            InsightDetailLoaderView(summary: summary)
                        }
                    }
                    .toolbar {
                        ToolbarItem(placement: .navigation) {
                            CoordinatorHistoryNavigationControl()
                        }
                        ToolbarItemGroup(placement: .principal) {
                            ToolbarTitleMenu(
                                selection: sidebarSelectionBinding,
                                subtitle: toolbarSubtitle
                            )
                        }
                        UnifiedLibraryToolbarGroup(performanceModeEnabled: $performanceModeEnabled) {
                            toolbarPageOperations
                        }
                    }
            }
            .environment(\.macAlbumTitleResolver) { albumID in
                libraryViewModel.albums.first(where: { $0.id == albumID })?.name
            }
            .overlay(alignment: .bottomTrailing) {
                if columnVisibility == .detailOnly {
                    SidebarMiniPlayerLiveSlot(
                        onOpenNowPlaying: {
                            if store.playbackStore.hasActiveNowPlaying {
                                showNowPlaying = true
                            }
                        },
                        isFloatingCorner: true
                    )
                    .padding(.trailing, 22)
                    .padding(.bottom, 18)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .animation(.easeInOut(duration: 0.2), value: columnVisibility == .detailOnly)
        }
        .navigationSplitViewStyle(.balanced)
        .environment(\.sonicPerformanceModeEnabled, performanceModeEnabled)
        .environment(\.openAlbumAction) { albumID in
            navigationCoordinator.push(.albumDetail(albumID: albumID))
        }
        .environment(\.openArtistAction) { artistName in
            navigationCoordinator.push(.artistDetail(artistName: artistName))
        }
        .environment(\.openArtistsTabAction) {
            navigationCoordinator.selectTab(.artists)
        }
        .environmentObject(navigationCoordinator)
        .background(
            MacPlaybackOverlayHostView(
                nowPlayingOverlayController: nowPlayingOverlayController,
                showNowPlaying: $showNowPlaying
            )
            .environmentObject(navigationCoordinator)
        )
        .task {
            guard let server = store.currentServer else { return }
            await libraryViewModel.load(using: server)
        }
        .onChange(of: store.currentServer) { _, server in
            guard let server else { return }
            Task {
                await libraryViewModel.load(using: server)
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            Task {
                await store.performForegroundConnectionHealthCheckIfNeeded()
                guard let server = store.currentServer, store.isConnectionHealthy else { return }
                await libraryViewModel.refresh(using: server)
            }
        }
        .sheet(item: $store.sharePreviewRequest) { request in
            SharePreviewView(payload: request.payload)
        }
        .onReceive(NSWorkspace.shared.notificationCenter.publisher(for: NSWorkspace.didWakeNotification)) { _ in
            Task {
                await store.performForegroundConnectionHealthCheckIfNeeded()
                guard let server = store.currentServer, store.isConnectionHealthy else { return }
                await libraryViewModel.refresh(using: server)
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .librarySyncDidUpdate)) { _ in
            guard let server = store.currentServer else { return }
            Task {
                await libraryViewModel.refresh(using: server)
            }
        }
        .onDisappear {
            nowPlayingOverlayController.detach()
            quickFavoriteShortcutMonitor.stop()
        }
        .onAppear {
            #if DEBUG
            guard !didApplyUIVerificationLaunchConfig else { return }
            didApplyUIVerificationLaunchConfig = true
            let config = UIVerificationLaunchConfig.current
            guard config.isEnabled else { return }
            if let override = config.performanceModeOverride {
                performanceModeEnabled = override
            }
            if let tabRaw = config.initialTabRawValue,
               let destination = SidebarDestination(rawValue: tabRaw) {
                navigationCoordinator.selectedTab = destination
            }
            #endif
        }
        .frame(minWidth: 760, minHeight: 560)
        .onReceive(NotificationCenter.default.publisher(for: .sonicMenuNavigateToTab)) { notification in
            guard let rawValue = notification.object as? String,
                  let destination = SidebarDestination(rawValue: rawValue) else {
                return
            }
            navigationCoordinator.selectTab(destination)
        }
        .onReceive(NotificationCenter.default.publisher(for: .sonicMenuGoBack)) { _ in
            navigationCoordinator.goBack()
        }
        .onReceive(NotificationCenter.default.publisher(for: .sonicMenuGoForward)) { _ in
            navigationCoordinator.goForward()
        }
        .onReceive(NotificationCenter.default.publisher(for: .sonicMenuToggleSidebar)) { _ in
            toggleSidebarVisibility()
        }
        .onReceive(NotificationCenter.default.publisher(for: .sonicMenuTogglePlayback)) { _ in
            guard store.currentServer != nil else { return }
            triggerPlaybackToggleFromShortcut()
        }
        .onReceive(NotificationCenter.default.publisher(for: .sonicMenuQuickFavorite)) { _ in
            triggerQuickFavoriteFromShortcut()
        }
        .onReceive(NotificationCenter.default.publisher(for: .sonicMenuLocateCurrent)) { _ in
            triggerLocateCurrentFromShortcut()
        }
        .onChange(of: navigationCoordinator.selectedTab) { _, _ in
            clearResidualTextFocus()
        }
        .onChange(of: showNowPlaying) { _, _ in
            clearResidualTextFocus()
        }
        .background(
            MacWindowHostProbe { window in
                quickFavoriteShortcutMonitor.start(
                    window: window,
                    canTriggerQuickFavorite: { store.playbackStore.hasActiveNowPlaying },
                    onTriggerQuickFavorite: triggerQuickFavoriteFromShortcut,
                    canTriggerSpacePlayback: { store.currentServer != nil && (store.playbackStore.hasActiveNowPlaying || store.playbackStore.nowPlaying != nil) },
                    onTriggerSpacePlayback: triggerPlaybackToggleFromShortcut
                )
            }
            .opacity(0)
            .allowsHitTesting(false)
        )
    }

    private func clearResidualTextFocus() {
        guard let window = NSApp.keyWindow ?? NSApp.mainWindow else { return }
        let firstResponder = window.firstResponder
        let isTextInput = (firstResponder is NSText)
            || (firstResponder is NSTextField)
            || (firstResponder is NSSearchField)
        guard isTextInput else { return }
        guard (firstResponder as? NSTextInputClient)?.hasMarkedText() != true else { return }
        window.makeFirstResponder(nil)
    }

    private func toggleSidebarVisibility() {
        guard let nextVisibility = SidebarVisibilityTogglePolicy.nextVisibility(
            from: columnVisibility,
            isNowPlayingVisible: showNowPlaying
        ) else {
            return
        }
        if reduceMotion {
            columnVisibility = nextVisibility
        } else {
            withAnimation(.easeInOut(duration: 0.22)) {
                columnVisibility = nextVisibility
            }
        }
    }

    private func triggerQuickFavoriteFromShortcut() {
        guard store.playbackStore.hasActiveNowPlaying,
              let active = store.playbackStore.nowPlaying else {
            return
        }

        if !showNowPlaying {
            let projection = active.favoriteProjection
            if projection.allowsFavoriteAction,
               !store.favoriteActionStore.state.isLoading(matching: active) {
                ToastManager.shared.show("正在收藏「\(active.track)」…", style: .info, duration: 2.0)
            }
        }

        Task { @MainActor in
            let outcome = await store.favoriteActiveNowPlaying()
            guard !showNowPlaying else { return }

            switch outcome {
            case .triggered:
                switch store.favoriteActionStore.state {
                case .success(_, let message):
                    ToastManager.shared.show("「\(active.track)」\(message)", style: .success, duration: 3.0)
                    store.favoriteActionStore.clear()
                case .failure(_, let message):
                    ToastManager.shared.show("「\(active.track)」\(message)", style: .error, duration: 3.5)
                    store.favoriteActionStore.clear()
                case .loading, .idle:
                    break
                }
            case .alreadyFavorited:
                ToastManager.shared.show("「\(active.track)」已双端收藏", style: .info, duration: 2.0)
            case .pendingSync:
                ToastManager.shared.show("「\(active.track)」收藏已记录，等待归因", style: .info, duration: 2.0)
            case .unfavoritePendingSync:
                ToastManager.shared.show("「\(active.track)」取消收藏处理中", style: .info, duration: 2.0)
            case .noActiveNowPlaying, .alreadyLoading:
                break
            }
        }
    }

    private func triggerPlaybackToggleFromShortcut() {
        Task { @MainActor in
            let outcome = await store.controlPlayback(action: .togglePlayPause)
            switch outcome {
            case .succeeded, .alreadyInFlight, .notConnected:
                break
            case .failed(let message):
                ToastManager.shared.show(message, style: .info, duration: 2.5)
            }
        }
    }

    private func triggerLocateCurrentFromShortcut() {
        guard let active = store.playbackStore.nowPlaying,
              !active.track.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            ToastManager.shared.show("当前没有正在播放的曲目", style: .info, duration: 2.0)
            return
        }

        let targetTab = navigationCoordinator.selectedTab
        switch targetTab {
        case .artists:
            let artistName = active.artist.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !artistName.isEmpty else {
                ToastManager.shared.show("当前曲目缺少艺术家信息", style: .warning, duration: 2.5)
                return
            }
            guard let server = store.currentServer else {
                ToastManager.shared.show("当前未连接到服务端", style: .warning, duration: 2.5)
                return
            }
            Task { @MainActor in
                guard let detail = await ArtistDetailResolver.fetchExistingDetail(
                    artistName: artistName,
                    server: server
                ) else {
                    ToastManager.shared.show("艺术家「\(artistName)」暂未建档或未加入资源库", style: .info, duration: 3.0)
                    return
                }
                showNowPlaying = false
                navigationCoordinator.push(.artistDetail(artistName: detail.artistName))
            }

        case .albums:
            let albumTitle = active.displayAlbumTitle ?? active.album ?? ""
            guard let albumID = active.albumID, albumID > 0 else {
                let message = albumTitle.isEmpty
                    ? "当前专辑尚未加入资源库"
                    : "专辑「\(albumTitle)」尚未加入资源库"
                ToastManager.shared.show(message, style: .info, duration: 3.0)
                return
            }
            Task { @MainActor in
                let exists = (try? await LibraryIndexStore.shared.albumExists(id: albumID)) ?? false
                guard exists else {
                    let message = albumTitle.isEmpty
                        ? "当前专辑尚未加入资源库"
                        : "专辑「\(albumTitle)」尚未加入本地资源库"
                    ToastManager.shared.show(message, style: .info, duration: 3.0)
                    return
                }
                showNowPlaying = false
                navigationCoordinator.push(.albumDetail(albumID: albumID))
            }

        default:
            let album = (active.album ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            let artist = active.artist.trimmingCharacters(in: .whitespacesAndNewlines)
            let trackName = active.track.trimmingCharacters(in: .whitespacesAndNewlines)
            Task { @MainActor in
                let matchedWithPosition = try? await LibraryIndexStore.shared.findTrack(
                    artist: artist,
                    album: album,
                    track: trackName,
                    trackNumber: active.trackNumber,
                    discNumber: active.discNumber
                )
                let matched: Track?
                if let matchedWithPosition {
                    matched = matchedWithPosition
                } else if active.trackNumber != nil || active.discNumber != nil {
                    matched = try? await LibraryIndexStore.shared.findTrack(artist: artist, album: album, track: trackName)
                } else {
                    matched = nil
                }
                guard let matched else {
                    ToastManager.shared.show("曲目「\(trackName)」尚未加入资源库", style: .info, duration: 3.0)
                    return
                }
                showNowPlaying = false
                navigationCoordinator.push(.trackDetail(track: matched))
            }
        }
    }

    @ViewBuilder
    private var contentView: some View {
        switch navigationCoordinator.selectedTab {
        case .home:
            HomeView()
        case .artists:
            ArtistGridView(query: artistQuery)
        case .albums:
            AlbumGridView(
                viewModel: libraryViewModel,
                sort: albumSort,
                query: albumQuery,
                artworkBaseURL: store.currentServer?.artworkBaseURL,
                apiBaseURL: store.currentServer?.baseURL
            )
        case .tracks:
            TrackListView(
                viewModel: libraryViewModel,
                sort: trackSort,
                filter: trackFilter,
                query: trackQuery,
                showsInlineControls: false
            )
        case .sonicLens:
            SonicLensInsightsView(viewModel: libraryViewModel)
        case .unreported:
            UnreportedListView(viewModel: libraryViewModel)
        }
    }

    private var toolbarSubtitle: String? {
        switch navigationCoordinator.selectedTab {
        case .albums:
            return LibraryStatusSummary.album(sort: albumSort)
        case .tracks:
            return LibraryStatusSummary.track(sort: trackSort, filter: trackFilter)
        default:
            return navigationCoordinator.selectedTab.subtitle
        }
    }

    @ViewBuilder
    private var toolbarPageOperations: some View {
        switch navigationCoordinator.selectedTab {
        case .artists:
            ToolbarSearchField(text: $artistQuery)
        case .albums:
            ToolbarSearchField(text: $albumQuery)
            LibrarySortMenu(title: "排序", selection: $albumSort, options: LibrarySort.albumOptions)
        case .tracks:
            ToolbarSearchField(text: $trackQuery)
            LibrarySortMenu(title: "排序", selection: $trackSort, options: LibrarySort.trackOptions)
            TrackFilterMenu(selection: $trackFilter)
        default:
            EmptyView()
        }
    }
}

private struct MacPlaybackOverlayHostView: View {
    @EnvironmentObject private var store: AppStore
    @EnvironmentObject private var navigationCoordinator: NavigationCoordinator
    @Environment(PlaybackStore.self) private var playbackStore
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    let nowPlayingOverlayController: NowPlayingWindowOverlayController
    @Binding var showNowPlaying: Bool

    var body: some View {
        let hasActiveNowPlaying = playbackStore.hasActiveNowPlaying
        Color.clear
            .allowsHitTesting(false)
            .background(
                NowPlayingWindowOverlayBridge(
                    controller: nowPlayingOverlayController,
                    hasActiveNowPlaying: hasActiveNowPlaying,
                    nowPlayingProvider: { playbackStore.nowPlaying },
                    appStore: store,
                    playbackStore: playbackStore,
                    performanceModeEnabled: performanceModeEnabled,
                    isVisible: showNowPlaying,
                    onClose: {
                        showNowPlaying = false
                    },
                    onOpenArtist: { artistName in
                        showNowPlaying = false
                        navigationCoordinator.push(.artistDetail(artistName: artistName))
                    },
                    onOpenAlbum: { albumID in
                        showNowPlaying = false
                        navigationCoordinator.push(.albumDetail(albumID: albumID))
                    }
                )
            )
            .onReceive(NotificationCenter.default.publisher(for: .sonicMenuToggleNowPlaying)) { _ in
                if showNowPlaying {
                    showNowPlaying = false
                } else if playbackStore.hasActiveNowPlaying {
                    showNowPlaying = true
                }
            }
            .onChange(of: hasActiveNowPlaying) { _, active in
                guard !active else { return }
                showNowPlaying = false
            }
    }
}

struct SidebarView: View {
    @Binding var selection: SidebarDestination
    var onOpenNowPlaying: (() -> Void)? = nil
    var previewNowPlaying: SidebarMiniPlayerSnapshot? = nil

    private let items: [SidebarDestination] = [.home, .artists, .albums, .tracks, .unreported, .sonicLens]

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                ZStack {
                    Circle()
                        .fill(SonicTheme.amberAccent.opacity(0.18))
                        .frame(width: 26, height: 26)
                    Image(systemName: "record.circle")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(SonicTheme.amberAccent)
                }

                Text("SonicLens Bridge")
                    .font(SonicTypography.cardTitle())
                    .foregroundStyle(SonicTheme.textPrimary)
                    .lineLimit(1)
            }
            .padding(.horizontal, 16)
            .padding(.top, 16)
            .padding(.bottom, 18)

            VStack(spacing: 4) {
                ForEach(items, id: \.self) { item in
                    SidebarItemView(
                        item: item,
                        isSelected: selection == item
                    ) {
                        selection = item
                    }
                }
            }
            .padding(.horizontal, 10)

            Spacer(minLength: 12)

            if let previewNowPlaying {
                SidebarMiniPlayerContent(
                    snapshot: previewNowPlaying,
                    isControlLoading: false,
                    onActivate: { onOpenNowPlaying?() },
                    onTogglePlayPause: {}
                )
            } else {
                SidebarMiniPlayerLiveSlot(onOpenNowPlaying: onOpenNowPlaying)
            }
        }
        .frame(minWidth: 210, idealWidth: 220, maxWidth: 244, maxHeight: .infinity, alignment: .topLeading)
        .background(SonicTheme.sidebarBackground)
        .navigationTitle("音眸")
    }
}

struct SidebarItemView: View {
    let item: SidebarDestination
    var isSelected: Bool = false
    var action: (() -> Void)? = nil

    @State private var isHovered = false

    var body: some View {
        Button {
            action?()
        } label: {
            HStack(spacing: 10) {
                Image(systemName: item.systemImage)
                    .font(.system(size: 13.5, weight: isSelected ? .semibold : .medium))
                    .foregroundStyle(isSelected ? SonicTheme.amberAccent : (isHovered ? SonicTheme.textPrimary : SonicTheme.textSecondary))
                    .frame(width: 18)

                Text(item.title)
                    .font(.system(size: 13.5, weight: isSelected ? .semibold : .medium))
                    .foregroundStyle(isSelected ? SonicTheme.textPrimary : (isHovered ? SonicTheme.textPrimary : SonicTheme.textSecondary))

                Spacer(minLength: 6)

                if isSelected {
                    Circle()
                        .fill(SonicTheme.amberAccent)
                        .frame(width: 6, height: 6)
                }
            }
            .padding(.vertical, 8)
            .padding(.horizontal, 10)
            .background(
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .fill(
                        isSelected
                        ? SonicTheme.amberAccent.opacity(0.14)
                        : (isHovered ? Color.primary.opacity(0.05) : Color.clear)
                    )
            )
            .overlay(
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(isSelected ? SonicTheme.amberAccent.opacity(0.28) : Color.clear, lineWidth: 0.8)
            )
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { hovering in
            isHovered = hovering
        }
        .accessibilityIdentifier(UIAccessibilityID.sidebarTab(item.rawValue))
    }
}

struct SidebarMiniPlayerSnapshot: Equatable {
    let track: String
    let artist: String
    let artworkURL: String?
    let isPaused: Bool
    let isActive: Bool
}

private struct SidebarMiniPlayerLiveSlot: View {
    @EnvironmentObject private var store: AppStore
    @EnvironmentObject private var navigationCoordinator: NavigationCoordinator
    @Environment(PlaybackStore.self) private var playbackStore
    let onOpenNowPlaying: (() -> Void)?
    var isFloatingCorner: Bool = false

    private var snapshot: SidebarMiniPlayerSnapshot {
        if let nowPlaying = playbackStore.nowPlaying, playbackStore.hasActiveNowPlaying {
            return SidebarMiniPlayerSnapshot(
                track: nowPlaying.track,
                artist: nowPlaying.artist,
                artworkURL: nowPlaying.artwork,
                isPaused: nowPlaying.isPaused,
                isActive: true
            )
        }
        return SidebarMiniPlayerSnapshot(
            track: "无活动播放",
            artist: store.currentServer?.displayName ?? "等待播放器连接",
            artworkURL: nil,
            isPaused: true,
            isActive: false
        )
    }

    var body: some View {
        if isFloatingCorner && !playbackStore.hasActiveNowPlaying {
            EmptyView()
        } else {
            SidebarMiniPlayerContent(
                snapshot: snapshot,
                isControlLoading: playbackStore.isPlaybackControlInFlight,
                isFloatingCorner: isFloatingCorner,
                onActivate: {
                    guard playbackStore.hasActiveNowPlaying else { return }
                    onOpenNowPlaying?()
                },
                onTogglePlayPause: {
                    Task { @MainActor in
                        let outcome = await store.controlPlayback()
                        if case .failed(let message) = outcome {
                            ToastManager.shared.show(message, style: .info, duration: 2.5)
                        }
                    }
                }
            )
        }
    }
}

struct SidebarMiniPlayerContent: View {
    let snapshot: SidebarMiniPlayerSnapshot
    let isControlLoading: Bool
    var isFloatingCorner: Bool = false
    let onActivate: () -> Void
    let onTogglePlayPause: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            if !isFloatingCorner {
                Divider()
                    .opacity(0.28)
            }

            HStack(spacing: 10) {
                Button(action: onActivate) {
                    HStack(spacing: 10) {
                        ArtworkSquareView(
                            artworkURL: snapshot.artworkURL,
                            fallbackTitle: snapshot.track,
                            size: isFloatingCorner ? 34 : 36,
                            cornerRadius: 8,
                            style: .subtle
                        )
                        .equatable()

                        VStack(alignment: .leading, spacing: 2) {
                            Text(snapshot.track)
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(snapshot.isActive ? SonicTheme.textPrimary : SonicTheme.textSecondary)
                                .lineLimit(1)

                            Text(snapshot.artist)
                                .font(.system(size: 11, weight: .regular))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .lineLimit(1)
                        }

                        Spacer(minLength: 4)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!snapshot.isActive)

                if snapshot.isActive {
                    Button(action: onTogglePlayPause) {
                        Group {
                            if isControlLoading {
                                ProgressView()
                                    .controlSize(.mini)
                            } else {
                                Image(systemName: snapshot.isPaused ? "play.fill" : "pause.fill")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(SonicTheme.textPrimary)
                            }
                        }
                        .frame(width: 26, height: 26)
                        .background(Color.primary.opacity(0.08), in: Circle())
                    }
                    .buttonStyle(.plain)
                    .disabled(isControlLoading)
                    .help(snapshot.isPaused ? "继续播放（空格）" : "暂停播放（空格）")
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, isFloatingCorner ? 8 : 10)
            .background(
                RoundedRectangle(cornerRadius: isFloatingCorner ? 14 : 12, style: .continuous)
                    .fill(
                        isFloatingCorner
                        ? SonicTheme.sidebarBackground.opacity(0.94)
                        : Color.primary.opacity(0.04)
                    )
            )
            .overlay(
                RoundedRectangle(cornerRadius: isFloatingCorner ? 14 : 12, style: .continuous)
                    .stroke(isFloatingCorner ? SonicTheme.glassBorder : Color.clear, lineWidth: 0.8)
            )
            .shadow(
                color: isFloatingCorner ? Color.black.opacity(0.28) : .clear,
                radius: isFloatingCorner ? 14 : 0,
                x: 0,
                y: isFloatingCorner ? 6 : 0
            )
            .frame(maxWidth: isFloatingCorner ? 240 : .infinity)
            .padding(isFloatingCorner ? 0 : 10)
        }
        .accessibilityIdentifier(isFloatingCorner ? "mac_corner_floating_playback_bar" : "mac_floating_playback_bar")
    }
}

struct AppWindowBackground: View {
    var useMaterial: Bool = true
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    var body: some View {
        SonicTheme.background
            .ignoresSafeArea()
    }
}

struct AppBackground: View {
    var useMaterial: Bool = true
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    var body: some View {
        AppWindowBackground(useMaterial: useMaterial && !performanceModeEnabled && !reduceTransparency)
    }
}
#else
struct AppBackground: View {
    var useMaterial: Bool = true
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    var body: some View {
        let simplified = performanceModeEnabled || reduceTransparency || !useMaterial
        ZStack {
            LinearGradient(
                colors: [
                    SonicTheme.background,
                    SonicTheme.background.opacity(0.92),
                    Color.accentColor.opacity(0.12)
                ],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
            .ignoresSafeArea()

            if !simplified {
                Rectangle()
                    .fill(.ultraThinMaterial)
                    .opacity(0.2)
                    .ignoresSafeArea()
            }
        }
    }
}
#endif

struct FeatureCard: View {
    let title: String
    let subtitle: String

    var body: some View {
        HStack {
            VStack(alignment: .leading, spacing: 6) {
                Text(title)
                    .font(.headline)
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer()
            Image(systemName: "sparkle")
                .font(.system(size: 20, weight: .semibold))
                .foregroundStyle(.secondary)
        }
        .padding(18)
        .glassCard(cornerRadius: 12)
    }
}

struct SonicLensPlaceholderView: View {
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                SectionHeader(title: "音眸")
                Text("智能赏析、歌词与背景解读将呈现在这里。")
                    .font(.body)
                    .foregroundStyle(.secondary)
                FeatureCard(title: "赏析卡片", subtitle: "生成曲目背景与深度解读")
                FeatureCard(title: "歌词智能", subtitle: "实时歌词、翻译与注解")
            }
            .padding(32)
        }
    }
}

struct UnreportedListView: View {
    @EnvironmentObject private var store: AppStore
    @ObservedObject var viewModel: LibraryViewModel

    var body: some View {
        ViewportScrollView { _ in
            VStack(alignment: .leading, spacing: 16) {
                SectionHeader(title: "未上报")

                if viewModel.unscrobbled.isEmpty {
                    EmptyStateView(
                        title: "已全部完成",
                        subtitle: "暂无待上报曲目。"
                    )
                } else {
                    VStack(spacing: 12) {
                        ForEach(viewModel.unscrobbled) { record in
                            UnreportedRow(record: record)
                        }
                    }
                }
            }
            .padding(32)
        }
        .task(id: store.currentServer?.baseURL) {
            guard let server = store.currentServer else { return }
            guard viewModel.unscrobbled.isEmpty, viewModel.unscrobbledCount != 0 else { return }
            await viewModel.reloadUnscrobbled(using: server)
        }
    }
}

struct UnreportedRow: View {
    let record: UnscrobbledRecord
    @State private var isHovered = false
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    var body: some View {
        let hoverEnabled = !performanceModeEnabled
        let hoverFill = isHovered && hoverEnabled ? Color.primary.opacity(0.05) : Color.clear

        HStack(spacing: 16) {
            Image(systemName: "waveform")
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(.secondary)
            VStack(alignment: .leading, spacing: 4) {
                Text(record.track)
                    .font(.body)
                Text("\(record.artist) · \(record.displayAlbum)")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Spacer()
            Text(record.playTime)
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .padding(14)
        .background(
            RoundedRectangle(cornerRadius: 12)
                .fill(hoverFill)
        )
        .background(
            Group {
                if performanceModeEnabled {
                    RoundedRectangle(cornerRadius: 12)
                        .fill(SonicTheme.card)
                } else {
                    RoundedRectangle(cornerRadius: 12)
                        .fill(.ultraThinMaterial)
                }
            }
        )
        .onHover { hovering in
            guard hoverEnabled else { return }
            withAnimation(.easeInOut(duration: 0.15)) {
                isHovered = hovering
            }
        }
    }
}

struct EmptyStateView: View {
    let title: String
    let subtitle: String

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.headline)
            Text(subtitle)
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .padding(18)
        .frame(maxWidth: .infinity, alignment: .leading)
        .glassCard(cornerRadius: 12)
    }
}

enum LibrarySort: String, CaseIterable {
    case recent = "最近添加"
    case updated = "最近更新"
    case releaseDate = "发行时间"
    case alpha = "按字母"
    case plays = "播放最多"

    static let albumOptions: [LibrarySort] = [.recent, .updated, .releaseDate, .alpha, .plays]
    static let trackOptions: [LibrarySort] = [.recent, .updated, .alpha, .plays]

    var systemImage: String {
        switch self {
        case .recent:
            return "clock"
        case .updated:
            return "arrow.clockwise"
        case .releaseDate:
            return "calendar"
        case .alpha:
            return "textformat.abc"
        case .plays:
            return "flame.fill"
        }
    }
}

enum TrackFilter: String, CaseIterable {
    case all = "全部曲目"
    case favorites = "已收藏"
    case unreported = "未上报"

    var systemImage: String {
        switch self {
        case .all:
            return "music.note.list"
        case .favorites:
            return "heart.fill"
        case .unreported:
            return "exclamationmark.triangle"
        }
    }
}

struct LibrarySortMenu: View {
    let title: String
    @Binding var selection: LibrarySort
    var options: [LibrarySort] = LibrarySort.albumOptions

    var body: some View {
        Menu {
            Picker(title, selection: $selection) {
                ForEach(options, id: \.self) { sort in
                    Label(sort.rawValue, systemImage: sort.systemImage)
                        .tag(sort)
                }
            }
            .pickerStyle(.inline)
        } label: {
            ToolbarIconButton(
                systemImage: selection.systemImage,
                isActive: !selection.isDefault,
                helpText: "排序：\(selection.rawValue)"
            )
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
    }
}

struct TrackFilterMenu: View {
    @Binding var selection: TrackFilter

    var body: some View {
        Menu {
            Picker("筛选", selection: $selection) {
                ForEach(TrackFilter.allCases, id: \.self) { filter in
                    Label(filter.rawValue, systemImage: filter.systemImage)
                        .tag(filter)
                }
            }
            .pickerStyle(.inline)
        } label: {
            ToolbarIconButton(
                systemImage: selection.systemImage,
                isActive: !selection.isDefault,
                activeTint: .red,
                helpText: "筛选：\(selection.rawValue)"
            )
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
    }
}

struct PerformanceModeToolbarButton: View {
    @Binding var isEnabled: Bool

    var body: some View {
        Button {
            withAnimation(.easeInOut(duration: 0.2)) {
                isEnabled.toggle()
            }
        } label: {
            ToolbarIconButton(
                systemImage: isEnabled ? "gauge.with.dots.needle.50percent" : "speedometer",
                isActive: isEnabled,
                activeTint: .orange,
                helpText: isEnabled ? "性能模式已开启（极简渲染）" : "开启性能模式",
                showIndicatorDot: isEnabled
            )
        }
        .buttonStyle(.plain)
    }
}

struct ToolbarDivider: View {
    var body: some View {
        Rectangle()
            .fill(Color.primary.opacity(0.15))
            .frame(width: 1, height: 14)
            .padding(.horizontal, 4)
    }
}

struct ToolbarSearchField: View {
    @Binding var text: String
    var isFocused: FocusState<Bool>.Binding? = nil

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: "magnifyingglass")
                .font(.caption)
                .foregroundStyle(.secondary)
            if let isFocused {
                TextField("搜索", text: $text)
                    .textFieldStyle(.plain)
                    .focused(isFocused)
                    #if os(macOS)
                    .onSubmit {
                        NSApp.keyWindow?.makeFirstResponder(nil)
                    }
                    #endif
            } else {
                TextField("搜索", text: $text)
                    .textFieldStyle(.plain)
                    #if os(macOS)
                    .onSubmit {
                        NSApp.keyWindow?.makeFirstResponder(nil)
                    }
                    #endif
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .frame(width: 160, height: 28)
        .background(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .fill(Color.primary.opacity(0.06))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .stroke((isFocused?.wrappedValue ?? false) ? Color.accentColor.opacity(0.6) : Color.primary.opacity(0.12), lineWidth: 1)
        )
        .accessibilityLabel("搜索")
        .accessibilityIdentifier(UIAccessibilityID.toolbarSearchField)
    }
}

struct ToolbarIconButton: View {
    let systemImage: String
    var title: String? = nil
    var isActive: Bool = false
    var activeTint: Color = .accentColor
    var helpText: String? = nil
    var showIndicatorDot: Bool = false
    var action: (() -> Void)? = nil

    @State private var isHovered = false

    var body: some View {
        Group {
            if let action {
                Button(action: action) {
                    content
                }
                .buttonStyle(.plain)
            } else {
                content
            }
        }
        .ifLet(helpText) { view, help in
            view.help(help)
        }
    }

    private var minHitSize: CGFloat {
        #if os(iOS)
        44
        #else
        28
        #endif
    }

    private var content: some View {
        HStack(spacing: 4) {
            Image(systemName: systemImage)
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(isActive ? activeTint : (isHovered ? Color.primary : Color.secondary))

            if let title {
                Text(title)
                    .font(.caption)
                    .foregroundStyle(isActive ? Color.primary : Color.secondary)
            }

            if showIndicatorDot {
                Circle()
                    .fill(activeTint)
                    .frame(width: 4, height: 4)
            }
        }
        .padding(.horizontal, title == nil ? 0 : 8)
        .frame(width: title == nil ? 28 : nil, height: 28)
        .frame(minWidth: 28)
        .background(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .fill(isActive ? activeTint.opacity(0.15) : (isHovered ? Color.primary.opacity(0.08) : Color.primary.opacity(0.04)))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .stroke(isActive ? activeTint.opacity(0.35) : (isHovered ? Color.primary.opacity(0.18) : Color.primary.opacity(0.08)), lineWidth: 1)
        )
        .frame(minWidth: minHitSize, minHeight: minHitSize)
        .contentShape(Rectangle())
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
    }
}

struct UnifiedLibraryToolbarGroup<Controls: View>: ToolbarContent {
    @Binding var performanceModeEnabled: Bool
    @EnvironmentObject private var store: AppStore
    @State private var isDisconnectConfirmationPresented = false
    @ViewBuilder var pageControls: () -> Controls

    init(performanceModeEnabled: Binding<Bool>, @ViewBuilder pageControls: @escaping () -> Controls = { EmptyView() }) {
        self._performanceModeEnabled = performanceModeEnabled
        self.pageControls = pageControls
    }

    private var groupPlacement: ToolbarItemPlacement {
        #if os(macOS)
        return .automatic
        #else
        return .topBarTrailing
        #endif
    }

    var body: some ToolbarContent {
        ToolbarItemGroup(placement: groupPlacement) {
            pageControls()

            #if os(macOS)
            if store.currentServer == nil && store.isOfflineBrowsing {
                ToolbarDivider()
                Button {
                    store.isConnectionSheetPresented = true
                } label: {
                    ToolbarIconButton(systemImage: "antenna.radiowaves.left.and.right", helpText: "连接服务端")
                }
                .buttonStyle(.plain)
                .accessibilityLabel("连接服务端")
            }
            #else
            Menu {
                Toggle(isOn: $performanceModeEnabled) {
                    Label("性能模式（极简渲染）", systemImage: performanceModeEnabled ? "gauge.with.dots.needle.50percent" : "speedometer")
                }

                if store.currentServer != nil {
                    Divider()
                    Button(role: .destructive) {
                        isDisconnectConfirmationPresented = true
                    } label: {
                        Label("断开当前服务端", systemImage: "power")
                    }
                } else if store.isOfflineBrowsing {
                    Divider()
                    Button {
                        store.isConnectionSheetPresented = true
                    } label: {
                        Label("连接服务端", systemImage: "antenna.radiowaves.left.and.right")
                    }
                }
            } label: {
                ToolbarIconButton(systemImage: "ellipsis.circle", helpText: "更多选项")
            }
            .accessibilityLabel("更多选项")
            .confirmationDialog(
                "确定断开当前服务端？",
                isPresented: $isDisconnectConfirmationPresented,
                titleVisibility: .visible
            ) {
                Button("断开连接", role: .destructive) {
                    store.disconnect()
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("断开后将回到服务端选择页面。")
            }
            #endif
        }
    }
}

private extension View {
    @ViewBuilder
    func ifLet<Value, Content: View>(_ value: Value?, transform: (Self, Value) -> Content) -> some View {
        if let value {
            transform(self, value)
        } else {
            self
        }
    }
}


struct ToolbarTitleSubtitleView: View, Equatable {
    let title: String
    let subtitle: String?

    var body: some View {
        VStack(spacing: 2) {
            Text(title)
                .font(.title3)
                .fontWeight(.semibold)
                .lineLimit(1)

            if let subtitle, !subtitle.isEmpty {
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
        }
    }
}

struct ToolbarPillLabel: View {
    let title: String
    let systemImage: String

    var body: some View {
        Label(title, systemImage: systemImage)
            .font(.caption)
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(
                Capsule()
                    .fill(Color.white.opacity(0.14))
            )
            .overlay(
                Capsule()
                    .stroke(Color.white.opacity(0.25), lineWidth: 1)
            )
    }
}

#if os(macOS)
struct ToolbarTitleMenu: View {
    @Binding var selection: SidebarDestination
    let subtitle: String?

    @State private var isHovered = false

    private let browseItems: [SidebarDestination] = [.home, .artists, .albums, .tracks, .unreported]
    private let deepContentItems: [SidebarDestination] = [.sonicLens]

    var body: some View {
        Menu {
            Section("浏览") {
                ForEach(browseItems, id: \.self) { item in
                    destinationButton(for: item)
                }
            }

            Section("深度内容") {
                ForEach(deepContentItems, id: \.self) { item in
                    destinationButton(for: item)
                }
            }
        } label: {
            HStack(spacing: 5) {
                ToolbarTitleSubtitleView(
                    title: selection.title,
                    subtitle: subtitle
                )
                .equatable()

                Image(systemName: "chevron.down")
                    .font(.system(size: 9, weight: .bold))
                    .foregroundStyle(.secondary)
                    .padding(.top, 1)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 4)
            .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(isHovered ? Color.primary.opacity(0.06) : Color.clear)
            )
            .contentShape(Rectangle())
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.15)) {
                isHovered = hovering
            }
        }
        .help("点击快速切换模块 (⌃1~⌃5)")
        .accessibilityIdentifier(UIAccessibilityID.toolbarTitleMenu)
    }

    @ViewBuilder
    private func destinationButton(for item: SidebarDestination) -> some View {
        Toggle(isOn: Binding(
            get: { selection == item },
            set: { if $0 { selection = item } }
        )) {
            Label(item.title, systemImage: item.systemImage)
        }
        .keyboardShortcut(item.keyboardShortcutKey, modifiers: .control)
    }
}

enum MacNowPlayingQuickFavoriteShortcut {
    static let periodKeyCode: UInt16 = 47
    static let keypadDecimalKeyCode: UInt16 = 65

    static func shouldTrigger(
        keyCode: UInt16? = nil,
        charactersIgnoringModifiers: String?,
        modifierFlags: NSEvent.ModifierFlags,
        isRepeat: Bool,
        isAppActive: Bool,
        isSameWindow: Bool,
        isKeyWindow: Bool,
        hasAttachedSheet: Bool,
        hasModalWindow: Bool,
        isTextInputFocused: Bool,
        hasMarkedText: Bool,
        hasActiveNowPlaying: Bool
    ) -> Bool {
        guard hasActiveNowPlaying,
              !isRepeat,
              isAppActive,
              isSameWindow,
              isKeyWindow,
              !hasAttachedSheet,
              !hasModalWindow,
              !isTextInputFocused,
              !hasMarkedText else {
            return false
        }

        let blockedModifiers: NSEvent.ModifierFlags = [.command, .control, .option, .shift, .function]
        guard modifierFlags.intersection(blockedModifiers).isEmpty else {
            return false
        }

        return keyCode == periodKeyCode
            || keyCode == keypadDecimalKeyCode
            || charactersIgnoringModifiers == "."
            || charactersIgnoringModifiers == "。"
    }
}

enum MacNowPlayingSpaceShortcut {
    static let spaceKeyCode: UInt16 = 49

    static func shouldTrigger(
        keyCode: UInt16,
        charactersIgnoringModifiers: String?,
        modifierFlags: NSEvent.ModifierFlags,
        isRepeat: Bool,
        isAppActive: Bool,
        isSameWindow: Bool,
        isKeyWindow: Bool,
        hasAttachedSheet: Bool,
        hasModalWindow: Bool,
        isTextInputFocused: Bool,
        hasMarkedText: Bool,
        isInteractiveControlFocused: Bool,
        canControlPlayback: Bool
    ) -> Bool {
        guard canControlPlayback,
              !isRepeat,
              isAppActive,
              isSameWindow,
              isKeyWindow,
              !hasAttachedSheet,
              !hasModalWindow,
              !isTextInputFocused,
              !hasMarkedText,
              !isInteractiveControlFocused else {
            return false
        }

        let blockedModifiers: NSEvent.ModifierFlags = [.command, .control, .option, .shift, .function]
        guard modifierFlags.intersection(blockedModifiers).isEmpty else {
            return false
        }

        return keyCode == spaceKeyCode || charactersIgnoringModifiers == " "
    }
}

@MainActor
private final class MacNowPlayingShortcutMonitor {
    private static let logger = Logger(subsystem: "com.vincentchyu.soniclens-bridge", category: "MacShortcut")
    private static let escapeKeyCode: UInt16 = 53
    private weak var hostWindow: NSWindow?
    nonisolated(unsafe) private var monitor: Any?
    private var canTriggerQuickFavorite: (@MainActor () -> Bool)?
    private var onTriggerQuickFavorite: (@MainActor () -> Void)?
    private var canTriggerSpacePlayback: (@MainActor () -> Bool)?
    private var onTriggerSpacePlayback: (@MainActor () -> Void)?

    func start(
        window: NSWindow?,
        canTriggerQuickFavorite: @escaping @MainActor () -> Bool,
        onTriggerQuickFavorite: @escaping @MainActor () -> Void,
        canTriggerSpacePlayback: @escaping @MainActor () -> Bool,
        onTriggerSpacePlayback: @escaping @MainActor () -> Void
    ) {
        if let window {
            hostWindow = window
        }
        self.canTriggerQuickFavorite = canTriggerQuickFavorite
        self.onTriggerQuickFavorite = onTriggerQuickFavorite
        self.canTriggerSpacePlayback = canTriggerSpacePlayback
        self.onTriggerSpacePlayback = onTriggerSpacePlayback

        guard monitor == nil else { return }
        monitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] event in
            guard Thread.isMainThread else { return event }
            let keyCode = event.keyCode
            let characters = event.charactersIgnoringModifiers
            let modifierRawValue = event.modifierFlags.rawValue
            let isRepeat = event.isARepeat
            let eventWindowNumber = event.windowNumber

            let shouldConsume = MainActor.assumeIsolated { [weak self] in
                guard let self else { return false }
                return self.handleKeyDown(
                    keyCode: keyCode,
                    charactersIgnoringModifiers: characters,
                    modifierFlags: NSEvent.ModifierFlags(rawValue: modifierRawValue),
                    isRepeat: isRepeat,
                    eventWindowNumber: eventWindowNumber
                )
            }
            return shouldConsume ? nil : event
        }
    }

    func stop() {
        if let monitor {
            NSEvent.removeMonitor(monitor)
            self.monitor = nil
        }
        canTriggerQuickFavorite = nil
        onTriggerQuickFavorite = nil
        canTriggerSpacePlayback = nil
        onTriggerSpacePlayback = nil
        hostWindow = nil
    }

    private func handleKeyDown(
        keyCode: UInt16,
        charactersIgnoringModifiers: String?,
        modifierFlags: NSEvent.ModifierFlags,
        isRepeat: Bool,
        eventWindowNumber: Int
    ) -> Bool {
        let targetWindow = NSApp.window(withWindowNumber: eventWindowNumber) ?? NSApp.keyWindow
        let firstResponder = targetWindow?.firstResponder
        let isTextInputFocused = (firstResponder is NSText)
            || (firstResponder is NSTextField)
            || (firstResponder is NSSearchField)
        let isInteractiveControlFocused = !isTextInputFocused && (
            (firstResponder is NSButton)
            || (firstResponder is NSPopUpButton)
            || (firstResponder is NSSegmentedControl)
            || (firstResponder is NSSlider)
        )
        let hasMarkedText = (firstResponder as? NSTextInputClient)?.hasMarkedText() ?? false
        let isSameWindow = (hostWindow == nil) ? (targetWindow != nil) : (targetWindow === hostWindow)
        let isKeyWindow = targetWindow?.isKeyWindow ?? false
        let hasAttachedSheet = targetWindow?.attachedSheet != nil
        let hasModalWindow = NSApp.modalWindow != nil

        // 在主窗口搜索框等文本输入框中按 Escape（且无未上屏候选词、无弹窗/Sheet）时释放焦点，
        // 避免 firstResponder 长期残留导致 Space / . 快捷键静默失效。
        if keyCode == Self.escapeKeyCode,
           !isRepeat,
           isTextInputFocused,
           !hasMarkedText,
           NSApp.isActive,
           isSameWindow,
           isKeyWindow,
           !hasAttachedSheet,
           !hasModalWindow {
            targetWindow?.makeFirstResponder(nil)
            return true
        }

        let canQuickFavorite = canTriggerQuickFavorite?() ?? false
        if MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
            keyCode: keyCode,
            charactersIgnoringModifiers: charactersIgnoringModifiers,
            modifierFlags: modifierFlags,
            isRepeat: isRepeat,
            isAppActive: NSApp.isActive,
            isSameWindow: isSameWindow,
            isKeyWindow: isKeyWindow,
            hasAttachedSheet: hasAttachedSheet,
            hasModalWindow: hasModalWindow,
            isTextInputFocused: isTextInputFocused,
            hasMarkedText: hasMarkedText,
            hasActiveNowPlaying: canQuickFavorite
        ) {
            onTriggerQuickFavorite?()
            return true
        }

        let canSpacePlayback = canTriggerSpacePlayback?() ?? false
        if MacNowPlayingSpaceShortcut.shouldTrigger(
            keyCode: keyCode,
            charactersIgnoringModifiers: charactersIgnoringModifiers,
            modifierFlags: modifierFlags,
            isRepeat: isRepeat,
            isAppActive: NSApp.isActive,
            isSameWindow: isSameWindow,
            isKeyWindow: isKeyWindow,
            hasAttachedSheet: hasAttachedSheet,
            hasModalWindow: hasModalWindow,
            isTextInputFocused: isTextInputFocused,
            hasMarkedText: hasMarkedText,
            isInteractiveControlFocused: isInteractiveControlFocused,
            canControlPlayback: canSpacePlayback
        ) {
            onTriggerSpacePlayback?()
            return true
        }

        let isPeriodCandidate = keyCode == MacNowPlayingQuickFavoriteShortcut.periodKeyCode
            || keyCode == MacNowPlayingQuickFavoriteShortcut.keypadDecimalKeyCode
            || charactersIgnoringModifiers == "."
            || charactersIgnoringModifiers == "。"
        let isSpaceCandidate = keyCode == MacNowPlayingSpaceShortcut.spaceKeyCode
            || charactersIgnoringModifiers == " "
        if (isPeriodCandidate || isSpaceCandidate), !isRepeat {
            Self.logger.debug(
                "快捷键未触发 key=\(isSpaceCandidate ? "Space" : ".", privacy: .public) keyCode=\(keyCode) modifiers=\(modifierFlags.rawValue) active=\(NSApp.isActive) sameWin=\(isSameWindow) keyWin=\(isKeyWindow) sheet=\(hasAttachedSheet) modal=\(hasModalWindow) textFocus=\(isTextInputFocused) marked=\(hasMarkedText) ctrlFocus=\(isInteractiveControlFocused) canFav=\(canQuickFavorite) canPlay=\(canSpacePlayback)"
            )
        }

        return false
    }

    deinit {
        if let monitor {
            NSEvent.removeMonitor(monitor)
        }
    }
}

private struct MacWindowHostProbe: NSViewRepresentable {
    let onWindowChange: (NSWindow?) -> Void

    func makeNSView(context: Context) -> ProbeView {
        let view = ProbeView(frame: .zero)
        view.onWindowChange = onWindowChange
        return view
    }

    func updateNSView(_ nsView: ProbeView, context: Context) {
        nsView.onWindowChange = onWindowChange
        if let window = nsView.window {
            onWindowChange(window)
        }
    }

    final class ProbeView: NSView {
        var onWindowChange: ((NSWindow?) -> Void)?

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            onWindowChange?(window)
        }
    }
}
#endif

enum SidebarVisibilityTogglePolicy {
    static func nextVisibility(
        from current: NavigationSplitViewVisibility,
        isNowPlayingVisible: Bool
    ) -> NavigationSplitViewVisibility? {
        guard !isNowPlayingVisible else { return nil }
        return current == .detailOnly ? .all : .detailOnly
    }
}

struct MenuSelectionRow: View {
    let title: String
    let isSelected: Bool

    var body: some View {
        HStack(spacing: 10) {
            Text(title)
            Spacer(minLength: 12)
            if isSelected {
                Image(systemName: "checkmark")
                    .font(.caption.weight(.semibold))
            }
        }
    }
}

enum LibraryStatusSummary {
    static func album(sort: LibrarySort) -> String? {
        guard !sort.isDefault else { return nil }
        return sort.rawValue
    }

    static func track(sort: LibrarySort, filter: TrackFilter) -> String? {
        var parts: [String] = []
        if !sort.isDefault {
            parts.append(sort.rawValue)
        }
        if !filter.isDefault {
            parts.append(filter.rawValue)
        }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }
}

struct LibraryStatusSummaryChip: View {
    let text: String

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "arrow.up.arrow.down")
                .font(.caption2.weight(.semibold))
                .foregroundStyle(.secondary)
            Text(text)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineLimit(1)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(
            Capsule()
                .fill(Color.white.opacity(0.12))
        )
        .overlay(
            Capsule()
                .stroke(Color.white.opacity(0.18), lineWidth: 1)
        )
    }
}

extension LibrarySort {
    var isDefault: Bool {
        self == .recent
    }
}

extension TrackFilter {
    var isDefault: Bool {
        self == .all
    }
}
