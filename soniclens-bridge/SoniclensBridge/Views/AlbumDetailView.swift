import SwiftUI
import Combine

@ViewBuilder
func albumDetailDestination(albumID: Int64, selectedTab: AlbumDetailTab = .info) -> some View {
    AlbumDetailView(albumID: albumID, selectedTab: selectedTab)
}

private struct OpenAlbumActionKey: EnvironmentKey {
    static let defaultValue: ((Int64) -> Void)? = nil
}

extension EnvironmentValues {
    var openAlbumAction: ((Int64) -> Void)? {
        get { self[OpenAlbumActionKey.self] }
        set { self[OpenAlbumActionKey.self] = newValue }
    }
}

/// 跨端统一的专辑详情跳转触发器：
/// - 若上层注入了 `onOpenAlbum`（如全屏播放浮层）或 `openAlbumAction`（如 macOS `NavigationCoordinator`），通过回调触发；
/// - 否则在 iOS/iPadOS 的 `NavigationStack` 内部直接使用 `NavigationLink` 推入专辑详情。
struct AlbumNavigationTrigger<Label: View>: View {
    let albumID: Int64
    var onOpenAlbum: ((Int64) -> Void)? = nil
    @ViewBuilder let label: () -> Label

    @Environment(\.openAlbumAction) private var openAlbumAction

    var body: some View {
        if let action = onOpenAlbum ?? openAlbumAction {
            Button {
                action(albumID)
            } label: {
                label()
            }
            .buttonStyle(.plain)
            #if os(macOS)
            .onHover { hovering in
                if hovering {
                    NSCursor.pointingHand.push()
                } else {
                    NSCursor.pop()
                }
            }
            #endif
        } else {
            NavigationLink(destination: albumDetailDestination(albumID: albumID)) {
                label()
            }
            .buttonStyle(.plain)
        }
    }
}

/// 跨端统一的「艺术家 · 专辑」副标题行：
/// - 仅当 `artistEnabled` 为 `true` 且艺术家名非空时渲染为可点击的艺术家详情链接；
/// - 仅当存在有效 `albumID` 时才将专辑名渲染为可点击跳转链接。
struct ClickableArtistAlbumLine: View {
    let artist: String
    let album: String?
    let albumID: Int64?
    var font: Font = SonicTypography.heroSubtitle()
    var artistColor: Color = SonicTheme.textSecondary
    var albumLinkColor: Color = SonicTheme.primary
    var lineLimit: Int? = 2
    var centered: Bool = false
    var artistEnabled: Bool = true
    var onOpenArtist: ((String) -> Void)? = nil
    var onOpenAlbum: ((Int64) -> Void)? = nil

    private var trimmedArtist: String {
        artist.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var trimmedAlbum: String? {
        guard let trimmed = album?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    private var validAlbumID: Int64? {
        guard let albumID, albumID > 0 else { return nil }
        return albumID
    }

    @ViewBuilder
    private func artistLabel(lineLimit: Int?, multilineAlignment: TextAlignment = .leading) -> some View {
        if artistEnabled && !trimmedArtist.isEmpty {
            ArtistNavigationTrigger(artistName: artist, onOpenArtist: onOpenArtist) {
                Text(artist)
                    .font(font)
                    .foregroundStyle(artistColor)
                    .lineLimit(lineLimit)
                    .multilineTextAlignment(multilineAlignment)
                    .contentShape(Rectangle())
            }
        } else {
            Text(artist)
                .font(font)
                .foregroundStyle(artistColor)
                .lineLimit(lineLimit)
                .multilineTextAlignment(multilineAlignment)
        }
    }

    var body: some View {
        if let trimmedAlbum {
            if let validAlbumID {
                HStack(spacing: 4) {
                    artistLabel(lineLimit: 1)
                    Text("·")
                        .font(font)
                        .foregroundStyle(artistColor)

                    AlbumNavigationTrigger(albumID: validAlbumID, onOpenAlbum: onOpenAlbum) {
                        HStack(spacing: 3) {
                            Text(trimmedAlbum)
                                .font(font)
                                .foregroundStyle(albumLinkColor)
                                .lineLimit(1)
                            Image(systemName: "chevron.right")
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(albumLinkColor.opacity(0.85))
                        }
                        .contentShape(Rectangle())
                    }
                    .accessibilityLabel("查看专辑 \(trimmedAlbum)")
                }
                .frame(maxWidth: centered ? .infinity : nil, alignment: centered ? .center : .leading)
            } else {
                HStack(spacing: 4) {
                    artistLabel(lineLimit: 1)
                    Text("· \(trimmedAlbum)")
                        .font(font)
                        .foregroundStyle(artistColor)
                        .lineLimit(lineLimit)
                }
                .frame(maxWidth: centered ? .infinity : nil, alignment: centered ? .center : .leading)
            }
        } else {
            artistLabel(lineLimit: lineLimit, multilineAlignment: centered ? .center : .leading)
        }
    }
}

/// 跨端统一的纯专辑名展示（用于「曲目档案」网格等位置）。
struct ClickableAlbumValueView: View {
    let album: String
    let albumID: Int64?
    var font: Font = SonicTypography.listPrimary()
    var textColor: Color = SonicTheme.textPrimary
    var linkColor: Color = SonicTheme.primary
    var onOpenAlbum: ((Int64) -> Void)? = nil

    private var validAlbumID: Int64? {
        guard let albumID, albumID > 0 else { return nil }
        return albumID
    }

    var body: some View {
        if let validAlbumID, !album.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            AlbumNavigationTrigger(albumID: validAlbumID, onOpenAlbum: onOpenAlbum) {
                HStack(spacing: 4) {
                    Text(album)
                        .font(font)
                        .foregroundStyle(linkColor)
                        .lineLimit(2)
                    Image(systemName: "chevron.right")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(linkColor.opacity(0.85))
                }
                .contentShape(Rectangle())
            }
            .accessibilityLabel("查看专辑 \(album)")
        } else {
            Text(album)
                .font(font)
                .foregroundStyle(textColor)
                .monospacedDigit()
                .lineLimit(2)
        }
    }
}

struct AlbumDetailView: View {
    @EnvironmentObject private var store: AppStore
    @EnvironmentObject private var navigationCoordinator: NavigationCoordinator
    @Environment(FavoriteStore.self) private var favoriteStore
    @EnvironmentObject private var insightCoordinator: InsightAnalysisCoordinator
    @StateObject private var viewModel: AlbumDetailViewModel

    let albumID: Int64
    @State private var isCurationExpanded: Bool = false
    @State private var selectedTab: AlbumDetailTab = .info
    @State private var isNeoDBManageSheetPresented: Bool = false
    @State private var isCurationSheetPresented: Bool = false
    @State private var isCurationSheetExpanded: Bool = true

    init(albumID: Int64, selectedTab: AlbumDetailTab = .info) {
        self.albumID = albumID
        _selectedTab = State(initialValue: selectedTab)
        _viewModel = StateObject(wrappedValue: AlbumDetailViewModel())
    }

    private var isPhoneLayout: Bool {
        #if os(iOS)
        UIDevice.current.userInterfaceIdiom == .phone
        #else
        false
        #endif
    }

