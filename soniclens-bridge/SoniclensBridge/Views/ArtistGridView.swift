import SwiftUI
import Nuke
import NukeUI

enum ArtistGalleryFilter: String, CaseIterable, Identifiable {
    case all = "全部"
    case withAvatar = "有头像"

    var id: String { rawValue }
}

private struct ArtistGalleryDisplayItem: Identifiable, Equatable {
    let id: Int64
    let artistName: String
    let normalizedArtistKey: String
    let hasAvatar: Bool
    let hasMBID: Bool
    let avatarURL: URL?
    let initial: String
}

private struct ArtistGridMetrics: Equatable {
    let horizontalPadding: CGFloat = 28
    let columnSpacing: CGFloat = 24
    let rowSpacing: CGFloat = 26
    let avatarSize: CGFloat
    let columns: [GridItem]

    init(availableWidth: CGFloat) {
        let clampedContainer = min(availableWidth > 0 ? availableWidth : 980, 1120)
        let contentWidth = max(clampedContainer - horizontalPadding * 2, 0)
        let minWidth: CGFloat = 132
        let maxWidth: CGFloat = 164

        let rawCount = Int((contentWidth + columnSpacing) / (minWidth + columnSpacing))
        let columnCount = max(rawCount, 1)
        let totalSpacing = CGFloat(max(columnCount - 1, 0)) * columnSpacing
        let candidate = floor((contentWidth - totalSpacing) / CGFloat(columnCount))
        let resolvedWidth = min(max(candidate, minWidth), maxWidth)

        avatarSize = resolvedWidth
        columns = Array(
            repeating: GridItem(.fixed(resolvedWidth), spacing: columnSpacing, alignment: .top),
            count: columnCount
        )
    }

    static func == (lhs: ArtistGridMetrics, rhs: ArtistGridMetrics) -> Bool {
        lhs.avatarSize == rhs.avatarSize && lhs.columns.count == rhs.columns.count
    }
}

/// 艺术家画廊：消费客户端专用轻量快照接口 `GET /api/artists` 并通过 `SnapshotCache` 缓存，
/// 采用预计算展示列表、固定列宽 `ViewportScrollView`、`Equatable` 卡片与 Nuke `LazyImage` 降采样，
/// 避免滚动时重复排序、原图全尺寸解码与高频 hover 动画重绘。
struct ArtistGridView: View {
    var query: String = ""
    var preloadedItems: [ArtistProfileListItem]? = nil

    @EnvironmentObject private var store: AppStore

    @State private var sortedItems: [ArtistProfileListItem] = []
    @State private var displayedItems: [ArtistGalleryDisplayItem] = []
    @State private var totalCount: Int64 = 0
    @State private var avatarCount: Int64 = 0
    @State private var cachedETag: String?
    @State private var filter: ArtistGalleryFilter = .all
    @State private var isLoading = false
    @State private var errorMessage: String?

    private let cache = SnapshotCache()
    private static let cacheKey = "soniclens.artists.catalog.snapshot"

    init(query: String = "", preloadedItems: [ArtistProfileListItem]? = nil) {
        self.query = query
        self.preloadedItems = preloadedItems
        let sorted = Self.sortArtists(preloadedItems ?? [])
        _sortedItems = State(initialValue: sorted)
        _displayedItems = State(
            initialValue: Self.buildDisplayItems(
                from: sorted,
                query: query,
                filter: .all,
                serverBaseURL: nil
            )
        )
        _totalCount = State(initialValue: Int64(sorted.count))
        _avatarCount = State(initialValue: Int64(sorted.filter(\.hasAvatar).count))
    }

