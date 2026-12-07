import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class AlbumNeoDBSectionSnapshotTests: XCTestCase {
    func testAlbumNeoDBRegularLightExpanded() throws {
        let info = Self.makeSampleInfo()
        let comments = Self.makeSampleComments()
        let canvas = ZStack {
            Color(nsColor: .windowBackgroundColor)
            VStack(alignment: .leading, spacing: 18) {
                AlbumNeoDBIntroCard(info: info, compact: false, initiallyExpanded: true)
                AlbumNeoDBCommentsCard(comments: comments, webURL: info.webURL, compact: false)
            }
            .padding(24)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_regular_light.png",
            size: CGSize(width: 760, height: 760),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testAlbumNeoDBRegularDarkCollapsed() throws {
        let info = Self.makeSampleInfo()
        let comments = Self.makeSampleComments()
        let canvas = ZStack {
            Color(nsColor: .windowBackgroundColor)
            VStack(alignment: .leading, spacing: 18) {
                AlbumNeoDBIntroCard(info: info, compact: false, initiallyExpanded: false)
                AlbumNeoDBCommentsCard(comments: Array(comments.prefix(2)), webURL: info.webURL, compact: false)
            }
            .padding(24)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_regular_dark.png",
            size: CGSize(width: 760, height: 560),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testAlbumNeoDBPhoneLightCompact() throws {
        let info = Self.makeSampleInfo()
        let comments = Self.makeSampleComments()
        let canvas = ZStack {
            Color(nsColor: .windowBackgroundColor)
            VStack(alignment: .leading, spacing: 14) {
                AlbumNeoDBIntroCard(info: info, compact: true, initiallyExpanded: false)
                AlbumNeoDBCommentsCard(comments: Array(comments.prefix(2)), webURL: info.webURL, compact: true)
            }
            .padding(16)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_phone_light.png",
            size: CGSize(width: 390, height: 640),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    private static func makeSampleInfo() -> AlbumNeoDBInfo {
        AlbumNeoDBInfo(
            albumID: 1,
            neodbUUID: "7VVMknuzuiYJnk9bunjO4A",
            neodbURL: "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A",
            confirmed: true,
            title: "如意里",
            description: "白象是一支南京的乐队，最初组建于2014年。那时候的白象是贝斯手卡列宁与鼓手李文的二重奏项目，他们创作了一系列短小精悍高能量的器乐曲；间或有几首，卡列宁在其中加入了人声念白，读他写的小故事。\n专辑《如意里》中包含了多个小故事。它们残忍、冷酷、生活化，又有着超现实与黑色幽默：落魄的女人，失意的中年，渗透到日常血管中的都市荒诞图景。",
            company: "兵马司唱片 Maybe Mars",
            releaseDate: "2020-01-13",
            rating: 8.0,
            ratingCount: 23,
            ratingDistribution: [4, 0, 13, 57, 26],
            tags: ["实验摇滚", "南京", "兵马司", "配乐朗诵", "中国摇滚", "2020"],
            externalResources: ["https://music.douban.com/subject/34947296/"],
            trackList: nil
        )
    }

    private static func makeSampleComments() -> [AlbumNeoDBPost] {
        [
            AlbumNeoDBPost(
                postID: "c1",
                kind: "comment",
                author: "earth",
                authorAcct: "earth@neodb.social",
                content: "器乐极好，念白讲的故事也很抓人，带着冷峻的幽默感把南方的夜色与城市暗面写活了。",
                rating: 10,
                hasRating: true,
                favouritesCount: 12,
                reblogsCount: 2,
                repliesCount: 1
            ),
            AlbumNeoDBPost(
                postID: "c2",
                kind: "comment",
                author: "Archiphobia",
                authorAcct: "Coty@neodb.social",
                content: "听着有种看某南美短篇小说集的错觉，吉他和提琴的铺陈特别贴合念白节奏。",
                rating: 8,
                hasRating: true,
                favouritesCount: 5,
                reblogsCount: 0,
                repliesCount: 0
            ),
            AlbumNeoDBPost(
                postID: "c3",
                kind: "comment",
                author: "chironray",
                authorAcct: "chironray@neodb.social",
                content: "很独特的一张配乐朗诵作品，后半段情绪张力拉得很满。",
                rating: 8,
                hasRating: true,
                favouritesCount: 3,
                reblogsCount: 0,
                repliesCount: 0
            )
        ]
    }
}