    var body: some View {
        ZStack {
            if let message = viewModel.errorMessage {
                ErrorBanner(message: message)
                    .padding(16)
            }

            if let detail = viewModel.detail {
                AlbumDetailPlatformContainer(
                    albumID: albumID,
                    detail: detail,
                    resolvedArtworkURL: viewModel.resolvedArtworkURL,
                    candidates: viewModel.candidates,
                    favoriteTrackIDs: viewModel.favoriteTrackIDs,
                    trackPresentation: viewModel.trackPresentation,
                    albumInsights: viewModel.albumInsights,
                    neodbContext: viewModel.neodbContext,
                    listeningStats: viewModel.listeningStats,
                    isLoadingNeoDB: viewModel.isLoadingNeoDB,
                    isLoadingNeoDBComments: viewModel.isLoadingNeoDBComments,
                    showNeoDBUnmatchedHint: viewModel.didAttemptNeoDBAutoMatch && viewModel.neodbContext?.bound != true && !viewModel.isLoadingNeoDB,
                    onOpenNeoDBManage: { isNeoDBManageSheetPresented = true },
                    albumInsightGenerationState: viewModel.albumInsightGenerationState,
                    generationStatusMessage: viewModel.generationStatusMessage,
                    activeInsightJob: viewModel.activeInsightJob,
                    selectedTab: $selectedTab,
                    isCurationExpanded: $isCurationExpanded,
                    isSearchingCandidates: viewModel.isSearchingCandidates,
                    onSearch: searchCandidates,
                    onConfirm: confirmCandidate,
                    onGenerateInsight: startAlbumInsightGeneration,
                    selectedInsightIndex: $viewModel.selectedInsightIndex,
                    insightViewMode: $viewModel.insightViewMode
                )
            }

            if viewModel.isLoading && viewModel.detail == nil {
                LoadingOverlay()
            }

            if !viewModel.isLoading, viewModel.detail == nil, viewModel.errorMessage == nil {
                EmptyStateView(
                    title: store.currentServer == nil ? "离线模式" : "暂无专辑详情",
                    subtitle: store.currentServer == nil ? "连接服务端后可加载完整专辑曲目与音眸解析。" : "请稍后重试或返回重进。"
                )
                .padding(32)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(SonicTheme.background)
        #if os(macOS)
        .macDetailAddressToolbar()
        #else
        .navigationTitle("专辑详情")
        #endif
        .toolbar {
            if isPhoneLayout {
                shareMenu
            } else {
                exportMenu
            }
        }
        .onChange(of: viewModel.detail?.displayName) { _, newTitle in
            guard let newTitle else { return }
            navigationCoordinator.registerTitle(newTitle, for: .albumDetail(albumID: albumID))
        }
        .task(id: albumID) {
            if let server = store.currentServer {
                await viewModel.load(using: server, albumID: albumID, favoriteKeys: favoriteStore.favoriteKeys)
                if let displayName = viewModel.detail?.displayName {
                    navigationCoordinator.registerTitle(displayName, for: .albumDetail(albumID: albumID))
                }
                await viewModel.syncInsightJob(insightCoordinator.activeJob, using: server, albumID: albumID, forceRefresh: true)
                await insightCoordinator.reconcileIfNeeded(using: server)
            }
        }
        .task(id: insightJobTaskToken) {
            guard let server = store.currentServer else { return }
            await viewModel.syncInsightJob(matchingInsightJob, using: server, albumID: albumID)
        }
        .onDisappear {
            insightCoordinator.clearTerminalJobIfMatching(albumID: albumID)
        }
        .onReceive(NotificationCenter.default.publisher(for: .librarySyncDidUpdate)) { _ in
            guard let server = store.currentServer, viewModel.detail != nil else { return }
            Task {
                await viewModel.refreshTracks(using: server, albumID: albumID, favoriteKeys: favoriteStore.favoriteKeys)
            }
        }
        .onChange(of: viewModel.selectedAIPlatform) { _, newValue in
            guard viewModel.isModelPickerPresented, let server = store.currentServer, !newValue.isEmpty else { return }
            Task {
                try? await viewModel.selectAIPlatform(newValue, using: server)
            }
        }
        .sheet(isPresented: $isNeoDBManageSheetPresented) {
            AlbumNeoDBManageSheet(
                albumTitle: viewModel.detail?.displayName ?? "当前专辑",
                albumArtist: viewModel.detail?.artist ?? "",
                neodbContext: viewModel.neodbContext,
                candidates: viewModel.neodbCandidates,
                isSearching: viewModel.isSearchingNeoDBCandidates,
                isMutating: viewModel.isMutatingNeoDB,
                errorMessage: viewModel.neodbErrorMessage,
                onSearch: { query in
                    guard let server = store.currentServer else { return }
                    Task { await viewModel.searchNeoDBCandidates(using: server, albumID: albumID, query: query) }
                },
                onBind: { target in
                    guard let server = store.currentServer else { return }
                    Task {
                        await viewModel.bindNeoDB(using: server, albumID: albumID, target: target)
                    }
                },
                onRefresh: {
                    guard let server = store.currentServer else { return }
                    Task { await viewModel.refreshNeoDB(using: server, albumID: albumID) }
                },
                onUnbind: {
                    guard let server = store.currentServer else { return }
                    Task { await viewModel.unbindNeoDB(using: server, albumID: albumID) }
                },
                onClose: {
                    isNeoDBManageSheetPresented = false
                }
            )
            #if os(macOS)
            .frame(minWidth: 580, idealWidth: 640, minHeight: 560, idealHeight: 620)
            #else
            .presentationDetents([.large])
            .presentationDragIndicator(.visible)
            #endif
        }
        .sheet(isPresented: $isCurationSheetPresented) {
            if let detail = viewModel.detail {
                NavigationStack {
                    ScrollView {
                        AlbumCurationSection(
                            albumID: albumID,
                            detail: detail,
                            candidates: viewModel.candidates,
                            isExpanded: $isCurationSheetExpanded,
                            isCompact: isPhoneLayout,
                            isSearchingCandidates: viewModel.isSearchingCandidates,
                            onSearch: searchCandidates,
                            onConfirm: confirmCandidate
                        )
                        .padding(isPhoneLayout ? 16 : 24)
                    }
                    .navigationTitle("版本归因维护")
                    #if os(iOS)
                    .navigationBarTitleDisplayMode(.inline)
                    #endif
                    .toolbar {
                        ToolbarItem(placement: .confirmationAction) {
                            Button("完成") {
                                isCurationSheetPresented = false
                            }
                        }
                    }
                }
                #if os(macOS)
                .frame(minWidth: 520, idealWidth: 580, minHeight: 460, idealHeight: 540)
                #else
                .presentationDetents([.medium, .large])
                .presentationDragIndicator(.visible)
                #endif
            }
        }
        #if os(macOS)
        .popover(isPresented: modelPickerPresentedBinding, arrowEdge: .top) {
            InsightModelPickerContent(
                subjectLabel: "专辑",
                selectedAIPlatform: $viewModel.selectedAIPlatform,
                selectedAIModel: $viewModel.selectedAIModel,
                availableAIPlatforms: viewModel.availableAIPlatforms,
                availableAIModels: viewModel.availableAIModels,
                isConfirmDisabled: viewModel.selectedAIPlatform.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                    || viewModel.availableAIModels.isEmpty
                    || viewModel.albumInsightGenerationState == .loadingModels
                    || viewModel.albumInsightGenerationState == .generating
                    || viewModel.selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                onCancel: { viewModel.dismissModelPicker() },
                onConfirm: { confirmAlbumInsightGeneration() }
            )
                .padding(18)
                .frame(width: 360)
        }
        #else
        .sheet(isPresented: modelPickerPresentedBinding) {
            NavigationStack {
                InsightModelPickerContent(
                    subjectLabel: "专辑",
                    selectedAIPlatform: $viewModel.selectedAIPlatform,
                    selectedAIModel: $viewModel.selectedAIModel,
                    availableAIPlatforms: viewModel.availableAIPlatforms,
                    availableAIModels: viewModel.availableAIModels,
                    isConfirmDisabled: viewModel.selectedAIPlatform.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                        || viewModel.availableAIModels.isEmpty
                        || viewModel.albumInsightGenerationState == .loadingModels
                        || viewModel.albumInsightGenerationState == .generating
                        || viewModel.selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                    onCancel: { viewModel.dismissModelPicker() },
                    onConfirm: { confirmAlbumInsightGeneration() }
                )
                .padding(20)
                .navigationTitle("选择音眸模型")
                .navigationBarTitleDisplayMode(.inline)
            }
            .presentationDetents(isPhoneLayout ? [.medium, .large] : [.fraction(0.45), .large])
            .presentationDragIndicator(.visible)
        }
        #endif
    }

    private func openSharePreview(scene: ShareScene) {
        print("[ShareTiming] 1. [专辑] openSharePreview 触发, scene: \(scene)")
        guard let detail = viewModel.detail else {
            print("[ShareTiming] [专辑] viewModel.detail 为 nil，中断")
            return
        }
        let tBuildStart = CFAbsoluteTimeGetCurrent()
        let payload = SharePayloadBuilder.buildAlbum(
            scene: scene,
            albumDetail: detail,
            albumInsight: currentAlbumInsight,
            resolvedArtworkURL: viewModel.resolvedArtworkURL
        )
        let tBuildEnd = CFAbsoluteTimeGetCurrent()
        print("[ShareTiming] 2. [专辑] SharePayloadBuilder.buildAlbum 耗时: \(String(format: "%.2f", (tBuildEnd - tBuildStart) * 1000)) ms")
        store.presentSharePreview(payload: payload)
    }

    private func searchCandidates() {
        guard let server = store.currentServer else { return }
        Task { await viewModel.searchCandidates(using: server, albumID: albumID) }
    }

    private func confirmCandidate(_ candidate: ReleaseCandidate) {
        guard let server = store.currentServer else { return }
        Task { await viewModel.confirmSelection(using: server, albumID: albumID, candidate: candidate) }
    }

    private func refreshNeoDB() {
        guard let server = store.currentServer else { return }
        Task { await viewModel.refreshNeoDB(using: server, albumID: albumID) }
    }

    @ViewBuilder
    private var neodbMenuItems: some View {
        if viewModel.neodbContext?.bound == true {
            Button {
                isNeoDBManageSheetPresented = true
            } label: {
                Label("管理 NeoDB 资料", systemImage: "books.vertical")
            }
            Button {
                refreshNeoDB()
            } label: {
                Label("刷新 NeoDB 资料", systemImage: "arrow.clockwise")
            }
        } else {
            Button {
                isNeoDBManageSheetPresented = true
            } label: {
                Label(
                    viewModel.isLoadingNeoDB ? "正在加载 NeoDB…（可手动关联）" : "关联 NeoDB 资料",
                    systemImage: "books.vertical"
                )
            }
        }

        Button {
            isCurationSheetPresented = true
        } label: {
            Label("匹配 MusicBrainz 版本…", systemImage: "opticaldisc")
        }
    }

    @ToolbarContentBuilder
    private var exportMenu: some ToolbarContent {
        ToolbarItem(placement: .primaryAction) {
            Menu {
                Button("导出海报：基础信息") {
                    openSharePreview(scene: .albumInfo)
                }
                Button("导出海报：音眸专辑") {
                    openSharePreview(scene: .albumInsight)
                }
                Divider()
                neodbMenuItems
            } label: {
                Label("导出/更多", systemImage: "ellipsis.circle")
            }
            .disabled(viewModel.detail == nil)
        }
    }

    @ToolbarContentBuilder
    private var shareMenu: some ToolbarContent {
        ToolbarItem(placement: .primaryAction) {
            Menu {
                Button("分享：基础信息") {
                    openSharePreview(scene: .albumInfo)
                }
                Button("分享：音眸") {
                    openSharePreview(scene: .albumInsight)
                }
                Divider()
                neodbMenuItems
            } label: {
                Label("更多", systemImage: "ellipsis.circle")
            }
            .disabled(viewModel.detail == nil)
        }
    }

    private var modelPickerPresentedBinding: Binding<Bool> {
        Binding(
            get: { viewModel.isModelPickerPresented },
            set: { presented in
                if presented {
                    viewModel.isModelPickerPresented = true
                } else {
                    viewModel.dismissModelPicker()
                }
            }
        )
    }

    private func startAlbumInsightGeneration() {
        guard let server = store.currentServer else { return }
        selectedTab = .insights
        Task {
            await viewModel.beginAlbumInsightGeneration(using: server)
        }
    }

    private func confirmAlbumInsightGeneration() {
        guard let server = store.currentServer else { return }
        selectedTab = .insights
        Task {
            await viewModel.confirmAlbumInsightGeneration(
                using: server,
                coordinator: insightCoordinator,
                albumID: albumID
            )
        }
    }

    private var matchingInsightJob: InsightAnalysisJob? {
        guard let activeJob = insightCoordinator.activeJob, activeJob.matches(albumID: albumID) else {
            return nil
        }
        return activeJob
    }

    private var insightJobTaskToken: String {
        guard let job = matchingInsightJob else { return "none" }
        return job.progressSyncToken
    }

    private var currentAlbumInsight: AlbumInsight? {
        guard viewModel.albumInsights.indices.contains(viewModel.selectedInsightIndex) else {
            return viewModel.albumInsights.primaryInsight
        }
        return viewModel.albumInsights[viewModel.selectedInsightIndex]
    }
}

struct AlbumDetailPlatformContainer: View {
    let albumID: Int64
    let detail: AlbumDetail
    let resolvedArtworkURL: String?
    let candidates: [ReleaseCandidate]
    let favoriteTrackIDs: Set<Int64>
    let trackPresentation: AlbumTrackPresentation
    let albumInsights: [AlbumInsight]
    var neodbContext: AlbumNeoDBContextPreview? = nil
    var listeningStats: AlbumListeningStats? = nil
    var isLoadingNeoDB: Bool = false
    var isLoadingNeoDBComments: Bool = false
    var showNeoDBUnmatchedHint: Bool = false
    var onOpenNeoDBManage: (() -> Void)? = nil
    let albumInsightGenerationState: InsightGenerationState
    let generationStatusMessage: String?
    var activeInsightJob: InsightAnalysisJob? = nil
    @Binding var selectedTab: AlbumDetailTab
    @Binding var isCurationExpanded: Bool
    let isSearchingCandidates: Bool
    let onSearch: () -> Void
    let onConfirm: (ReleaseCandidate) -> Void
    let onGenerateInsight: () -> Void
    @Binding var selectedInsightIndex: Int
    @Binding var insightViewMode: InsightViewMode

    var body: some View {
        #if os(iOS)
        if UIDevice.current.userInterfaceIdiom == .phone {
            PhoneAlbumDetailView(
                albumID: albumID,
                detail: detail,
                resolvedArtworkURL: resolvedArtworkURL,
                candidates: candidates,
                favoriteTrackIDs: favoriteTrackIDs,
                trackPresentation: trackPresentation,
                albumInsights: albumInsights,
                neodbContext: neodbContext,
                listeningStats: listeningStats,
                isLoadingNeoDB: isLoadingNeoDB,
                isLoadingNeoDBComments: isLoadingNeoDBComments,
                showNeoDBUnmatchedHint: showNeoDBUnmatchedHint,
                onOpenNeoDBManage: onOpenNeoDBManage,
                albumInsightGenerationState: albumInsightGenerationState,
                generationStatusMessage: generationStatusMessage,
                activeInsightJob: activeInsightJob,
                selectedTab: $selectedTab,
                isCurationExpanded: $isCurationExpanded,
                isSearchingCandidates: isSearchingCandidates,
                onSearch: onSearch,
                onConfirm: onConfirm,
                onGenerateInsight: onGenerateInsight,
                selectedInsightIndex: $selectedInsightIndex,
                insightViewMode: $insightViewMode
            )
        } else {
            RegularAlbumDetailView(
                albumID: albumID,
                detail: detail,
                resolvedArtworkURL: resolvedArtworkURL,
                candidates: candidates,
                favoriteTrackIDs: favoriteTrackIDs,
                trackPresentation: trackPresentation,
                albumInsights: albumInsights,
                neodbContext: neodbContext,
                listeningStats: listeningStats,
                isLoadingNeoDB: isLoadingNeoDB,
                isLoadingNeoDBComments: isLoadingNeoDBComments,
                showNeoDBUnmatchedHint: showNeoDBUnmatchedHint,
                onOpenNeoDBManage: onOpenNeoDBManage,
                albumInsightGenerationState: albumInsightGenerationState,
                generationStatusMessage: generationStatusMessage,
                activeInsightJob: activeInsightJob,
                selectedTab: $selectedTab,
                isCurationExpanded: $isCurationExpanded,
                isSearchingCandidates: isSearchingCandidates,
                onSearch: onSearch,
                onConfirm: onConfirm,
                onGenerateInsight: onGenerateInsight,
                selectedInsightIndex: $selectedInsightIndex,
                insightViewMode: $insightViewMode
            )
        }
        #else
        RegularAlbumDetailView(
            albumID: albumID,
            detail: detail,
            resolvedArtworkURL: resolvedArtworkURL,
            candidates: candidates,
            favoriteTrackIDs: favoriteTrackIDs,
            trackPresentation: trackPresentation,
            albumInsights: albumInsights,
            neodbContext: neodbContext,
            listeningStats: listeningStats,
            isLoadingNeoDB: isLoadingNeoDB,
            isLoadingNeoDBComments: isLoadingNeoDBComments,
            showNeoDBUnmatchedHint: showNeoDBUnmatchedHint,
            onOpenNeoDBManage: onOpenNeoDBManage,
            albumInsightGenerationState: albumInsightGenerationState,
            generationStatusMessage: generationStatusMessage,
            activeInsightJob: activeInsightJob,
            selectedTab: $selectedTab,
            isCurationExpanded: $isCurationExpanded,
            isSearchingCandidates: isSearchingCandidates,
            onSearch: onSearch,
            onConfirm: onConfirm,
            onGenerateInsight: onGenerateInsight,
            selectedInsightIndex: $selectedInsightIndex,
            insightViewMode: $insightViewMode
        )
        #endif
    }
}

private struct RegularAlbumDetailView: View {
    let albumID: Int64
    let detail: AlbumDetail
    let resolvedArtworkURL: String?
    let candidates: [ReleaseCandidate]
    let favoriteTrackIDs: Set<Int64>
    let trackPresentation: AlbumTrackPresentation
    let albumInsights: [AlbumInsight]
    var neodbContext: AlbumNeoDBContextPreview? = nil
    var listeningStats: AlbumListeningStats? = nil
    var isLoadingNeoDB: Bool = false
    var isLoadingNeoDBComments: Bool = false
    var showNeoDBUnmatchedHint: Bool = false
    var onOpenNeoDBManage: (() -> Void)? = nil
    let albumInsightGenerationState: InsightGenerationState
    let generationStatusMessage: String?
    var activeInsightJob: InsightAnalysisJob? = nil
    @Binding var selectedTab: AlbumDetailTab
    @Binding var isCurationExpanded: Bool
    let isSearchingCandidates: Bool
    let onSearch: () -> Void
    let onConfirm: (ReleaseCandidate) -> Void
    let onGenerateInsight: () -> Void
    @Binding var selectedInsightIndex: Int
    @Binding var insightViewMode: InsightViewMode

    var body: some View {
        EditorialTabbedScrollView(
            tabs: AlbumDetailTab.allCases,
            selectedTab: $selectedTab,
            title: \.title,
            compact: false,
            horizontalPadding: 24,
            topPadding: 24,
            headerSpacing: 20,
            contentSpacing: 24,
            accessibilityID: { UIAccessibilityID.editorialTab("albumDetail", $0.rawValue) }
        ) {
            AlbumHeroSection(
                detail: detail,
                resolvedArtworkURL: resolvedArtworkURL,
                layout: .regular,
                favoriteTrackCount: favoriteTrackIDs.count,
                trackCountOverride: trackPresentation.trackCount,
                totalDurationOverride: trackPresentation.totalDuration,
                neodbInfo: neodbContext?.album,
                isLoadingNeoDB: isLoadingNeoDB,
                showNeoDBUnmatchedHint: showNeoDBUnmatchedHint,
                onOpenNeoDBManage: onOpenNeoDBManage
            )
        } content: {
            AlbumDetailTabContent(
                albumID: albumID,
                detail: detail,
                candidates: candidates,
                favoriteTrackIDs: favoriteTrackIDs,
                trackPresentation: trackPresentation,
                albumInsights: albumInsights,
                neodbContext: neodbContext,
                listeningStats: listeningStats,
                isLoadingNeoDB: isLoadingNeoDB,
                isLoadingNeoDBComments: isLoadingNeoDBComments,
                albumInsightGenerationState: albumInsightGenerationState,
                generationStatusMessage: generationStatusMessage,
                activeInsightJob: activeInsightJob,
                selectedTab: selectedTab,
                isCurationExpanded: $isCurationExpanded,
                isSearchingCandidates: isSearchingCandidates,
                heroLayout: .regular,
                onSearch: onSearch,
                onConfirm: onConfirm,
                onGenerateInsight: onGenerateInsight,
                selectedInsightIndex: $selectedInsightIndex,
                insightViewMode: $insightViewMode
            )
        }
    }
}

private struct PhoneAlbumDetailView: View {
    let albumID: Int64
    let detail: AlbumDetail
    let resolvedArtworkURL: String?
    let candidates: [ReleaseCandidate]
    let favoriteTrackIDs: Set<Int64>
    let trackPresentation: AlbumTrackPresentation
    let albumInsights: [AlbumInsight]
    var neodbContext: AlbumNeoDBContextPreview? = nil
    var listeningStats: AlbumListeningStats? = nil
    var isLoadingNeoDB: Bool = false
    var isLoadingNeoDBComments: Bool = false
    var showNeoDBUnmatchedHint: Bool = false
    var onOpenNeoDBManage: (() -> Void)? = nil
    let albumInsightGenerationState: InsightGenerationState
    let generationStatusMessage: String?
    var activeInsightJob: InsightAnalysisJob? = nil
    @Binding var selectedTab: AlbumDetailTab
    @Binding var isCurationExpanded: Bool
    let isSearchingCandidates: Bool
    let onSearch: () -> Void
    let onConfirm: (ReleaseCandidate) -> Void
    let onGenerateInsight: () -> Void
    @Binding var selectedInsightIndex: Int
    @Binding var insightViewMode: InsightViewMode

    var body: some View {
        EditorialTabbedScrollView(
            tabs: AlbumDetailTab.allCases,
            selectedTab: $selectedTab,
            title: \.title,
            compact: true,
            horizontalPadding: 16,
            topPadding: 16,
            headerSpacing: 16,
            contentSpacing: 20,
            accessibilityID: { UIAccessibilityID.editorialTab("albumDetail", $0.rawValue) }
        ) {
            AlbumHeroSection(
                detail: detail,
                resolvedArtworkURL: resolvedArtworkURL,
                layout: .phone,
                favoriteTrackCount: favoriteTrackIDs.count,
                trackCountOverride: trackPresentation.trackCount,
                totalDurationOverride: trackPresentation.totalDuration,
                neodbInfo: neodbContext?.album,
                isLoadingNeoDB: isLoadingNeoDB,
                showNeoDBUnmatchedHint: showNeoDBUnmatchedHint,
                onOpenNeoDBManage: onOpenNeoDBManage
            )
        } content: {
            AlbumDetailTabContent(
                albumID: albumID,
                detail: detail,
                candidates: candidates,
                favoriteTrackIDs: favoriteTrackIDs,
                trackPresentation: trackPresentation,
                albumInsights: albumInsights,
                neodbContext: neodbContext,
                listeningStats: listeningStats,
                isLoadingNeoDB: isLoadingNeoDB,
                isLoadingNeoDBComments: isLoadingNeoDBComments,
                albumInsightGenerationState: albumInsightGenerationState,
                generationStatusMessage: generationStatusMessage,
                activeInsightJob: activeInsightJob,
                selectedTab: selectedTab,
                isCurationExpanded: $isCurationExpanded,
                isSearchingCandidates: isSearchingCandidates,
                heroLayout: .phone,
                onSearch: onSearch,
                onConfirm: onConfirm,
                onGenerateInsight: onGenerateInsight,
                selectedInsightIndex: $selectedInsightIndex,
                insightViewMode: $insightViewMode
            )
        }
    }
}

private struct AlbumDetailTabContent: View {
    let albumID: Int64
    let detail: AlbumDetail
    let candidates: [ReleaseCandidate]
    let favoriteTrackIDs: Set<Int64>
    let trackPresentation: AlbumTrackPresentation
    let albumInsights: [AlbumInsight]
    var neodbContext: AlbumNeoDBContextPreview? = nil
    var listeningStats: AlbumListeningStats? = nil
    var isLoadingNeoDB: Bool = false
    var isLoadingNeoDBComments: Bool = false
    let albumInsightGenerationState: InsightGenerationState
    let generationStatusMessage: String?
    var activeInsightJob: InsightAnalysisJob? = nil
    let selectedTab: AlbumDetailTab
    @Binding var isCurationExpanded: Bool
    let isSearchingCandidates: Bool
    let heroLayout: AlbumHeroLayout
    let onSearch: () -> Void
    let onConfirm: (ReleaseCandidate) -> Void
    let onGenerateInsight: () -> Void
    @Binding var selectedInsightIndex: Int
    @Binding var insightViewMode: InsightViewMode

    var body: some View {
        Group {
            if selectedTab == .info {
                AlbumDetailContentView(
                    albumID: albumID,
                    detail: detail,
                    candidates: candidates,
                    favoriteTrackIDs: favoriteTrackIDs,
                    trackPresentation: trackPresentation,
                    neodbContext: neodbContext,
                    listeningStats: listeningStats,
                    isLoadingNeoDBComments: isLoadingNeoDBComments,
                    isCurationExpanded: $isCurationExpanded,
                    isSearchingCandidates: isSearchingCandidates,
                    heroLayout: heroLayout,
                    onSearch: onSearch,
                    onConfirm: onConfirm
                )
            } else {
                let currentInsight = albumInsights.indices.contains(selectedInsightIndex)
                    ? albumInsights[selectedInsightIndex]
                    : albumInsights.primaryInsight
                VStack(alignment: .leading, spacing: heroLayout.sectionSpacing) {
                    AlbumInsightActionCard(
                        hasInsight: currentInsight != nil,
                        generationState: albumInsightGenerationState,
                        generationStatusMessage: generationStatusMessage,
                        activeInsightJob: activeInsightJob,
                        isCompact: heroLayout == .phone,
                        onGenerateInsight: onGenerateInsight
                    )

                    if let insight = currentInsight {
                        AlbumInsightDetailView(
                            insight: insight,
                            allInsights: albumInsights,
                            selectedInsightIndex: $selectedInsightIndex,
                            insightViewMode: $insightViewMode,
                            showsContextHeader: false,
                            regenerateTitle: "重新生成",
                            isRegenerateDisabled: albumInsightGenerationState == .loadingModels || albumInsightGenerationState == .generating,
                            isRegenerating: albumInsightGenerationState == .loadingModels || albumInsightGenerationState == .generating,
                            onRegenerate: onGenerateInsight
                        )
                    } else {
                        AlbumInsightPrimaryContentView(
                            insight: nil,
                            compact: heroLayout == .phone,
                            emptyTitle: "暂无专辑音眸",
                            emptySubtitle: "当前专辑还没有可展示的音眸内容，可在此直接触发生成。"
                        )
                    }
                }
            }
        }
    }
}

enum AlbumDetailTab: String, Hashable, CaseIterable {
    case info
    case insights

    var title: String {
        switch self {
        case .info:
            return "信息"
        case .insights:
            return "音眸"
        }
    }
}

private struct AlbumDetailContentView: View {
    let albumID: Int64
    let detail: AlbumDetail
    let candidates: [ReleaseCandidate]
    let favoriteTrackIDs: Set<Int64>
    let trackPresentation: AlbumTrackPresentation
    var neodbContext: AlbumNeoDBContextPreview? = nil
    var listeningStats: AlbumListeningStats? = nil
    var isLoadingNeoDBComments: Bool = false
    @Binding var isCurationExpanded: Bool
    let isSearchingCandidates: Bool
    let heroLayout: AlbumHeroLayout
    let onSearch: () -> Void
    let onConfirm: (ReleaseCandidate) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: heroLayout.sectionSpacing) {
            if let neodbContext, neodbContext.bound, let neodbAlbum = neodbContext.album,
               neodbAlbum.trimmedDescription != nil || !neodbAlbum.normalizedTags.isEmpty {
                AlbumNeoDBIntroCard(
                    info: neodbAlbum,
                    compact: heroLayout == .phone
                )
            }

            AlbumTrackListSection(
                presentation: trackPresentation,
                isCompact: heroLayout == .phone,
                favoriteTrackIDs: favoriteTrackIDs,
                albumID: detail.id,
                albumTitle: detail.name,
                albumArtist: detail.artist
            )

            if let neodbContext, neodbContext.bound, !neodbContext.comments.isEmpty {
                AlbumNeoDBCommentsCard(
                    comments: neodbContext.comments,
                    webURL: neodbContext.album?.webURL,
                    compact: heroLayout == .phone
                )
            } else if neodbContext?.bound == true && isLoadingNeoDBComments {
                AlbumNeoDBCommentsLoadingCard(compact: heroLayout == .phone)
            }

            if let listeningStats, listeningStats.totalPlays > 0 {
                AlbumListeningHistorySection(
                    stats: listeningStats,
                    compact: heroLayout == .phone
                )
            }
            
        }
        .animation(.easeInOut(duration: 0.24), value: neodbContext?.bound == true)
    }
}

struct AlbumInsightPrimaryContentView: View {
    let insight: AlbumInsight?
    let compact: Bool
    var showsMetadataRow: Bool = true
    var emptyTitle: String = "暂无专辑音眸"
    var emptySubtitle: String = "当前专辑还没有可展示的音眸内容。"

