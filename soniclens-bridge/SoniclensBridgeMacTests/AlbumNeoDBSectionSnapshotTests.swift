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

    func testAlbumDetailHeroAndTracksRegularLight() throws {
        let info = Self.makeSampleInfo()
        let tracks = [
            Track(id: 1, artist: "Pink Floyd", album: "Wish You Were Here", track: "Shine On You Crazy Diamond, Pts. 1–5", playCount: 18, trackNumber: 1, discNumber: 1, duration: 814, hasInsight: true),
            Track(id: 2, artist: "Pink Floyd", album: "Wish You Were Here", track: "Welcome to the Machine", playCount: 12, trackNumber: 2, discNumber: 1, duration: 450, hasInsight: true),
            Track(id: 3, artist: "Pink Floyd", album: "Wish You Were Here", track: "Have a Cigar", playCount: 9, trackNumber: 3, discNumber: 1, duration: 307, hasInsight: false),
            Track(id: 4, artist: "Pink Floyd feat. Roy Harper", album: "Wish You Were Here", track: "Wish You Were Here", playCount: 24, trackNumber: 4, discNumber: 1, duration: 338, hasInsight: true)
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
                SonicTheme.background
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
            named: "album_detail_hero_tracks_regular_light.png",
            size: CGSize(width: 900, height: 820),
            appearance: .light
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

    func testInsightDetailReadingRegularLight() throws {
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
            SonicTheme.background
            InsightPrimaryContentView(insight: insight, style: .detail)
                .frame(maxWidth: 740, alignment: .leading)
                .padding(28)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "insight_detail_reading_regular_light.png",
            size: CGSize(width: 900, height: 860),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testTrackDetailStageAndDualPaneRegularDark() throws {
        try renderTrackDetailDualPaneSnapshot(
            named: "track_detail_dual_regular_dark.png",
            appearance: .dark
        )
    }

    func testTrackDetailStageAndDualPaneRegularLight() throws {
        try renderTrackDetailDualPaneSnapshot(
            named: "track_detail_dual_regular_light.png",
            appearance: .light
        )
    }

    private func renderTrackDetailDualPaneSnapshot(
        named: String,
        appearance: SnapshotAppearance
    ) throws {
        let track = Track(
            id: 4,
            artist: "Pink Floyd",
            album: "Wish You Were Here",
            track: "Wish You Were Here",
            playCount: 24,
            trackNumber: 4,
            discNumber: 1,
            duration: 338,
            genre: "Progressive Rock",
            hasInsight: true
        )
        let lines = [
            LyricLine(time: 12, text: "So, so you think you can tell", secondaryText: "那么，你以为你能分辨吗", isSectionLabel: false),
            LyricLine(time: 18, text: "Heaven from hell", secondaryText: "天堂与地狱的边界", isSectionLabel: false),
            LyricLine(time: 24, text: "Blue skies from pain", secondaryText: "蔚蓝天空与痛苦之间", isSectionLabel: false),
            LyricLine(time: 31, text: "Can you tell a green field", secondaryText: "你能辨认出一片绿野", isSectionLabel: false),
            LyricLine(time: 36, text: "From a cold steel rail?", secondaryText: "与冰冷钢轨的区别吗？", isSectionLabel: false)
        ]
        let json = """
        {
          "id": 101,
          "artist": "Pink Floyd",
          "album": "Wish You Were Here",
          "track": "Wish You Were Here",
          "llm_provider": "Gemini 2.5 Pro",
          "created_at": "2026-12-07 19:20",
          "analysis_summary": "这是一首写给缺席者的挽歌，木吉他十二弦泛音像电台里传来的遥远信号，把听众迅速拉入私人记忆与历史错位之间。",
          "analysis_by_section": {
            "编曲与音色": "前奏使用经过高频滤波的十二弦吉他与调频广播杂音叠加，刻意营造出“隔着客厅收音机听往事”的疏离感。"
          }
        }
        """
        let insight = try JSONDecoder().decode(Insight.self, from: Data(json.utf8))
        let canvas = ZStack {
            if appearance == .light {
                SonicTheme.background
            } else {
                Color(nsColor: .windowBackgroundColor)
            }
            VStack(alignment: .leading, spacing: 26) {
                TrackDetailHeader(
                    track: track,
                    playCount: 24,
                    artworkURL: nil,
                    isFavorite: true,
                    layout: .regular,
                    onToggleFavorite: {}
                )

                HStack(alignment: .top, spacing: 28) {
                    VStack(alignment: .leading, spacing: 12) {
                        HStack {
                            Text("歌词")
                                .font(SonicTypography.editorialTitle(compact: true))
                                .foregroundStyle(SonicTheme.textPrimary)
                            Spacer()
                            Text("LRC")
                                .font(SonicTypography.metaLabel())
                                .foregroundStyle(SonicTheme.textSecondary)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 3)
                                .background(Color.primary.opacity(0.06), in: Capsule())
                        }
                        Divider().opacity(0.32)
                        LyricsPane(lines: lines, currentLineID: lines[1].id)
                            .frame(height: 360)
                    }
                    .frame(width: 340, alignment: .topLeading)

                    Rectangle()
                        .fill(Color.primary.opacity(0.08))
                        .frame(width: 1)

                    InsightPrimaryContentView(insight: insight, style: .detail)
                        .frame(maxWidth: .infinity, alignment: .topLeading)
                }
            }
            .padding(32)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: named,
            size: CGSize(width: 1080, height: 820),
            appearance: appearance
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testTrackDetailLongInsightDualPaneDark() throws {
        let track = Track(
            id: 24,
            artist: "万能青年旅店",
            album: "冀西南林路行",
            track: "郊眠寺",
            playCount: 39,
            trackNumber: 8,
            discNumber: 1,
            duration: 502,
            genre: "Progressive Rock",
            hasInsight: true
        )
        let lines = (1...18).map { index in
            LyricLine(
                time: TimeInterval(index * 15),
                text: index == 4 ? "没有潮汐的梦 胸口已暮色苍茫" : "第 \(index) 段示例歌词行 —— 星河滚烫与霓虹倒影",
                secondaryText: nil,
                isSectionLabel: false
            )
        }
        let repeatedSegments = (1...6).map { idx in
            """
            <original>肥胖的城市 递给他一个 第 \(idx) 幕</original>
            <original>背叛能让你获得自由</original>
            <explain>“肥胖的城市”是极具批判色彩的拟人化意象，指代过度扩张与功利化的现代都市；第 \(idx) 节进一步揭示个体理想逝去后的苍凉与异化。</explain>
            """
        }.joined(separator: "\n")

        let jsonDict: [String: Any] = [
            "id": 902,
            "artist": "万能青年旅店",
            "album": "冀西南林路行",
            "track": "郊眠寺",
            "llm_provider": "Gemini 2.5 Pro",
            "created_at": "2026-12-13 16:20",
            "analysis_summary": "全曲以宏大管弦与工业噪音交织，在长篇叙事中刻画个体于现代都市进程中的疏离与精神求索。",
            "lyrics_translation": repeatedSegments
        ]
        let jsonData = try JSONSerialization.data(withJSONObject: jsonDict)
        let insight = try JSONDecoder().decode(Insight.self, from: jsonData)

        let canvas = VStack(alignment: .leading, spacing: 22) {
            TrackDetailHeader(
                track: track,
                playCount: 39,
                artworkURL: nil,
                isFavorite: true,
                layout: .regular,
                onToggleFavorite: {}
            )

            HStack(alignment: .top, spacing: 28) {
                VStack(alignment: .leading, spacing: 14) {
                    Text("歌词")
                        .font(SonicTypography.editorialTitle(compact: true))
                        .foregroundStyle(SonicTheme.textPrimary)
                    Divider().opacity(0.32)
                    LyricsPane(
                        lines: lines,
                        currentLineID: nil,
                        scrollable: true,
                        fadeEdges: false,
                        isReadingMode: true
                    )
                    .frame(maxHeight: .infinity)
                }
                .frame(width: 340, alignment: .topLeading)
                .frame(maxHeight: .infinity, alignment: .topLeading)

                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(width: 1)

                ScrollView {
                    InsightPrimaryContentView(insight: insight, style: .detail)
                        .frame(maxWidth: .infinity, alignment: .topLeading)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
        .padding(.top, 24)
        .padding(.horizontal, 32)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(SonicTheme.background)

        let url = try SnapshotRenderer.render(
            canvas,
            named: "track_detail_long_insight_dual_dark.png",
            size: CGSize(width: 1080, height: 820),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testTrackDetailMultiVersionHeaderLight() throws {
        let track = Track(
            id: 3,
            artist: "万能青年旅店",
            album: "万能青年旅店",
            track: "揪心的玩笑与漫长的白日梦",
            playCount: 24,
            trackNumber: 3,
            discNumber: 1,
            duration: 335,
            genre: "Adult Alternative",
            hasInsight: true
        )
        let lines = [
            LyricLine(time: nil, text: "VERSE", secondaryText: nil, isSectionLabel: true),
            LyricLine(time: 12, text: "溜出时代银行的后门", secondaryText: nil, isSectionLabel: false),
            LyricLine(time: 18, text: "撕开夜幕和喧嚣的平原", secondaryText: nil, isSectionLabel: false),
            LyricLine(time: 24, text: "越过淡季森林和电", secondaryText: nil, isSectionLabel: false),
            LyricLine(time: 30, text: "牵引我们癫痫的心", secondaryText: nil, isSectionLabel: false),
            LyricLine(time: nil, text: "VERSE", secondaryText: nil, isSectionLabel: true),
            LyricLine(time: 40, text: "在愿望的最后一个季节", secondaryText: nil, isSectionLabel: false),
            LyricLine(time: 46, text: "解散清晨还有黄昏", secondaryText: nil, isSectionLabel: false),
            LyricLine(time: 52, text: "记起我曾身藏利刃", secondaryText: nil, isSectionLabel: false),
            LyricLine(time: nil, text: "VERSE", secondaryText: nil, isSectionLabel: true),
            LyricLine(time: 64, text: "是谁来自山川湖海", secondaryText: nil, isSectionLabel: false),
            LyricLine(time: 70, text: "却囿于昼夜厨房与爱", secondaryText: nil, isSectionLabel: false)
        ]
        let jsonDict: [String: Any] = [
            "id": 303,
            "artist": "万能青年旅店",
            "album": "万能青年旅店",
            "track": "揪心的玩笑与漫长的白日梦",
            "llm_provider": "gemini:gemini-3-flash-preview",
            "created_at": "2026-03-08T17:26:30+08:00",
            "analysis_summary": "《揪心的玩笑与漫长的白日梦》是万能青年旅店的灵魂之作，它以诗化的语言勾勒了一幅当代人的精神图景。歌曲通过“山川湖海”与“厨房与爱”的经典对峙，探讨了理想主义者在平庸现实中的精神磨损。",
            "lyrics_translation": "<original>溜出时代银行的后门</original><original>撕开夜幕和喧嚣的平原</original><explain>开篇以极富工业秩序感的意象切入，逃离规则束缚，奔向广袤而不羁的精神原野。</explain>"
        ]
        let insight = try JSONDecoder().decode(Insight.self, from: JSONSerialization.data(withJSONObject: jsonDict))
        let cards = [
            InsightWorkbenchVersionCard(id: 303, selection: .primary, title: "当前推荐", provider: "gemini:gemini-3-flash-preview", createdAt: "2026-03-08T17:26:30+08:00", score: 5, feedbackStatusText: "已认可", analysisSummary: nil, badges: ["当前推荐", "最佳"]),
            InsightWorkbenchVersionCard(id: 302, selection: .history(302), title: "历史版本", provider: "doubao:doubao-seed-2-0", createdAt: "2026-03-01T10:15:00+08:00", score: 1, feedbackStatusText: "未评价", analysisSummary: nil, badges: []),
            InsightWorkbenchVersionCard(id: 301, selection: .history(301), title: "历史版本", provider: "claude:claude-3-7-sonnet", createdAt: "2026-02-20T14:00:00+08:00", score: 0, feedbackStatusText: "未评价", analysisSummary: nil, badges: []),
            InsightWorkbenchVersionCard(id: 300, selection: .history(300), title: "历史版本", provider: "openai:gpt-4.1", createdAt: "2026-02-12T09:00:00+08:00", score: 0, feedbackStatusText: "未评价", analysisSummary: nil, badges: [])
        ]

        let canvas = VStack(alignment: .leading, spacing: 22) {
            TrackDetailHeader(
                track: track,
                playCount: 24,
                artworkURL: nil,
                isFavorite: true,
                layout: .regular,
                onToggleFavorite: {}
            )

            HStack(alignment: .top, spacing: 28) {
                VStack(alignment: .leading, spacing: 14) {
                    Text("歌词")
                        .font(SonicTypography.editorialTitle(compact: true))
                        .foregroundStyle(SonicTheme.textPrimary)
                    Divider().opacity(0.32)
                    LyricsPane(
                        lines: lines,
                        currentLineID: nil,
                        scrollable: true,
                        fadeEdges: false,
                        isReadingMode: true
                    )
                    .frame(maxHeight: .infinity)
                }
                .frame(width: 340, alignment: .topLeading)
                .frame(maxHeight: .infinity, alignment: .topLeading)

                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(width: 1)

                ScrollView {
                    VStack(alignment: .leading, spacing: 12) {
                        InsightWorkbenchHeaderBar(
                            versionCountText: "共 4 个版本",
                            cards: cards,
                            selectedSelection: .primary,
                            isCompact: false,
                            isRailExpanded: false,
                            activeProviderLine: insight.providerLine,
                            regenerateTitle: "重新生成",
                            isRegenerateDisabled: false,
                            isRegenerating: false,
                            onSelectCard: { _ in },
                            onToggleRail: {},
                            onRegenerate: {}
                        )

                        InsightPrimaryContentView(
                            insight: insight,
                            style: InsightRenderStyle.detail.hidingProviderLine()
                        )
                    }
                    .frame(maxWidth: .infinity, alignment: .topLeading)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
        .padding(.top, 24)
        .padding(.horizontal, 32)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(SonicTheme.background)

        let url = try SnapshotRenderer.render(
            canvas,
            named: "track_detail_multi_version_light.png",
            size: CGSize(width: 1080, height: 820),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testInsightFeedbackEditorialDark() throws {
        try renderInsightFeedbackEditorialSnapshot(
            named: "insight_feedback_editorial_dark.png",
            appearance: .dark
        )
    }

    func testInsightFeedbackEditorialLight() throws {
        try renderInsightFeedbackEditorialSnapshot(
            named: "insight_feedback_editorial_light.png",
            appearance: .light
        )
    }

    private func renderInsightFeedbackEditorialSnapshot(
        named: String,
        appearance: SnapshotAppearance
    ) throws {
        let negativeLatest = InsightFeedbackRecord(
            id: 201,
            insightID: 303,
            score: -1,
            comment: "歌词第 3 段把“肥胖的城市”简单归因于自然衰退，忽略了工业转型的历史肌理。",
            reasonCodes: ["背景理解偏差", "细节不够贴合"],
            sectionKey: "lyrics_translation",
            sourcePlatform: "macos",
            createdAt: "2026-03-09T11:20:00+08:00"
        )
        let negativeOlder = InsightFeedbackRecord(
            id: 200,
            insightID: 303,
            score: -1,
            comment: "开头综述略偏笼统，可以点出小号进入段落的情绪转折。",
            reasonCodes: ["概述太空泛"],
            sectionKey: "summary",
            sourcePlatform: "macos",
            createdAt: "2026-03-08T18:05:00+08:00"
        )
        let summary = InsightFeedbackSummary(
            insightID: 303,
            analysisTargetType: .track,
            likeCount: 5,
            dislikeCount: 2,
            hasFeedback: true,
            latestFeedback: negativeLatest,
            latestNegativeFeedback: negativeLatest,
            topReasonCodes: ["背景理解偏差", "概述太空泛"]
        )

        let canvas = VStack(alignment: .leading, spacing: 18) {
            Divider().opacity(0.28)
            InsightFeedbackSection(
                summary: summary,
                history: [negativeLatest, negativeOlder],
                isLoading: false,
                isSubmitting: false,
                errorMessage: nil,
                isCompact: false,
                onHelpful: {},
                onSubmitIssue: { _ in }
            )
        }
        .padding(28)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(SonicTheme.background)

        let url = try SnapshotRenderer.render(
            canvas,
            named: named,
            size: CGSize(width: 720, height: 420),
            appearance: appearance
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testDashboardSonicJournalRegularDark() throws {
        try renderDashboardSonicJournalSnapshot(
            named: "dashboard_journal_regular_dark.png",
            appearance: .dark
        )
    }

    func testDashboardSonicJournalRegularLight() throws {
        try renderDashboardSonicJournalSnapshot(
            named: "dashboard_journal_regular_light.png",
            appearance: .light
        )
    }

    func testDashboardWidePulseHoverLight() throws {
        let viewModel = HomeViewModel()
        viewModel.applyUIVerificationFixture(.dense)
        let hotPresentation = viewModel.hotModulePresentation
        let pulseSnapshot = viewModel.journalPulseSnapshot
        let pulseDays = pulseSnapshot.rangeDays > 0 ? pulseSnapshot.rangeDays : viewModel.topAlbumsDays
        let canvas = VStack(alignment: .leading, spacing: 26) {
            SonicJournalMasthead(
                narrative: viewModel.journalNarrative,
                selectedPeriod: viewModel.topAlbumsDays,
                compact: false,
                onSelectPeriod: { _ in }
            )

            HStack(alignment: .top, spacing: 28) {
                SonicJournalAlbumStage(
                    items: Array(hotPresentation.albums.prefix(6)),
                    artworkBaseURL: nil,
                    totalAlbumsCount: hotPresentation.totalAlbumsCount,
                    periodDays: viewModel.topAlbumsDays,
                    maxCompanions: 5,
                    compact: false,
                    onAlbumTap: { _ in }
                )
                .frame(maxWidth: .infinity, alignment: .topLeading)

                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(width: 1)
                    .padding(.vertical, 4)

                SonicJournalPulsePanel(
                    rangeDays: pulseDays,
                    points: pulseSnapshot.points,
                    hourlyData: pulseSnapshot.hourlyData,
                    genres: hotPresentation.genres,
                    sources: hotPresentation.sources,
                    availableWidth: 740,
                    previewHoveredCell: PulseCellCoordinate(row: 2, col: 14),
                    onOpenTrendDetail: {}
                )
                .frame(maxWidth: .infinity, alignment: .topLeading)
            }

            Divider()
                .opacity(0.28)

            HStack(alignment: .top, spacing: 28) {
                SonicJournalTrackList(
                    items: Array(hotPresentation.tracks.prefix(5)),
                    artworkBaseURL: nil,
                    totalTracksCount: hotPresentation.totalTracksCount,
                    compact: false,
                    onTrackTap: { _ in }
                )
                .frame(maxWidth: .infinity, alignment: .topLeading)

                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(width: 1)
                    .padding(.vertical, 4)

                RecentPlaysSection(
                    items: viewModel.recentPlays,
                    artworkURLs: [:],
                    totalPlaysCount: hotPresentation.totalPlaysCount,
                    accentKey: hotPresentation.primaryAccentKey,
                    isEditorialStyle: true,
                    maxEditorialItems: 4,
                    onTrackTap: { _ in }
                )
                .frame(maxWidth: .infinity, alignment: .topLeading)
            }
        }
        .padding(.horizontal, 32)
        .padding(.vertical, 24)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(SonicTheme.background)

        let url = try SnapshotRenderer.render(
            canvas,
            named: "dashboard_wide_pulse_hover_light.png",
            size: CGSize(width: 1680, height: 820),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    private func renderDashboardSonicJournalSnapshot(
        named: String,
        appearance: SnapshotAppearance
    ) throws {
        let viewModel = HomeViewModel()
        viewModel.applyUIVerificationFixture(.dense)
        let canvas = HStack(spacing: 0) {
            SidebarView(
                selection: .constant(.home),
                previewNowPlaying: SidebarMiniPlayerSnapshot(
                    track: "Wish You Were Here",
                    artist: "Pink Floyd",
                    artworkURL: nil,
                    isPaused: false,
                    isActive: true
                )
            )
            .frame(width: 220)
            .frame(maxHeight: .infinity)

            Rectangle()
                .fill(Color.primary.opacity(appearance == .dark ? 0.08 : 0.09))
                .frame(width: 1)

            HomeContentView(
                viewModel: viewModel,
                currentServer: nil,
                selectedRecentTrack: .constant(nil),
                selectedAlbumID: .constant(nil),
                selectedGenreItem: .constant(nil),
                rankingSearchText: .constant(""),
                onSelectAlbum: { _ in },
                onSelectTrack: { _ in }
            )
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .background(SonicTheme.background)

        let url = try SnapshotRenderer.render(
            canvas,
            named: named,
            size: CGSize(width: 1440, height: 900),
            appearance: appearance
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testDashboardCollapsedSidebarFloatingPlayerDark() throws {
        let viewModel = HomeViewModel()
        viewModel.applyUIVerificationFixture(.dense)
        let canvas = HomeContentView(
            viewModel: viewModel,
            currentServer: nil,
            selectedRecentTrack: .constant(nil),
            selectedAlbumID: .constant(nil),
            selectedGenreItem: .constant(nil),
            rankingSearchText: .constant(""),
            onSelectAlbum: { _ in },
            onSelectTrack: { _ in }
        )
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .overlay(alignment: .bottomTrailing) {
            SidebarMiniPlayerContent(
                snapshot: SidebarMiniPlayerSnapshot(
                    track: "Wish You Were Here",
                    artist: "Pink Floyd",
                    artworkURL: nil,
                    isPaused: false,
                    isActive: true
                ),
                isControlLoading: false,
                isFloatingCorner: true,
                onActivate: {},
                onTogglePlayPause: {}
            )
            .padding(.trailing, 22)
            .padding(.bottom, 18)
        }
        .background(SonicTheme.background)

        let url = try SnapshotRenderer.render(
            canvas,
            named: "dashboard_journal_collapsed_sidebar_dark.png",
            size: CGSize(width: 1440, height: 900),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testDashboardInsightMagazineDark() throws {
        try renderDashboardInsightMagazineSnapshot(
            named: "dashboard_insight_magazine_dark.png",
            appearance: .dark
        )
    }

    func testDashboardInsightMagazineLight() throws {
        try renderDashboardInsightMagazineSnapshot(
            named: "dashboard_insight_magazine_light.png",
            appearance: .light
        )
    }

    private func renderDashboardInsightMagazineSnapshot(
        named: String,
        appearance: SnapshotAppearance
    ) throws {
        let insights = UIVerificationFixtures.homeSnapshot(days: 30, kind: .dense).featuredInsights ?? []
        let canvas = VStack(alignment: .leading) {
            SonicJournalInsightMagazineSection(
                items: insights,
                compact: false,
                onSelectInsight: { _ in },
                onOpenAll: {}
            )
            .padding(.horizontal, 32)
            .padding(.vertical, 28)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(SonicTheme.background)

        let url = try SnapshotRenderer.render(
            canvas,
            named: named,
            size: CGSize(width: 1220, height: 420),
            appearance: appearance
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testDashboardSecondCanvasArchiveDark() throws {
        try renderSecondCanvasArchiveSnapshot(
            named: "dashboard_second_canvas_archive_dark.png",
            appearance: .dark
        )
    }

    func testDashboardSecondCanvasArchiveLight() throws {
        try renderSecondCanvasArchiveSnapshot(
            named: "dashboard_second_canvas_archive_light.png",
            appearance: .light
        )
    }

    @MainActor
    private func renderSecondCanvasArchiveSnapshot(
        named: String,
        appearance: SnapshotAppearance
    ) throws {
        let viewModel = HomeViewModel()
        viewModel.applyUIVerificationFixture(.dense)
        let hotPresentation = viewModel.hotModulePresentation
        let canvasWidth: CGFloat = 1360
        let contentWidth = canvasWidth - 64
        let artworkLookup = SonicJournalInsightMagazineSection.buildArtworkLookup(
            albums: hotPresentation.albums,
            recentPlays: viewModel.recentPlays
        )

        let canvas = VStack(alignment: .leading, spacing: 26) {
            HStack(spacing: 6) {
                Circle()
                    .fill(SonicTheme.amberAccent)
                    .frame(width: 5, height: 5)
                Text("SONIC ARCHIVE · 个人声音档案")
                    .font(.system(size: 11, weight: .semibold, design: .monospaced))
                    .tracking(0.8)
                    .foregroundStyle(SonicTheme.textSecondary)
            }

            SonicJournalInsightMagazineSection(
                items: viewModel.featuredInsights,
                artworkBaseURL: nil,
                artworkLookup: artworkLookup,
                compact: false,
                onSelectInsight: { _ in },
                onOpenAll: {}
            )

            Divider()
                .opacity(0.24)

            SonicJournalArchiveOverviewSection(
                totalPlaysCount: hotPresentation.totalPlaysCount,
                totalAlbumsCount: hotPresentation.totalAlbumsCount,
                totalTracksCount: hotPresentation.totalTracksCount,
                totalArtistsCount: hotPresentation.totalArtistsCount,
                clock: viewModel.listeningClock,
                wideLayout: true,
                compact: false
            )

            Divider()
                .opacity(0.24)

            SonicJournalArtistStrip(
                items: hotPresentation.artists,
                itemsByTracks: hotPresentation.artistsByTracks,
                artworkBaseURL: nil,
                totalArtistsCount: hotPresentation.totalArtistsCount,
                availableWidth: contentWidth,
                compact: false
            )
        }
        .padding(.horizontal, 32)
        .padding(.vertical, 28)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(SonicTheme.background)

        let url = try SnapshotRenderer.render(
            canvas,
            named: named,
            size: CGSize(width: canvasWidth, height: 820),
            appearance: appearance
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
            trackList: nil,
            listenedMarkedAt: nil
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

    func testAlbumListeningHistoryRegularAndCompactSnapshots() throws {
        let now = Date()
        let formatter = ISO8601DateFormatter()
        let monthCounts = [
            ("2026-01", 4), ("2026-02", 8), ("2026-03", 12), ("2026-04", 2),
            ("2026-05", 0), ("2026-06", 6), ("2026-07", 14), ("2026-08", 22),
            ("2026-09", 9), ("2026-10", 42), ("2026-11", 19), ("2026-12", 30)
        ].map { AlbumListeningMonthBucket(month: $0.0, count: $0.1) }

        var hourly = Array(repeating: 0, count: 24)
        for hour in 0..<6 { hourly[hour] = 2 }
        for hour in 6..<12 { hourly[hour] = 4 }
        for hour in 12..<18 { hourly[hour] = 8 }
        for hour in 18..<24 { hourly[hour] = 14 }

        let recentPlays = [
            AlbumListeningRecentPlay(id: 101, track: "大石碎胸口", artist: "万能青年旅店", source: "Apple Music", playTime: formatter.string(from: now.addingTimeInterval(-720)), duration: 424),
            AlbumListeningRecentPlay(id: 102, track: "秦皇岛", artist: "万能青年旅店", source: "Apple Music", playTime: formatter.string(from: now.addingTimeInterval(-3600)), duration: 481),
            AlbumListeningRecentPlay(id: 103, track: "杀死那个石家庄人", artist: "万能青年旅店", source: "Roon", playTime: formatter.string(from: now.addingTimeInterval(-86400)), duration: 344),
            AlbumListeningRecentPlay(id: 104, track: "十万嬉皮", artist: "万能青年旅店", source: "Roon", playTime: formatter.string(from: now.addingTimeInterval(-172800)), duration: 284)
        ]

        let richStats = AlbumListeningStats(
            albumID: 1,
            totalPlays: 168,
            totalDurationSeconds: 168 * 320,
            firstPlayedAt: "2023-08-14T10:15:00Z",
            lastPlayedAt: formatter.string(from: now.addingTimeInterval(-720)),
            peakMonth: "2026-10",
            peakMonthCount: 42,
            monthlyCounts: monthCounts,
            hourlyCounts: hourly,
            recentPlays: recentPlays
        )

        let regularCanvas = ScrollView {
            AlbumListeningHistorySection(
                stats: richStats,
                compact: false,
                previewHoveredMonthIndex: 9
            )
            .padding(28)
        }
        .background(SonicTheme.background)

        let darkRegularURL = try SnapshotRenderer.render(
            regularCanvas,
            named: "album_listening_history_regular_dark.png",
            size: CGSize(width: 900, height: 420),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: darkRegularURL.path))

        let lightRegularURL = try SnapshotRenderer.render(
            regularCanvas,
            named: "album_listening_history_regular_light.png",
            size: CGSize(width: 900, height: 420),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: lightRegularURL.path))

        let sparseStats = AlbumListeningStats(
            albumID: 2,
            totalPlays: 3,
            totalDurationSeconds: 780,
            firstPlayedAt: "2026-12-01T19:00:00Z",
            lastPlayedAt: formatter.string(from: now.addingTimeInterval(-3600)),
            peakMonth: "2026-12",
            peakMonthCount: 3,
            monthlyCounts: monthCounts,
            hourlyCounts: hourly,
            recentPlays: Array(recentPlays.prefix(2))
        )

        let compactCanvas = VStack(alignment: .leading, spacing: 20) {
            AlbumListeningHistorySection(stats: sparseStats, compact: true)
            AlbumListeningHistorySection(stats: richStats, compact: true)
        }
        .padding(16)
        .background(SonicTheme.background)

        let compactURL = try SnapshotRenderer.render(
            compactCanvas,
            named: "album_listening_history_compact_light.png",
            size: CGSize(width: 390, height: 640),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: compactURL.path))
    }
}