    private var trimmedQuery: String {
        query.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var body: some View {
        ViewportScrollView { viewportWidth in
            let metrics = ArtistGridMetrics(availableWidth: viewportWidth)

            VStack(alignment: .leading, spacing: 24) {
                headerSection

                if isLoading && sortedItems.isEmpty {
                    loadingSection
                } else if let errorMessage, sortedItems.isEmpty {
                    errorSection(message: errorMessage)
                } else if displayedItems.isEmpty {
                    emptySection
                } else {
                    LazyVGrid(
                        columns: metrics.columns,
                        alignment: .leading,
                        spacing: metrics.rowSpacing
                    ) {
                        ForEach(displayedItems) { item in
                            ArtistGalleryCard(item: item, avatarSize: metrics.avatarSize)
                                .equatable()
                        }
                    }
                    .accessibilityIdentifier(UIAccessibilityID.artistsGrid)
                }
            }
            .padding(.horizontal, metrics.horizontalPadding)
            .padding(.vertical, 24)
            .frame(maxWidth: 1120, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .center)
        }
        .background(SonicTheme.background)
        .accessibilityIdentifier(UIAccessibilityID.artistsScrollView)
        .onChange(of: query) { _, _ in
            rebuildDisplayedItems()
        }
        .onChange(of: filter) { _, _ in
            rebuildDisplayedItems()
        }
        .task(id: store.currentServer?.baseURL.absoluteString ?? "offline") {
            guard preloadedItems == nil else { return }
            loadFromCacheIfNeeded()
            rebuildDisplayedItems()
            await syncCatalog()
        }
    }

    private var headerSection: some View {
        HStack(alignment: .bottom, spacing: 16) {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Circle()
                        .fill(SonicTheme.primary)
                        .frame(width: 6, height: 6)
                    Text("ARTIST GALLERY")
                        .font(.system(size: 11, weight: .semibold))
                        .tracking(1.1)
                        .foregroundStyle(SonicTheme.textSecondary)
                }
                Text("艺术家")
                    .font(.system(size: 28, weight: .bold))
                    .foregroundStyle(SonicTheme.textPrimary)
                if totalCount > 0 {
                    Text(subtitleText)
                        .font(.system(size: 13))
                        .foregroundStyle(SonicTheme.textSecondary)
                }
            }

            Spacer(minLength: 12)

            Picker("筛选", selection: $filter) {
                ForEach(ArtistGalleryFilter.allCases) { item in
                    Text(item.rawValue).tag(item)
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .frame(width: 132)
        }
        .padding(.bottom, 16)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(SonicTheme.glassBorder)
                .frame(height: 1)
        }
    }

    private var subtitleText: String {
        let base = "共 \(totalCount) 位已建档艺人 · \(avatarCount) 位已收录头像"
        if !trimmedQuery.isEmpty {
            return "\(base) · 匹配 \(displayedItems.count) 位"
        }
        return base
    }

    private var loadingSection: some View {
        HStack(spacing: 10) {
            ProgressView().controlSize(.small)
            Text("正在加载已建档艺术家…")
                .font(.system(size: 13))
                .foregroundStyle(SonicTheme.textSecondary)
        }
        .padding(.vertical, 40)
    }

    private func errorSection(message: String) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(message)
                .font(.system(size: 13))
                .foregroundStyle(SonicTheme.textSecondary)
            Button("重试") {
                Task { await syncCatalog() }
            }
            .buttonStyle(.bordered)
        }
        .padding(.vertical, 32)
    }

    private var emptySection: some View {
        Text(trimmedQuery.isEmpty ? "暂无已建档艺术家" : "未找到匹配的艺术家")
            .font(.system(size: 13))
            .foregroundStyle(SonicTheme.textSecondary)
            .padding(.vertical, 40)
    }

    private static func sortArtists(_ raw: [ArtistProfileListItem]) -> [ArtistProfileListItem] {
        raw.sorted { lhs, rhs in
            if lhs.hasAvatar != rhs.hasAvatar { return lhs.hasAvatar && !rhs.hasAvatar }
            return lhs.artistName.localizedStandardCompare(rhs.artistName) == .orderedAscending
        }
    }

    private static func resolveAvatarURL(_ raw: String?, serverBaseURL: URL?) -> URL? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        if trimmed.hasPrefix("http://") || trimmed.hasPrefix("https://") {
            return URL(string: trimmed)
        }
        guard let serverBaseURL else { return nil }
        let base = serverBaseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let path = trimmed.hasPrefix("/") ? trimmed : "/" + trimmed
        return URL(string: base + path)
    }

    private static func buildDisplayItems(
        from sorted: [ArtistProfileListItem],
        query: String,
        filter: ArtistGalleryFilter,
        serverBaseURL: URL?
    ) -> [ArtistGalleryDisplayItem] {
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        var result: [ArtistGalleryDisplayItem] = []
        result.reserveCapacity(sorted.count)

        for artist in sorted {
            if filter == .withAvatar && !artist.hasAvatar {
                continue
            }
            if !trimmed.isEmpty
                && !artist.artistName.localizedCaseInsensitiveContains(trimmed)
                && !artist.normalizedArtistKey.localizedCaseInsensitiveContains(trimmed)
            {
                continue
            }
            result.append(
                ArtistGalleryDisplayItem(
                    id: artist.id,
                    artistName: artist.artistName,
                    normalizedArtistKey: artist.normalizedArtistKey,
                    hasAvatar: artist.hasAvatar,
                    hasMBID: artist.hasMBID,
                    avatarURL: resolveAvatarURL(artist.avatarURL, serverBaseURL: serverBaseURL),
                    initial: artist.artistName.prefix(1).uppercased()
                )
            )
        }
        return result
    }

    private func rebuildDisplayedItems() {
        displayedItems = Self.buildDisplayItems(
            from: sortedItems,
            query: query,
            filter: filter,
            serverBaseURL: store.currentServer?.baseURL
        )
    }

    private func loadFromCacheIfNeeded() {
        guard let snapshot = cache.load(ArtistCatalogSnapshot.self, key: Self.cacheKey) else {
            return
        }
        if sortedItems.isEmpty {
            sortedItems = Self.sortArtists(snapshot.items)
            totalCount = snapshot.total
            avatarCount = snapshot.avatarCount
        }
        if cachedETag == nil {
            cachedETag = snapshot.etag ?? (snapshot.version.isEmpty ? nil : "\"\(snapshot.version)\"")
        }
    }

    private func syncCatalog() async {
        guard let server = store.currentServer else {
            if sortedItems.isEmpty {
                errorMessage = store.isOfflineBrowsing
                    ? "暂无已缓存的艺术家快照"
                    : "当前未连接到 SonicLens 服务端"
            }
            return
        }

        if sortedItems.isEmpty {
            isLoading = true
        }
        errorMessage = nil
        defer { isLoading = false }

        do {
            let client = APIClient(baseURL: server.baseURL)
            let result: ConditionalJSONResult<ArtistCatalogResponse> = try await client.getConditionalJSON(
                path: APIPath.artists,
                ifNoneMatch: cachedETag
            )
            switch result {
            case let .notModified(etag):
                if let etag {
                    cachedETag = etag
                }
            case let .modified(catalog, etag):
                let resolvedETag = etag ?? (catalog.version.isEmpty ? nil : "\"\(catalog.version)\"")
                let sorted = Self.sortArtists(catalog.items)
                sortedItems = sorted
                totalCount = catalog.total
                avatarCount = catalog.avatarCount
                cachedETag = resolvedETag
                rebuildDisplayedItems()
                cache.save(
                    ArtistCatalogSnapshot(
                        version: catalog.version,
                        etag: resolvedETag,
                        total: catalog.total,
                        avatarCount: catalog.avatarCount,
                        items: sorted,
                        updatedAt: Date()
                    ),
                    key: Self.cacheKey
                )
            }
        } catch {
            if sortedItems.isEmpty {
                errorMessage = "加载艺术家列表失败：\(error.localizedDescription)"
            }
        }
    }
}