    var body: some View {
        Group {
            if let insight, insight.hasDisplayContent {
                AlbumInsightRichContentView(
                    insight: insight,
                    compact: compact,
                    showsMetadataRow: showsMetadataRow
                )
            } else {
                DetailSectionCard(title: "内容状态", compact: compact) {
                    VStack(alignment: .leading, spacing: 8) {
                        Text(emptyTitle)
                            .font(compact ? .subheadline.weight(.semibold) : .headline.weight(.semibold))
                        Text(emptySubtitle)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
            }
        }
    }
}

private struct AlbumInsightRichContentView: View {
    let insight: AlbumInsight
    let compact: Bool
    var showsMetadataRow: Bool = true

    private var extraSectionBlocks: [InsightSectionBlock] {
        insight.analysisBySection.values.keys
            .filter { !AlbumInsightSectionCatalog.orderedKeys.contains($0) }
            .sorted()
            .compactMap { key in
                guard let value = insight.analysisBySection.values[key]?.trimmingCharacters(in: .whitespacesAndNewlines),
                      !value.isEmpty else {
                    return nil
                }
                return InsightSectionBlock(id: key, title: AlbumInsightSectionCatalog.titleMap[key] ?? key, content: value)
            }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 22 : 28) {
            if (showsMetadataRow && insight.providerLine != nil) || insight.metadata?.externalContextSummary != nil {
                VStack(alignment: .leading, spacing: 8) {
                    if showsMetadataRow, let providerLine = insight.providerLine {
                        HStack(spacing: 6) {
                            Image(systemName: "sparkles")
                                .font(.caption2.weight(.semibold))
                                .foregroundStyle(SonicTheme.primary)
                            Text(providerLine)
                                .font(SonicTypography.metaLabel(compact: compact))
                                .foregroundStyle(SonicTheme.textSecondary)
                        }
                    }

                    if let extSummary = insight.metadata?.externalContextSummary {
                        HStack(spacing: 6) {
                            Image(systemName: "text.book.closed")
                                .font(SonicTypography.metaLabel(compact: compact))
                            Text(extSummary)
                                .font(SonicTypography.metaLabel(compact: compact))
                        }
                        .foregroundStyle(SonicTheme.textSecondary)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(Color.primary.opacity(0.05), in: Capsule())
                    }
                }
            }

            if let summary = trimmed(insight.analysisSummary) {
                AlbumInsightLeadSection(
                    title: "专辑总评",
                    text: summary,
                    compact: compact
                )
            }

            VStack(alignment: .leading, spacing: compact ? 14 : 18) {
                Divider()
                    .opacity(0.32)

                Text("音眸分析")
                    .font(SonicTypography.editorialTitle(compact: true))
                    .foregroundStyle(SonicTheme.textPrimary)

                VStack(alignment: .leading, spacing: compact ? 16 : 20) {
                    ForEach(AlbumInsightSectionCatalog.orderedKeys, id: \.self) { key in
                        AlbumInsightSectionCard(
                            title: AlbumInsightSectionCatalog.titleMap[key] ?? key,
                            text: insight.analysisBySection.values[key],
                            compact: compact
                        )
                    }
                }
            }

            if !extraSectionBlocks.isEmpty {
                VStack(alignment: .leading, spacing: compact ? 14 : 18) {
                    Divider()
                        .opacity(0.32)

                    Text("扩展分区")
                        .font(SonicTypography.editorialTitle(compact: true))
                        .foregroundStyle(SonicTheme.textPrimary)

                    VStack(alignment: .leading, spacing: compact ? 16 : 20) {
                        ForEach(extraSectionBlocks) { block in
                            AlbumInsightSectionCard(
                                title: block.title,
                                text: block.content,
                                compact: compact
                            )
                        }
                    }
                }
            }

            if let backgroundInfo = trimmed(insight.backgroundInfo) {
                AlbumInsightTextSectionCard(
                    title: "背景信息",
                    text: backgroundInfo,
                    compact: compact
                )
            }

            if let eraContext = trimmed(insight.eraContext) {
                AlbumInsightTextSectionCard(
                    title: "时代语境",
                    text: eraContext,
                    compact: compact
                )
            }
        }
        .textSelection(.enabled)
    }

    private func trimmed(_ text: String?) -> String? {
        guard let text else { return nil }
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }
}

private struct AlbumInsightContentView: View {
    let insight: AlbumInsight?
    let generationState: InsightGenerationState
    let generationStatusMessage: String?
    let isCompact: Bool
    let onGenerateInsight: (() -> Void)?

