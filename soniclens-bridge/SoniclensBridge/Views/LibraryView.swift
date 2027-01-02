import SwiftUI
import Foundation
import Nuke
import NukeUI

struct LibraryView: View {
    @EnvironmentObject private var store: AppStore
    @StateObject private var viewModel = LibraryViewModel()

    var body: some View {
        ZStack {
            ViewportScrollView { _ in
                VStack(alignment: .leading, spacing: 24) {
                    LibraryHeroPanel(viewModel: viewModel)

                    if let message = viewModel.errorMessage {
                        ErrorBanner(message: message)
                    }

                    LibraryNavigationSection(viewModel: viewModel)
                }
                .padding(28)
            }

            if viewModel.isLoading && viewModel.albums.isEmpty && viewModel.tracks.isEmpty {
                LoadingOverlay()
            }
        }
        .navigationTitle("我的")
        .task {
            if let server = store.currentServer {
                await viewModel.load(using: server)
            }
        }
        .onChange(of: store.currentServer) { _, server in
            guard let server else { return }
            Task { await viewModel.load(using: server) }
        }
    }
}

private struct LibraryHeroPanel: View {
    @ObservedObject var viewModel: LibraryViewModel

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 6) {
                    Text("本地资料库")
                        .font(.title2)
                        .fontWeight(.bold)
                        .foregroundStyle(SonicTheme.textPrimary)
                    Text("先展示本地索引，再在后台补偿同步。滚动与检索都保持轻量。")
                        .font(.subheadline)
                        .foregroundStyle(SonicTheme.textSecondary)
                }

                Spacer()

                LibrarySyncBadge(
                    title: viewModel.syncStatusText,
                    isSyncing: viewModel.isSyncing
                )
            }

            HStack(spacing: 14) {
                LibraryMetricCard(title: "专辑", value: viewModel.albumCountText, systemImage: "square.stack")
                LibraryMetricCard(title: "曲目", value: viewModel.trackCountText, systemImage: "music.note")
                LibraryMetricCard(title: "收藏", value: viewModel.favoriteCountText, systemImage: "heart")
                LibraryMetricCard(title: "待上报", value: viewModel.pendingScrobbleCountText, systemImage: "waveform.badge.exclamationmark")
            }
        }
        .padding(22)
        .background(
            LinearGradient(
                colors: [
                    Color.accentColor.opacity(0.20),
                    SonicTheme.card.opacity(0.95)
                ],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
        )
        .overlay(
            RoundedRectangle(cornerRadius: 22)
                .stroke(SonicTheme.glassBorder, lineWidth: 1)
        )
        .clipShape(RoundedRectangle(cornerRadius: 22))
    }
}

private struct LibraryMetricCard: View {
    let title: String
    let value: String
    let systemImage: String

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label(title, systemImage: systemImage)
                .font(.caption)
                .foregroundStyle(SonicTheme.textSecondary)
            Text(value)
                .font(.title3)
                .fontWeight(.semibold)
                .foregroundStyle(SonicTheme.textPrimary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(14)
        .glassCard(cornerRadius: 16, isSimplified: true)
    }
}

private struct LibrarySyncBadge: View {
    let title: String
    let isSyncing: Bool

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: isSyncing ? "arrow.triangle.2.circlepath" : "checkmark.circle")
                .font(.caption.weight(.semibold))
            Text(title)
                .font(.caption)
                .foregroundStyle(SonicTheme.textPrimary)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(Color.white.opacity(0.16), in: Capsule())
        .overlay(
            Capsule()
                .stroke(Color.white.opacity(0.2), lineWidth: 1)
        )
    }
}

private struct LibraryNavigationSection: View {
    @ObservedObject var viewModel: LibraryViewModel

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            SectionHeader(title: "内容入口")

