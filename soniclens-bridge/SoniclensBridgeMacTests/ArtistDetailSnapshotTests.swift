import XCTest
import SwiftUI
@testable import SoniclensBridgeMac

@MainActor
final class ArtistDetailSnapshotTests: XCTestCase {
    private func sampleDetail() -> ArtistPublicDetail {
        ArtistPublicDetail(
            artistName: "万能青年旅店",
            hasProfile: true,
            profileID: 8,
            artistMBID: "mb-wanqing",
            avatarURL: nil,
            stats: ArtistPublicStats(albumCount: 3, trackCount: 24, playCount: 312, favoriteTrackCount: 7),
            aliases: ["Omnipotent Youth Society", "萬能青年旅店"],
            albums: [
                ArtistPublicAlbum(id: 47, name: "万能青年旅店", nameSubtitle: nil, artist: "万能青年旅店", releaseDate: "2010-11-12", originalReleaseDate: "2010-11-12", genre: "Adult Alternative", releaseType: "album", playCount: 168, coverArtURL: nil),
                ArtistPublicAlbum(id: 98, name: "冀西南林路行", nameSubtitle: nil, artist: "万能青年旅店", releaseDate: "2020-12-22", originalReleaseDate: "2020-12-22", genre: "Indie Rock", releaseType: "album", playCount: 144, coverArtURL: nil),
            ],
            topTracks: [
                ArtistPublicTrack(id: 1, artist: "万能青年旅店", album: "万能青年旅店", albumSubtitle: nil, track: "杀死那个石家庄人", duration: 342, playCount: 52, trackNumber: 8, discNumber: 1, genre: "Adult Alternative", isAppleMusicFav: true, isLastFmFav: true, isListenBrainzFav: false),
                ArtistPublicTrack(id: 2, artist: "万能青年旅店", album: "万能青年旅店", albumSubtitle: nil, track: "秦皇岛", duration: 486, playCount: 41, trackNumber: 5, discNumber: 1, genre: "Adult Alternative", isAppleMusicFav: true, isLastFmFav: false, isListenBrainzFav: false),
                ArtistPublicTrack(id: 3, artist: "万能青年旅店", album: "冀西南林路行", albumSubtitle: nil, track: "泥河", duration: 378, playCount: 29, trackNumber: 2, discNumber: 1, genre: "Indie Rock", isAppleMusicFav: false, isLastFmFav: false, isListenBrainzFav: false),
            ]
        )
    }

    func testArtistDetailSnapshotsLightAndDark() throws {
        let detail = sampleDetail()
        let store = AppStore()

        for appearance in ["light", "dark"] {
            let root = NavigationStack {
                ArtistDetailView(artistName: detail.artistName, preloadedDetail: detail)
                    .environmentObject(store)
            }
            .preferredColorScheme(appearance == "dark" ? .dark : .light)

            let fileURL = try SnapshotRenderer.render(
                root,
                named: "artist_detail_\(appearance).png",
                size: CGSize(width: 980, height: 720),
                appearance: appearance == "dark" ? .dark : .light
            )
            XCTAssertTrue(FileManager.default.fileExists(atPath: fileURL.path))
        }
    }
}