    private var isActionDisabled: Bool {
        generationState == .loadingModels || generationState == .generating
    }

    private var inFlightHint: String? {
        switch generationState {
        case .loadingModels:
            return "正在加载可用模型，请稍候。"
        case .generating:
            return "专辑音眸通常需要数分钟，切到桌面后可通过灵动岛继续关注状态。"
        default:
            return nil
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: isCompact ? 14 : 18) {
            DetailSectionCard(title: "音眸专辑", compact: isCompact) {
                VStack(alignment: .leading, spacing: 12) {
                    if let onGenerateInsight {
                        InsightActionButton(
                            title: insight == nil
                                ? (generationState == .loadingModels ? "读取模型中…" : "生成专辑音眸")
                                : (generationState == .loadingModels ? "读取模型中…" : "重新生成"),
                            role: insight == nil ? .primary : .secondary,
                            surface: .editorial,
                            isLoading: generationState == .loadingModels || generationState == .generating,
                            isDisabled: isActionDisabled,
                            compact: isCompact,
                            action: onGenerateInsight
                        )
                    }

                    if let generationStatusMessage {
                        Text(generationStatusMessage)
                            .font(.caption)
                            .foregroundStyle(generationState == .error ? Color(red: 0.78, green: 0.24, blue: 0.22) : SonicTheme.textSecondary)
                    }

                    if let inFlightHint {
                        Text(inFlightHint)
                            .font(.caption)
                            .foregroundStyle(SonicTheme.amberAccent)
                    }
                }
            }

            AlbumInsightPrimaryContentView(
                insight: insight,
                compact: isCompact,
                emptyTitle: "暂无专辑音眸",
                emptySubtitle: "当前专辑还没有可展示的音眸内容，可在此直接触发生成。"
            )
        }
    }
}

private struct AlbumInsightActionCard: View {
    let hasInsight: Bool
    let generationState: InsightGenerationState
    let generationStatusMessage: String?
    var activeInsightJob: InsightAnalysisJob? = nil
    let isCompact: Bool
    let onGenerateInsight: () -> Void

    private var isActionDisabled: Bool {
        generationState == .loadingModels || generationState == .generating
    }

    private var inFlightHint: String? {
        switch generationState {
        case .loadingModels:
            return "正在加载可用模型，请稍候。"
        case .generating:
            return "专辑音眸通常需要数分钟，切到桌面后可通过灵动岛继续关注状态。"
        default:
            return nil
        }
    }

    private var hasActiveJobCard: Bool {
        guard let activeInsightJob else { return false }
        return !activeInsightJob.phase.isTerminal || activeInsightJob.phase == .failed || generationState == .generating
    }

    var body: some View {
        if !hasInsight || hasActiveJobCard || generationStatusMessage != nil || inFlightHint != nil {
            VStack(alignment: .leading, spacing: 12) {
                if !hasInsight {
                    InsightActionButton(
                        title: generationState == .loadingModels ? "读取模型中…" : "生成专辑音眸",
                        role: .primary,
                        surface: .editorial,
                        isLoading: generationState == .loadingModels || generationState == .generating,
                        isDisabled: isActionDisabled,
                        compact: isCompact,
                        action: onGenerateInsight
                    )
                }

                if let activeInsightJob, hasActiveJobCard {
                    InsightJobProgressCardView(
                        job: activeInsightJob,
                        style: .standard,
                        compact: isCompact
                    )
                } else {
                    if let generationStatusMessage {
                        Text(generationStatusMessage)
                            .font(SonicTypography.metaValue(compact: isCompact))
                            .foregroundStyle(generationState == .error ? Color(red: 0.78, green: 0.24, blue: 0.22) : SonicTheme.textSecondary)
                    }

                    if let inFlightHint {
                        Text(inFlightHint)
                            .font(SonicTypography.metaValue(compact: isCompact))
                            .foregroundStyle(SonicTheme.amberAccent)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

private struct AlbumInsightLeadSection: View {
    let title: String
    let text: String
    let compact: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 14) {
            Text(title)
                .font(SonicTypography.editorialTitle(compact: true))
                .foregroundStyle(SonicTheme.textPrimary)

            Text(text)
                .font(SonicTypography.editorialBody(compact: compact))
                .foregroundStyle(SonicTheme.textPrimary)
                .lineSpacing(SonicTypography.editorialLineSpacing(compact: compact))
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.leading, 14)
                .overlay(alignment: .leading) {
                    RoundedRectangle(cornerRadius: 2, style: .continuous)
                        .fill(SonicTheme.primary.opacity(0.45))
                        .frame(width: 2.5)
                        .padding(.vertical, 3)
                }
        }
    }
}

private struct AlbumInsightTextSectionCard: View {
    let title: String
    let text: String
    let compact: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 14) {
            Divider()
                .opacity(0.32)

            Text(title)
                .font(SonicTypography.editorialTitle(compact: true))
                .foregroundStyle(SonicTheme.textPrimary)

            Text(text)
                .font(SonicTypography.editorialBody(compact: compact))
                .foregroundStyle(SonicTheme.textPrimary)
                .lineSpacing(SonicTypography.editorialLineSpacing(compact: compact))
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

private struct AlbumInsightSectionCard: View {
    let title: String
    let text: String?
    let compact: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Circle()
                    .fill(SonicTheme.primary.opacity(0.75))
                    .frame(width: 5, height: 5)
                Text(title)
                    .font(SonicTypography.cardTitle(compact: compact))
                    .foregroundStyle(SonicTheme.textPrimary)
            }

            if let text = trimmed(text) {
                Text(text)
                    .font(SonicTypography.editorialBody(compact: compact))
                    .foregroundStyle(SonicTheme.textPrimary)
                    .lineSpacing(SonicTypography.editorialLineSpacing(compact: compact))
                    .frame(maxWidth: .infinity, alignment: .leading)
            } else {
                Text("本次结果暂未生成这一分区内容。")
                    .font(SonicTypography.listSecondary(compact: compact))
                    .foregroundStyle(SonicTheme.textSecondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func trimmed(_ text: String?) -> String? {
        guard let text else { return nil }
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }
}

enum AlbumHeroLayout {
    case regular
    case phone

    var artworkSize: CGFloat {
        switch self {
        case .regular:
            return 204
        case .phone:
            return 188
        }
    }

    var sectionSpacing: CGFloat {
        switch self {
        case .regular:
            return 22
        case .phone:
            return 16
        }
    }
}

struct AlbumTrackListSection: View {
    let presentation: AlbumTrackPresentation
    let isCompact: Bool
    let favoriteTrackIDs: Set<Int64>
    var albumID: Int64? = nil
    var albumTitle: String? = nil
    var albumArtist: String? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: isCompact ? 14 : 16) {
            if isCompact {
                VStack(alignment: .leading, spacing: 10) {
                    Text("曲目")
                        .font(SonicTypography.editorialTitle(compact: true))
                        .foregroundStyle(SonicTheme.textPrimary)

                    AlbumTracksSummary(
                        trackCount: presentation.trackCount,
                        analyzedTrackCount: presentation.analyzedTrackCount,
                        totalDuration: presentation.totalDuration,
                        compact: true
                    )
                }
            } else {
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    Text("曲目")
                        .font(SonicTypography.editorialTitle(compact: true))
                        .foregroundStyle(SonicTheme.textPrimary)

                    Spacer()

                    HStack(spacing: 8) {
                        Text("共 \(presentation.trackCount) 首")
                        if presentation.totalDuration > 0 {
                            Text("·")
                            Text("总时长 \(formatSummaryDuration(presentation.totalDuration))")
                        }
                        Text("·")
                        HStack(spacing: 5) {
                            if presentation.analyzedTrackCount > 0 {
                                TrackInsightIndicatorDot(compact: false)
                            }
                            Text("已分析 \(presentation.analyzedTrackCount)/\(presentation.trackCount)")
                        }
                    }
                    .font(SonicTypography.listSecondary(compact: false))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .monospacedDigit()
                }
            }

            Divider()
                .opacity(0.35)

            if presentation.discGroups.count > 1 {
                LazyVStack(alignment: .leading, spacing: isCompact ? 14 : 18) {
                    ForEach(presentation.discGroups) { discGroup in
                        VStack(alignment: .leading, spacing: isCompact ? 6 : 8) {
                            AlbumDiscHeader(title: discGroup.title, compact: isCompact)

                            trackGroupList(tracks: discGroup.tracks)
                        }
                    }
                }
            } else {
                trackGroupList(tracks: presentation.discGroups.first?.tracks ?? [])
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder
    private func trackGroupList(tracks: [Track]) -> some View {
        LazyVStack(spacing: 0) {
            ForEach(Array(tracks.enumerated()), id: \.element.id) { index, track in
                let isFavorite = favoriteTrackIDs.contains(track.id)
                let contextualTrack = track.withAlbumContext(albumID: albumID, albumTitle: albumTitle)
                NavigationLink(value: AppRoute.trackDetail(track: contextualTrack)) {
                    AlbumTrackRow(
                        track: track,
                        compact: isCompact,
                        isFavorite: isFavorite,
                        albumArtist: albumArtist
                    )
                }
                .buttonStyle(.plain)

                if index < tracks.count - 1 {
                    Divider()
                        .opacity(0.35)
                        .padding(.leading, isCompact ? 34 : 40)
                }
            }
        }
    }

    private func formatSummaryDuration(_ seconds: Int64) -> String {
        guard seconds > 0 else { return "—" }
        let total = Int(seconds)
        let hours = total / 3600
        let minutes = (total % 3600) / 60
        let secs = total % 60
        if hours > 0 {
            return String(format: "%d:%02d:%02d", hours, minutes, secs)
        }
        return String(format: "%02d:%02d", minutes, secs)
    }
}

private struct AlbumDiscHeader: View {
    let title: String
    let compact: Bool

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: "opticaldisc")
                .font(.caption.weight(.semibold))
                .foregroundStyle(SonicTheme.primary.opacity(0.85))
            Text(title)
                .font(SonicTypography.cardTitle(compact: compact))
                .foregroundStyle(SonicTheme.textSecondary)
        }
        .padding(.top, compact ? 4 : 6)
    }
}

struct DetailSectionCard<Content: View>: View {
    let title: String
    var compact: Bool = false
    let content: Content

    init(title: String, compact: Bool = false, @ViewBuilder content: () -> Content) {
        self.title = title
        self.compact = compact
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 14) {
            Text(title)
                .font(SonicTypography.sectionTitle(compact: compact))
                .foregroundStyle(SonicTheme.textPrimary)

            content
        }
        .padding(compact ? 14 : 18)
        .glassCard(cornerRadius: compact ? 16 : 14, isSimplified: true)
    }
}

struct AlbumTracksSummary: View {
    let trackCount: Int
    var analyzedTrackCount: Int = 0
    let totalDuration: Int64
    var compact: Bool = false