            VStack(spacing: 12) {
                NavigationLink(destination: AlbumListView(viewModel: viewModel)) {
                    LibraryEntryCard(
                        title: "专辑",
                        subtitle: "按本地索引分页浏览，支持搜索与排序。",
                        systemImage: "square.stack.3d.up"
                    )
                }
                .buttonStyle(.plain)

                NavigationLink(destination: TrackListView(viewModel: viewModel)) {
                    LibraryEntryCard(
                        title: "曲目",
                        subtitle: "更轻的表格式长列表，支持筛选、收藏与快速定位。",
                        systemImage: "music.note.list"
                    )
                }
                .buttonStyle(.plain)

                NavigationLink(destination: InsightListView(viewModel: viewModel)) {
                    LibraryEntryCard(
                        title: "音眸",
                        subtitle: "浏览歌曲洞察与历史生成结果。",
                        systemImage: "sparkles.rectangle.stack"
                    )
                }
                .buttonStyle(.plain)

                NavigationLink(destination: UnscrobbledListView(viewModel: viewModel)) {
                    LibraryEntryCard(
                        title: "未上报",
                        subtitle: "查看待同步到 Last.fm 的播放记录。",
                        systemImage: "clock.badge.exclamationmark"
                    )
                }
                .buttonStyle(.plain)
            }
        }
    }
}

private struct LibraryEntryCard: View {
    let title: String
    let subtitle: String
    let systemImage: String
    @State private var isHovered = false

    var body: some View {
        HStack(spacing: 16) {
            RoundedRectangle(cornerRadius: 14)
                .fill(
                    LinearGradient(
                        colors: [Color.accentColor.opacity(0.3), Color.accentColor.opacity(0.12)],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    )
                )
                .frame(width: 52, height: 52)
                .overlay(
                    Image(systemName: systemImage)
                        .font(.system(size: 18, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                )

            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                    .font(.headline)
                    .foregroundStyle(SonicTheme.textPrimary)
                Text(subtitle)
                    .font(.subheadline)
                    .foregroundStyle(SonicTheme.textSecondary)
            }

            Spacer()

            Image(systemName: "chevron.right")
                .font(.caption.weight(.semibold))
                .foregroundStyle(SonicTheme.textSecondary)
        }
        .padding(18)
        .background(
            RoundedRectangle(cornerRadius: 18)
                .fill(isHovered ? Color.primary.opacity(0.045) : Color.clear)
        )
        .glassCard(cornerRadius: 18, isSimplified: true)
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
    }
}

struct AlbumListView: View {
    @EnvironmentObject private var store: AppStore
    @ObservedObject var viewModel: LibraryViewModel
    @State private var selectedSort: LibrarySort = .recent
    @State private var searchText = ""
    @State private var committedQuery = ""
    @State private var searchCommitTask: Task<Void, Never>?

    private let columns = [
        GridItem(.adaptive(minimum: 208), spacing: 18)
    ]

    var body: some View {
        let artworkBaseURL = store.currentServer?.artworkBaseURL
        let apiBaseURL = store.currentServer?.baseURL

        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                LibraryCollectionHeader(
                    title: "专辑",
                    subtitle: "本地分页索引，适合快速滚动浏览。",
                    statusSummary: LibraryStatusSummary.album(sort: selectedSort),
                    trailing: {
                        HStack(spacing: 10) {
                            ToolbarSearchField(text: $searchText)
                            LibrarySortMenu(title: "排序", selection: $selectedSort, options: LibrarySort.albumOptions)
                        }
                    }
                )

                if let loadingStatus = viewModel.albumLoadingStatusText {
                    LibraryCollectionLoadingHint(text: loadingStatus)
                }

                if viewModel.albums.isEmpty {
                    EmptyStateView(
                        title: "未找到专辑",
                        subtitle: "请尝试更换搜索关键词或清除筛选。"
                    )
                } else {
                    LazyVGrid(columns: columns, spacing: 18) {
                        ForEach(Array(viewModel.albums.enumerated()), id: \.element.id) { index, album in
                            NavigationLink(destination: albumDetailDestination(albumID: album.id)) {
                                AlbumGridCard(album: album, artworkBaseURL: artworkBaseURL, apiBaseURL: apiBaseURL)
                            }
                            .buttonStyle(.plain)
                            .onAppear {
                                if viewModel.shouldLoadMoreAlbums(at: index) {
                                    Task {
                                        await viewModel.loadMoreAlbums(sort: selectedSort, query: committedQuery)
                                    }
                                }
                            }
                        }
                    }
                }
            }
            .padding(28)
        }
        .task(id: "\(selectedSort.rawValue)|\(committedQuery)") {
            await viewModel.reloadAlbums(sort: selectedSort, query: committedQuery)
        }
        .onChange(of: searchText) { _, value in
            scheduleSearchCommit(value)
        }
        .navigationTitle("专辑")
    }

    private func scheduleSearchCommit(_ text: String) {
        searchCommitTask?.cancel()
        let committedText = text
        searchCommitTask = Task { @MainActor in
            do {
                try await Task.sleep(nanoseconds: 250_000_000)
            } catch {
                return
            }

            guard !Task.isCancelled else { return }
            guard committedQuery != committedText else { return }
            committedQuery = committedText
        }
    }
}

