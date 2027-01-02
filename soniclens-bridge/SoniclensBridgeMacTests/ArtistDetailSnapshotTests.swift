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
            bio: "万能青年旅店（Omnipotent Youth Society）是一支组建于河北石家庄的摇滚乐队，早期成员多为当地乐手，风格融合另类摇滚、独立摇滚与前卫摇滚，以富有文学性的歌词与标志性的小号编排著称。",
            bioSource: "wikipedia_zh",
            bioSourceURL: "https://zh.wikipedia.org/wiki/%E4%B8%87%E8%83%BD%E9%9D%92%E5%B9%B4%E6%97%85%E5%BA%97",
            bioMeta: ArtistInfobox(
                type: "乐队",
                aliases: ["The Nico", "万青（非官方）"],
                nationality: "中华人民共和国",
                origin: "中华人民共和国河北省石家庄市",
                genres: ["另类摇滚", "独立摇滚", "民谣摇滚", "前卫摇滚"],
                instruments: ["爵士鼓", "小号", "贝斯", "吉他", "萨克斯"],
                yearsActive: "1996年至今",
                labels: ["郊眠寺"],
                currentMembers: ["董亚千（主唱/吉他/曼陀铃）", "姬赓（贝斯）", "史立（小号/长笛/次中音号）"],
                pastMembers: ["冯江（鼓）", "杨旭（萨克斯/单簧管）"]
            ),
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

    func testExistsInLibraryOrProfile() {
        let missing = ArtistPublicDetail(
            artistName: "不存在的艺术家",
            hasProfile: false,
            profileID: nil,
            artistMBID: nil,
            avatarURL: nil,
            stats: ArtistPublicStats(albumCount: 0, trackCount: 0, playCount: 0, favoriteTrackCount: 0),
            aliases: [],
            albums: [],
            topTracks: []
        )
        XCTAssertFalse(missing.existsInLibraryOrProfile)

        let unprofiledWithTrack = ArtistPublicDetail(
            artistName: "未建档但有曲目",
            hasProfile: false,
            profileID: nil,
            artistMBID: nil,
            avatarURL: nil,
            stats: ArtistPublicStats(albumCount: 0, trackCount: 1, playCount: 3, favoriteTrackCount: 0),
            aliases: [],
            albums: [],
            topTracks: []
        )
        XCTAssertTrue(unprofiledWithTrack.existsInLibraryOrProfile)
        XCTAssertTrue(sampleDetail().existsInLibraryOrProfile)
    }
}