    var body: some View {
        HStack(spacing: compact ? 8 : 10) {
            SummaryChip(title: "曲目数", value: "\(trackCount)", compact: compact)
            SummaryChip(title: "总时长", value: formatDuration(totalDuration), compact: compact)
            SummaryChip(
                title: "已分析",
                value: "\(analyzedTrackCount)/\(trackCount)",
                compact: compact,
                showsInsightDot: analyzedTrackCount > 0
            )
            Spacer()
        }
    }

    private func formatDuration(_ seconds: Int64) -> String {
        guard seconds > 0 else { return "—" }
        let total = Int(seconds)
        let hours = total / 3600
        let minutes = (total % 3600) / 60
        let secs = total % 60
        if hours > 0 {
            return String(format: "%d:%02d:%02d", hours, minutes, secs)
        }
        return String(format: "%02d:%02d", minutes, secs)
    }
}

struct SummaryChip: View {
    let title: String
    let value: String
    var compact: Bool = false
    var showsInsightDot: Bool = false

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
                .font(SonicTypography.metaLabel(compact: compact))
                .foregroundStyle(SonicTheme.textSecondary)
            HStack(spacing: 5) {
                if showsInsightDot {
                    TrackInsightIndicatorDot(compact: compact)
                }
                Text(value)
                    .font(SonicTypography.metaValue(compact: compact))
                    .monospacedDigit()
            }
        }
        .padding(.horizontal, compact ? 8 : 10)
        .padding(.vertical, compact ? 5 : 6)
        .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 10))
    }
}

struct AlbumCurationSection: View {
    let albumID: Int64
    let detail: AlbumDetail
    let candidates: [ReleaseCandidate]
    @Binding var isExpanded: Bool
    let isCompact: Bool
    let isSearchingCandidates: Bool
    let onSearch: () -> Void
    let onConfirm: (ReleaseCandidate) -> Void

    var body: some View {
        DetailSectionCard(title: "候选版本", compact: isCompact) {
            VStack(alignment: .leading, spacing: isCompact ? 10 : 12) {
                HStack(alignment: .top, spacing: 12) {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("核对 MusicBrainz 候选并标记精选")
                            .font(SonicTypography.listPrimary(compact: isCompact))
                            .foregroundStyle(SonicTheme.textPrimary)
                        Text("不会控制播放器，仅用于专辑版本整理。")
                            .font(SonicTypography.listSecondary(compact: isCompact))
                            .foregroundStyle(SonicTheme.textSecondary)
                    }
                    Spacer()
                    Button(isExpanded ? "收起" : "展开管理") {
                        withAnimation(.easeInOut(duration: 0.15)) {
                            isExpanded.toggle()
                        }
                    }
                    .buttonStyle(.plain)
                    .font(SonicTypography.metaValue(compact: isCompact))
                    .foregroundStyle(SonicTheme.primary)
                }

                if let link = detail.releaseMB {
                    HStack(spacing: 12) {
                        VStack(alignment: .leading, spacing: 4) {
                            Text("当前精选")
                                .font(SonicTypography.metaLabel(compact: isCompact))
                                .foregroundStyle(SonicTheme.textSecondary)
                            Text(link.mbid)
                                .font(SonicTypography.monoMeta(compact: isCompact))
                                .foregroundStyle(SonicTheme.textPrimary)
                                .lineLimit(1)
                        }
                        .textSelection(.enabled)
                        Spacer()
                        if link.confirmed {
                            Text("已确认")
                                .font(SonicTypography.metaLabel(compact: isCompact))
                                .padding(.horizontal, 8)
                                .padding(.vertical, 4)
                                .background(Color.green.opacity(0.14), in: RoundedRectangle(cornerRadius: 8))
                        }
                    }
                    .padding(12)
                    .background(Color.primary.opacity(0.035), in: RoundedRectangle(cornerRadius: 12))
                } else {
                    Text("尚未选择精选版本")
                        .font(SonicTypography.listSecondary(compact: isCompact))
                        .foregroundStyle(SonicTheme.textSecondary)
                }

                if isExpanded {
                    HStack(spacing: 10) {
                        Button(isSearchingCandidates ? "搜索中..." : "搜索候选") { onSearch() }
                            .buttonStyle(.plain)
                            .font(SonicTypography.metaValue(compact: isCompact))
                            .padding(.horizontal, 12)
                            .padding(.vertical, 6)
                            .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 10))
                            .disabled(isSearchingCandidates)
                        if isSearchingCandidates {
                            ProgressView()
                                .controlSize(.small)
                        }
                        Text("共 \(candidates.count) 条")
                            .font(SonicTypography.metaLabel(compact: isCompact))
                            .foregroundStyle(SonicTheme.textSecondary)
                    }

                    if candidates.isEmpty {
                        Text("暂无候选。可点击“搜索候选”从 MusicBrainz 补全。")
                            .font(SonicTypography.listSecondary(compact: isCompact))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .padding(.top, 4)
                    } else {
                        VStack(spacing: 8) {
                            ForEach(candidates.prefix(12)) { candidate in
                                CandidateRow(
                                    candidate: candidate,
                                    isSelected: candidate.id == detail.releaseMB?.releaseMBID,
                                    onConfirm: { onConfirm(candidate) }
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

struct CandidateRow: View {
    let candidate: ReleaseCandidate
    let isSelected: Bool
    let onConfirm: () -> Void

    var body: some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text(candidate.name ?? "未命名版本")
                    .font(SonicTypography.listPrimary())
                    .foregroundStyle(SonicTheme.textPrimary)
                    .lineLimit(1)
                Text(candidate.mbid)
                    .font(SonicTypography.monoMeta())
                    .foregroundStyle(SonicTheme.textSecondary)
                    .lineLimit(1)
            }
            .textSelection(.enabled)
            Spacer()
            if isSelected {
                Text("已选")
                    .font(SonicTypography.metaLabel())
                    .foregroundStyle(SonicTheme.primary)
            } else {
                Button("确认精选", action: onConfirm)
                    .buttonStyle(.plain)
                    .font(SonicTypography.metaLabel())
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .background(Color.accentColor.opacity(0.14), in: RoundedRectangle(cornerRadius: 10))
            }
        }
        .padding(12)
        .background(
            isSelected ? Color.accentColor.opacity(0.08) : Color.primary.opacity(0.035),
            in: RoundedRectangle(cornerRadius: 12)
        )
    }
}

struct AlbumHeroSection: View {
    let detail: AlbumDetail
    let resolvedArtworkURL: String?
    let layout: AlbumHeroLayout
    let favoriteTrackCount: Int
    var trackCountOverride: Int? = nil
    var totalDurationOverride: Int64? = nil
    var neodbInfo: AlbumNeoDBInfo? = nil
    var isLoadingNeoDB: Bool = false
    var showNeoDBUnmatchedHint: Bool = false
    var onOpenNeoDBManage: (() -> Void)? = nil

    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.colorSchemeContrast) private var colorSchemeContrast

    private var eyebrowLabel: String {
        if let releaseType = detail.releaseType?.trimmingCharacters(in: .whitespacesAndNewlines),
           !releaseType.isEmpty {
            return releaseType.uppercased()
        }
        return "ALBUM ARCHIVE"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: layout == .phone ? 18 : 22) {
            if layout == .phone {
                VStack(alignment: .leading, spacing: 18) {
                    artwork
                        .frame(maxWidth: .infinity)

                    VStack(alignment: .leading, spacing: 12) {
                        titleBlock
                        metaFlow
                    }
                }
            } else {
                HStack(alignment: .center, spacing: 28) {
                    artwork
                    VStack(alignment: .leading, spacing: 14) {
                        titleBlock
                        metaFlow
                    }
                    Spacer(minLength: 0)
                }
            }

            Divider()
                .opacity(0.38)
        }
        .padding(.top, layout == .phone ? 4 : 8)
    }

    private var artwork: some View {
        let increasedContrast = colorSchemeContrast == .increased
        return ArtworkSquareView(
            artworkURL: resolvedArtworkURL,
            fallbackTitle: detail.displayName,
            size: layout.artworkSize,
            cornerRadius: 18,
            style: .vivid
        )
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(
                    increasedContrast ? SonicTheme.highContrastBorder : Color.white.opacity(0.24),
                    lineWidth: increasedContrast ? 1.4 : 1
                )
        )
        .shadow(color: Color.black.opacity(0.22), radius: 18, x: 0, y: 10)
    }

    private var titleBlock: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Circle()
                    .fill(SonicTheme.primary)
                    .frame(width: 6, height: 6)
                Text(eyebrowLabel)
                    .font(SonicTypography.metaLabel(compact: layout == .phone))
                    .tracking(0.8)
                    .foregroundStyle(SonicTheme.textSecondary)
            }

            Text(detail.displayName)
                .font(SonicTypography.editorialTitle(compact: layout == .phone))
                .foregroundStyle(SonicTheme.textPrimary)

            ArtistNavigationTrigger(artistName: detail.artist) {
                Text(detail.artist)
                    .font(SonicTypography.heroSubtitle(compact: layout == .phone))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .contentShape(Rectangle())
            }
        }
        .textSelection(.enabled)
    }

    private var factFragments: [String] {
        var items: [String] = []
        if let genre = detail.genre, !genre.isEmpty {
            items.append(genre)
        }
        if let trackCountOverride {
            items.append("\(trackCountOverride) 首")
        }
        if let totalDurationOverride, totalDurationOverride > 0 {
            items.append(formatDuration(totalDurationOverride))
        }
        if let discs = detail.totalDiscs, discs > 1 {
            items.append("\(discs) 碟")
        }
        if let company = neodbInfo?.trimmedCompany {
            items.append(company)
        }
        return items
    }

    @ViewBuilder
    private var metaFlow: some View {
        let isCompact = layout == .phone
        let hasReleaseDate = (detail.releaseDate?.isEmpty == false)
        let hasBadges = favoriteTrackCount > 0 || (neodbInfo?.formattedRating != nil) || (neodbInfo?.formattedListenedMarked != nil) || isLoadingNeoDB || showNeoDBUnmatchedHint

        VStack(alignment: .leading, spacing: 10) {
            if hasReleaseDate || !factFragments.isEmpty {
                FlexibleChipWrap(spacing: 6, lineSpacing: 6) {
                    if let release = detail.releaseDate, !release.isEmpty {
                        AlbumReleaseDateInlineFact(
                            releaseDate: release,
                            originalReleaseDate: detail.originalReleaseDate,
                            compact: isCompact
                        )
                    }

                    ForEach(Array(factFragments.enumerated()), id: \.offset) { index, fragment in
                        HStack(spacing: 6) {
                            if hasReleaseDate || index > 0 {
                                Text("·")
                                    .foregroundStyle(SonicTheme.textSecondary.opacity(0.6))
                            }
                            Text(fragment)
                        }
                        .font(SonicTypography.listSecondary(compact: isCompact))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .monospacedDigit()
                    }
                }
            }

            if hasBadges {
                FlexibleChipWrap(spacing: 8, lineSpacing: 8) {
                    if let neodbRating = neodbInfo?.formattedRating {
                        AlbumMetaChip(title: "NeoDB", value: neodbRating)
                    } else if isLoadingNeoDB {
                        AlbumNeoDBLoadingChip(text: neodbInfo != nil ? "拉取评论中" : "加载中")
                    } else if showNeoDBUnmatchedHint {
                        AlbumNeoDBUnmatchedChip(onTap: onOpenNeoDBManage)
                    }
                    // 本地确认已听的闭环回显：评分胶囊之外补一枚绿色「✓ 已听 日期」标记胶囊
                    if let listenedMarked = neodbInfo?.formattedListenedMarked {
                        AlbumNeoDBListenedChip(text: listenedMarked)
                    }
                    if favoriteTrackCount > 0 {
                        AlbumMetaChip(title: "收藏", value: "\(favoriteTrackCount) 首")
                    }
                }
            }
        }
        .animation(reduceMotion ? nil : .easeInOut(duration: 0.2), value: isLoadingNeoDB)
        .animation(reduceMotion ? nil : .easeInOut(duration: 0.22), value: showNeoDBUnmatchedHint)
        .animation(reduceMotion ? nil : .easeInOut(duration: 0.22), value: neodbInfo?.formattedRating != nil)
    }

    private func formatDuration(_ seconds: Int64) -> String {
        guard seconds > 0 else { return "—" }
        let total = Int(seconds)
        let hours = total / 3600
        let minutes = (total % 3600) / 60
        let secs = total % 60
        if hours > 0 {
            return String(format: "%d:%02d:%02d", hours, minutes, secs)
        }
        return String(format: "%02d:%02d", minutes, secs)
    }
}

private struct AlbumReleaseDateInlineFact: View {
    let releaseDate: String
    let originalReleaseDate: String?
    let compact: Bool
    @State private var isOriginalReleasePopoverPresented = false