struct AlbumGridCard: View {
    let album: Album
    let artworkBaseURL: URL?
    let apiBaseURL: URL?
    @State private var isHovered = false
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    var body: some View {
        let artworkURL = ArtworkURLResolver.resolveArtworkPath(album.coverArtURL, artworkBaseURL: artworkBaseURL, apiBaseURL: apiBaseURL)
        let hoverEnabled = !performanceModeEnabled
        let hoverFill = isHovered && hoverEnabled ? Color.primary.opacity(0.04) : Color.clear

        VStack(alignment: .leading, spacing: 12) {
            Group {
                if let artworkURL, let url = URL(string: artworkURL) {
                    let request = ImageRequest(
                        url: url,
                        processors: [
                            ImageProcessors.Resize(
                                size: CGSize(width: 220, height: 220),
                                unit: .points,
                                contentMode: .aspectFill,
                                crop: true
                            )
                        ]
                    )
                    LazyImage(request: request) { state in
                        if let image = state.image {
                            image
                                .resizable()
                                .scaledToFill()
                        } else {
                            ArtworkSquareView(
                                artworkURL: nil,
                                fallbackTitle: album.displayName,
                                size: 184,
                                cornerRadius: 16,
                                style: .vivid
                            )
                        }
                    }
                    .onDisappear(.cancel)
                } else {
                    ArtworkSquareView(
                        artworkURL: nil,
                        fallbackTitle: album.displayName,
                        size: 184,
                        cornerRadius: 16,
                        style: .vivid
                    )
                }
            }
            .frame(maxWidth: .infinity, minHeight: 184, maxHeight: 184)
            .clipShape(RoundedRectangle(cornerRadius: 16))
            .overlay(alignment: .topLeading) {
                Capsule()
                    .fill(Color.white.opacity(0.14))
                    .frame(width: 72, height: 24)
                    .overlay(
                        Text(album.releaseDate ?? "未知年份")
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(.white.opacity(0.86))
                    )
                    .padding(14)
            }

            VStack(alignment: .leading, spacing: 6) {
                Text(album.displayName)
                    .font(SonicTypography.cardTitle())
                    .foregroundStyle(SonicTheme.textPrimary)
                    .lineLimit(2)
                Text(album.artist)
                    .font(SonicTypography.listSecondary())
                    .foregroundStyle(SonicTheme.textSecondary)
                    .lineLimit(1)

                HStack(spacing: 10) {
                    LibraryMetaLabel(title: "播放", value: "\(album.playCount ?? 0)")
                    if let genre = album.genre, !genre.isEmpty {
                        LibraryMetaLabel(title: "流派", value: genre)
                    }
                }
            }
        }
        .padding(12)
        .background(
            RoundedRectangle(cornerRadius: 20)
                .fill(hoverFill)
        )
        .glassCard(cornerRadius: 20, isSimplified: true)
        .onHover { hovering in
            guard hoverEnabled else { return }
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
    }
}

private struct LibraryMetaLabel: View {
    let title: String
    let value: String

    var body: some View {
        HStack(spacing: 4) {
            Text(title)
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
            Text(value)
                .font(SonicTypography.metaValue())
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textPrimary)
                .lineLimit(1)
        }
    }
}

