import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class EditorialTabBarSnapshotTests: XCTestCase {
    func testAlbumEditorialTabBarLight() throws {
        let canvas = makeAlbumTabCanvas()
        let url = try SnapshotRenderer.render(
            canvas,
            named: "editorial_tab_bar_album_light.png",
            size: CGSize(width: 720, height: 180),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testAlbumEditorialTabBarDark() throws {
        let canvas = makeAlbumTabCanvas()
        let url = try SnapshotRenderer.render(
            canvas,
            named: "editorial_tab_bar_album_dark.png",
            size: CGSize(width: 720, height: 180),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testTrackCompactEditorialTabBarLight() throws {
        let canvas = makeTrackCompactTabCanvas()
        let url = try SnapshotRenderer.render(
            canvas,
            named: "editorial_tab_bar_track_compact_light.png",
            size: CGSize(width: 420, height: 210),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testTrackCompactEditorialTabBarDark() throws {
        let canvas = makeTrackCompactTabCanvas()
        let url = try SnapshotRenderer.render(
            canvas,
            named: "editorial_tab_bar_track_compact_dark.png",
            size: CGSize(width: 420, height: 210),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testEditorialTabbedScrollViewRegularLight() throws {
        let canvas = makeTabbedScrollCanvas()
        let url = try SnapshotRenderer.render(
            canvas,
            named: "editorial_tabbed_scroll_regular_light.png",
            size: CGSize(width: 720, height: 420),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testEditorialTabbedScrollViewRegularDark() throws {
        let canvas = makeTabbedScrollCanvas()
        let url = try SnapshotRenderer.render(
            canvas,
            named: "editorial_tabbed_scroll_regular_dark.png",
            size: CGSize(width: 720, height: 420),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    private func makeTabbedScrollCanvas() -> some View {
        EditorialTabbedScrollView(
            tabs: AlbumDetailTab.allCases,
            selectedTab: .constant(.info),
            title: \.title,
            compact: false,
            horizontalPadding: 24,
            topPadding: 24,
            bottomPadding: 32,
            headerSpacing: 20,
            contentSpacing: 20
        ) {
            HStack(spacing: 18) {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(SonicTheme.primary.opacity(0.22))
                    .frame(width: 96, height: 96)
                VStack(alignment: .leading, spacing: 6) {
                    Text("ALBUM")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(SonicTheme.textSecondary)
                    Text("万能青年旅店")
                        .font(.system(size: 22, weight: .bold))
                        .foregroundStyle(SonicTheme.textPrimary)
                    Text("万能青年旅店 · 2010")
                        .font(.system(size: 13))
                        .foregroundStyle(SonicTheme.textSecondary)
                }
                Spacer(minLength: 0)
            }
        } content: {
            VStack(alignment: .leading, spacing: 14) {
                Text("专辑简介")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(SonicTheme.textPrimary)
                Text("唱片的录音棚就是排练室，更早以前它是董亚千家里的老宅。公共吸顶容器确保 Header、Tab 栏与正文严格共轴，并在向下滚动时将 Tab 栏置顶。")
                    .font(.system(size: 14))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .lineSpacing(4)
            }
        }
        .background(SonicTheme.background)
    }

    private func makeAlbumTabCanvas() -> some View {
        ZStack {
            SonicTheme.background
            VStack(alignment: .leading, spacing: 20) {
                EditorialTabBar(
                    tabs: AlbumDetailTab.allCases,
                    selectedTab: .constant(.info),
                    title: \.title,
                    compact: false
                )

                EditorialTabBar(
                    tabs: AlbumDetailTab.allCases,
                    selectedTab: .constant(.insights),
                    title: \.title,
                    compact: false
                )
            }
            .padding(24)
        }
    }

    private func makeTrackCompactTabCanvas() -> some View {
        ZStack {
            SonicTheme.background
            VStack(alignment: .leading, spacing: 20) {
                EditorialTabBar(
                    tabs: TrackDetailTab.compactTabs,
                    selectedTab: .constant(.insights),
                    title: \.title,
                    compact: true
                )

                EditorialTabBar(
                    tabs: TrackDetailTab.compactTabs,
                    selectedTab: .constant(.lyrics),
                    title: \.title,
                    compact: true
                )
            }
            .padding(20)
        }
    }

    func testInsightActionButtonMatrixSnapshots() throws {
        let lightURL = try SnapshotRenderer.render(
            makeInsightActionButtonMatrixCanvas(isDark: false),
            named: "insight_action_button_light.png",
            size: CGSize(width: 680, height: 340),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: lightURL.path))

        let darkURL = try SnapshotRenderer.render(
            makeInsightActionButtonMatrixCanvas(isDark: true),
            named: "insight_action_button_dark.png",
            size: CGSize(width: 680, height: 340),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: darkURL.path))
    }

    private func makeInsightActionButtonMatrixCanvas(isDark: Bool) -> some View {
        VStack(alignment: .leading, spacing: 20) {
            VStack(alignment: .leading, spacing: 14) {
                EditorialTabBar(
                    tabs: AlbumDetailTab.allCases,
                    selectedTab: .constant(.insights),
                    title: \.title,
                    compact: false
                )

                HStack(spacing: 12) {
                    InsightActionButton(title: "生成专辑音眸", role: .primary, surface: .editorial) {}
                    InsightActionButton(title: "重新生成", role: .secondary, surface: .editorial) {}
                    InsightActionButton(title: "读取模型中…", role: .primary, surface: .editorial, isLoading: true) {}
                    InsightActionButton(title: "生成曲目音眸", role: .primary, surface: .editorial, isDisabled: true) {}
                }

                HStack(spacing: 12) {
                    InsightActionButton(
                        title: "重新生成",
                        systemImage: "arrow.clockwise",
                        role: .compactToolbar,
                        surface: .editorial
                    ) {}
                    InsightActionButton(
                        title: "生成中",
                        systemImage: "arrow.clockwise",
                        role: .compactToolbar,
                        surface: .editorial,
                        isLoading: true
                    ) {}
                }
            }
            .padding(20)
            .background(SonicTheme.background)

            HStack(spacing: 12) {
                InsightActionButton(title: "生成音眸", role: .primary, surface: .immersiveDark) {}
                InsightActionButton(title: "重新生成", role: .secondary, surface: .immersiveDark) {}
                InsightActionButton(
                    title: "重新生成",
                    systemImage: "arrow.clockwise",
                    role: .compactToolbar,
                    surface: .immersiveDark
                ) {}
            }
            .padding(20)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color(red: 0.08, green: 0.09, blue: 0.12))
        }
        .background(isDark ? Color.black : SonicTheme.background)
    }
}