    private var trimmedOriginalReleaseDate: String? {
        originalReleaseDate?.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var shouldShowOriginalReleaseHint: Bool {
        guard let original = trimmedOriginalReleaseDate, !original.isEmpty else {
            return false
        }
        return original != releaseDate.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var originalReleaseHintText: String {
        guard let original = trimmedOriginalReleaseDate, !original.isEmpty else {
            return ""
        }
        return "原始发行时间：\(original)"
    }

    var body: some View {
        HStack(alignment: .center, spacing: 5) {
            Text(releaseDate)
                .font(SonicTypography.listSecondary(compact: compact))
                .foregroundStyle(SonicTheme.textSecondary)
                .monospacedDigit()

            #if os(macOS)
            if shouldShowOriginalReleaseHint {
                OriginalReleaseHintButton(
                    isPresented: $isOriginalReleasePopoverPresented,
                    helpText: originalReleaseHintText
                )
                .popover(isPresented: $isOriginalReleasePopoverPresented, arrowEdge: .top) {
                    OriginalReleasePopoverContent(
                        releaseDate: releaseDate,
                        originalReleaseDate: trimmedOriginalReleaseDate ?? ""
                    )
                    .padding(14)
                    .frame(width: 220)
                }
            }
            #endif
        }
    }
}

private struct FlexibleChipWrap<Content: View>: View {
    let spacing: CGFloat
    let lineSpacing: CGFloat
    let content: Content

    init(spacing: CGFloat, lineSpacing: CGFloat, @ViewBuilder content: () -> Content) {
        self.spacing = spacing
        self.lineSpacing = lineSpacing
        self.content = content()
    }

    var body: some View {
        WrappingChipLayout(spacing: spacing, lineSpacing: lineSpacing) {
            content
        }
    }
}

private struct WrappingChipLayout: Layout {
    let spacing: CGFloat
    let lineSpacing: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let maxWidth = proposal.width ?? .infinity
        var currentX: CGFloat = 0
        var currentY: CGFloat = 0
        var lineHeight: CGFloat = 0
        var usedWidth: CGFloat = 0

        for subview in subviews {
            let subSize = subview.sizeThatFits(
                ProposedViewSize(width: maxWidth.isFinite ? maxWidth : nil, height: nil)
            )
            if currentX > 0, currentX + subSize.width > maxWidth {
                currentX = 0
                currentY += lineHeight + lineSpacing
                lineHeight = 0
            }
            usedWidth = max(usedWidth, currentX + subSize.width)
            currentX += subSize.width + spacing
            lineHeight = max(lineHeight, subSize.height)
        }

        let finalWidth = maxWidth.isFinite ? maxWidth : usedWidth
        return CGSize(width: finalWidth, height: currentY + lineHeight)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        let maxWidth = bounds.width
        var currentX = bounds.minX
        var currentY = bounds.minY
        var lineHeight: CGFloat = 0

        for subview in subviews {
            let subSize = subview.sizeThatFits(ProposedViewSize(width: maxWidth, height: nil))
            let clampedWidth = min(subSize.width, maxWidth)
            if currentX > bounds.minX, currentX + clampedWidth > bounds.maxX {
                currentX = bounds.minX
                currentY += lineHeight + lineSpacing
                lineHeight = 0
            }
            subview.place(
                at: CGPoint(x: currentX, y: currentY),
                proposal: ProposedViewSize(width: clampedWidth, height: subSize.height)
            )
            currentX += clampedWidth + spacing
            lineHeight = max(lineHeight, subSize.height)
        }
    }
}

/// 专辑详情页自然融合的 NeoDB 中文简介与标签卡片
struct AlbumNeoDBIntroCard: View {
    let info: AlbumNeoDBInfo
    let compact: Bool
    @State private var isExpanded: Bool

    init(info: AlbumNeoDBInfo, compact: Bool, initiallyExpanded: Bool = false) {
        self.info = info
        self.compact = compact
        _isExpanded = State(initialValue: initiallyExpanded)
    }

    private var collapsedLineLimit: Int {
        compact ? 4 : 5
    }

    private var shouldAllowExpand: Bool {
        guard let description = info.trimmedDescription else { return false }
        return description.count > 110 || description.contains("\n")
    }