private struct ArtistGalleryCard: View, Equatable {
    let item: ArtistGalleryDisplayItem
    let avatarSize: CGFloat

    static func == (lhs: ArtistGalleryCard, rhs: ArtistGalleryCard) -> Bool {
        lhs.item == rhs.item && lhs.avatarSize == rhs.avatarSize
    }

    var body: some View {
        // 密集滚动网格中关闭 hover 光标栈操作与缩放动画，避免滚动经过卡片时触发连续重绘与合成。
        ArtistNavigationTrigger(artistName: item.artistName, updatesCursorOnHover: false) {
            VStack(spacing: 10) {
                ArtistAvatarCircleView(
                    avatarURL: item.avatarURL,
                    initial: item.initial,
                    size: avatarSize
                )
                .equatable()

                VStack(spacing: 3) {
                    Text(item.artistName)
                        .font(.system(size: 13.5, weight: .medium))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(1)
                        .multilineTextAlignment(.center)

                    if item.hasMBID {
                        Text("已关联 MusicBrainz")
                            .font(.system(size: 11))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }
                }
            }
            .frame(width: avatarSize)
            .contentShape(Rectangle())
        }
    }
}

private struct ArtistAvatarCircleView: View, Equatable {
    let avatarURL: URL?
    let initial: String
    let size: CGFloat

    static func == (lhs: ArtistAvatarCircleView, rhs: ArtistAvatarCircleView) -> Bool {
        lhs.avatarURL == rhs.avatarURL && lhs.initial == rhs.initial && lhs.size == rhs.size
    }

    private var imageRequest: ImageRequest? {
        guard let avatarURL else { return nil }
        return ImageRequest(
            url: avatarURL,
            processors: [
                ImageProcessors.Resize(
                    size: CGSize(width: size, height: size),
                    unit: .points,
                    contentMode: .aspectFill,
                    crop: true
                )
            ]
        )
    }

    var body: some View {
        Group {
            if let imageRequest {
                LazyImage(request: imageRequest) { state in
                    if let image = state.image {
                        image
                            .resizable()
                            .scaledToFill()
                    } else {
                        placeholder
                    }
                }
                .onDisappear(.cancel)
            } else {
                placeholder
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
        .overlay(
            Circle().stroke(SonicTheme.glassBorder, lineWidth: 1)
        )
    }

    private var placeholder: some View {
        ZStack {
            Circle().fill(SonicTheme.primary.opacity(0.11))
            Text(initial)
                .font(.system(size: 40, weight: .semibold))
                .foregroundStyle(SonicTheme.primary)
        }
    }
}