struct TrackListView: View {
    @EnvironmentObject private var store: AppStore
    #if os(macOS)
    @EnvironmentObject private var navigationCoordinator: NavigationCoordinator
    #endif
    @Environment(PlaybackStore.self) private var playbackStore
    @Environment(FavoriteStore.self) private var favoriteStore
    @ObservedObject var viewModel: LibraryViewModel
    private let externalSort: LibrarySort
    private let externalFilter: TrackFilter
    private let externalQuery: String
    private let showsInlineControls: Bool
    private let prefersCompactLayout: Bool
    @State private var selectedSort: LibrarySort
    @State private var selectedFilter: TrackFilter
    @State private var query: String
    @State private var committedQuery: String
    @State private var selectedTrack: Track?
    @State private var searchCommitTask: Task<Void, Never>?
    @State private var lastExecutedQuery: String = ""
    @State private var measuredWidth: CGFloat = 0

    init(
        viewModel: LibraryViewModel,
        sort: LibrarySort = .recent,
        filter: TrackFilter = .all,
        query: String = "",
        showsInlineControls: Bool = true,
        prefersCompactLayout: Bool = false
    ) {
        self.viewModel = viewModel
        self.externalSort = sort
        self.externalFilter = filter
        self.externalQuery = query
        self.showsInlineControls = showsInlineControls
        self.prefersCompactLayout = prefersCompactLayout
        _selectedSort = State(initialValue: sort)
        _selectedFilter = State(initialValue: filter)
        _query = State(initialValue: query)
        _committedQuery = State(initialValue: query)
    }