    private var displayTags: [String] {
        Array(info.normalizedTags.prefix(6))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 14) {
            HStack(alignment: .firstTextBaseline, spacing: 12) {
                Text("专辑简介")
                    .font(SonicTypography.editorialTitle(compact: true))
                    .foregroundStyle(SonicTheme.textPrimary)

                Spacer(minLength: 8)

                NeoDBSourceFooter(
                    label: info.confirmed ? "资料来源 · NeoDB" : "自动匹配 · NeoDB",
                    url: info.webURL
                )
            }

            Divider()
                .opacity(0.35)

            VStack(alignment: .leading, spacing: compact ? 10 : 12) {
                if let description = info.trimmedDescription {
                    Text(description)
                        .font(SonicTypography.readingBody(compact: compact))
                        .foregroundStyle(SonicTheme.textPrimary.opacity(0.92))
                        .lineSpacing(SonicTypography.readingLineSpacing(compact: compact))
                        .lineLimit(isExpanded ? nil : collapsedLineLimit)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .textSelection(.enabled)

                    if shouldAllowExpand {
                        Button {
                            withAnimation(.easeInOut(duration: 0.2)) {
                                isExpanded.toggle()
                            }
                        } label: {
                            Text(isExpanded ? "收起简介" : "展开全文")
                                .font(SonicTypography.metaValue(compact: compact))
                                .foregroundStyle(SonicTheme.primary)
                                .padding(.vertical, 2)
                        }
                        .buttonStyle(.plain)
                    }
                }

                if !displayTags.isEmpty {
                    WrappingChipLayout(spacing: 6, lineSpacing: 6) {
                        ForEach(displayTags, id: \.self) { tag in
                            Text(tag)
                                .font(SonicTypography.metaLabel(compact: compact))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .padding(.horizontal, 10)
                                .padding(.vertical, 4)
                                .background(Color.primary.opacity(0.05), in: Capsule())
                        }
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityIdentifier(UIAccessibilityID.albumNeoDBIntroCard)
    }
}

/// 专辑详情页自然融合的 NeoDB 精选乐迷短评卡片
struct AlbumNeoDBCommentsCard: View {
    let comments: [AlbumNeoDBPost]
    let webURL: URL?
    let compact: Bool

    private var visibleComments: [AlbumNeoDBPost] {
        Array(comments.prefix(5))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 14) {
            HStack(alignment: .firstTextBaseline, spacing: 12) {
                Text("乐迷短评")
                    .font(SonicTypography.editorialTitle(compact: true))
                    .foregroundStyle(SonicTheme.textPrimary)

                Spacer(minLength: 8)

                NeoDBSourceFooter(label: "精选自 NeoDB 社区", url: webURL)
            }

            Divider()
                .opacity(0.35)

            VStack(alignment: .leading, spacing: 0) {
                ForEach(Array(visibleComments.enumerated()), id: \.element.id) { index, post in
                    if let text = post.trimmedContent {
                        VStack(alignment: .leading, spacing: 8) {
                            HStack(spacing: 8) {
                                Text(post.trimmedAuthor)
                                    .font(SonicTypography.listPrimary(compact: compact))
                                    .foregroundStyle(SonicTheme.textPrimary)
                                    .lineLimit(1)

                                if let ratingText = post.formattedRating {
                                    Text(ratingText)
                                        .font(SonicTypography.metaLabel(compact: compact))
                                        .foregroundStyle(SonicTheme.primary)
                                        .padding(.horizontal, 8)
                                        .padding(.vertical, 2)
                                        .background(SonicTheme.primary.opacity(0.12), in: Capsule())
                                }

                                Spacer(minLength: 0)

                                if post.favouritesCount > 0 {
                                    HStack(spacing: 4) {
                                        Image(systemName: "hand.thumbsup")
                                            .font(SonicTypography.metaLabel(compact: compact))
                                        Text("\(post.favouritesCount)")
                                            .font(SonicTypography.metaLabel(compact: compact))
                                            .monospacedDigit()
                                    }
                                    .foregroundStyle(SonicTheme.textSecondary)
                                }
                            }

                            Text(text)
                                .font(SonicTypography.readingBody(compact: compact))
                                .foregroundStyle(SonicTheme.textPrimary.opacity(0.92))
                                .lineSpacing(compact ? 5 : 6)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .textSelection(.enabled)
                        }
                        .padding(.vertical, compact ? 10 : 12)

                        if index < visibleComments.count - 1 {
                            Divider()
                                .opacity(0.18)
                        }
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityIdentifier(UIAccessibilityID.albumNeoDBCommentsCard)
    }
}

private struct NeoDBSourceFooter: View {
    let label: String
    let url: URL?

    var body: some View {
        HStack {
            Spacer(minLength: 0)
            if let url {
                Link(destination: url) {
                    HStack(spacing: 4) {
                        Text(label)
                        Image(systemName: "arrow.up.right")
                    }
                    .font(SonicTypography.metaLabel(compact: true))
                    .foregroundStyle(SonicTheme.textSecondary)
                }
                .buttonStyle(.plain)
            } else {
                Text(label)
                    .font(SonicTypography.metaLabel(compact: true))
                    .foregroundStyle(SonicTheme.textSecondary)
            }
        }
    }
}

/// 三端通用的 NeoDB 资料关联、候选搜索与刷新管理弹窗
struct AlbumNeoDBManageSheet: View {
    let albumTitle: String
    let albumArtist: String
    let neodbContext: AlbumNeoDBContextPreview?
    let candidates: [AlbumNeoDBCandidate]
    let isSearching: Bool
    let isMutating: Bool
    let errorMessage: String?
    let onSearch: (String) -> Void
    let onBind: (String) -> Void
    let onRefresh: () -> Void
    let onUnbind: () -> Void
    let onClose: () -> Void

    @State private var searchQuery: String = ""
    @State private var manualTarget: String = ""

    private var boundAlbum: AlbumNeoDBInfo? {
        guard let neodbContext, neodbContext.bound else { return nil }
        return neodbContext.album
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack(alignment: .top, spacing: 12) {
                VStack(alignment: .leading, spacing: 4) {
                    Text("关联 NeoDB 中文资料")
                        .font(.title3.weight(.semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                    Text(albumArtist.isEmpty ? albumTitle : "\(albumArtist) · \(albumTitle)")
                        .font(.caption)
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                }

                Spacer(minLength: 0)

                Button("关闭", action: onClose)
                    .buttonStyle(.bordered)
                    .controlSize(.small)
            }

            if let errorMessage, !errorMessage.isEmpty {
                Text(errorMessage)
                    .font(.caption)
                    .foregroundStyle(Color.red)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.red.opacity(0.08), in: RoundedRectangle(cornerRadius: 10))
            }

            if let boundAlbum {
                VStack(alignment: .leading, spacing: 10) {
                    HStack(alignment: .center, spacing: 8) {
                        Text(boundAlbum.title ?? albumTitle)
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(1)

                        Text(boundAlbum.confirmed ? "已确认" : "自动匹配")
                            .font(.caption2.weight(.medium))
                            .foregroundStyle(boundAlbum.confirmed ? SonicTheme.primary : Color.orange)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2)
                            .background(
                                (boundAlbum.confirmed ? SonicTheme.primary : Color.orange).opacity(0.14),
                                in: Capsule()
                            )

                        if let ratingText = boundAlbum.formattedRating {
                            Text(ratingText)
                                .font(.caption2)
                                .foregroundStyle(SonicTheme.textSecondary)
                        }

                        Spacer(minLength: 0)

                        if let webURL = boundAlbum.webURL {
                            Link(destination: webURL) {
                                Image(systemName: "arrow.up.right.square")
                                    .font(.subheadline)
                                    .foregroundStyle(SonicTheme.textSecondary)
                            }
                            .buttonStyle(.plain)
                            .help("在浏览器中打开 NeoDB 原网页")
                        }
                    }

                    if let company = boundAlbum.trimmedCompany {
                        Text("厂牌：\(company)")
                            .font(.caption)
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }

                    if let desc = boundAlbum.trimmedDescription {
                        Text(desc)
                            .font(.caption)
                            .foregroundStyle(SonicTheme.textPrimary.opacity(0.85))
                            .lineLimit(3)
                    }

                    HStack(spacing: 10) {
                        if !boundAlbum.confirmed, !boundAlbum.neodbUUID.isEmpty {
                            Button {
                                onBind(boundAlbum.neodbUUID)
                            } label: {
                                Label("确认匹配", systemImage: "checkmark.circle.fill")
                            }
                            .buttonStyle(.borderedProminent)
                            .controlSize(.small)
                            .disabled(isMutating)
                        }

                        Button(action: onRefresh) {
                            Label("刷新资料", systemImage: "arrow.clockwise")
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                        .disabled(isMutating)

                        Button(role: .destructive, action: onUnbind) {
                            Label("解除绑定", systemImage: "link.badge.plus")
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                        .disabled(isMutating)
                    }
                }
                .padding(14)
                .background(Color.primary.opacity(0.045), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .stroke(SonicTheme.glassBorder.opacity(0.55), lineWidth: 1)
                )
            }

            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 8) {
                    TextField("搜索 NeoDB 关键词（默认专辑名与艺人）", text: $searchQuery)
                        .textFieldStyle(.roundedBorder)
                        .onSubmit { onSearch(searchQuery) }

                    Button("搜索") {
                        onSearch(searchQuery)
                    }
                    .buttonStyle(.bordered)
                    .disabled(isSearching || isMutating)
                }

                HStack(spacing: 8) {
                    TextField("或直接粘贴 NeoDB 专辑链接 / UUID", text: $manualTarget)
                        .textFieldStyle(.roundedBorder)
                        .onSubmit {
                            let target = manualTarget.trimmingCharacters(in: .whitespacesAndNewlines)
                            if !target.isEmpty {
                                onBind(target)
                            }
                        }

                    Button("直接绑定") {
                        onBind(manualTarget)
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(manualTarget.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isMutating)
                }
            }

            Divider()

            if isSearching {
                HStack(spacing: 8) {
                    ProgressView()
                        .controlSize(.small)
                    Text("正在检索 NeoDB 候选专辑...")
                        .font(.caption)
                        .foregroundStyle(SonicTheme.textSecondary)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
            } else if candidates.isEmpty {
                VStack(spacing: 6) {
                    Text(boundAlbum != nil ? "已关联上述 NeoDB 条目" : "暂无候选结果")
                        .font(.subheadline.weight(.medium))
                        .foregroundStyle(SonicTheme.textPrimary)
                    Text(boundAlbum != nil
                        ? "如需改绑其他条目，可在上方输入关键词并点击「搜索」，或直接粘贴 NeoDB 链接绑定。"
                        : "可尝试调整搜索关键词，或直接粘贴 NeoDB 专辑链接进行绑定。")
                        .font(.caption)
                        .foregroundStyle(SonicTheme.textSecondary)
                        .multilineTextAlignment(.center)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
            } else {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 10) {
                        ForEach(candidates) { candidate in
                            let isCurrentBound = boundAlbum?.neodbUUID == candidate.uuid
                            let isCurrentConfirmed = isCurrentBound && (boundAlbum?.confirmed == true)
                            HStack(alignment: .top, spacing: 12) {
                                VStack(alignment: .leading, spacing: 5) {
                                    HStack(spacing: 6) {
                                        Text(candidate.displayHeading)
                                            .font(.subheadline.weight(.semibold))
                                            .foregroundStyle(SonicTheme.textPrimary)
                                            .lineLimit(1)
                                            .truncationMode(.tail)

                                        if isCurrentBound {
                                            Text(isCurrentConfirmed ? "当前关联" : "当前匹配")
                                                .font(.caption2.weight(.medium))
                                                .foregroundStyle(isCurrentConfirmed ? SonicTheme.primary : Color.orange)
                                                .padding(.horizontal, 6)
                                                .padding(.vertical, 2)
                                                .background(
                                                    (isCurrentConfirmed ? SonicTheme.primary : Color.orange).opacity(0.14),
                                                    in: Capsule()
                                                )
                                                .fixedSize(horizontal: true, vertical: false)
                                        }

                                        if let ratingText = candidate.formattedRating {
                                            Text(ratingText)
                                                .font(.caption2.weight(.medium))
                                                .foregroundStyle(SonicTheme.primary)
                                                .padding(.horizontal, 6)
                                                .padding(.vertical, 2)
                                                .background(SonicTheme.primary.opacity(0.12), in: Capsule())
                                                .fixedSize(horizontal: true, vertical: false)
                                        }

                                        Text(candidate.formattedScore)
                                            .font(.caption2)
                                            .foregroundStyle(SonicTheme.textSecondary)
                                            .padding(.horizontal, 6)
                                            .padding(.vertical, 2)
                                            .background(Color.primary.opacity(0.06), in: Capsule())
                                            .fixedSize(horizontal: true, vertical: false)
                                    }

                                    if !candidate.matchReasons.isEmpty {
                                        Text(candidate.matchReasons.joined(separator: " · "))
                                            .font(.caption2)
                                            .foregroundStyle(SonicTheme.textSecondary)
                                            .lineLimit(1)
                                    }

                                    if let brief = candidate.trimmedBrief {
                                        Text(brief)
                                            .font(.caption)
                                            .foregroundStyle(SonicTheme.textPrimary.opacity(0.82))
                                            .lineLimit(2)
                                    }
                                }

                                Spacer(minLength: 0)

                                HStack(spacing: 6) {
                                    if let webURL = candidate.webURL {
                                        Link(destination: webURL) {
                                            Label("预览", systemImage: "arrow.up.right.square")
                                        }
                                        .buttonStyle(.bordered)
                                        .controlSize(.small)
                                        .help("在浏览器中打开 NeoDB 原网页预览")
                                        .accessibilityIdentifier(UIAccessibilityID.albumNeoDBCandidatePreviewLink)
                                    }

                                    if isCurrentConfirmed {
                                        Text("已关联")
                                            .font(.caption.weight(.medium))
                                            .foregroundStyle(SonicTheme.primary)
                                            .padding(.horizontal, 10)
                                            .padding(.vertical, 5)
                                            .background(SonicTheme.primary.opacity(0.12), in: Capsule())
                                    } else {
                                        Button(isCurrentBound ? "确认" : "绑定") {
                                            onBind(candidate.uuid)
                                        }
                                        .buttonStyle(.borderedProminent)
                                        .controlSize(.small)
                                        .disabled(isMutating)
                                    }
                                }
                                .fixedSize(horizontal: true, vertical: false)
                            }
                            .padding(12)
                            .background(Color.primary.opacity(0.035), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                    .stroke(SonicTheme.glassBorder.opacity(0.45), lineWidth: 1)
                            )
                        }
                    }
                    .padding(.vertical, 2)
                }
            }
        }
        .padding(20)
        .accessibilityIdentifier(UIAccessibilityID.albumNeoDBManageSheet)
        .task {
            // 仅在尚未绑定 NeoDB 时自动发起候选检索；已绑定（含已确认与自动匹配）时避免打开弹窗即无故重查远端接口
            if boundAlbum == nil && candidates.isEmpty && !isSearching {
                onSearch("")
            }
        }
    }
}

struct AlbumMetaChip: View {
    let title: String
    let value: String

    var body: some View {
        HStack(spacing: 6) {
            Text(title)
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
            Text(value)
                .font(SonicTypography.metaValue())
                .foregroundStyle(SonicTheme.textPrimary)
                .lineLimit(1)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 8))
    }
}

struct AlbumNeoDBLoadingChip: View {
    var text: String = "加载中"

    var body: some View {
        HStack(spacing: 6) {
            ProgressView()
                .controlSize(.mini)
            Text("NeoDB")
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
            Text(text)
                .font(SonicTypography.metaValue())
                .foregroundStyle(SonicTheme.textSecondary)
                .lineLimit(1)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 8))
        .accessibilityIdentifier(UIAccessibilityID.albumNeoDBLoadingChip)
    }
}

struct AlbumNeoDBUnmatchedChip: View {
    var onTap: (() -> Void)? = nil

    var body: some View {
        Button {
            onTap?()
        } label: {
            HStack(spacing: 6) {
                Image(systemName: "books.vertical")
                    .font(SonicTypography.metaLabel())
                    .foregroundStyle(SonicTheme.textSecondary)
                Text("NeoDB")
                    .font(SonicTypography.metaLabel())
                    .foregroundStyle(SonicTheme.textSecondary)
                Text("未匹配 · 手动关联")
                    .font(SonicTypography.metaValue())
                    .foregroundStyle(SonicTheme.primary)
                    .lineLimit(1)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 8))
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier(UIAccessibilityID.albumNeoDBUnmatchedChip)
    }
}

/// NeoDB 已听标记回显胶囊：与 admin 列表绿色 ✓ 已听徽标同语义，形成标记闭环展示。
struct AlbumNeoDBListenedChip: View {
    let text: String

    var body: some View {
        HStack(spacing: 5) {
            Image(systemName: "checkmark.circle.fill")
                .font(.caption2)
                .foregroundStyle(Color.green)
            Text(text)
                .font(SonicTypography.metaValue())
                .foregroundStyle(SonicTheme.textPrimary)
                .lineLimit(1)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(Color.green.opacity(0.14), in: RoundedRectangle(cornerRadius: 8))
        .accessibilityIdentifier(UIAccessibilityID.albumNeoDBListenedChip)
    }
}

private struct AlbumReleaseDateChip: View {
    let releaseDate: String
    let originalReleaseDate: String?
    @State private var isOriginalReleasePopoverPresented = false

    private var trimmedOriginalReleaseDate: String? {
        originalReleaseDate?.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var shouldShowOriginalReleaseHint: Bool {
        guard let original = trimmedOriginalReleaseDate, !original.isEmpty else {
            return false
        }
        return original != releaseDate.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var originalReleaseHintText: String {
        guard let original = trimmedOriginalReleaseDate, !original.isEmpty else {
            return ""
        }
        return "原始发行时间：\(original)"
    }

    var body: some View {
        HStack(alignment: .center, spacing: 6) {
            VStack(alignment: .leading, spacing: 2) {
                Text("发行日期")
                    .font(SonicTypography.metaLabel())
                    .foregroundStyle(SonicTheme.textSecondary)
                Text(releaseDate)
                    .font(SonicTypography.metaValue())
                    .lineLimit(1)
            }

            #if os(macOS)
            if shouldShowOriginalReleaseHint {
                OriginalReleaseHintButton(
                    isPresented: $isOriginalReleasePopoverPresented,
                    helpText: originalReleaseHintText
                )
                .popover(isPresented: $isOriginalReleasePopoverPresented, arrowEdge: .top) {
                    OriginalReleasePopoverContent(
                        releaseDate: releaseDate,
                        originalReleaseDate: trimmedOriginalReleaseDate ?? ""
                    )
                    .padding(14)
                    .frame(width: 220)
                }
            }
            #endif
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 8))
    }
}

#if os(macOS)
private struct OriginalReleaseHintButton: View {
    @Binding var isPresented: Bool
    let helpText: String

    var body: some View {
        Button {
            isPresented.toggle()
        } label: {
            Circle()
                .fill(Color.red)
                .frame(width: 7, height: 7)
                .frame(width: 14, height: 14, alignment: .center)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help("点击查看原始发行时间")
        .accessibilityLabel(helpText)
    }
}

private struct OriginalReleasePopoverContent: View {
    let releaseDate: String
    let originalReleaseDate: String

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("原始发行时间")
                .font(.caption)
                .foregroundStyle(.secondary)
            Text(originalReleaseDate)
                .font(.subheadline.weight(.semibold))
            Divider()
            Text("当前发行时间")
                .font(.caption)
                .foregroundStyle(.secondary)
            Text(releaseDate)
                .font(.subheadline)
        }
    }
}
#endif

struct AlbumTrackRow: View {
    let track: Track
    var compact: Bool = false
    let isFavorite: Bool
    var albumArtist: String? = nil
    @State private var isHovered = false
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    private var shouldShowArtistSubtitle: Bool {
        let trimmedTrackArtist = track.artist.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedTrackArtist.isEmpty else { return false }
        guard let albumArtist else { return true }
        let trimmedAlbumArtist = albumArtist.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedAlbumArtist.isEmpty else { return true }
        return trimmedTrackArtist.caseInsensitiveCompare(trimmedAlbumArtist) != .orderedSame
    }

    var body: some View {
        let hoverEnabled = !performanceModeEnabled

        HStack(spacing: compact ? 10 : 14) {
            Text(trackNumber)
                .font(SonicTypography.metaValue(compact: compact))
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textSecondary)
                .frame(width: compact ? 24 : 28, alignment: .leading)

            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 6) {
                    Text(track.track)
                        .font(SonicTypography.listPrimary(compact: compact))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(1)
                    if track.hasInsight {
                        TrackInsightIndicatorDot(compact: compact)
                    }
                }
                if shouldShowArtistSubtitle {
                    Text(track.artist)
                        .font(SonicTypography.listSecondary(compact: compact))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                }
            }

            Spacer(minLength: 12)

            HStack(spacing: 10) {
                Text(formatDuration(track.duration))
                    .font(SonicTypography.metaValue(compact: compact))
                    .monospacedDigit()
                    .foregroundStyle(SonicTheme.textSecondary)

                TrackFavoriteBadge(isFavorite: isFavorite)
            }
        }
        .padding(.horizontal, compact ? 8 : 10)
        .padding(.vertical, compact ? 10 : 11)
        .contentShape(Rectangle())
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(isHovered && hoverEnabled ? Color.primary.opacity(0.055) : Color.clear)
        )
        .onHover { hovering in
            guard hoverEnabled else { return }
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .contextMenu {
            Button {
                #if os(macOS)
                NSPasteboard.general.clearContents()
                NSPasteboard.general.setString(track.track, forType: .string)
                #else
                UIPasteboard.general.string = track.track
                #endif
            } label: {
                Label("拷贝曲目名称", systemImage: "doc.on.doc")
            }

            Button {
                let fullInfo = "\(track.artist) - \(track.track)"
                #if os(macOS)
                NSPasteboard.general.clearContents()
                NSPasteboard.general.setString(fullInfo, forType: .string)
                #else
                UIPasteboard.general.string = fullInfo
                #endif
            } label: {
                Label("拷贝曲目与歌手", systemImage: "person.crop.square")
            }
        }
    }

    private var trackNumber: String {
        if let trackNumber = track.trackNumber {
            return "\(trackNumber)"
        }
        return "—"
    }

    private func formatDuration(_ duration: Int64?) -> String {
        guard let duration else { return "--:--" }
        let totalSeconds = Int(duration)
        let minutes = totalSeconds / 60
        let seconds = totalSeconds % 60
        return String(format: "%02d:%02d", minutes, seconds)
    }
}

/// 评论区独立加载占位卡，避免远端短评拉取阻塞顶部评分与本地已落库专辑简介的渲染
struct AlbumNeoDBCommentsLoadingCard: View {
    let compact: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 14) {
            Text("乐迷短评")
                .font(SonicTypography.editorialTitle(compact: true))
                .foregroundStyle(SonicTheme.textPrimary)

            Divider()
                .opacity(0.35)

            HStack(spacing: 8) {
                ProgressView()
                    .controlSize(.small)
                Text("正在从 NeoDB 加载社区短评...")
                    .font(SonicTypography.readingBody(compact: compact))
                    .foregroundStyle(SonicTheme.textSecondary)
            }
            .padding(.vertical, 4)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// 专辑详情页「聆听印记」模块（位于曲目下方，去框化编辑部排版 + 稀疏数据优雅降级）
struct AlbumListeningHistorySection: View {
    let stats: AlbumListeningStats
    let compact: Bool
    var previewHoveredMonthIndex: Int? = nil

    @State private var hoveredMonthIndex: Int?
    @State private var isShowingAllRecentPlays = false

    private var activeHoveredIndex: Int? {
        hoveredMonthIndex ?? previewHoveredMonthIndex
    }

    private var firstEncounterText: String {
        AlbumListeningStats.formatDateShort(stats.firstPlayedAt) ?? "未知"
    }

    private var lastRevisitText: String {
        AlbumListeningStats.formatRelativePlayTime(stats.lastPlayedAt)
    }

    private var peakSlot: AlbumListeningClockSlot? {
        stats.clockSlots.max(by: { $0.count < $1.count })
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 14 : 18) {
            if stats.totalPlays < 5 {
                sparseSummaryRow
            } else {
                fullEditorialSection
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .sheet(isPresented: $isShowingAllRecentPlays) {
            recentPlaysModal
        }
    }

    private var sparseSummaryRow: some View {
        VStack(alignment: .leading, spacing: compact ? 10 : 12) {
            HStack(alignment: .firstTextBaseline, spacing: 12) {
                Text("聆听印记")
                    .font(SonicTypography.editorialTitle(compact: true))
                    .foregroundStyle(SonicTheme.textPrimary)

                Spacer(minLength: 8)

                Text("共 \(stats.totalPlays) 次")
                    .font(SonicTypography.metaLabel(compact: compact))
                    .monospacedDigit()
                    .foregroundStyle(SonicTheme.amberAccent)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 3.5)
                    .background(SonicTheme.amberAccent.opacity(0.12), in: Capsule())
            }

            Divider()
                .opacity(0.35)

            Text("初次相遇 \(firstEncounterText)  ·  最近重温 \(lastRevisitText)")
                .font(SonicTypography.listSecondary(compact: compact))
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textSecondary)
                .lineLimit(1)
        }
    }

    private var fullEditorialSection: some View {
        VStack(alignment: .leading, spacing: compact ? 16 : 20) {
            // 顶部标题行、分割线与叙事副标题
            VStack(alignment: .leading, spacing: compact ? 10 : 12) {
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    Text("聆听印记")
                        .font(SonicTypography.editorialTitle(compact: true))
                        .foregroundStyle(SonicTheme.textPrimary)

                    Spacer(minLength: 8)

                    HStack(spacing: 6) {
                        Text("累计 \(stats.totalPlays) 次")
                        if let durationText = stats.formattedTotalDuration {
                            Text("· \(durationText)")
                        }
                    }
                    .font(SonicTypography.metaLabel(compact: compact))
                    .monospacedDigit()
                    .foregroundStyle(SonicTheme.amberAccent)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 3.5)
                    .background(SonicTheme.amberAccent.opacity(0.12), in: Capsule())
                }

                Divider()
                    .opacity(0.35)

                Text("初次相遇 \(firstEncounterText)  ·  最近重温 \(lastRevisitText)")
                    .font(SonicTypography.listSecondary(compact: compact))
                    .monospacedDigit()
                    .foregroundStyle(SonicTheme.textSecondary)
            }

            // 中部：近 12 个月轨迹 × 昼夜聆听生物钟
            if compact {
                VStack(alignment: .leading, spacing: 18) {
                    monthlyPulseColumn
                    Divider().opacity(0.20)
                    listeningClockColumn
                }
            } else {
                HStack(alignment: .top, spacing: 26) {
                    monthlyPulseColumn
                        .frame(maxWidth: .infinity, alignment: .topLeading)

                    Rectangle()
                        .fill(Color.primary.opacity(0.08))
                        .frame(width: 1)
                        .padding(.vertical, 2)

                    listeningClockColumn
                        .frame(maxWidth: .infinity, alignment: .topLeading)
                }
            }

            // 底部：最近重温明细
            if !stats.recentPlays.isEmpty {
                Divider().opacity(0.20)
                recentRevisitSection
            }
        }
    }

