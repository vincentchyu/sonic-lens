import SwiftUI
import Nuke
import NukeUI

private struct OpenArtistActionKey: EnvironmentKey {
    static let defaultValue: ((String) -> Void)? = nil
}

extension EnvironmentValues {
    var openArtistAction: ((String) -> Void)? {
        get { self[OpenArtistActionKey.self] }
        set { self[OpenArtistActionKey.self] = newValue }
    }
}

private struct OpenArtistsTabActionKey: EnvironmentKey {
    static let defaultValue: (() -> Void)? = nil
}

extension EnvironmentValues {
    var openArtistsTabAction: (() -> Void)? {
        get { self[OpenArtistsTabActionKey.self] }
        set { self[OpenArtistsTabActionKey.self] = newValue }
    }
}

/// 统一校验艺术家是否已建档或存在于曲库中，供正在播放与快捷键定位共用。
@MainActor
enum ArtistDetailResolver {
    static func fetchExistingDetail(
        artistName: String,
        server: ServerConfig
    ) async -> ArtistPublicDetail? {
        let trimmed = artistName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        do {
            let client = APIClient(baseURL: server.baseURL)
            let detail: ArtistPublicDetail = try await client.getJSON(
                path: APIPath.artistProfileDetail,
                queryItems: [URLQueryItem(name: "name", value: trimmed)]
            )
            return detail.existsInLibraryOrProfile ? detail : nil
        } catch {
            return nil
        }
    }
}

/// 跨端统一的艺术家详情跳转触发器：
/// - macOS 等注入 `openArtistAction` 的容器通过回调推入 `NavigationCoordinator`；
/// - 其他上下文直接通过 `NavigationLink` 打开 `ArtistDetailView`。
struct ArtistNavigationTrigger<Label: View>: View {
    let artistName: String
    var onOpenArtist: ((String) -> Void)? = nil
    var updatesCursorOnHover: Bool = true
    @ViewBuilder let label: () -> Label

    @Environment(\.openArtistAction) private var openArtistAction

