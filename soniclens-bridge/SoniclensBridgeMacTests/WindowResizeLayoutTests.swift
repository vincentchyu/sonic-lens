import AppKit
import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class WindowResizeLayoutTests: XCTestCase {
    func testAppLayoutDynamicResizeDiagnostics() throws {
        let store = AppStore()
        let rootView = AppLayoutView()
            .environmentObject(store)
            .environment(store.playbackStore)
            .environment(store.favoriteStore)
            .environment(store.favoriteActionStore)
            .environment(store.connectionRecoveryStore)
            .environment(store.mobileScrobbleCoordinator)
            .environmentObject(store.insightCoordinator)

        let sizes: [(String, CGSize, CGFloat)] = [
            ("1_init_1100", CGSize(width: 1100, height: 760), 800),
            ("2_wide_1800", CGSize(width: 1800, height: 960), 1500),
            ("3_back_1100", CGSize(width: 1100, height: 760), 800),
            ("4_narrow_900", CGSize(width: 900, height: 720), 600)
        ]

        try runResizeSequence(
            prefix: "applayout",
            rootView: rootView,
            sizes: sizes
        )
    }

    func testAlbumDetailInSplitNavigationDynamicResizeDiagnostics() throws {
        let store = AppStore()
        let detail = Self.makeSampleAlbumDetail()
        let info = Self.makeSampleNeoDBInfo()
        let preview = AlbumNeoDBContextPreview(
            albumID: 1,
            bound: true,
            album: info,
            comments: Self.makeSampleComments()
        )
        let presentation = AlbumTrackPresentation.build(from: detail.tracks)

        let harness = AlbumDetailResizeHarnessView(
            detail: detail,
            presentation: presentation,
            neodbContext: preview
        )
        .environmentObject(store)
        .environment(store.playbackStore)
        .environment(store.favoriteStore)
        .environment(store.favoriteActionStore)
        .environment(store.connectionRecoveryStore)
        .environment(store.mobileScrobbleCoordinator)
        .environmentObject(store.insightCoordinator)

        let sizes: [(String, CGSize, CGFloat)] = [
            ("1_init_1100", CGSize(width: 1100, height: 760), 800),
            ("2_wide_1800", CGSize(width: 1800, height: 960), 1500),
            ("3_back_1100", CGSize(width: 1100, height: 760), 800),
            ("4_narrow_900", CGSize(width: 900, height: 720), 600)
        ]

        try runResizeSequence(
            prefix: "albumdetail",
            rootView: harness,
            sizes: sizes
        )
    }

    func testAlbumGridAndTrackListDynamicResizeDiagnostics() throws {
        let store = AppStore()
        let libraryVM = LibraryViewModel()
        let harness = GridAndTracksResizeHarnessView(viewModel: libraryVM)
            .environmentObject(store)
            .environment(store.playbackStore)
            .environment(store.favoriteStore)
            .environment(store.favoriteActionStore)
            .environment(store.connectionRecoveryStore)
            .environment(store.mobileScrobbleCoordinator)
            .environmentObject(store.insightCoordinator)

        let sizes: [(String, CGSize, CGFloat)] = [
            ("1_init_1100", CGSize(width: 1100, height: 760), 800),
            ("2_wide_1800", CGSize(width: 1800, height: 960), 1500),
            ("3_back_1100", CGSize(width: 1100, height: 760), 800),
            ("4_narrow_900", CGSize(width: 900, height: 720), 600)
        ]

        try runResizeSequence(
            prefix: "gridtracks",
            rootView: harness,
            sizes: sizes
        )
    }

    func testTrackListDynamicResizeDiagnostics() throws {
        let store = AppStore()
        let libraryVM = LibraryViewModel()
        let harness = TrackListResizeHarnessView(viewModel: libraryVM)
            .environmentObject(store)
            .environment(store.playbackStore)
            .environment(store.favoriteStore)
            .environment(store.favoriteActionStore)
            .environment(store.connectionRecoveryStore)
            .environment(store.mobileScrobbleCoordinator)
            .environmentObject(store.insightCoordinator)

        let sizes: [(String, CGSize, CGFloat)] = [
            ("1_init_1100", CGSize(width: 1100, height: 760), 800),
            ("2_wide_1800", CGSize(width: 1800, height: 960), 1500),
            ("3_back_1100", CGSize(width: 1100, height: 760), 800),
            ("4_narrow_760", CGSize(width: 760, height: 720), 480)
        ]

        try runResizeSequence(
            prefix: "tracklist",
            rootView: harness,
            sizes: sizes
        )
    }

    private func runResizeSequence<V: View>(
        prefix: String,
        rootView: V,
        sizes: [(String, CGSize, CGFloat)]
    ) throws {
        let initialSize = sizes[0].1
        let window = NSWindow(
            contentRect: NSRect(x: -12000, y: -12000, width: initialSize.width, height: initialSize.height),
            styleMask: [.titled, .closable, .resizable, .miniaturizable],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.appearance = NSAppearance(named: .aqua)

        let hostingView = NSHostingView(rootView: rootView)
        hostingView.translatesAutoresizingMaskIntoConstraints = true
        hostingView.autoresizingMask = [.width, .height]
        hostingView.frame = NSRect(origin: .zero, size: initialSize)
        window.contentView = hostingView
        window.makeKeyAndOrderFront(nil)
        defer { window.close() }

        let outDir = SnapshotRenderer.outputDirectory()

        for (label, targetSize, minDetailViewportWidth) in sizes {
            window.setContentSize(targetSize)
            let deadline = Date().addingTimeInterval(0.32)
            while Date() < deadline {
                RunLoop.main.run(mode: .default, before: Date().addingTimeInterval(0.02))
            }
            window.layoutIfNeeded()
            hostingView.layoutSubtreeIfNeeded()

            guard let contentView = window.contentView else {
                XCTFail("[\(prefix) :: \(label)] missing window.contentView")
                continue
            }

            XCTAssertEqual(
                contentView.bounds.width,
                targetSize.width,
                accuracy: 2.0,
                "[\(prefix) :: \(label)] 窗口根视图未能按目标宽度 \(targetSize.width) 收缩/扩展"
            )

            let scrollViews = findDetailScrollViews(in: contentView)
            XCTAssertFalse(scrollViews.isEmpty, "[\(prefix) :: \(label)] 未找到 detail 区 HostingScrollView")
            for scroll in scrollViews {
                let clipWidth = scroll.contentView.bounds.width
                let docWidth = scroll.documentView?.frame.width ?? 0
                let clipOriginX = scroll.contentView.bounds.origin.x
                let frameInSuperviewX = scroll.superview?.frame.origin.x ?? 0

                print("=== [\(prefix) :: \(label)] detailScroll clip=\(scroll.contentView.bounds) doc=\(scroll.documentView?.frame ?? .zero) containerOriginX=\(frameInSuperviewX) ===")
                XCTAssertGreaterThanOrEqual(
                    clipWidth,
                    minDetailViewportWidth,
                    "[\(prefix) :: \(label)] detail 滚动视口未占满可用宽度，出现窄栏退化 clipWidth=\(clipWidth)"
                )
                XCTAssertLessThanOrEqual(
                    docWidth,
                    clipWidth + 1.5,
                    "[\(prefix) :: \(label)] 内容宽度溢出视口导致右裁切 docWidth=\(docWidth) clipWidth=\(clipWidth)"
                )
                XCTAssertLessThanOrEqual(
                    abs(clipOriginX),
                    1.0,
                    "[\(prefix) :: \(label)] 滚动视图存在横向偏移 origin.x=\(clipOriginX)"
                )
                XCTAssertLessThanOrEqual(
                    abs(frameInSuperviewX),
                    1.0,
                    "[\(prefix) :: \(label)] PlatformContainer 未左对齐铺满 detail 列 origin.x=\(frameInSuperviewX)"
                )
            }

            try savePNG(view: contentView, to: outDir.appendingPathComponent("resize_\(prefix)_\(label).png"))
        }
    }

    private func findDetailScrollViews(in root: NSView) -> [NSScrollView] {
        var result: [NSScrollView] = []
        func walk(_ view: NSView) {
            let cls = String(describing: type(of: view))
            if let scroll = view as? NSScrollView, cls.contains("HostingScrollView") {
                result.append(scroll)
            }
            for sub in view.subviews {
                walk(sub)
            }
        }
        walk(root)
        return result
    }

    private func savePNG(view: NSView, to url: URL) throws {
        let bounds = view.bounds
        guard bounds.width > 0, bounds.height > 0,
              let rep = view.bitmapImageRepForCachingDisplay(in: bounds) else {
            return
        }
        rep.size = bounds.size
        view.cacheDisplay(in: bounds, to: rep)
        guard let png = rep.representation(using: .png, properties: [:]) else { return }
        try png.write(to: url, options: .atomic)
    }

    private static func makeSampleAlbumDetail() -> AlbumDetail {
        let tracks = [
            Track(id: 1, artist: "腰", album: "相见恨晚", track: "情书", playCount: 12, trackNumber: 1, discNumber: 1, duration: 537, hasInsight: true),
            Track(id: 2, artist: "腰", album: "相见恨晚", track: "不只是南方", playCount: 8, trackNumber: 2, discNumber: 1, duration: 508, hasInsight: true),
            Track(id: 3, artist: "腰", album: "相见恨晚", track: "一个短篇", playCount: 15, trackNumber: 3, discNumber: 1, duration: 452, hasInsight: false)
        ]
        return AlbumDetail(
            id: 1,
            name: "相见恨晚",
            nameSubtitle: nil,
            artist: "腰",
            releaseDate: "2014-07-24",
            originalReleaseDate: "2014-07-24",
            coverArtURL: nil,
            coverArtMime: nil,
            coverArtObjectKey: nil,
            genre: "Chinese Rock",
            totalDiscs: 1,
            tracks: tracks,
            releaseMB: nil,
            releaseType: "ALBUM"
        )
    }

    private static func makeSampleNeoDBInfo() -> AlbumNeoDBInfo {
        AlbumNeoDBInfo(
            albumID: 1,
            neodbUUID: "mock-yao",
            neodbURL: "https://neodb.social/album/mock-yao",
            confirmed: false,
            title: "相见恨晚",
            description: "我們有幸存活的時空早已精彩過頭，我們心情經常不好；以至於我們還有興致來完成這一張甜膩黑暗的唱片。这是一段用于测试宽屏自适应与窄屏回缩时是否会被截断或者右偏的较长文本描述内容。",
            company: "局部娛樂",
            releaseDate: "2014-07-24",
            rating: 9.4,
            ratingCount: 291,
            ratingDistribution: [0, 2, 8, 25, 65],
            tags: ["2010s", "2014", "folk", "indie", "rock"],
            externalResources: [],
            trackList: nil,
            listenedMarkedAt: nil
        )
    }

    private static func makeSampleComments() -> [AlbumNeoDBPost] {
        [
            AlbumNeoDBPost(
                postID: "p1",
                kind: "comment",
                author: "listener1",
                authorAcct: "l1@neodb.social",
                content: "非常精彩的一张唱片，编曲克制又锋利。",
                rating: 10,
                hasRating: true,
                favouritesCount: 12,
                reblogsCount: 1,
                repliesCount: 0
            )
        ]
    }
}

private struct AlbumDetailResizeHarnessView: View {
    let detail: AlbumDetail
    let presentation: AlbumTrackPresentation
    let neodbContext: AlbumNeoDBContextPreview
    @EnvironmentObject private var store: AppStore
    @State private var columnVisibility: NavigationSplitViewVisibility = .all
    @State private var selection: SidebarDestination = .albums
    @State private var navPath: [Int64] = [1]
    @State private var selectedTab: AlbumDetailTab = .info
    @State private var isCurationExpanded = false
    @State private var selectedInsightIndex = 0
    @State private var insightViewMode: InsightViewMode = .current
    @State private var showNowPlaying = false

    var body: some View {
        NavigationSplitView(columnVisibility: $columnVisibility) {
            SidebarView(selection: $selection)
        } detail: {
            NavigationStack(path: $navPath) {
                Color.clear
                    .navigationDestination(for: Int64.self) { _ in
                        AlbumDetailPlatformContainer(
                            albumID: 1,
                            detail: detail,
                            resolvedArtworkURL: nil,
                            candidates: [],
                            favoriteTrackIDs: [1, 3],
                            trackPresentation: presentation,
                            albumInsights: [],
                            neodbContext: neodbContext,
                            isLoadingNeoDB: false,
                            isLoadingNeoDBComments: false,
                            showNeoDBUnmatchedHint: false,
                            onOpenNeoDBManage: nil,
                            albumInsightGenerationState: .idle,
                            generationStatusMessage: nil,
                            activeInsightJob: nil,
                            selectedTab: $selectedTab,
                            isCurationExpanded: $isCurationExpanded,
                            isSearchingCandidates: false,
                            onSearch: {},
                            onConfirm: { _ in },
                            onGenerateInsight: {},
                            selectedInsightIndex: $selectedInsightIndex,
                            insightViewMode: $insightViewMode
                        )
                        .navigationTitle("专辑详情")
                    }
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                Color.clear.frame(height: PlaybackBarView.regularHeight + 14)
            }
        }
        .overlay(alignment: .bottom) {
            PlaybackBarView(isExpanded: $showNowPlaying)
        }
    }
}

private struct GridAndTracksResizeHarnessView: View {
    @ObservedObject var viewModel: LibraryViewModel
    @State private var columnVisibility: NavigationSplitViewVisibility = .all
    @State private var selection: SidebarDestination = .albums
    @State private var showNowPlaying = false

    var body: some View {
        NavigationSplitView(columnVisibility: $columnVisibility) {
            SidebarView(selection: $selection)
        } detail: {
            NavigationStack {
                AlbumGridView(
                    viewModel: viewModel,
                    sort: .recent,
                    query: "",
                    artworkBaseURL: nil
                )
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                Color.clear.frame(height: PlaybackBarView.regularHeight + 14)
            }
        }
        .overlay(alignment: .bottom) {
            PlaybackBarView(isExpanded: $showNowPlaying)
        }
    }
}

private struct TrackListResizeHarnessView: View {
    @ObservedObject var viewModel: LibraryViewModel
    @State private var columnVisibility: NavigationSplitViewVisibility = .all
    @State private var selection: SidebarDestination = .tracks
    @State private var showNowPlaying = false

    var body: some View {
        NavigationSplitView(columnVisibility: $columnVisibility) {
            SidebarView(selection: $selection)
        } detail: {
            NavigationStack {
                TrackListView(
                    viewModel: viewModel,
                    sort: .recent,
                    filter: .all,
                    query: "",
                    showsInlineControls: false
                )
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                Color.clear.frame(height: PlaybackBarView.regularHeight + 14)
            }
        }
        .overlay(alignment: .bottom) {
            PlaybackBarView(isExpanded: $showNowPlaying)
        }
    }
}