    private var monthlyPulseColumn: some View {
        let months = stats.monthlyCounts
        let maxCount = max(months.map(\.count).max() ?? 0, 1)

        return VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .center, spacing: 8) {
                Text("近 12 个月轨迹")
                    .font(SonicTypography.cardTitle(compact: true))
                    .foregroundStyle(SonicTheme.textSecondary)

                Spacer(minLength: 6)

                if activeHoveredIndex == nil, let peakMonth = stats.peakMonth, stats.peakMonthCount > 0 {
                    Text("峰值 \(peakMonth.replacingOccurrences(of: "-", with: "/")) · \(stats.peakMonthCount) 次")
                        .font(SonicTypography.metaLabel(compact: compact))
                        .monospacedDigit()
                        .foregroundStyle(SonicTheme.amberAccent)
                }
            }

            HStack(alignment: .bottom, spacing: compact ? 5 : 6) {
                ForEach(Array(months.enumerated()), id: \.element.id) { index, bucket in
                    let isHovered = activeHoveredIndex == index
                    let ratio = bucket.count > 0 ? CGFloat(bucket.count) / CGFloat(maxCount) : 0
                    let barHeight = bucket.count > 0 ? max(8, 52 * ratio) : 4
                    let fillColor = monthlyBarColor(count: bucket.count, maxCount: maxCount)

                    VStack(spacing: 4) {
                        Spacer(minLength: 0)
                        RoundedRectangle(cornerRadius: 3, style: .continuous)
                            .fill(fillColor)
                            .frame(maxWidth: .infinity)
                            .frame(height: barHeight)
                            .overlay(
                                RoundedRectangle(cornerRadius: 3, style: .continuous)
                                    .stroke(isHovered ? SonicTheme.amberAccent : Color.clear, lineWidth: 1.2)
                            )
                    }
                    .frame(height: 54)
                    .contentShape(Rectangle())
                    #if os(macOS)
                    .onHover { hovering in
                        if hovering {
                            hoveredMonthIndex = index
                        } else if hoveredMonthIndex == index {
                            hoveredMonthIndex = nil
                        }
                    }
                    #endif
                }
            }
            .overlay(alignment: .top) {
                if let activeHoveredIndex, months.indices.contains(activeHoveredIndex) {
                    let hovered = months[activeHoveredIndex]
                    Text("\(hovered.month.replacingOccurrences(of: "-", with: "/")) · \(hovered.count) 次")
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .padding(.horizontal, 9)
                        .padding(.vertical, 4)
                        .background(
                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                .fill(SonicTheme.card)
                        )
                        .overlay(
                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                .stroke(SonicTheme.amberAccent.opacity(0.32), lineWidth: 0.8)
                        )
                        .offset(y: -26)
                        .allowsHitTesting(false)
                }
            }

            if let first = months.first, let last = months.last {
                HStack {
                    Text(first.shortMonthLabel)
                    Spacer()
                    if months.count >= 6 {
                        Text(months[months.count / 2].shortMonthLabel)
                        Spacer()
                    }
                    Text(last.shortMonthLabel)
                }
                .font(.system(size: 10, weight: .regular, design: .monospaced))
                .foregroundStyle(SonicTheme.textSecondary.opacity(0.78))
            }
        }
    }

    private var listeningClockColumn: some View {
        let slots = stats.clockSlots
        let dominantID = peakSlot?.count ?? 0 > 0 ? peakSlot?.id : nil

        return VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .center, spacing: 8) {
                Text("昼夜聆听生物钟")
                    .font(SonicTypography.cardTitle(compact: true))
                    .foregroundStyle(SonicTheme.textSecondary)

                Spacer(minLength: 6)

                if let peakSlot, peakSlot.count > 0 {
                    Text("偏好\(peakSlot.title) \(peakSlot.rangeText)")
                        .font(SonicTypography.metaLabel(compact: compact))
                        .monospacedDigit()
                        .foregroundStyle(SonicTheme.amberAccent)
                }
            }

            VStack(spacing: 8) {
                ForEach(slots) { slot in
                    let isDominant = slot.id == dominantID
                    let pct = Int((slot.share * 100).rounded())

                    HStack(spacing: 10) {
                        Text("\(slot.title) \(slot.rangeText)")
                            .font(SonicTypography.metaLabel(compact: compact))
                            .fontWeight(isDominant ? .semibold : .regular)
                            .monospacedDigit()
                            .foregroundStyle(isDominant ? SonicTheme.textPrimary : SonicTheme.textSecondary)
                            .frame(minWidth: 84, alignment: .leading)
                            .fixedSize(horizontal: true, vertical: false)

                        GeometryReader { proxy in
                            let fillWidth = max(slot.share > 0 ? 4 : 0, proxy.size.width * slot.share)
                            ZStack(alignment: .leading) {
                                Capsule(style: .continuous)
                                    .fill(Color.primary.opacity(0.06))
                                Capsule(style: .continuous)
                                    .fill(
                                        isDominant
                                            ? SonicTheme.amberAccent
                                            : SonicTheme.amberAccent.opacity(0.42)
                                    )
                                    .frame(width: fillWidth)
                            }
                        }
                        .frame(height: 6)

                        Text("\(pct)%")
                            .font(SonicTypography.metaLabel(compact: compact))
                            .fontWeight(isDominant ? .semibold : .regular)
                            .monospacedDigit()
                            .foregroundStyle(isDominant ? SonicTheme.amberAccent : SonicTheme.textSecondary)
                            .frame(width: 38, alignment: .trailing)
                    }
                }
            }
        }
    }

    private var recentRevisitSection: some View {
        let previewPlays = Array(stats.recentPlays.prefix(3))
        return VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .center) {
                Text("最近重温")
                    .font(SonicTypography.cardTitle(compact: true))
                    .foregroundStyle(SonicTheme.textSecondary)

                Spacer()

                if stats.recentPlays.count > 3 {
                    Button {
                        isShowingAllRecentPlays = true
                    } label: {
                        HStack(spacing: 3) {
                            Text("查看最近 \(stats.recentPlays.count) 条")
                            Image(systemName: "chevron.right")
                                .font(.system(size: 10, weight: .semibold))
                        }
                        .font(SonicTypography.metaValue(compact: compact))
                        .foregroundStyle(SonicTheme.amberAccent)
                    }
                    .buttonStyle(.plain)
                }
            }

            VStack(spacing: 0) {
                ForEach(previewPlays) { play in
                    recentPlayRow(play)
                }
            }
        }
    }

    private func recentPlayRow(_ play: AlbumListeningRecentPlay) -> some View {
        HStack(spacing: 12) {
            Text(AlbumListeningStats.formatRelativePlayTime(play.playTime))
                .font(SonicTypography.metaLabel(compact: compact))
                .foregroundStyle(SonicTheme.textSecondary)
                .monospacedDigit()
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .frame(minWidth: 88, alignment: .leading)

            Text(play.track)
                .font(SonicTypography.listPrimary(compact: compact))
                .foregroundStyle(SonicTheme.textPrimary)
                .lineLimit(1)

            Spacer(minLength: 8)

            if !play.source.isEmpty {
                Text(play.source)
                    .font(SonicTypography.metaLabel(compact: true))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 2.5)
                    .background(Color.primary.opacity(0.05), in: Capsule())
            }
        }
        .padding(.vertical, 6)
    }

    private var recentPlaysModal: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(stats.recentPlays) { play in
                        recentPlayRow(play)
                        Divider().opacity(0.16)
                    }
                }
                .padding(20)
            }
            .background(SonicTheme.background)
            .navigationTitle("专辑最近重温记录")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("完成") {
                        isShowingAllRecentPlays = false
                    }
                }
            }
        }
        #if os(macOS)
        .frame(minWidth: 460, minHeight: 380)
        #endif
    }

    private func monthlyBarColor(count: Int, maxCount: Int) -> Color {
        guard count > 0, maxCount > 0 else {
            return Color.primary.opacity(0.07)
        }
        let ratio = Double(count) / Double(maxCount)
        switch ratio {
        case 0.72...:
            return SonicTheme.amberAccent
        case 0.42...:
            return SonicTheme.amberAccent.opacity(0.72)
        default:
            return SonicTheme.amberAccent.opacity(0.42)
        }
    }
}
