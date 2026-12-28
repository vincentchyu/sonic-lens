import XCTest
import SwiftUI
@testable import SoniclensBridgeMac

@MainActor
final class ArtistGridSnapshotTests: XCTestCase {
    private func sampleArtists() -> [ArtistProfileListItem] {
        [
            ArtistProfileListItem(id: 1, artistName: "Pink Floyd", normalizedArtistKey: "pink floyd", artistMBID: "mb-1", avatarURL: "/artist/v1/originals/a"),
            ArtistProfileListItem(id: 9, artistName: "Radiohead", normalizedArtistKey: "radiohead", artistMBID: "mb-2", avatarURL: "/artist/v1/originals/b"),
            ArtistProfileListItem(id: 8, artistName: "万能青年旅店", normalizedArtistKey: "万能青年旅店", artistMBID: "mb-3", avatarURL: "/artist/v1/originals/c"),
            ArtistProfileListItem(id: 17, artistName: "李志", normalizedArtistKey: "李志", artistMBID: "mb-4", avatarURL: "/artist/v1/originals/d"),
            ArtistProfileListItem(id: 19, artistName: "许巍", normalizedArtistKey: "许巍", artistMBID: "mb-5", avatarURL: "/artist/v1/originals/e"),
            ArtistProfileListItem(id: 21, artistName: "David Gilmour", normalizedArtistKey: "david gilmour", artistMBID: "mb-6", avatarURL: "/artist/v1/originals/f"),
            ArtistProfileListItem(id: 28, artistName: "Norah Jones", normalizedArtistKey: "norah jones", artistMBID: "mb-7", avatarURL: nil),
            ArtistProfileListItem(id: 29, artistName: "福山雅治", normalizedArtistKey: "福山雅治", artistMBID: nil, avatarURL: nil),
        ]
    }

    func testArtistGridSnapshotsLightAndDark() throws {
        let items = sampleArtists()
        let store = AppStore()

        for appearance in ["light", "dark"] {
            let root = NavigationStack {
                ArtistGridView(preloadedItems: items)
                    .environmentObject(store)
            }
            .preferredColorScheme(appearance == "dark" ? .dark : .light)

            let fileURL = try SnapshotRenderer.render(
                root,
                named: "artist_grid_\(appearance).png",
                size: CGSize(width: 980, height: 680),
                appearance: appearance == "dark" ? .dark : .light
            )
            XCTAssertTrue(FileManager.default.fileExists(atPath: fileURL.path))
        }
    }
}