    var body: some View {
        let nowPlaying = playbackStore.nowPlaying
        let favoriteKeys = favoriteStore.favoriteKeys

        ViewportScrollView { viewportWidth in
            let effectiveWidth = viewportWidth > 0 ? viewportWidth : (prefersCompactLayout ? 390 : 880)
            let columns = TrackColumnLayout(totalWidth: effectiveWidth - 40)
            let usesCompactRows = prefersCompactLayout || effectiveWidth < 560

            VStack(alignment: .leading, spacing: 16) {
                if showsInlineControls {
                    LibraryCollectionHeader(
                        title: "曲目",
                        subtitle: "长列表使用轻量表面，避免在滚动时叠加高成本材质。",
                        statusSummary: LibraryStatusSummary.track(sort: selectedSort, filter: selectedFilter),
                        trailing: {
                            if usesCompactRows {
                                VStack(alignment: .trailing, spacing: 10) {
                                    ToolbarSearchField(text: $query)
                                    HStack(spacing: 10) {
                                        TrackFilterMenu(selection: $selectedFilter)
                                        LibrarySortMenu(title: "排序", selection: $selectedSort, options: LibrarySort.trackOptions)
                                    }
                                }
                            } else {
                                HStack(spacing: 10) {
                                    ToolbarSearchField(text: $query)
                                    TrackFilterMenu(selection: $selectedFilter)
                                    LibrarySortMenu(title: "排序", selection: $selectedSort, options: LibrarySort.trackOptions)
                                }
                            }
                        }
                    )
                }

                if let loadingStatus = viewModel.trackLoadingStatusText {
                    LibraryCollectionLoadingHint(text: loadingStatus)
                }

                if viewModel.tracks.isEmpty {
                    EmptyStateView(
                        title: emptyTitle,
                        subtitle: emptySubtitle
                    )
                } else if usesCompactRows {
                    LazyVStack(spacing: 8) {
                        ForEach(Array(viewModel.tracks.enumerated()), id: \.element.id) { index, track in
                            let isFavorite = track.isFavorited || favoriteKeys.contains(
                                favoriteKey(
                                    artist: track.artist,
                                    album: track.album,
                                    track: track.track,
                                    trackNumber: track.trackNumber,
                                    discNumber: track.discNumber
                                )
                            )
                            CompactTrackRowView(
                                track: track,
                                isNowPlaying: nowPlaying?.track == track.track &&
                                    nowPlaying?.artist == track.artist &&
                                    nowPlaying?.album == track.album,
                                isFavorite: isFavorite,
                                onFavorite: {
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
                            )
                            .contentShape(Rectangle())
                            .onTapGesture {
                                #if os(macOS)
                                navigationCoordinator.push(.trackDetail(track: track))
                                #else
                                selectedTrack = track
                                #endif
                            }
                            .onAppear {
                                if viewModel.shouldLoadMoreTracks(at: index) {
                                    Task {
                                        await viewModel.loadMoreTracks(
                                            sort: selectedSort,
                                            filter: selectedFilter,
                                            query: committedQuery
                                        )
                                    }
                                }
                            }
                        }
                    }
                    .accessibilityIdentifier(UIAccessibilityID.tracksList)
                } else {
                    VStack(spacing: 0) {
                        TrackHeaderRow(columns: columns)

                        Divider()
                            .opacity(0.45)

                        LazyVStack(spacing: 0) {
                            ForEach(Array(viewModel.tracks.enumerated()), id: \.element.id) { index, track in
                                let isFavorite = track.isFavorited || favoriteKeys.contains(
                                    favoriteKey(
                                        artist: track.artist,
                                        album: track.album,
                                        track: track.track,
                                        trackNumber: track.trackNumber,
                                        discNumber: track.discNumber
                                    )
                                )
                                TrackRowView(
                                    track: track,
                                    columns: columns,
                                    isNowPlaying: nowPlaying?.track == track.track &&
                                        nowPlaying?.artist == track.artist &&
                                        nowPlaying?.album == track.album,
                                    isFavorite: isFavorite,
                                    onFavorite: {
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
                                )
                                .contentShape(Rectangle())
                                .onTapGesture {
                                    #if os(macOS)
                                    navigationCoordinator.push(.trackDetail(track: track))
                                    #else
                                    selectedTrack = track
                                    #endif
                                }
                                .onAppear {
                                    if viewModel.shouldLoadMoreTracks(at: index) {
                                        Task {
                                            await viewModel.loadMoreTracks(
                                                sort: selectedSort,
                                                filter: selectedFilter,
                                                query: committedQuery
                                            )
                                        }
                                    }
                                }

                                if index < viewModel.tracks.count - 1 {
                                    Divider()
                                        .opacity(0.32)
                                        .padding(.horizontal, 12)
                                }
                            }
                        }
                        .accessibilityIdentifier(UIAccessibilityID.tracksList)
                    }
                    .padding(.vertical, 4)
                    .glassCard(cornerRadius: 14, isSimplified: true)
                }
            }
            .padding(.horizontal, 20)
            .padding(.top, showsInlineControls ? 24 : 16)
            .padding(.bottom, 108)
        }
        .accessibilityIdentifier(UIAccessibilityID.tracksScrollView)
        .task(id: "\(selectedSort.rawValue)|\(selectedFilter.rawValue)|\(committedQuery)") {
            let trimmed = committedQuery.trimmingCharacters(in: .whitespacesAndNewlines)
            if !showsInlineControls && committedQuery != lastExecutedQuery && !trimmed.isEmpty {
                try? await Task.sleep(nanoseconds: 150_000_000)
                guard !Task.isCancelled else { return }
            }
            lastExecutedQuery = committedQuery
            await viewModel.reloadTracks(sort: selectedSort, filter: selectedFilter, query: committedQuery)
        }
        .onChange(of: externalSort) { _, value in
            selectedSort = value
        }
        .onChange(of: externalFilter) { _, value in
            selectedFilter = value
        }
        .onChange(of: externalQuery) { _, value in
            query = value
            committedQuery = value
        }
        .onChange(of: query) { _, value in
            guard showsInlineControls else { return }
            scheduleSearchCommit(value)
        }
        #if !os(macOS)
        .navigationDestination(item: $selectedTrack) { track in
            trackDetailDestination(track: track)
        }
        #endif
    }

    private func favoriteKey(
        artist: String,
        album: String,
        track: String,
        trackNumber: Int?,
        discNumber: Int?
    ) -> String {
        [artist, album, track, String(trackNumber ?? 0), String(discNumber ?? 0)].joined(separator: "•")
    }

    private var emptyTitle: String {
        switch selectedFilter {
        case .favorites:
            return "暂无收藏"
        case .unreported:
            return "已全部完成"
        case .all:
            return "暂无曲目"
        }
    }

    private var emptySubtitle: String {
        switch selectedFilter {
        case .favorites:
            return "收藏曲目后会显示在这里。"
        case .unreported:
            return "暂无待上报曲目。"
        case .all:
            return "开始播放后资料库会逐步丰富。"
        }
    }

    private func scheduleSearchCommit(_ text: String) {
        searchCommitTask?.cancel()
        let committedText = text
        searchCommitTask = Task { @MainActor in
            do {
                try await Task.sleep(nanoseconds: 250_000_000)
            } catch {
                return
            }

            guard !Task.isCancelled else { return }
            guard committedQuery != committedText else { return }
            committedQuery = committedText
        }
    }
}

struct LibraryCollectionLoadingHint: View {
    let text: String

    var body: some View {
        HStack(spacing: 8) {
            ProgressView()
                .controlSize(.small)
            Text(text)
                .font(.caption)
                .foregroundStyle(SonicTheme.textSecondary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .glassCard(cornerRadius: 12, isSimplified: true)
    }
}

private struct LibraryCollectionHeader<Trailing: View>: View {
    let title: String
    let subtitle: String
    let statusSummary: String?
    let trailing: Trailing

    init(
        title: String,
        subtitle: String,
        statusSummary: String? = nil,
        @ViewBuilder trailing: () -> Trailing
    ) {
        self.title = title
        self.subtitle = subtitle
        self.statusSummary = statusSummary
        self.trailing = trailing()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .top, spacing: 16) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(title)
                        .font(.title3)
                        .fontWeight(.semibold)
                    Text(subtitle)
                        .font(.subheadline)
                        .foregroundStyle(SonicTheme.textSecondary)
                    if let statusSummary, !statusSummary.isEmpty {
                        LibraryStatusSummaryChip(text: statusSummary)
                            .padding(.top, 2)
                    }
                }
                Spacer(minLength: 12)
                trailing
            }
        }
    }
}