    private var trimmedName: String {
        artistName.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var body: some View {
        if let action = onOpenArtist ?? openArtistAction {
            let button = Button {
                guard !trimmedName.isEmpty else { return }
                action(trimmedName)
            } label: {
                label()
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier(UIAccessibilityID.artistDetailLink)
            .accessibilityLabel("查看艺术家 \(trimmedName)")

            #if os(macOS)
            if updatesCursorOnHover {
                button.onHover { hovering in
                    if hovering {
                        NSCursor.pointingHand.push()
                    } else {
                        NSCursor.pop()
                    }
                }
            } else {
                button
            }
            #else
            button
            #endif
        } else {
            NavigationLink(destination: ArtistDetailView(artistName: trimmedName)) {
                label()
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier(UIAccessibilityID.artistDetailLink)
            .accessibilityLabel("查看艺术家 \(trimmedName)")
        }
    }
}

/// 面向三端客户端的轻量艺术家详情页：仅展示核心身份、关键统计、关联专辑与热门曲目。
struct ArtistDetailView: View {
    let artistName: String
    var preloadedDetail: ArtistPublicDetail? = nil

    @EnvironmentObject private var store: AppStore
    @Environment(\.openAlbumAction) private var openAlbumAction

    @State private var detail: ArtistPublicDetail?
    @State private var isLoading = false
    @State private var errorMessage: String?
    @State private var isBioExpanded = false
    @State private var areMembersExpanded = false

    init(artistName: String, preloadedDetail: ArtistPublicDetail? = nil) {
        self.artistName = artistName
        self.preloadedDetail = preloadedDetail
        _detail = State(initialValue: preloadedDetail)
    }

    private var displayName: String {
        let loaded = detail?.artistName.trimmingCharacters(in: .whitespacesAndNewlines)
        if let loaded, !loaded.isEmpty { return loaded }
        return artistName.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var body: some View {
        ViewportScrollView { _ in
            VStack(alignment: .leading, spacing: 28) {
                heroSection

                if isLoading && detail == nil {
                    loadingSection
                } else if let errorMessage, detail == nil {
                    errorSection(message: errorMessage)
                } else if let detail {
                    if detail.trimmedBio != nil || (detail.bioMeta != nil && detail.bioMeta?.isEmpty == false) {
                        bioSection(detail: detail)
                    }
                    if !detail.albums.isEmpty {
                        albumsSection(detail.albums)
                    }
                    if !detail.topTracks.isEmpty {
                        topTracksSection(detail.topTracks)
                    }
                    if detail.albums.isEmpty && detail.topTracks.isEmpty {
                        emptyContentSection
                    }
                }
            }
            .padding(.horizontal, 28)
            .padding(.vertical, 24)
            .frame(maxWidth: 1080, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .center)
        }
        .background(SonicTheme.background)
        .accessibilityIdentifier(UIAccessibilityID.artistDetailScrollView)
        #if os(macOS)
        .macDetailAddressToolbar()
        #else
        .navigationTitle(displayName)
        #endif
        .task(id: artistName) {
            guard preloadedDetail == nil else { return }
            await loadDetail()
        }
    }

    private var heroSection: some View {
        HStack(alignment: .center, spacing: 22) {
            avatarView

            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 6) {
                    Circle()
                        .fill(SonicTheme.primary)
                        .frame(width: 6, height: 6)
                    Text("ARTIST PROFILE")
                        .font(.system(size: 11, weight: .semibold))
                        .tracking(1.1)
                        .foregroundStyle(SonicTheme.textSecondary)
                }

                Text(displayName)
                    .font(.system(size: 32, weight: .bold))
                    .foregroundStyle(SonicTheme.textPrimary)
                    .lineLimit(2)

                if let aliases = detail?.aliases, !aliases.isEmpty {
                    Text(aliases.prefix(4).joined(separator: " / "))
                        .font(.system(size: 13))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(2)
                }

                if let stats = detail?.stats {
                    statsBar(stats)
                }
            }

            Spacer(minLength: 0)
        }
        .padding(.bottom, 18)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(SonicTheme.glassBorder)
                .frame(height: 1)
        }
        .accessibilityIdentifier(UIAccessibilityID.artistDetailHero)
    }

    private var avatarView: some View {
        let size: CGFloat = 104
        return Group {
            if let raw = detail?.avatarURL?.trimmingCharacters(in: .whitespacesAndNewlines),
               !raw.isEmpty,
               let url = resolveMediaURL(raw) {
                let request = ImageRequest(
                    url: url,
                    processors: [
                        ImageProcessors.Resize(
                            size: CGSize(width: size, height: size),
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
                        avatarPlaceholder
                    }
                }
                .onDisappear(.cancel)
            } else {
                avatarPlaceholder
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
        .overlay(Circle().stroke(SonicTheme.glassBorder, lineWidth: 1))
    }

    private var avatarPlaceholder: some View {
        ZStack {
            Circle()
                .fill(SonicTheme.primary.opacity(0.12))
            Text(String(displayName.prefix(1)).uppercased())
                .font(.system(size: 38, weight: .semibold))
                .foregroundStyle(SonicTheme.primary)
        }
    }

    private func bioSection(detail: ArtistPublicDetail) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center, spacing: 8) {
                Text("艺术家简介")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(SonicTheme.textSecondary)

                Spacer(minLength: 0)

                if let sourceLabel = detail.bioSourceDisplayName {
                    if let rawURL = detail.bioSourceURL?.trimmingCharacters(in: .whitespacesAndNewlines),
                       let url = URL(string: rawURL),
                       !rawURL.isEmpty {
                        Link(destination: url) {
                            HStack(spacing: 3) {
                                Text(sourceLabel)
                                Image(systemName: "arrow.up.right")
                                    .font(.system(size: 9, weight: .semibold))
                            }
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(SonicTheme.primary)
                        }
                        .buttonStyle(.plain)
                    } else {
                        Text(sourceLabel)
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary)
                    }
                }
            }

            if let bio = detail.trimmedBio {
                Text(bio)
                    .font(.system(size: 14))
                    .lineSpacing(5)
                    .foregroundStyle(SonicTheme.textPrimary.opacity(0.9))
                    .lineLimit(isBioExpanded ? nil : 4)
                    .textSelection(.enabled)

                if bio.count > 120 {
                    Button {
                        withAnimation(.easeInOut(duration: 0.2)) {
                            isBioExpanded.toggle()
                        }
                    } label: {
                        Text(isBioExpanded ? "收起" : "展开全文")
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(SonicTheme.primary)
                    }
                    .buttonStyle(.plain)
                }
            }

            if let meta = detail.bioMeta, !meta.isEmpty {
                infoboxFactsView(meta)
            }
        }
        .padding(.bottom, 18)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(SonicTheme.glassBorder)
                .frame(height: 1)
        }
    }

    private func infoboxFactsView(_ meta: ArtistInfobox) -> some View {
        let rows: [(String, String)] = [
            ("活跃年代", meta.yearsActive),
            ("出道地点", meta.origin),
            ("国籍", meta.nationality),
            ("音乐类型", meta.genres?.joined(separator: " · ")),
            ("演奏乐器", meta.instruments?.joined(separator: "、")),
            ("唱片公司", meta.labels?.joined(separator: "、")),
        ].compactMap { label, val in
            guard let trimmed = val?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
                return nil
            }
            return (label, trimmed)
        }
        let currentMembers = meta.currentMembers ?? []
        let pastMembers = meta.pastMembers ?? []
        let hasMembers = !currentMembers.isEmpty || !pastMembers.isEmpty

        return VStack(alignment: .leading, spacing: 10) {
            if !rows.isEmpty {
                LazyVGrid(
                    columns: [
                        GridItem(.flexible(minimum: 180), alignment: .topLeading),
                        GridItem(.flexible(minimum: 180), alignment: .topLeading),
                    ],
                    alignment: .leading,
                    spacing: 8
                ) {
                    ForEach(rows, id: \.0) { label, value in
                        HStack(alignment: .top, spacing: 8) {
                            Text(label)
                                .font(.system(size: 11, weight: .medium))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .frame(width: 52, alignment: .leading)
                            Text(value)
                                .font(.system(size: 12))
                                .foregroundStyle(SonicTheme.textPrimary.opacity(0.9))
                                .lineLimit(2)
                        }
                    }
                }
                .padding(.top, 4)
            }

            if hasMembers {
                VStack(alignment: .leading, spacing: 6) {
                    Button {
                        withAnimation(.easeInOut(duration: 0.2)) {
                            areMembersExpanded.toggle()
                        }
                    } label: {
                        HStack(spacing: 4) {
                            Text("成员信息")
                                .font(.system(size: 12, weight: .medium))
                            Text("（现任 \(currentMembers.count)\(pastMembers.isEmpty ? "" : " · 曾任 \(pastMembers.count)")）")
                                .font(.system(size: 11))
                                .foregroundStyle(SonicTheme.textSecondary)
                            Image(systemName: areMembersExpanded ? "chevron.up" : "chevron.down")
                                .font(.system(size: 10, weight: .semibold))
                        }
                        .foregroundStyle(SonicTheme.primary)
                    }
                    .buttonStyle(.plain)

                    if areMembersExpanded {
                        VStack(alignment: .leading, spacing: 6) {
                            if !currentMembers.isEmpty {
                                Text("现任：\(currentMembers.joined(separator: "、"))")
                                    .font(.system(size: 12))
                                    .lineSpacing(3)
                                    .foregroundStyle(SonicTheme.textPrimary.opacity(0.88))
                            }
                            if !pastMembers.isEmpty {
                                Text("已离开：\(pastMembers.joined(separator: "、"))")
                                    .font(.system(size: 12))
                                    .lineSpacing(3)
                                    .foregroundStyle(SonicTheme.textSecondary)
                            }
                        }
                        .textSelection(.enabled)
                    }
                }
                .padding(.top, 2)
            }
        }
        .padding(.top, 4)
    }

    private func statsBar(_ stats: ArtistPublicStats) -> some View {
        HStack(spacing: 10) {
            statPill(label: "专辑", value: "\(stats.albumCount)")
            statPill(label: "曲目", value: "\(stats.trackCount)")
            statPill(label: "播放", value: "\(stats.playCount)", emphasized: true)
            if stats.favoriteTrackCount > 0 {
                statPill(label: "收藏", value: "\(stats.favoriteTrackCount)")
            }
        }
        .padding(.top, 2)
    }

    private func statPill(label: String, value: String, emphasized: Bool = false) -> some View {
        HStack(spacing: 5) {
            Text(label)
                .font(.system(size: 12))
                .foregroundStyle(emphasized ? SonicTheme.primary : SonicTheme.textSecondary)
            Text(value)
                .font(.system(size: 12, weight: .semibold).monospacedDigit())
                .foregroundStyle(emphasized ? SonicTheme.primary : SonicTheme.textPrimary)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 5)
        .background(
            emphasized ? SonicTheme.primary.opacity(0.14) : SonicTheme.contentSurface,
            in: RoundedRectangle(cornerRadius: 8)
        )
    }

    private func albumsSection(_ albums: [ArtistPublicAlbum]) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("已收集唱片")
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(SonicTheme.textPrimary)

            LazyVGrid(
                columns: [GridItem(.adaptive(minimum: 152, maximum: 184), spacing: 16)],
                alignment: .leading,
                spacing: 18
            ) {
                ForEach(albums) { album in
                    AlbumNavigationTrigger(albumID: album.id, onOpenAlbum: openAlbumAction) {
                        VStack(alignment: .leading, spacing: 8) {
                            albumCover(album.coverArtURL)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(album.name)
                                    .font(.system(size: 13.5, weight: .medium))
                                    .foregroundStyle(SonicTheme.textPrimary)
                                    .lineLimit(1)
                                HStack(spacing: 5) {
                                    if let year = album.displayYear {
                                        Text(year)
                                    }
                                    if album.playCount > 0 {
                                        Text("· \(album.playCount) 播")
                                    }
                                }
                                .font(.system(size: 11.5))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .lineLimit(1)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .contentShape(Rectangle())
                    }
                }
            }
        }
    }

    private func albumCover(_ rawURL: String?) -> some View {
        // 先以透明正方形锁定网格列宽，再在 overlay 内等比铺满裁剪，防止非 1:1 封面撑破 LazyVGrid 导致相邻卡片重叠。
        Color.clear
            .aspectRatio(1, contentMode: .fit)
            .overlay {
                if let raw = rawURL?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !raw.isEmpty,
                   let url = resolveMediaURL(raw) {
                    let request = ImageRequest(
                        url: url,
                        processors: [
                            ImageProcessors.Resize(
                                size: CGSize(width: 200, height: 200),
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
                            coverPlaceholder
                        }
                    }
                    .onDisappear(.cancel)
                } else {
                    coverPlaceholder
                }
            }
            .clipShape(RoundedRectangle(cornerRadius: 10))
            .contentShape(RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).stroke(SonicTheme.glassBorder, lineWidth: 1))
    }

    private var coverPlaceholder: some View {
        ZStack {
            Rectangle().fill(SonicTheme.contentSurface)
            Image(systemName: "opticaldisc")
                .font(.system(size: 28, weight: .light))
                .foregroundStyle(SonicTheme.textSecondary.opacity(0.6))
        }
    }

    private func topTracksSection(_ tracks: [ArtistPublicTrack]) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("热门曲目")
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(SonicTheme.textPrimary)

            VStack(spacing: 0) {
                ForEach(tracks.indices, id: \.self) { index in
                    let track = tracks[index]
                    trackRow(index: index + 1, track: track)
                    if index < tracks.count - 1 {
                        Rectangle()
                            .fill(SonicTheme.glassBorder)
                            .frame(height: 1)
                            .padding(.leading, 34)
                    }
                }
            }
        }
    }

    private func trackRow(index: Int, track: ArtistPublicTrack) -> some View {
        NavigationLink(destination: TrackDetailView(track: track.toTrack())) {
            HStack(spacing: 12) {
                Text("\(index)")
                    .font(.system(size: 12).monospacedDigit())
                    .foregroundStyle(SonicTheme.textSecondary)
                    .frame(width: 22, alignment: .trailing)

                VStack(alignment: .leading, spacing: 2) {
                    Text(track.track)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(1)
                    Text(track.album)
                        .font(.system(size: 12))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                }

                Spacer(minLength: 12)

                if track.isFavorited {
                    Image(systemName: "heart.fill")
                        .font(.system(size: 11))
                        .foregroundStyle(SonicTheme.primary)
                }

                if track.playCount > 0 {
                    Text("\(track.playCount) 播")
                        .font(.system(size: 12).monospacedDigit())
                        .foregroundStyle(SonicTheme.textSecondary)
                        .frame(minWidth: 44, alignment: .trailing)
                }

                Text(formatDuration(track.duration))
                    .font(.system(size: 12).monospacedDigit())
                    .foregroundStyle(SonicTheme.textSecondary)
                    .frame(width: 42, alignment: .trailing)
            }
            .padding(.vertical, 10)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private var loadingSection: some View {
        HStack(spacing: 10) {
            ProgressView()
                .controlSize(.small)
            Text("正在加载艺术家资料…")
                .font(.system(size: 13))
                .foregroundStyle(SonicTheme.textSecondary)
        }
        .padding(.vertical, 24)
    }

    private func errorSection(message: String) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(message)
                .font(.system(size: 13))
                .foregroundStyle(SonicTheme.textSecondary)
            Button("重试") {
                Task { await loadDetail() }
            }
            .buttonStyle(.bordered)
        }
        .padding(.vertical, 20)
    }

    private var emptyContentSection: some View {
        Text("暂无该艺人的专辑或曲目记录")
            .font(.system(size: 13))
            .foregroundStyle(SonicTheme.textSecondary)
            .padding(.vertical, 24)
    }

    private func resolveMediaURL(_ raw: String) -> URL? {
        if raw.hasPrefix("http://") || raw.hasPrefix("https://") {
            return URL(string: raw)
        }
        guard let server = store.currentServer else { return nil }
        let base = server.baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let path = raw.hasPrefix("/") ? raw : "/" + raw
        return URL(string: base + path)
    }

    private func formatDuration(_ seconds: Int64) -> String {
        guard seconds > 0 else { return "--:--" }
        return String(format: "%d:%02d", seconds / 60, seconds % 60)
    }

    private func loadDetail() async {
        guard let server = store.currentServer else {
            errorMessage = "当前未连接到 SonicLens 服务端"
            return
        }
        let trimmed = artistName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            errorMessage = "艺术家名称为空"
            return
        }
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }
        do {
            let client = APIClient(baseURL: server.baseURL)
            let loaded: ArtistPublicDetail = try await client.getJSON(
                path: APIPath.artistProfileDetail,
                queryItems: [URLQueryItem(name: "name", value: trimmed)]
            )
            detail = loaded
        } catch {
            errorMessage = "加载艺术家详情失败：\(error.localizedDescription)"
        }
    }
}
