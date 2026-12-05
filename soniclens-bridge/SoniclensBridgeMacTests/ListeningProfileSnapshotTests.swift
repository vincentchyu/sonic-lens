import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class ListeningProfileSnapshotTests: XCTestCase {
    func testRenderListeningProfileSnapshots() throws {
        let genres: [HomeHotGenrePresentationItem] = [
            HomeHotGenrePresentationItem(
                id: "genre_rock",
                title: "摇滚",
                count: 2500,
                secondaryCount: 310,
                rank: 1,
                relativeWeight: 1.0,
                accentKey: .amber,
                navigationTarget: .genre("摇滚")
            ),
            HomeHotGenrePresentationItem(
                id: "genre_alt",
                title: "另类音乐",
                count: 1200,
                secondaryCount: 150,
                rank: 2,
                relativeWeight: 0.48,
                accentKey: .coral,
                navigationTarget: .genre("另类音乐")
            ),
            HomeHotGenrePresentationItem(
                id: "genre_jazz",
                title: "爵士",
                count: 1200,
                secondaryCount: 120,
                rank: 3,
                relativeWeight: 0.48,
                accentKey: .mint,
                navigationTarget: .genre("爵士")
            )
        ]

        let sources: [HomeHotSourcePresentationItem] = [
            HomeHotSourcePresentationItem(
                id: "source_apple_music",
                title: "Apple Music",
                count: 7900,
                share: 0.88,
                rank: 1,
                relativeWeight: 1.0,
                accentKey: .amber,
                symbolName: "music.note"
            ),
            HomeHotSourcePresentationItem(
                id: "source_audirvana",
                title: "Audirvana",
                count: 946,
                share: 0.11,
                rank: 2,
                relativeWeight: 0.12,
                accentKey: .coral,
                symbolName: "hifispeaker"
            ),
            HomeHotSourcePresentationItem(
                id: "source_roon",
                title: "Roon",
                count: 114,
                share: 0.01,
                rank: 3,
                relativeWeight: 0.015,
                accentKey: .mint,
                symbolName: "dot.radiowaves.left.and.right"
            )
        ]

        let summaryText = "当前更偏摇滚，播放主要来自 Apple Music。"
        let footnoteText = "流派画像与当前资料库累计播放来源分布会一起更新。"

        let splitLightURL = try SnapshotRenderer.render(
            snapshotContainer {
                ListeningProfileCard(
                    summaryText: summaryText,
                    footnoteText: footnoteText,
                    genres: genres,
                    sources: sources,
                    accentKey: .amber,
                    layoutStyle: .split
                )
            },
            named: "listening_profile_split_light.png",
            size: CGSize(width: 920, height: 320),
            appearance: .light
        )
        assertValidPNG(at: splitLightURL)

        let splitDarkURL = try SnapshotRenderer.render(
            snapshotContainer {
                ListeningProfileCard(
                    summaryText: summaryText,
                    footnoteText: footnoteText,
                    genres: genres,
                    sources: sources,
                    accentKey: .amber,
                    layoutStyle: .split
                )
            },
            named: "listening_profile_split_dark.png",
            size: CGSize(width: 920, height: 320),
            appearance: .dark
        )
        assertValidPNG(at: splitDarkURL)

        let sidebarLightURL = try SnapshotRenderer.render(
            snapshotContainer(padding: 16) {
                ListeningProfileCard(
                    summaryText: summaryText,
                    footnoteText: footnoteText,
                    genres: genres,
                    sources: sources,
                    accentKey: .amber,
                    layoutStyle: .sidebarSummary
                )
            },
            named: "listening_profile_sidebar_light.png",
            size: CGSize(width: 360, height: 420),
            appearance: .light
        )
        assertValidPNG(at: sidebarLightURL)

        let ringPairLightURL = try SnapshotRenderer.render(
            snapshotContainer(padding: 16) {
                ListeningProfileRingPairCard(
                    summaryText: summaryText,
                    genres: genres,
                    sources: sources,
                    accentKey: .amber,
                    onSelect: { _ in }
                )
            },
            named: "listening_profile_ring_pair_light.png",
            size: CGSize(width: 380, height: 220),
            appearance: .light
        )
        assertValidPNG(at: ringPairLightURL)
    }

    @ViewBuilder
    private func snapshotContainer<Content: View>(
        padding: CGFloat = 20,
        @ViewBuilder content: () -> Content
    ) -> some View {
        ZStack(alignment: .topLeading) {
            SonicTheme.background
            content()
                .padding(padding)
        }
    }

    private func assertValidPNG(at url: URL, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path), "快照文件不存在: \(url.path)", file: file, line: line)
        let data = try? Data(contentsOf: url)
        XCTAssertGreaterThan(data?.count ?? 0, 2048, "快照文件大小异常偏小: \(url.path)", file: file, line: line)
        print("UI_SNAPSHOT_FILE=\(url.path)")
    }
}
