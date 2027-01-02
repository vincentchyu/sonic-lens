import SwiftUI
import Combine

@ViewBuilder
func trackDetailDestination(track: Track, selectedTab: TrackDetailTab = .insights) -> some View {
    TrackDetailView(track: track, selectedTab: selectedTab)
}

struct TrackDetailView: View {
    @EnvironmentObject private var store: AppStore
    @Environment(FavoriteStore.self) private var favoriteStore
    @EnvironmentObject private var insightCoordinator: InsightAnalysisCoordinator
    @StateObject private var viewModel = TrackDetailViewModel()

    let track: Track
    @State private var selectedTab: TrackDetailTab = .insights

    init(track: Track, selectedTab: TrackDetailTab = .insights) {
        self.track = track
        _selectedTab = State(initialValue: selectedTab)
    }

    private var isPhoneLayout: Bool {
        #if os(iOS)
        UIDevice.current.userInterfaceIdiom == .phone
        #else
        false
        #endif
    }

    private var effectivePlayCount: Int {
        if let local = viewModel.localLibraryTrack, local.playCount > 0 {
            return local.playCount
        }
        if track.playCount > 0 {
            return track.playCount
        }
        return 1
    }

    private var effectiveAlbumID: Int64? {
        viewModel.resolvedAlbumID ?? ((track.albumID ?? 0) > 0 ? track.albumID : nil)
    }

    private var effectiveAlbumTitle: String {
        if let resolved = viewModel.resolvedAlbumTitle, !resolved.isEmpty {
            return resolved
        }
        return track.album
    }

    private var effectiveTrack: Track {
        track.withAlbumContext(albumID: effectiveAlbumID, albumTitle: effectiveAlbumTitle)
    }

    private var compactTabSelection: Binding<TrackDetailTab> {
        Binding(
            get: { selectedTab == .lyrics ? .lyrics : .insights },
            set: { selectedTab = $0 }
        )
    }

