import SwiftUI

enum ArtistGalleryFilter: String, CaseIterable, Identifiable {
    case all = "全部"
    case withAvatar = "有头像"

    var id: String { rawValue }
}

/// 艺术家画廊：直接消费 `GET /api/artist-profiles`（仅展示已确认建档的 `artist_profile` 记录），点击直达 `ArtistDetailView`。
struct ArtistGridView: View {
    var query: String = ""
    var preloadedItems: [ArtistProfileListItem]? = nil

    @EnvironmentObject private var store: AppStore

    @State private var items: [ArtistProfileListItem] = []
    @State private var totalCount: Int64 = 0
    @State private var filter: ArtistGalleryFilter = .all
    @State private var isLoading = false
    @State private var isLoadingMore = false
    @State private var errorMessage: String?

    private let pageSize = 100

    init(query: String = "", preloadedItems: [ArtistProfileListItem]? = nil) {
        self.query = query
        self.preloadedItems = preloadedItems
        _items = State(initialValue: preloadedItems ?? [])
        _totalCount = State(initialValue: Int64(preloadedItems?.count ?? 0))
    }

    private var displayedItems: [ArtistProfileListItem] {
        let base: [ArtistProfileListItem]
        if filter == .withAvatar {
            base = items.filter(\.hasAvatar)
        } else {
            base = items
        }
        return base.sorted { lhs, rhs in
            if lhs.hasAvatar != rhs.hasAvatar { return lhs.hasAvatar && !rhs.hasAvatar }
            return lhs.artistName.localizedStandardCompare(rhs.artistName) == .orderedAscending
        }
    }

    private var avatarCount: Int {
        items.filter(\.hasAvatar).count
    }

    private var hasMore: Bool {
        Int64(items.count) < totalCount
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                headerSection

                if isLoading && items.isEmpty {
                    loadingSection
                } else if let errorMessage, items.isEmpty {
                    errorSection(message: errorMessage)
                } else if displayedItems.isEmpty {
                    emptySection
                } else {
                    LazyVGrid(
                        columns: [GridItem(.adaptive(minimum: 132, maximum: 164), spacing: 24)],
                        alignment: .leading,
                        spacing: 26
                    ) {
                        ForEach(displayedItems) { artist in
                            ArtistGalleryCard(
                                artist: artist,
                                avatarURL: resolveAvatarURL(artist.avatarURL)
                            )
                        }
                    }
                    .accessibilityIdentifier(UIAccessibilityID.artistsGrid)

                    if preloadedItems == nil && hasMore {
                        HStack {
                            Spacer()
                            Button {
                                Task { await loadMoreArtists() }
                            } label: {
                                if isLoadingMore {
                                    ProgressView().controlSize(.small)
                                } else {
                                    Text("加载更多（已显示 \(items.count) / \(totalCount)）")
                                }
                            }
                            .buttonStyle(.bordered)
                            .disabled(isLoadingMore)
                            Spacer()
                        }
                        .padding(.top, 8)
                    }
                }
            }
            .padding(.horizontal, 28)
            .padding(.vertical, 24)
            .frame(maxWidth: 1120, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .center)
        }
        .background(SonicTheme.background)
        .accessibilityIdentifier(UIAccessibilityID.artistsScrollView)
        .task(id: query.trimmingCharacters(in: .whitespacesAndNewlines)) {
            guard preloadedItems == nil else { return }
            await loadArtists(reset: true)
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
                    Text("共 \(totalCount) 位已建档艺人 · \(avatarCount) 位已收录头像")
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
                Task { await loadArtists(reset: true) }
            }
            .buttonStyle(.bordered)
        }
        .padding(.vertical, 32)
    }

    private var emptySection: some View {
        Text(query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? "暂无已建档艺术家" : "未找到匹配的艺术家")
            .font(.system(size: 13))
            .foregroundStyle(SonicTheme.textSecondary)
            .padding(.vertical, 40)
    }

    private func resolveAvatarURL(_ raw: String?) -> URL? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        if trimmed.hasPrefix("http://") || trimmed.hasPrefix("https://") {
            return URL(string: trimmed)
        }
        guard let server = store.currentServer else { return nil }
        let base = server.baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let path = trimmed.hasPrefix("/") ? trimmed : "/" + trimmed
        return URL(string: base + path)
    }

    private func loadArtists(reset: Bool) async {
        guard let server = store.currentServer else {
            errorMessage = "当前未连接到 SonicLens 服务端"
            return
        }
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }

        let offset = reset ? 0 : items.count
        var queryItems = [
            URLQueryItem(name: "limit", value: "\(pageSize)"),
            URLQueryItem(name: "offset", value: "\(offset)"),
        ]
        let trimmedQuery = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedQuery.isEmpty {
            queryItems.append(URLQueryItem(name: "keyword", value: trimmedQuery))
        }

        do {
            let client = APIClient(baseURL: server.baseURL)
            let response: ArtistProfilesResponse = try await client.getJSON(
                path: APIPath.artistProfiles,
                queryItems: queryItems
            )
            if reset {
                items = response.items
            } else {
                items.append(contentsOf: response.items)
            }
            totalCount = response.total
        } catch {
            errorMessage = "加载艺术家列表失败：\(error.localizedDescription)"
        }
    }

    private func loadMoreArtists() async {
        guard !isLoadingMore, hasMore else { return }
        isLoadingMore = true
        defer { isLoadingMore = false }
        await loadArtists(reset: false)
    }
}

private struct ArtistGalleryCard: View {
    let artist: ArtistProfileListItem
    let avatarURL: URL?

    @State private var isHovered = false

    var body: some View {
        ArtistNavigationTrigger(artistName: artist.artistName) {
            VStack(spacing: 10) {
                avatarView
                    .scaleEffect(isHovered ? 1.03 : 1.0)
                    .animation(.easeOut(duration: 0.18), value: isHovered)

                VStack(spacing: 3) {
                    Text(artist.artistName)
                        .font(.system(size: 13.5, weight: .medium))
                        .foregroundStyle(isHovered ? SonicTheme.primary : SonicTheme.textPrimary)
                        .lineLimit(1)
                        .multilineTextAlignment(.center)

                    if artist.hasMBID {
                        Text("已关联 MusicBrainz")
                            .font(.system(size: 11))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }
                }
            }
            .frame(maxWidth: .infinity)
            .contentShape(Rectangle())
        }
        #if os(macOS)
        .onHover { hovering in
            isHovered = hovering
        }
        #endif
    }

    private var avatarView: some View {
        Group {
            if let avatarURL {
                AsyncImage(url: avatarURL) { phase in
                    switch phase {
                    case .success(let image):
                        image
                            .resizable()
                            .scaledToFill()
                    default:
                        placeholder
                    }
                }
            } else {
                placeholder
            }
        }
        .aspectRatio(1, contentMode: .fit)
        .clipShape(Circle())
        .overlay(
            Circle().stroke(isHovered ? SonicTheme.primary.opacity(0.65) : SonicTheme.glassBorder, lineWidth: isHovered ? 1.5 : 1)
        )
    }

    private var placeholder: some View {
        ZStack {
            Circle().fill(SonicTheme.primary.opacity(0.11))
            Text(String(artist.artistName.prefix(1)).uppercased())
                .font(.system(size: 40, weight: .semibold))
                .foregroundStyle(SonicTheme.primary)
        }
    }
}