private struct TrackColumnLayout {
    let numberWidth: CGFloat = 36
    let durationWidth: CGFloat = 60
    let actionWidth: CGFloat = 32
    let trackWidth: CGFloat
    let artistWidth: CGFloat
    let albumWidth: CGFloat

    init(totalWidth: CGFloat) {
        let availableWidth = max(totalWidth, 320)
        // TrackRowView 内共 5 个 spacing(16)=80 + 左右 padding(16)*2=32 + Spacer(minLength:12)=12，预留 132pt 确保行总宽绝不溢出容器
        let flexibleWidth = max(availableWidth - numberWidth - durationWidth - actionWidth - 132, 120)
        trackWidth = flexibleWidth * 0.42
        artistWidth = flexibleWidth * 0.24
        albumWidth = flexibleWidth * 0.34
    }
}

private struct TrackHeaderRow: View {
    let columns: TrackColumnLayout

    var body: some View {
        HStack(spacing: 16) {
            Text("#")
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
                .frame(width: columns.numberWidth, alignment: .leading)
            Text("曲目")
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
                .frame(width: columns.trackWidth, alignment: .leading)
            Text("艺术家")
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
                .frame(width: columns.artistWidth, alignment: .leading)
            Text("专辑")
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
                .frame(width: columns.albumWidth, alignment: .leading)
            Spacer()
            Text("时长")
                .font(SonicTypography.metaLabel())
                .foregroundStyle(SonicTheme.textSecondary)
                .frame(width: columns.durationWidth, alignment: .trailing)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
    }
}

private struct TrackRowView: View {
    let track: Track
    let columns: TrackColumnLayout
    let isNowPlaying: Bool
    let isFavorite: Bool
    let onFavorite: () -> Void
    @State private var isHovered = false
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    var body: some View {
        let hoverEnabled = !performanceModeEnabled
        let rowFill = isNowPlaying ? Color.accentColor.opacity(0.10) :
            (isHovered && hoverEnabled ? Color.primary.opacity(0.05) : Color.clear)

        HStack(spacing: 16) {
            Text(trackNumber)
                .font(SonicTypography.metaValue())
                .monospacedDigit()
                .foregroundStyle(isNowPlaying ? Color.accentColor : SonicTheme.textSecondary)
                .frame(width: columns.numberWidth, alignment: .leading)

            HStack(spacing: 6) {
                Text(track.track)
                    .font(SonicTypography.listPrimary())
                    .fontWeight(isNowPlaying ? .semibold : .medium)
                    .foregroundStyle(isNowPlaying ? Color.accentColor : SonicTheme.textPrimary)
                    .lineLimit(1)
                if track.hasInsight {
                    TrackInsightIndicatorDot()
                }
            }
            .frame(width: columns.trackWidth, alignment: .leading)

            Text(track.artist)
                .font(SonicTypography.listSecondary())
                .foregroundStyle(isNowPlaying ? SonicTheme.textPrimary : SonicTheme.textSecondary)
                .lineLimit(1)
                .frame(width: columns.artistWidth, alignment: .leading)

            Text(track.album)
                .font(SonicTypography.listSecondary())
                .foregroundStyle(SonicTheme.textSecondary)
                .lineLimit(1)
                .frame(width: columns.albumWidth, alignment: .leading)

            Spacer(minLength: 12)

            Text(formatDuration(track.duration))
                .font(SonicTypography.metaValue())
                .monospacedDigit()
                .foregroundStyle(isNowPlaying ? Color.accentColor : SonicTheme.textSecondary)
                .frame(width: columns.durationWidth, alignment: .trailing)

            TrackRowActions(
                isFavorite: isFavorite,
                onFavorite: onFavorite
            )
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 11)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(rowFill)
                .padding(.horizontal, 4)
        )
        .onHover { hovering in
            guard hoverEnabled else { return }
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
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

struct TrackRowActions: View {
    let isFavorite: Bool
    let onFavorite: () -> Void

    var body: some View {
        HStack(spacing: 8) {
            TrackRowActionButton(isFavorite: isFavorite, label: "收藏", action: onFavorite)
        }
    }
}

struct CompactTrackRowView: View {
    let track: Track
    let isNowPlaying: Bool
    let isFavorite: Bool
    let onFavorite: () -> Void
    @State private var isHovered = false
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    var body: some View {
        let hoverEnabled = !performanceModeEnabled
        let rowFill = isNowPlaying ? Color.accentColor.opacity(0.08) :
            (isHovered && hoverEnabled ? Color.primary.opacity(0.045) : SonicTheme.card.opacity(performanceModeEnabled ? 0.64 : 0.55))

        HStack(alignment: .top, spacing: 12) {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Text(track.track)
                        .font(SonicTypography.listPrimary(compact: true))
                        .fontWeight(isNowPlaying ? .semibold : .medium)
                        .foregroundStyle(isNowPlaying ? Color.accentColor : SonicTheme.textPrimary)
                        .lineLimit(1)
                    if track.hasInsight {
                        TrackInsightIndicatorDot(compact: true)
                    }
                }

                Text("\(track.artist) · \(track.album)")
                    .font(SonicTypography.listSecondary(compact: true))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .lineLimit(1)

                HStack(spacing: 10) {
                    if let trackNumber = track.trackNumber {
                        Text("Track \(trackNumber)")
                    }
                    if let discNumber = track.discNumber {
                        Text("Disc \(discNumber)")
                    }
                    Text(formatDuration(track.duration))
                }
                .font(SonicTypography.metaLabel(compact: true))
                .monospacedDigit()
                .foregroundStyle(isNowPlaying ? Color.accentColor : SonicTheme.textSecondary)
            }

            Spacer(minLength: 10)

            TrackRowActions(
                isFavorite: isFavorite,
                onFavorite: onFavorite
            )
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 13)
        .background(
            RoundedRectangle(cornerRadius: 16)
                .fill(rowFill)
        )
        .onHover { hovering in
            guard hoverEnabled else { return }
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
    }

    private func formatDuration(_ duration: Int64?) -> String {
        guard let duration else { return "--:--" }
        let totalSeconds = Int(duration)
        let minutes = totalSeconds / 60
        let seconds = totalSeconds % 60
        return String(format: "%02d:%02d", minutes, seconds)
    }
}

struct TrackRowActionButton: View {
    let isFavorite: Bool
    let label: String
    let action: () -> Void
    @State private var isHovered = false
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    var body: some View {
        Button(action: action) {
            TrackFavoriteBadge(isFavorite: isFavorite, isHighlighted: isHovered)
        }
        .buttonStyle(.plain)
        .buttonStyle(PressableButtonStyle())
        .help(isFavorite ? "取消收藏" : label)
        .onHover { hovering in
            guard !performanceModeEnabled else { return }
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
    }
}

struct TrackFavoriteBadge: View {
    let isFavorite: Bool
    var isHighlighted: Bool = false

