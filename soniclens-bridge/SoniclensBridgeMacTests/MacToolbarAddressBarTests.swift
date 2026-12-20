import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class MacToolbarAddressBarTests: XCTestCase {
    func testBreadcrumbSegmentsAndTitleResolution() {
        let coordinator = NavigationCoordinator()
        coordinator.selectedTab = .albums

        XCTAssertEqual(
            coordinator.breadcrumbSegments(),
            [NavigationBreadcrumbSegment(depth: 0, title: "专辑", isCurrent: true)]
        )

        let albumRoute = AppRoute.albumDetail(albumID: 42)
        coordinator.push(albumRoute)

        let resolvedViaEnv = coordinator.breadcrumbSegments { id in
            id == 42 ? "万能青年旅店" : nil
        }
        XCTAssertEqual(
            resolvedViaEnv,
            [
                NavigationBreadcrumbSegment(depth: 0, title: "专辑", isCurrent: false),
                NavigationBreadcrumbSegment(depth: 1, title: "万能青年旅店", isCurrent: true)
            ]
        )

        // 注册动态加载后的真实标题优先级高于 albumTitleResolver
        coordinator.registerTitle("万能青年旅店 (2022 Reissue)", for: albumRoute)
        let track = Track(
            id: 1001,
            artist: "万能青年旅店",
            album: "万能青年旅店",
            track: "狗尿馆",
            playCount: 12,
            trackNumber: 1,
            discNumber: 1,
            duration: 118
        )
        coordinator.push(.trackDetail(track: track))

        let segments = coordinator.breadcrumbSegments { _ in "万能青年旅店" }
        XCTAssertEqual(
            segments,
            [
                NavigationBreadcrumbSegment(depth: 0, title: "专辑", isCurrent: false),
                NavigationBreadcrumbSegment(depth: 1, title: "万能青年旅店 (2022 Reissue)", isCurrent: false),
                NavigationBreadcrumbSegment(depth: 2, title: "狗尿馆", isCurrent: true)
            ]
        )
    }

    func testNavigateToBreadcrumbUpdatesStackAndForwardHistory() {
        let coordinator = NavigationCoordinator()
        coordinator.selectedTab = .albums
        let albumRoute = AppRoute.albumDetail(albumID: 7)
        let track = Track(
            id: 2002,
            artist: "万能青年旅店",
            album: "万能青年旅店",
            track: "不万能的喜剧",
            playCount: 24,
            trackNumber: 2,
            discNumber: 1,
            duration: 334
        )
        let insight = InsightSummary(
            id: 88,
            analysisTargetType: .track,
            trackID: 2002,
            albumID: 7,
            artist: "万能青年旅店",
            album: "万能青年旅店",
            track: "不万能的喜剧（音眸）"
        )

        coordinator.push(albumRoute)
        coordinator.push(.trackDetail(track: track))
        coordinator.push(.insightSummary(summary: insight))
        XCTAssertEqual(coordinator.path.count, 3)

        // 点击当前层级应无变化
        coordinator.navigateToBreadcrumb(depth: 3)
        XCTAssertEqual(coordinator.path.count, 3)
        XCTAssertFalse(coordinator.canGoForward)

        // 点击面包屑第 1 级（专辑详情），应回退到专辑详情并允许前进回到音眸详情
        coordinator.navigateToBreadcrumb(depth: 1)
        XCTAssertEqual(coordinator.path, [albumRoute])
        XCTAssertTrue(coordinator.canGoBack)
        XCTAssertTrue(coordinator.canGoForward)

        coordinator.goForward()
        XCTAssertEqual(coordinator.path.count, 3)

        // 点击根节点（depth = 0），应清空详情栈并仍可前进恢复
        coordinator.navigateToBreadcrumb(depth: 0)
        XCTAssertTrue(coordinator.path.isEmpty)
        XCTAssertTrue(coordinator.canGoForward)
    }

    func testToolbarAddressTwoLevelLightAndDarkSnapshots() throws {
        let segments = [
            NavigationBreadcrumbSegment(depth: 0, title: "专辑", isCurrent: false),
            NavigationBreadcrumbSegment(depth: 1, title: "万能青年旅店", isCurrent: true)
        ]

        let lightURL = try SnapshotRenderer.render(
            toolbarHarness(segments: segments, canGoBack: true, canGoForward: false),
            named: "toolbar_address_2level_light.png",
            size: CGSize(width: 920, height: 64),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: lightURL.path))

        let darkURL = try SnapshotRenderer.render(
            toolbarHarness(segments: segments, canGoBack: true, canGoForward: true),
            named: "toolbar_address_2level_dark.png",
            size: CGSize(width: 920, height: 64),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: darkURL.path))
    }

    func testToolbarAddressDeepLongTextAndNarrowSnapshots() throws {
        let deepSegments = [
            NavigationBreadcrumbSegment(depth: 0, title: "主页", isCurrent: false),
            NavigationBreadcrumbSegment(depth: 1, title: "专辑", isCurrent: false),
            NavigationBreadcrumbSegment(depth: 2, title: "万能青年旅店（2022 Remastered Deluxe Edition）", isCurrent: false),
            NavigationBreadcrumbSegment(depth: 3, title: "杀死那个石家庄人（Live at Hebei Theater 2024）", isCurrent: true)
        ]

        let standardURL = try SnapshotRenderer.render(
            toolbarHarness(segments: deepSegments, canGoBack: true, canGoForward: false),
            named: "toolbar_address_deep_longtext_light.png",
            size: CGSize(width: 960, height: 64),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: standardURL.path))

        let narrowURL = try SnapshotRenderer.render(
            toolbarHarness(segments: deepSegments, canGoBack: true, canGoForward: true),
            named: "toolbar_address_narrow_760_light.png",
            size: CGSize(width: 560, height: 64),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: narrowURL.path))
    }

    private func toolbarHarness(
        segments: [NavigationBreadcrumbSegment],
        canGoBack: Bool,
        canGoForward: Bool
    ) -> some View {
        HStack(spacing: 12) {
            MacHistoryNavigationControl(
                canGoBack: canGoBack,
                canGoForward: canGoForward,
                onBack: {},
                onForward: {}
            )

            MacToolbarBreadcrumbBar(segments: segments, onSelectDepth: { _ in })

            Spacer(minLength: 8)

            Image(systemName: "ellipsis.circle")
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(.secondary)
                .frame(width: 28, height: 24)
        }
        .padding(.horizontal, 16)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color(nsColor: .windowBackgroundColor))
    }

    func testNowPlayingPayloadStoreEnforcesLRUCacheLimit() async {
        let store = NowPlayingPayloadStore.shared
        await store.reset()

        let server = ServerConfig(name: "Local", host: "127.0.0.1", port: 8082)
        let emptyInsight = TrackInsightResponse(insights: [], recommendedInsightID: nil)

        for idx in 1...60 {
            let trackName = "Track-\(idx)"
            let payload = TrackLyricsUpdatePayload(
                artist: "Artist",
                album: "Album",
                track: trackName,
                status: .ready,
                lyrics: "[00:01.00] Line \(idx)",
                hasLRC: true
            )
            await store.applyLyricsUpdate(payload, for: server)

            let request = NowPlayingPayloadRequest(
                serverBaseURL: server.baseURL.absoluteString,
                artist: "Artist",
                album: "Album",
                track: trackName,
                trackNumber: idx,
                discNumber: 1
            )
            await store.updateCachedInsights(for: request, response: emptyInsight)
        }

        let count = await store.cachedSnapshotCount
        let keys = await store.cachedSnapshotOrderKeys
        XCTAssertEqual(count, 48)
        XCTAssertEqual(keys.count, 48)
        XCTAssertFalse(keys.contains { $0.contains("•Track-1•") })
        XCTAssertTrue(keys.contains { $0.contains("•Track-60•") })

        await store.reset()
    }
}