    var body: some View {
        ZStack {
            GeometryReader { proxy in
                let viewportWidth = max(proxy.size.width, 0)
                let usesDualPane = !isPhoneLayout && viewportWidth >= 820

                if usesDualPane {
                    VStack(alignment: .leading, spacing: 22) {
                        TrackDetailHeader(
                            track: effectiveTrack,
                            playCount: effectivePlayCount,
                            artworkURL: viewModel.resolvedArtworkURL,
                            isFavorite: isCurrentTrackFavorite,
                            layout: .regular,
                            albumID: effectiveAlbumID,
                            onToggleFavorite: toggleFavorite
                        )

                        HStack(alignment: .top, spacing: 28) {
                            lyricsSection(compactHeight: true, scrollable: true)
                                .frame(minWidth: 280, idealWidth: 340, maxWidth: 360, maxHeight: .infinity, alignment: .topLeading)

                            Rectangle()
                                .fill(Color.primary.opacity(0.08))
                                .frame(width: 1)
                                .padding(.vertical, 4)

                            ScrollView {
                                VStack(alignment: .leading, spacing: 24) {
                                    insightsSection
                                    trackArchiveFootnote
                                }
                                .frame(maxWidth: .infinity, alignment: .topLeading)
                                .padding(.trailing, 4)
                                .padding(.bottom, 64)
                            }
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                            .clipped()
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                    }
                    .frame(maxWidth: 1080, maxHeight: .infinity, alignment: .topLeading)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
                    .padding(.top, 24)
                    .padding(.horizontal, 24)
                } else {
                    let contentMaxWidth: CGFloat? = isPhoneLayout ? nil : SonicTypography.desktopContentMaxWidth
                    EditorialTabbedScrollView(
                        tabs: TrackDetailTab.compactTabs,
                        selectedTab: compactTabSelection,
                        title: \.title,
                        compact: isPhoneLayout,
                        horizontalPadding: isPhoneLayout ? 16 : 24,
                        topPadding: isPhoneLayout ? 16 : 24,
                        headerSpacing: isPhoneLayout ? 16 : 20,
                        contentSpacing: isPhoneLayout ? 20 : 24,
                        contentMaxWidth: contentMaxWidth,
                        accessibilityID: { UIAccessibilityID.editorialTab("trackDetail", $0.rawValue) }
                    ) {
                        TrackDetailHeader(
                            track: effectiveTrack,
                            playCount: effectivePlayCount,
                            artworkURL: viewModel.resolvedArtworkURL,
                            isFavorite: isCurrentTrackFavorite,
                            layout: isPhoneLayout ? .phone : .regular,
                            albumID: effectiveAlbumID,
                            onToggleFavorite: toggleFavorite
                        )
                    } content: {
                        VStack(alignment: .leading, spacing: isPhoneLayout ? 20 : 28) {
                            if selectedTab == .lyrics {
                                lyricsSection(compactHeight: false, scrollable: false)
                            } else {
                                insightsSection
                            }

                            trackArchiveFootnote
                        }
                    }
                    .frame(width: viewportWidth, height: max(proxy.size.height, 0))
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)

            if viewModel.isLoading {
                LoadingOverlay()
            }
        }
        .background(SonicTheme.background)
        #if os(macOS)
        .macDetailAddressToolbar()
        #else
        .navigationTitle("曲目详情")
        #endif
        .toolbar {
            if isPhoneLayout {
                shareMenu
            } else {
                exportMenu
            }
        }
        .task(id: store.currentServer?.id) {
            guard let server = store.currentServer else { return }
            await viewModel.load(
                using: server,
                artist: track.artist,
                album: track.album,
                track: track.track,
                trackNumber: track.trackNumber,
                discNumber: track.discNumber,
                trackID: track.id > 0 ? track.id : nil,
                albumID: track.albumID
            )
            await insightCoordinator.reconcileActiveJobForTrackIfNeeded(using: server, track: track)
            await viewModel.syncInsightJob(
                insightCoordinator.activeJob,
                using: server,
                track: track,
                coordinator: insightCoordinator,
                forceRefresh: true
            )
            await insightCoordinator.reconcileIfNeeded(using: server)
        }
        .task(id: insightJobTaskToken) {
            guard let server = store.currentServer else { return }
            await viewModel.syncInsightJob(
                matchingInsightJob,
                using: server,
                track: track,
                coordinator: insightCoordinator
            )
        }
        .onDisappear {
            insightCoordinator.clearTerminalJobIfMatching(track: track)
        }
        .onChange(of: viewModel.selectedAIPlatform) { _, newValue in
            guard viewModel.isModelPickerPresented, let server = store.currentServer, !newValue.isEmpty else { return }
            Task {
                try? await viewModel.selectAIPlatform(newValue, using: server)
            }
        }
        #if os(macOS)
        .popover(isPresented: modelPickerPresentedBinding, arrowEdge: .top) {
            InsightModelPickerContent(
                subjectLabel: "曲目",
                selectedAIPlatform: $viewModel.selectedAIPlatform,
                selectedAIModel: $viewModel.selectedAIModel,
                availableAIPlatforms: viewModel.availableAIPlatforms,
                availableAIModels: viewModel.availableAIModels,
                isConfirmDisabled: viewModel.selectedAIPlatform.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                    || viewModel.availableAIModels.isEmpty
                    || viewModel.insightGenerationState == .loadingModels
                    || viewModel.insightGenerationState == .generating
                    || viewModel.selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                onCancel: { viewModel.dismissModelPicker() },
                onConfirm: { confirmInsightGeneration() }
            )
                .padding(18)
                .frame(width: 360)
        }
        #else
        .sheet(isPresented: modelPickerPresentedBinding) {
            NavigationStack {
                InsightModelPickerContent(
                    subjectLabel: "曲目",
                    selectedAIPlatform: $viewModel.selectedAIPlatform,
                    selectedAIModel: $viewModel.selectedAIModel,
                    availableAIPlatforms: viewModel.availableAIPlatforms,
                    availableAIModels: viewModel.availableAIModels,
                    isConfirmDisabled: viewModel.selectedAIPlatform.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                        || viewModel.availableAIModels.isEmpty
                        || viewModel.insightGenerationState == .loadingModels
                        || viewModel.insightGenerationState == .generating
                        || viewModel.selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                    onCancel: { viewModel.dismissModelPicker() },
                    onConfirm: { confirmInsightGeneration() }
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

    @ToolbarContentBuilder
    private var exportMenu: some ToolbarContent {
        ToolbarItem(placement: .primaryAction) {
            Menu {
                Button("导出海报：音眸解析") {
                    openSharePreview(scene: .trackInsight)
                }
                Button("导出海报：歌词") {
                    openSharePreview(scene: .trackLyrics)
                }
                Button("导出海报：基础信息") {
                    openSharePreview(scene: .trackInfo)
                }
            } label: {
                Label("导出/分享", systemImage: "square.and.arrow.up")
            }
        }
    }

    @ToolbarContentBuilder
    private var shareMenu: some ToolbarContent {
        ToolbarItem(placement: .primaryAction) {
            Menu {
                Button("分享：基础信息") {
                    openSharePreview(scene: .trackInfo)
                }
                Button("分享：歌词") {
                    openSharePreview(scene: .trackLyrics)
                }
                Button("分享：音眸") {
                    openSharePreview(scene: .trackInsight)
                }
            } label: {
                Label("分享", systemImage: "square.and.arrow.up")
            }
        }
    }

    private func lyricsSection(compactHeight: Bool, scrollable: Bool) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Text("歌词")
                    .font(SonicTypography.editorialTitle(compact: true))
                    .foregroundStyle(SonicTheme.textPrimary)

                Spacer()

                if viewModel.lyricLines.contains(where: { $0.time != nil }) {
                    Text("LRC")
                        .font(SonicTypography.metaLabel(compact: isPhoneLayout))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 3)
                        .background(Color.primary.opacity(0.06), in: Capsule())
                }
            }

            Divider()
                .opacity(0.32)

            if viewModel.lyricLines.isEmpty {
                VStack(spacing: 12) {
                    if viewModel.isLoadingLyrics {
                        HStack(spacing: 8) {
                            ProgressView()
                                .controlSize(.small)
                            Text("正在获取歌词…")
                                .font(.subheadline)
                                .foregroundStyle(.secondary)
                        }
                    } else if viewModel.lyricsLoadFailed {
                        Image(systemName: "exclamationmark.triangle")
                            .font(.system(size: 22))
                            .foregroundStyle(Color.orange)
                        Text("歌词装载失败")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                        Button(action: retryLoadLyrics) {
                            Label("重新加载", systemImage: "arrow.clockwise")
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                    } else if store.currentServer == nil {
                        Text("离线模式暂不支持加载远程歌词")
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    } else {
                        Text("暂无歌词")
                            .font(.subheadline)
                            .foregroundColor(.secondary)
                    }
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 32)
            } else {
                LyricsPane(
                    lines: viewModel.lyricLines,
                    currentLineID: nil,
                    scrollable: scrollable,
                    fadeEdges: false,
                    isReadingMode: true
                )
                .frame(maxHeight: scrollable ? .infinity : nil)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: compactHeight ? .infinity : nil, alignment: .topLeading)
    }

    private func retryLoadLyrics() {
        guard let server = store.currentServer else { return }
        Task {
            await viewModel.reloadLyrics(
                using: server,
                artist: track.artist,
                album: track.album,
                track: track.track,
                trackNumber: track.trackNumber,
                discNumber: track.discNumber
            )
        }
    }

    private var trackArchiveFootnote: some View {
        var items: [(String, String)] = [
            ("专辑", effectiveAlbumTitle),
            ("累计聆听", "\(effectivePlayCount) 次")
        ]
        if let duration = track.duration {
            items.append(("时长", formatDuration(duration)))
        }
        if let disc = track.discNumber {
            items.append(("碟号", "Disc \(disc)"))
        }
        if let no = track.trackNumber {
            items.append(("曲序", String(format: "#%02d", no)))
        }
        if let genre = track.genre, !genre.isEmpty {
            items.append(("流派", genre))
        }

        return VStack(alignment: .leading, spacing: 12) {
            Divider()
                .opacity(0.32)

            Text("曲目档案")
                .font(SonicTypography.metaLabel(compact: isPhoneLayout))
                .tracking(0.8)
                .foregroundStyle(SonicTheme.textSecondary)

            LazyVGrid(
                columns: [GridItem(.adaptive(minimum: isPhoneLayout ? 140 : 170), spacing: 16, alignment: .leading)],
                alignment: .leading,
                spacing: 12
            ) {
                ForEach(Array(items.enumerated()), id: \.offset) { _, pair in
                    VStack(alignment: .leading, spacing: 3) {
                        Text(pair.0)
                            .font(SonicTypography.metaLabel(compact: isPhoneLayout))
                            .foregroundStyle(SonicTheme.textSecondary)
                        if pair.0 == "专辑" {
                            ClickableAlbumValueView(
                                album: pair.1,
                                albumID: effectiveAlbumID,
                                font: SonicTypography.listPrimary(compact: isPhoneLayout)
                            )
                        } else {
                            Text(pair.1)
                                .font(SonicTypography.listPrimary(compact: isPhoneLayout))
                                .foregroundStyle(SonicTheme.textPrimary)
                                .monospacedDigit()
                                .lineLimit(2)
                        }
                    }
                }
            }
        }
        .padding(.top, 4)
    }

    private func toggleFavorite() {
        Task {
            await store.toggleFavorite(
                artist: track.artist,
                album: track.album,
                track: track.track,
                trackNumber: track.trackNumber,
                discNumber: track.discNumber
            )
        }
    }

    private var insightsSection: some View {
        VStack(alignment: .leading, spacing: 14) {
            if currentInsight == nil {
                insightActionRow
            }

            if let activeJob = viewModel.activeInsightJob,
               (!activeJob.phase.isTerminal || activeJob.phase == .failed || viewModel.insightGenerationState == .generating) {
                InsightJobProgressCardView(
                    job: activeJob,
                    style: .standard,
                    compact: isPhoneLayout
                )
            } else {
                if let message = viewModel.generationStatusMessage {
                    Text(message)
                        .font(SonicTypography.metaValue(compact: isPhoneLayout))
                        .foregroundStyle(viewModel.insightGenerationState == .error ? Color(red: 0.78, green: 0.24, blue: 0.22) : SonicTheme.textSecondary)
                }

                if let inFlightHint = insightInFlightHint {
                    Text(inFlightHint)
                        .font(SonicTypography.metaValue(compact: isPhoneLayout))
                        .foregroundStyle(SonicTheme.amberAccent)
                }
            }

            if let currentInsight {
                InsightDetailView(
                    insight: currentInsight,
                    allInsights: viewModel.insights,
                    selectedInsightIndex: $viewModel.selectedInsightIndex,
                    insightViewMode: $viewModel.insightViewMode,
                    showsContextHeader: false,
                    regenerateTitle: "重新生成",
                    isRegenerateDisabled: isInsightActionDisabled,
                    isRegenerating: viewModel.insightGenerationState == .loadingModels || viewModel.insightGenerationState == .generating,
                    onRegenerate: startInsightGeneration
                )
            } else {
                InsightPrimaryContentView(
                    insight: nil,
                    style: isPhoneLayout ? .phoneCompact : .detail,
                    emptyTitle: "暂无音眸",
                    emptySubtitle: "当前曲目还没有可展示的音眸内容。"
                )
            }
        }
    }

    private var insightActionRow: some View {
        let isLoading = viewModel.insightGenerationState == .loadingModels || viewModel.insightGenerationState == .generating
        return InsightActionButton(
            title: viewModel.insights.isEmpty
                ? (viewModel.insightGenerationState == .loadingModels ? "读取模型中…" : "生成曲目音眸")
                : (viewModel.insightGenerationState == .loadingModels ? "读取模型中…" : "重新生成"),
            role: viewModel.insights.isEmpty ? .primary : .secondary,
            surface: .editorial,
            isLoading: isLoading,
            isDisabled: isInsightActionDisabled,
            compact: isPhoneLayout,
            action: startInsightGeneration
        )
    }

    private var isInsightActionDisabled: Bool {
        store.currentServer == nil
            || viewModel.insightGenerationState == .loadingModels
            || viewModel.insightGenerationState == .generating
            || viewModel.activeInsightJob?.phase.isTerminal == false
    }

    private var isCurrentTrackFavorite: Bool {
        track.isFavorited
            || favoriteStore.favoriteKeys.contains(
                [track.artist, track.album, track.track, String(track.trackNumber ?? 0), String(track.discNumber ?? 0)].joined(separator: "•")
            )
    }

    private var currentInsight: Insight? {
        guard viewModel.insights.indices.contains(viewModel.selectedInsightIndex) else {
            return viewModel.insights.primaryInsight
        }
        return viewModel.insights[viewModel.selectedInsightIndex]
    }

    private func openSharePreview(scene: ShareScene) {
        print("[ShareTiming] 1. [曲目] openSharePreview 触发, scene: \(scene)")
        let tBuildStart = CFAbsoluteTimeGetCurrent()
        let payload = SharePayloadBuilder.build(
            scene: scene,
            track: track,
            resolvedArtworkURL: viewModel.resolvedArtworkURL,
            lyrics: viewModel.lyrics,
            insight: currentInsight,
            isFavorite: isCurrentTrackFavorite
        )
        let tBuildEnd = CFAbsoluteTimeGetCurrent()
        print("[ShareTiming] 2. [曲目] SharePayloadBuilder.build 耗时: \(String(format: "%.2f", (tBuildEnd - tBuildStart) * 1000)) ms")
        store.presentSharePreview(payload: payload)
    }

    private var insightInFlightHint: String? {
        switch viewModel.insightGenerationState {
        case .loadingModels:
            return "正在加载可用模型，请稍候。"
        case .generating:
            return "音眸解析可能持续数分钟，切到桌面后可通过灵动岛继续关注状态。"
        default:
            return nil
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

    private func startInsightGeneration() {
        guard let server = store.currentServer else { return }
        selectedTab = .insights
        Task {
            await viewModel.beginInsightGeneration(
                using: server,
                artist: track.artist,
                album: track.album,
                track: track.track,
                trackNumber: track.trackNumber,
                discNumber: track.discNumber
            )
        }
    }

    private func confirmInsightGeneration() {
        guard let server = store.currentServer else { return }
        selectedTab = .insights
        Task {
            await viewModel.confirmInsightGeneration(
                using: server,
                coordinator: insightCoordinator,
                track: track
            )
        }
    }

    private var matchingInsightJob: InsightAnalysisJob? {
        guard let activeJob = insightCoordinator.activeJob, activeJob.matches(track: track) else {
            return nil
        }
        return activeJob
    }

    private var insightJobTaskToken: String {
        guard let job = matchingInsightJob else { return "none" }
        return job.progressSyncToken
    }


    private func formatDuration(_ duration: Int64) -> String {
        let totalSeconds = Int(duration)
        let minutes = totalSeconds / 60
        let seconds = totalSeconds % 60
        return String(format: "%02d:%02d", minutes, seconds)
    }
}

enum TrackDetailTab: String, Hashable {
    case info
    case lyrics
    case insights

    static let compactTabs: [TrackDetailTab] = [.insights, .lyrics]

    var title: String {
        switch self {
        case .info:
            return "信息"
        case .lyrics:
            return "歌词"
        case .insights:
            return "音眸"
        }
    }
}

struct LyricsPane: View {
    let lines: [LyricLine]
    let currentLineID: UUID?
    var scrollable: Bool = true
    var fadeEdges: Bool = true
    var isReadingMode: Bool = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        if scrollable {
            ScrollViewReader { proxy in
                ScrollView {
                    lyricsContent
                }
                .modifier(OptionalLyricsFadeMask(enabled: fadeEdges))
                .onChange(of: currentLineID) { _, lineID in
                    guard let lineID else { return }
                    if reduceMotion {
                        proxy.scrollTo(lineID, anchor: .center)
                    } else {
                        withAnimation(.easeInOut(duration: 0.35)) {
                            proxy.scrollTo(lineID, anchor: .center)
                        }
                    }
                }
            }
        } else {
            lyricsContent
        }
    }

    private var lyricsContent: some View {
        VStack(alignment: .leading, spacing: isReadingMode ? 10 : 14) {
            if lines.isEmpty {
                Text("暂无歌词")
                    .font(SonicTypography.readingBody())
                    .foregroundStyle(SonicTheme.textSecondary)
            } else {
                ForEach(lines) { line in
                    let isCurrent = !isReadingMode && line.id == currentLineID
                    Group {
                        if line.isSectionLabel {
                            Text(line.text)
                                .font(.system(size: 11, weight: .semibold))
                                .tracking(2.0)
                                .textCase(.uppercase)
                                .foregroundStyle(isReadingMode ? SonicTheme.amberAccent.opacity(0.75) : SonicTheme.textSecondary)
                                .frame(maxWidth: .infinity, alignment: isReadingMode ? .leading : .center)
                                .padding(.top, isReadingMode ? 12 : 6)
                                .padding(.bottom, 2)
                        } else {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(line.text)
                                    .font(
                                        isReadingMode
                                        ? .system(size: 15, weight: .regular)
                                        : .system(size: isCurrent ? 19 : 15.5, weight: isCurrent ? .semibold : .regular)
                                    )
                                    .lineSpacing(isReadingMode ? 4 : 0)
                                    .foregroundStyle(
                                        isReadingMode
                                        ? SonicTheme.textPrimary.opacity(0.92)
                                        : (isCurrent ? SonicTheme.textPrimary : SonicTheme.textSecondary)
                                    )

                                if let secondaryText = line.secondaryText, !secondaryText.isEmpty {
                                    Text(secondaryText)
                                        .font(.system(size: isReadingMode ? 13 : 13.5, weight: isCurrent ? .medium : .regular))
                                        .foregroundStyle(isCurrent ? SonicTheme.textPrimary.opacity(0.76) : SonicTheme.textSecondary.opacity(0.84))
                                }
                            }
                            .padding(.vertical, isReadingMode ? 2 : 5)
                            .padding(.horizontal, isReadingMode ? 0 : 8)
                            .background(isCurrent ? Color.accentColor.opacity(0.12) : Color.clear)
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                    .id(line.id)
                }
            }
        }
        .padding(.vertical, isReadingMode ? 6 : 16)
        .padding(.horizontal, isReadingMode ? 2 : 16)
        .padding(.bottom, isReadingMode ? 36 : 0)
    }
}

private struct OptionalLyricsFadeMask: ViewModifier {
    let enabled: Bool

    func body(content: Content) -> some View {
        if enabled {
            content.mask(
                LinearGradient(
                    colors: [.clear, .black, .black, .clear],
                    startPoint: .top,
                    endPoint: .bottom
                )
            )
        } else {
            content
        }
    }
}

struct InfoRow: View {
    let title: String
    let value: String
    var compact: Bool = false

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Text(title)
                .font(SonicTypography.metaLabel(compact: compact))
                .foregroundStyle(SonicTheme.textSecondary)
                .frame(width: compact ? 58 : 68, alignment: .leading)
            Text(value)
                .font(SonicTypography.listPrimary(compact: compact))
                .foregroundStyle(SonicTheme.textPrimary)
            Spacer()
        }
    }
}

struct InsightDetailCard: View {
    let insight: Insight

    var body: some View {
        InsightPrimaryContentView(
            insight: insight,
            style: .detail,
            emptyTitle: "暂无音眸",
            emptySubtitle: "当前曲目还没有可展示的音眸内容。"
        )
    }
}

enum TrackDetailHeaderLayout {
    case regular
    case phone

    var artworkSize: CGFloat {
        switch self {
        case .regular:
            return 160
        case .phone:
            return 124
        }
    }
}

struct TrackDetailHeader: View {
    let track: Track
    let playCount: Int
    let artworkURL: String?
    let isFavorite: Bool
    let layout: TrackDetailHeaderLayout
    var albumID: Int64? = nil
    var onToggleFavorite: (() -> Void)? = nil

    @Environment(\.colorSchemeContrast) private var colorSchemeContrast

    private var eyebrowText: String {
        var parts: [String] = []
        if let genre = track.genre?.trimmingCharacters(in: .whitespacesAndNewlines), !genre.isEmpty {
            parts.append(genre.uppercased())
        } else {
            parts.append("TRACK MEMORY")
        }
        if let no = track.trackNumber {
            parts.append(String(format: "TRACK %02d", no))
        }
        return parts.joined(separator: " · ")
    }

    var body: some View {
        let increasedContrast = colorSchemeContrast == .increased
        VStack(alignment: .leading, spacing: layout == .phone ? 18 : 22) {
            switch layout {
            case .regular:
                HStack(alignment: .center, spacing: 26) {
                    artwork(cornerRadius: 16, increasedContrast: increasedContrast)

                    VStack(alignment: .leading, spacing: 10) {
                        eyebrowView(compact: false)

                        Text(track.track)
                            .font(SonicTypography.editorialTitle(compact: false))
                            .foregroundStyle(SonicTheme.textPrimary)

                        ClickableArtistAlbumLine(
                            artist: track.artist,
                            album: track.album,
                            albumID: albumID,
                            font: SonicTypography.heroSubtitle(compact: false),
                            artistColor: SonicTheme.textSecondary
                        )

                        DetailMetaFlowLayout(horizontalSpacing: 10, verticalSpacing: 8) {
                            memoryPlayBadge
                            if let duration = track.duration {
                                DetailMetaChip(title: "时长", value: formatDuration(duration))
                            }
                            if let genre = track.genre, !genre.isEmpty {
                                DetailMetaChip(title: "流派", value: genre)
                            }
                        }
                        .padding(.top, 2)
                    }

                    Spacer(minLength: 12)
                    favoriteButton
                }
            case .phone:
                VStack(alignment: .leading, spacing: 16) {
                    HStack(alignment: .top, spacing: 14) {
                        artwork(cornerRadius: 14, increasedContrast: increasedContrast)

                        Spacer(minLength: 12)

                        favoriteButton
                    }

                    VStack(alignment: .leading, spacing: 8) {
                        eyebrowView(compact: true)

                        Text(track.track)
                            .font(SonicTypography.editorialTitle(compact: true))
                            .foregroundStyle(SonicTheme.textPrimary)

                        ClickableArtistAlbumLine(
                            artist: track.artist,
                            album: track.album,
                            albumID: albumID,
                            font: SonicTypography.heroSubtitle(compact: true),
                            artistColor: SonicTheme.textSecondary,
                            lineLimit: 2
                        )

                        DetailMetaFlowLayout(horizontalSpacing: 8, verticalSpacing: 8) {
                            memoryPlayBadge
                            if let duration = track.duration {
                                DetailMetaChip(title: "时长", value: formatDuration(duration))
                            }
                        }
                        .padding(.top, 2)
                    }
                }
            }

            Divider()
                .opacity(0.38)
        }
        .padding(.top, layout == .phone ? 4 : 8)
    }

    private func artwork(cornerRadius: CGFloat, increasedContrast: Bool) -> some View {
        ArtworkSquareView(
            artworkURL: artworkURL,
            fallbackTitle: track.album,
            size: layout.artworkSize,
            cornerRadius: cornerRadius,
            style: .vivid
        )
        .overlay(
            RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                .stroke(
                    increasedContrast ? SonicTheme.highContrastBorder : Color.white.opacity(0.24),
                    lineWidth: increasedContrast ? 1.4 : 1
                )
        )
        .shadow(color: Color.black.opacity(0.20), radius: 18, x: 0, y: 10)
    }

    private func eyebrowView(compact: Bool) -> some View {
        HStack(spacing: 6) {
            Circle()
                .fill(SonicTheme.primary)
                .frame(width: 6, height: 6)
            Text(eyebrowText)
                .font(SonicTypography.metaLabel(compact: compact))
                .tracking(0.8)
                .foregroundStyle(SonicTheme.textSecondary)
        }
    }

    private var memoryPlayBadge: some View {
        HStack(spacing: 6) {
            Image(systemName: "waveform")
                .font(.caption.weight(.semibold))
                .foregroundStyle(SonicTheme.primary)
            Text("已聆听 \(playCount) 次")
                .font(SonicTypography.metaValue())
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textPrimary)
                .lineLimit(1)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(SonicTheme.primary.opacity(0.12), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    @ViewBuilder
    private var favoriteButton: some View {
        if let onToggleFavorite {
            FavoriteButton(isFavorite: isFavorite, action: onToggleFavorite)
        }
    }

    private func formatDuration(_ duration: Int64) -> String {
        let totalSeconds = Int(duration)
        let minutes = totalSeconds / 60
        let seconds = totalSeconds % 60
        return String(format: "%02d:%02d", minutes, seconds)
    }
}

struct DetailMetaChip: View {
    let title: String
    let value: String

    var body: some View {
        HStack(spacing: 6) {
            Text(title)
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
            Text(value)
                .font(SonicTypography.metaValue())
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textPrimary)
                .lineLimit(1)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 8))
    }
}

/// 曲目信息胶囊自适应换行布局，窄窗下自动折行避免文字被省略号截断
private struct DetailMetaFlowLayout: Layout {
    var horizontalSpacing: CGFloat = 8
    var verticalSpacing: CGFloat = 8

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let maxWidth = proposal.width ?? .infinity
        var currentX: CGFloat = 0
        var currentY: CGFloat = 0
        var rowHeight: CGFloat = 0
        var usedWidth: CGFloat = 0

        for subview in subviews {
            let size = subview.sizeThatFits(.unspecified)
            if currentX > 0 && currentX + size.width > maxWidth {
                currentX = 0
                currentY += rowHeight + verticalSpacing
                rowHeight = 0
            }
            usedWidth = max(usedWidth, currentX + size.width)
            currentX += size.width + horizontalSpacing
            rowHeight = max(rowHeight, size.height)
        }

        return CGSize(
            width: proposal.width ?? usedWidth,
            height: currentY + rowHeight
        )
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var currentX = bounds.minX
        var currentY = bounds.minY
        var rowHeight: CGFloat = 0

        for subview in subviews {
            let size = subview.sizeThatFits(.unspecified)
            if currentX > bounds.minX && currentX + size.width > bounds.maxX {
                currentX = bounds.minX
                currentY += rowHeight + verticalSpacing
                rowHeight = 0
            }
            subview.place(
                at: CGPoint(x: currentX, y: currentY),
                anchor: .topLeading,
                proposal: ProposedViewSize(size)
            )
            currentX += size.width + horizontalSpacing
            rowHeight = max(rowHeight, size.height)
        }
    }
}

struct FavoriteButton: View {
    let isFavorite: Bool
    let action: () -> Void
    @State private var isHovered = false

    private var hitSize: CGFloat {
        #if os(iOS)
        44
        #else
        32
        #endif
    }

    var body: some View {
        Button(action: action) {
            Image(systemName: isFavorite ? "heart.fill" : "heart")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(isFavorite ? Color.red : SonicTheme.textPrimary)
                .frame(width: 32, height: 32)
                .background(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(isHovered ? Color.primary.opacity(0.12) : Color.primary.opacity(0.06))
                )
                .frame(minWidth: hitSize, minHeight: hitSize)
                .contentShape(Rectangle())
        }
        .buttonStyle(PressableButtonStyle())
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .accessibilityLabel(isFavorite ? "取消收藏" : "收藏")
        .help(isFavorite ? "取消收藏" : "收藏")
    }
}