    var body: some View {
        Image(systemName: isFavorite ? "heart.fill" : "heart")
            .font(.system(size: 12, weight: .semibold))
            .foregroundStyle(SonicTheme.textPrimary)
            .frame(width: 26, height: 26)
            .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(isHighlighted ? Color.primary.opacity(0.12) : Color.primary.opacity(0.06))
            )
    }
}

struct TrackInsightIndicatorDot: View {
    var compact: Bool = false
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    private var diameter: CGFloat {
        compact ? 6 : 6.5
    }

    private var fillGradient: LinearGradient {
        LinearGradient(
            colors: [
                Color(red: 0.95, green: 0.83, blue: 0.39),
                Color(red: 0.82, green: 0.63, blue: 0.17)
            ],
            startPoint: .topLeading,
            endPoint: .bottomTrailing
        )
    }

    var body: some View {
        Circle()
            .fill(fillGradient)
            .frame(width: diameter, height: diameter)
            .overlay(
                Circle()
                    .stroke(Color.white.opacity(0.28), lineWidth: 0.5)
            )
            .shadow(
                color: performanceModeEnabled ? .clear : Color(red: 0.92, green: 0.74, blue: 0.24).opacity(0.42),
                radius: performanceModeEnabled ? 0 : 2.5,
                x: 0,
                y: 0
            )
            .accessibilityLabel("已有音眸分析")
            #if os(macOS)
            .help("已有音眸分析")
            #endif
    }
}

struct InsightListView: View {
    @ObservedObject var viewModel: LibraryViewModel

