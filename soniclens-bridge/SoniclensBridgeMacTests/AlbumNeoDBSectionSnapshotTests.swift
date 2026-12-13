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
            size: CGSize(width: 760, height: 920),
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
            size: CGSize(width: 760, height: 680),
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
            size: CGSize(width: 390, height: 720),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testAlbumDetailHeroAndTracksRegularDark() throws {
        let info = Self.makeSampleInfo()
        let tracks = [
            Track(
                id: 1,
                artist: "Pink Floyd",
                album: "Wish You Were Here",
                track: "Shine On You Crazy Diamond, Pts. 1–5",
                playCount: 28,
                trackNumber: 1,
                discNumber: 1,
                duration: 814,
                hasInsight: true
            ),
            Track(
                id: 2,
                artist: "Pink Floyd",
                album: "Wish You Were Here",
                track: "Welcome to the Machine",
                playCount: 19,
                trackNumber: 2,
                discNumber: 1,
                duration: 450,
                hasInsight: true
            ),
            Track(
                id: 3,
                artist: "Pink Floyd",
                album: "Wish You Were Here",
                track: "Have a Cigar",
                playCount: 14,
                trackNumber: 3,
                discNumber: 1,
                duration: 307,
                hasInsight: false
            ),
            Track(
                id: 4,
                artist: "Pink Floyd feat. Roy Harper",
                album: "Wish You Were Here",
                track: "Wish You Were Here",
                playCount: 36,
                trackNumber: 4,
                discNumber: 1,
                duration: 338,
                hasInsight: true
            )
        ]
        let detail = AlbumDetail(
            id: 1,
            name: "Wish You Were Here",
            nameSubtitle: "2011 Remaster",
            artist: "Pink Floyd",
            releaseDate: "1975-09-12",
            originalReleaseDate: "1975-09-12",
            coverArtURL: nil,
            coverArtMime: nil,
            coverArtObjectKey: nil,
            genre: "Rock",
            totalDiscs: 1,
            tracks: tracks,
            releaseMB: nil,
            releaseType: "album"
        )
        let presentation = AlbumTrackPresentation.build(from: tracks)
        let canvas = NavigationStack {
            ZStack {
                Color(nsColor: .windowBackgroundColor)
                VStack(alignment: .leading, spacing: 22) {
                    AlbumHeroSection(
                        detail: detail,
                        resolvedArtworkURL: nil,
                        layout: .regular,
                        favoriteTrackCount: 3,
                        trackCountOverride: presentation.trackCount,
                        totalDurationOverride: presentation.totalDuration,
                        neodbInfo: info
                    )
                    AlbumTrackListSection(
                        presentation: presentation,
                        isCompact: false,
                        favoriteTrackIDs: [1, 4],
                        albumArtist: detail.artist
                    )
                }
                .padding(28)
            }
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_detail_hero_tracks_regular_dark.png",
            size: CGSize(width: 900, height: 820),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testInsightDetailReadingRegularDark() throws {
        let json = """
        {
          "id": 101,
          "artist": "Pink Floyd",
          "album": "Wish You Were Here",
          "track": "Wish You Were Here",
          "llm_provider": "Gemini 2.5 Pro",
          "created_at": "2026-12-07 19:20",
          "analysis_summary": "这是一首写给缺席者的挽歌，也是对现代音乐工业异化的温柔控诉。木吉他十二弦泛音像电台里传来的遥远信号，把听众迅速拉入私人记忆与历史错位之间。",
          "lyrics_translation": "<original>So, so you think you can tell</original><translation>那么，你以为你能分辨吗</translation><original>Heaven from hell</original><translation>天堂与地狱的边界</translation><explain>开篇连续的二元对立（天堂/地狱、蓝天/痛苦）并非哲学思辨，而是对商业包装麻痹真实感知的反问。</explain>",
          "analysis_by_section": {
            "编曲与音色": "前奏使用经过高频滤波的十二弦吉他与调频广播杂音叠加，刻意营造出“隔着客厅收音机听往事”的疏离感，随后全频段原声吉他进入，实现空间由窄到宽的情绪释放。",
            "结构与主题": "全曲以简洁的民谣和弦行进承载极高密度的怀旧情绪，主副歌界限被故意模糊，像一封未寄出的书信。"
          },
          "background_info": "1975年录音期间，久未露面的 Syd Barrett 意外出现在 Abbey Road 录音室，这次震撼的重逢直接凝结成了整张专辑的情感核心。"
        }
        """
        let insight = try JSONDecoder().decode(Insight.self, from: Data(json.utf8))
        let canvas = ZStack {
            Color(nsColor: .windowBackgroundColor)
            InsightPrimaryContentView(insight: insight, style: .detail)
                .padding(28)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "insight_detail_reading_regular_dark.png",
            size: CGSize(width: 900, height: 820),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    private static func makeSampleInfo(confirmed: Bool = true) -> AlbumNeoDBInfo {
        AlbumNeoDBInfo(
            albumID: 1,
            neodbUUID: "7VVMknuzuiYJnk9bunjO4A",
            neodbURL: "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A",
            confirmed: confirmed,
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

    func testAlbumNeoDBManageSheetLight() throws {
        let info = Self.makeSampleInfo()
        let context = AlbumNeoDBContextPreview(albumID: 1, bound: true, album: info)
        let canvas = AlbumNeoDBManageSheet(
            albumTitle: "如意里",
            albumArtist: "白象",
            neodbContext: context,
            candidates: Self.makeSampleCandidates(),
            isSearching: false,
            isMutating: false,
            errorMessage: nil,
            onSearch: { _ in },
            onBind: { _ in },
            onRefresh: {},
            onUnbind: {},
            onClose: {}
        )
        .background(Color(nsColor: .windowBackgroundColor))

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_manage_sheet_light.png",
            size: CGSize(width: 620, height: 640),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testAlbumNeoDBManageSheetDark() throws {
        let canvas = AlbumNeoDBManageSheet(
            albumTitle: "劳动之余",
            albumArtist: "声音玩具",
            neodbContext: nil,
            candidates: Self.makeSampleCandidates(),
            isSearching: false,
            isMutating: false,
            errorMessage: nil,
            onSearch: { _ in },
            onBind: { _ in },
            onRefresh: {},
            onUnbind: {},
            onClose: {}
        )
        .background(Color(nsColor: .windowBackgroundColor))

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_manage_sheet_dark.png",
            size: CGSize(width: 620, height: 520),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testAlbumNeoDBManageSheetAutoMatchedDark() throws {
        let info = Self.makeSampleInfo(confirmed: false)
        let context = AlbumNeoDBContextPreview(albumID: 1, bound: true, album: info)
        let canvas = AlbumNeoDBManageSheet(
            albumTitle: "如意里",
            albumArtist: "白象",
            neodbContext: context,
            candidates: Self.makeSampleCandidates(),
            isSearching: false,
            isMutating: false,
            errorMessage: nil,
            onSearch: { _ in },
            onBind: { _ in },
            onRefresh: {},
            onUnbind: {},
            onClose: {}
        )
        .background(Color(nsColor: .windowBackgroundColor))

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_manage_sheet_auto_matched_dark.png",
            size: CGSize(width: 620, height: 640),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testAlbumNeoDBManageSheetCompactLight() throws {
        let canvas = AlbumNeoDBManageSheet(
            albumTitle: "Before The Applause",
            albumArtist: "Re-TROS",
            neodbContext: nil,
            candidates: Self.makeSampleCandidates(),
            isSearching: false,
            isMutating: false,
            errorMessage: nil,
            onSearch: { _ in },
            onBind: { _ in },
            onRefresh: {},
            onUnbind: {},
            onClose: {}
        )
        .background(Color(nsColor: .windowBackgroundColor))

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_manage_sheet_compact_light.png",
            size: CGSize(width: 390, height: 600),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    private static func makeSampleCandidates() -> [AlbumNeoDBCandidate] {
        [
            AlbumNeoDBCandidate(
                uuid: "7VVMknuzuiYJnk9bunjO4A",
                title: "如意里",
                displayTitle: "如意里",
                neodbURL: "https://neodb.social/album/7VVMknuzuiYJnk9bunjO4A",
                coverImageURL: nil,
                rating: 8.0,
                ratingCount: 23,
                brief: "白象是一支南京的乐队，配乐朗诵与摇滚实验的冷峻叙事作品。",
                score: 112,
                matchReasons: ["标题精确匹配", "艺人命中", "23人评分", "含详细中文介绍"]
            ),
            AlbumNeoDBCandidate(
                uuid: "mock-other-uuid",
                title: "如意里 (Live)",
                displayTitle: "如意里 (Live)",
                neodbURL: "https://neodb.social/album/mock-other-uuid",
                coverImageURL: nil,
                rating: 7.4,
                ratingCount: 4,
                brief: "现场录音版本。",
                score: 68,
                matchReasons: ["标题部分匹配", "艺人命中", "4人评分"]
            ),
            AlbumNeoDBCandidate(
                uuid: "mock-long-title-uuid",
                title: "Before The Applause (Rebuilding The Rights Of Statues)",
                displayTitle: "Before The Applause (Rebuilding The Rights Of Statues)",
                neodbURL: "https://neodb.social/album/mock-long-title-uuid",
                coverImageURL: nil,
                rating: nil,
                ratingCount: 1,
                brief: nil,
                score: 60,
                matchReasons: ["标题部分匹配", "艺人命中", "1人评分"]
            )
        ]
    }

    func testAlbumNeoDBLoadingChipLightAndDark() throws {
        let canvas = HStack(spacing: 8) {
            AlbumNeoDBLoadingChip(text: "拉取评论中")
            AlbumMetaChip(title: "收藏", value: "5 首")
        }
        .padding(16)
        .background(Color(nsColor: .windowBackgroundColor))

        let lightURL = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_loading_chip_light.png",
            size: CGSize(width: 320, height: 64),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: lightURL.path))

        let darkURL = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_loading_chip_dark.png",
            size: CGSize(width: 320, height: 64),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: darkURL.path))
    }

    func testAlbumNeoDBUnmatchedChipLightAndDark() throws {
        let canvas = HStack(spacing: 8) {
            AlbumNeoDBUnmatchedChip()
            AlbumMetaChip(title: "收藏", value: "5 首")
        }
        .padding(16)
        .background(Color(nsColor: .windowBackgroundColor))

        let lightURL = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_unmatched_chip_light.png",
            size: CGSize(width: 360, height: 64),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: lightURL.path))

        let darkURL = try SnapshotRenderer.render(
            canvas,
            named: "album_neodb_unmatched_chip_dark.png",
            size: CGSize(width: 360, height: 64),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: darkURL.path))
    }
}