    var body: some View {
        SonicLensInsightsView(viewModel: viewModel)
    }
}

struct UnscrobbledListView: View {
    @EnvironmentObject private var store: AppStore
    @ObservedObject var viewModel: LibraryViewModel

    var body: some View {
        Group {
            if store.currentServer == nil {
                VStack(spacing: 12) {
                    EmptyStateView(
                        title: "离线模式",
                        subtitle: "连接服务端后可查看尚未上报至 Last.fm 的播放流水。"
                    )
                    Button("连接服务端") {
                        store.isConnectionSheetPresented = true
                    }
                    .buttonStyle(.borderedProminent)
                }
                .padding()
            } else {
                List {
                    Section(header: Text("未上报")) {
                        ForEach(viewModel.unscrobbled) { record in
                            VStack(alignment: .leading, spacing: 4) {
                                Text(record.track)
                                    .font(.system(size: 14, weight: .semibold))
                                Text("\(record.artist) · \(record.displayAlbum)")
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                            }
                            .padding(.vertical, 4)
                        }
                    }
                }
            }
        }
        .navigationTitle("未上报")
        .task(id: store.currentServer?.baseURL) {
            guard let server = store.currentServer else { return }
            guard viewModel.unscrobbled.isEmpty, viewModel.unscrobbledCount != 0 else { return }
            await viewModel.reloadUnscrobbled(using: server)
        }
    }
}
