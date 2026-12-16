import Combine
import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class NowPlayingLyricsSnapshotTests: XCTestCase {
    func testLRCParserMergesBilingualLinesAndComputesEndTimes() {
        let rawLRC = """
        [ti:Midnight Echo]
        [00:12.00]I hear the ocean breathing in the dark
        [00:12.00]我在黑夜里听见海洋的呼吸
        [00:12.00]I hear the ocean breathing in the dark
        [00:17.50]Every streetlight melts into the rain
        [00:17.50]每一盏街灯都融化在雨幕之中
        [00:25.20]Hold onto the rhythm until morning comes
        """

        let parsed = LRCParser.parseLyrics(rawLRC, hasLRC: true)
        XCTAssertEqual(parsed.count, 3)

        XCTAssertEqual(parsed[0].time ?? -1, 12.0, accuracy: 0.001)
        XCTAssertEqual(parsed[0].text, "I hear the ocean breathing in the dark")
        XCTAssertEqual(parsed[0].secondaryText, "我在黑夜里听见海洋的呼吸")
        XCTAssertEqual(parsed[0].endTime ?? -1, 17.5, accuracy: 0.001)

        XCTAssertEqual(parsed[1].time ?? -1, 17.5, accuracy: 0.001)
        XCTAssertEqual(parsed[1].text, "Every streetlight melts into the rain")
        XCTAssertEqual(parsed[1].secondaryText, "每一盏街灯都融化在雨幕之中")
        XCTAssertEqual(parsed[1].endTime ?? -1, 25.2, accuracy: 0.001)

        XCTAssertEqual(parsed[2].time ?? -1, 25.2, accuracy: 0.001)
        XCTAssertNil(parsed[2].secondaryText)
        XCTAssertNil(parsed[2].endTime)
    }

    func testLyricTimelineAnchorInterpolation() {
        let syncedAt = Date(timeIntervalSince1970: 1_000)
        let playingAnchor = LyricTimelineAnchor(baseTime: 42.0, syncedAt: syncedAt, isPlaying: true)
        XCTAssertEqual(
            playingAnchor.interpolatedTime(at: syncedAt.addingTimeInterval(1.75)),
            43.75,
            accuracy: 0.001
        )

        let pausedAnchor = LyricTimelineAnchor(baseTime: 42.0, syncedAt: syncedAt, isPlaying: false)
        XCTAssertEqual(
            pausedAnchor.interpolatedTime(at: syncedAt.addingTimeInterval(5.0)),
            42.0,
            accuracy: 0.001
        )
    }

    func testVocalDurationAndTrailingInterludeGate() {
        // 7 个汉字后面间隔 12 秒 -> 演唱约 2.94s，其余长空档应允许在演唱结束后浮现间奏三点
        let longInterludeLine = LyricLine(time: 40.0, text: "坚硬的时刻 倒转的河", endTime: 52.0)
        let vocalDuration = LyricTimingEstimator.estimatedVocalDuration(
            for: longInterludeLine.text,
            endTime: longInterludeLine.endTime,
            startTime: longInterludeLine.time
        )
        XCTAssertLessThan(vocalDuration, 4.5)
        let window = LyricTimingEstimator.trailingInterludeWindow(for: longInterludeLine)
        XCTAssertNotNil(window)
        if let window {
            XCTAssertGreaterThan(window.triggerAt, 40.0 + vocalDuration)
            XCTAssertLessThan(window.triggerAt, 52.0)
        }

        // 正常 4 秒间隔句子 -> 绝不应触发间奏三点
        let normalLine = LyricLine(time: 10.0, text: "背叛能让你获得自由", endTime: 14.0)
        XCTAssertNil(LyricTimingEstimator.trailingInterludeWindow(for: normalLine))
    }

    func testRenderOS26LyricsSnapshots() throws {
        let lines = sampleBilingualLyrics()
        let activeIndex = 2
        let activeID = lines[activeIndex].id

        let immersiveMainURL = try SnapshotRenderer.render(
            snapshotLyricsBackdrop {
                NowPlayingLyricsPanel(
                    lines: lines,
                    currentLineID: activeID,
                    highlightedIndex: activeIndex,
                    followMode: .constant(true),
                    style: .immersiveMain,
                    viewportHeight: 620,
                    staticSweepProgress: 0.58
                )
            },
            named: "lyrics_macos_immersive_bilingual.png",
            size: CGSize(width: 760, height: 680),
            appearance: .dark
        )
        assertValidPNG(at: immersiveMainURL)

        let browsingClearURL = try SnapshotRenderer.render(
            snapshotLyricsBackdrop {
                NowPlayingLyricsPanel(
                    lines: lines,
                    currentLineID: activeID,
                    highlightedIndex: activeIndex,
                    followMode: .constant(false),
                    style: .immersiveMain,
                    viewportHeight: 620,
                    staticSweepProgress: 0.72
                )
            },
            named: "lyrics_macos_browsing_clear.png",
            size: CGSize(width: 760, height: 680),
            appearance: .dark
        )
        assertValidPNG(at: browsingClearURL)

        let interludeURL = try SnapshotRenderer.render(
            snapshotLyricsBackdrop {
                NowPlayingLyricsPanel(
                    lines: lines,
                    currentLineID: activeID,
                    highlightedIndex: activeIndex,
                    followMode: .constant(true),
                    style: .immersiveMain,
                    viewportHeight: 500,
                    staticSweepProgress: 1.0,
                    previewInterludeProgress: 0.58
                )
            },
            named: "lyrics_macos_interlude.png",
            size: CGSize(width: 760, height: 560),
            appearance: .dark
        )
        assertValidPNG(at: interludeURL)

        let phoneImmersiveURL = try SnapshotRenderer.render(
            snapshotLyricsBackdrop {
                NowPlayingLyricsPanel(
                    lines: lines,
                    currentLineID: activeID,
                    highlightedIndex: activeIndex,
                    followMode: .constant(true),
                    style: .immersivePhone,
                    viewportHeight: 640,
                    staticSweepProgress: 0.54
                )
            },
            named: "lyrics_phone_immersive_bilingual.png",
            size: CGSize(width: 390, height: 700),
            appearance: .dark
        )
        assertValidPNG(at: phoneImmersiveURL)

        let chineseLines = sampleChineseLyrics()
        let chineseActiveIndex = 3
        let chineseURL = try SnapshotRenderer.render(
            snapshotChineseBackdrop {
                NowPlayingLyricsPanel(
                    lines: chineseLines,
                    currentLineID: chineseLines[chineseActiveIndex].id,
                    highlightedIndex: chineseActiveIndex,
                    followMode: .constant(true),
                    style: .immersiveMain,
                    viewportHeight: 620,
                    staticSweepProgress: 0.62
                )
            },
            named: "lyrics_macos_chinese_depth.png",
            size: CGSize(width: 760, height: 680),
            appearance: .dark
        )
        assertValidPNG(at: chineseURL)

        let loadingURL = try SnapshotRenderer.render(
            snapshotLyricsBackdrop {
                NowPlayingLyricsPanel(
                    lines: [],
                    currentLineID: nil,
                    highlightedIndex: nil,
                    followMode: .constant(true),
                    style: .immersiveMain,
                    isLoading: true,
                    viewportHeight: 620
                )
            },
            named: "lyrics_macos_loading.png",
            size: CGSize(width: 760, height: 680),
            appearance: .dark
        )
        assertValidPNG(at: loadingURL)

        let emptyURL = try SnapshotRenderer.render(
            snapshotLyricsBackdrop {
                NowPlayingLyricsPanel(
                    lines: [],
                    currentLineID: nil,
                    highlightedIndex: nil,
                    followMode: .constant(true),
                    style: .immersiveMain,
                    isLoading: false,
                    viewportHeight: 620
                )
            },
            named: "lyrics_macos_empty.png",
            size: CGSize(width: 760, height: 680),
            appearance: .dark
        )
        assertValidPNG(at: emptyURL)

        let sampleNowPlayingJSON = """
        {
          "artist": "表情银行",
          "album": "妈妈，女儿，镜子",
          "title": "妈妈，女儿，镜子",
          "duration": 260,
          "position": 135,
          "position_ms": 135000,
          "genre": "Indie Rock",
          "track_number": 1,
          "disc_number": 1
        }
        """
        let sampleNowPlaying = try JSONDecoder().decode(NowPlaying.self, from: Data(sampleNowPlayingJSON.utf8))
        let fullLayoutEmptyURL = try SnapshotRenderer.render(
            snapshotLyricsBackdrop {
                VStack(spacing: 28) {
                    NowPlayingTopBar(
                        favoriteStatus: .none,
                        favoriteActionLoading: false,
                        favoriteActionNotice: nil,
                        lyricsFollowMode: .constant(true),
                        selectedTab: .constant(.lyrics),
                        statusBannerText: nil,
                        isPaused: false,
                        leftColumnWidth: 410,
                        columnSpacing: 72,
                        primaryContentLeadingInset: LyricsPresentationStyle.immersiveMain.horizontalPadding,
                        onTogglePlayPause: {},
                        onFavorite: {},
                        onClose: {}
                    )

                    HStack(alignment: .top, spacing: 72) {
                        NowPlayingLeftPanel(
                            nowPlaying: sampleNowPlaying,
                            artworkSize: 320,
                            insightSummary: nil,
                            favoriteStatusTagText: nil,
                            favoriteStatusTagTone: nil,
                            staticProgress: (135, 260)
                        )
                        .frame(width: 370, alignment: .topLeading)

                        NowPlayingLyricsPanel(
                            lines: [],
                            currentLineID: nil,
                            highlightedIndex: nil,
                            followMode: .constant(true),
                            style: .immersiveMain,
                            isLoading: false,
                            viewportHeight: 610
                        )
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                    }
                    .frame(maxHeight: .infinity, alignment: .topLeading)
                }
                .padding(.horizontal, 34)
                .padding(.top, 36)
                .padding(.bottom, 22)
            },
            named: "now_playing_macos_layout_empty.png",
            size: CGSize(width: 1240, height: 820),
            appearance: .dark
        )
        assertValidPNG(at: fullLayoutEmptyURL)

        let fullLayoutLyricsURL = try SnapshotRenderer.render(
            snapshotChineseBackdrop {
                VStack(spacing: 28) {
                    NowPlayingTopBar(
                        favoriteStatus: .none,
                        favoriteActionLoading: false,
                        favoriteActionNotice: nil,
                        lyricsFollowMode: .constant(true),
                        selectedTab: .constant(.lyrics),
                        statusBannerText: "已暂停",
                        isPaused: true,
                        leftColumnWidth: 370,
                        columnSpacing: 72,
                        primaryContentLeadingInset: LyricsPresentationStyle.immersiveMain.horizontalPadding,
                        onTogglePlayPause: {},
                        onFavorite: {},
                        onClose: {}
                    )

                    HStack(alignment: .top, spacing: 72) {
                        NowPlayingLeftPanel(
                            nowPlaying: sampleNowPlaying,
                            artworkSize: 320,
                            insightSummary: nil,
                            favoriteStatusTagText: nil,
                            favoriteStatusTagTone: nil,
                            staticProgress: (135, 260)
                        )
                        .frame(width: 370, alignment: .topLeading)

                        NowPlayingLyricsPanel(
                            lines: chineseLines,
                            currentLineID: chineseLines[chineseActiveIndex].id,
                            highlightedIndex: chineseActiveIndex,
                            followMode: .constant(true),
                            style: .immersiveMain,
                            viewportHeight: 610,
                            staticSweepProgress: 0.62
                        )
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                    }
                    .frame(maxHeight: .infinity, alignment: .topLeading)
                }
                .padding(.horizontal, 34)
                .padding(.top, 36)
                .padding(.bottom, 22)
            },
            named: "now_playing_macos_layout_lyrics.png",
            size: CGSize(width: 1240, height: 820),
            appearance: .dark
        )
        assertValidPNG(at: fullLayoutLyricsURL)
    }

    func testRenderFluidStageFullscreenSnapshots() throws {
        let longTitleTrackJSON = """
        {
          "artist": "马条",
          "album": "魔鬼城 (feat. SAYNO 尹彦博)",
          "title": "魔鬼城 (feat. 尹卓文 Sayno) [Feat.SAYNO 尹彦博]",
          "duration": 292,
          "position": 96,
          "position_ms": 96000,
          "sample_rate": 96000,
          "genre": "C-Pop",
          "track_number": 1,
          "disc_number": 1,
          "apple_music": true,
          "lastfm": true,
          "favorite_state": "favorited"
        }
        """
        let sampleTrack = try JSONDecoder().decode(NowPlaying.self, from: Data(longTitleTrackJSON.utf8))
        let sampleInsight = try sampleFluidStageInsight()
        let sampleSecondaryInsight = try sampleFluidStageSecondaryInsight()
        let chineseLines = sampleChineseLyrics()
        let bilingualLines = sampleBilingualLyrics()

        // 1. 标准窗口双栏（1240x820）
        let compactDualURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_compact_dual_1240x820.png",
            size: CGSize(width: 1240, height: 820),
            isWindowFullscreen: false,
            nowPlaying: sampleTrack,
            lines: chineseLines,
            highlightedIndex: 3,
            insights: [sampleInsight],
            selectedTab: .lyrics,
            isInsightPaneExpanded: false
        )
        assertValidPNG(at: compactDualURL)

        // 2. 标准窗口音眸态 + 左侧迷你曲目头与辅助歌词（1240x820，多版本切换 + 顶部重生成入口）
        let compactInsightURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_compact_insight_1240x820.png",
            size: CGSize(width: 1240, height: 820),
            isWindowFullscreen: false,
            nowPlaying: sampleTrack,
            lines: chineseLines,
            highlightedIndex: 3,
            insights: [sampleInsight, sampleSecondaryInsight],
            selectedTab: .insights,
            isInsightPaneExpanded: false,
            insightActionState: MacNowPlayingInsightActionState(
                generationState: .idle,
                statusMessage: nil,
                activeModelLabel: nil,
                isEnabled: true
            ),
            onGenerateInsight: {}
        )
        assertValidPNG(at: compactInsightURL)

        // 2b. 标准窗口音眸空态 + 生成音眸主按钮（1240x820）
        let compactInsightEmptyURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_compact_insight_empty_1240x820.png",
            size: CGSize(width: 1240, height: 820),
            isWindowFullscreen: false,
            nowPlaying: sampleTrack,
            lines: chineseLines,
            highlightedIndex: 3,
            insights: [],
            selectedTab: .insights,
            isInsightPaneExpanded: false,
            insightActionState: MacNowPlayingInsightActionState(
                generationState: .idle,
                statusMessage: nil,
                activeModelLabel: nil,
                isEnabled: true
            ),
            onGenerateInsight: {}
        )
        assertValidPNG(at: compactInsightEmptyURL)

        // 2c. 标准窗口音眸后台生成中态（1240x820）
        let compactInsightGeneratingURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_compact_insight_generating_1240x820.png",
            size: CGSize(width: 1240, height: 820),
            isWindowFullscreen: false,
            nowPlaying: sampleTrack,
            lines: chineseLines,
            highlightedIndex: 3,
            insights: [],
            selectedTab: .insights,
            isInsightPaneExpanded: false,
            insightActionState: MacNowPlayingInsightActionState(
                generationState: .generating,
                statusMessage: "正在后台生成音眸，可先切回歌词继续聆听…",
                activeModelLabel: "Gemini · Gemini 2.5 Pro",
                isEnabled: true
            ),
            onGenerateInsight: {}
        )
        assertValidPNG(at: compactInsightGeneratingURL)

        // 3. 16" 全屏无音眸黄金双栏（1728x1117）
        let fullscreenDualURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_fullscreen_dual_1728x1117.png",
            size: CGSize(width: 1728, height: 1117),
            isWindowFullscreen: true,
            nowPlaying: sampleTrack,
            lines: chineseLines,
            highlightedIndex: 3,
            insights: [],
            selectedTab: .lyrics,
            isInsightPaneExpanded: false
        )
        assertValidPNG(at: fullscreenDualURL)

        // 4. 16" 全屏三栏剧场：封面 + 歌词 + 音眸同屏（1728x1117）
        let fullscreenTripleURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_fullscreen_triple_1728x1117.png",
            size: CGSize(width: 1728, height: 1117),
            isWindowFullscreen: true,
            nowPlaying: sampleTrack,
            lines: bilingualLines,
            highlightedIndex: 2,
            insights: [sampleInsight],
            selectedTab: .lyrics,
            isInsightPaneExpanded: true,
            insightActionState: MacNowPlayingInsightActionState(
                generationState: .idle,
                statusMessage: nil,
                activeModelLabel: nil,
                isEnabled: true
            ),
            onGenerateInsight: {}
        )
        assertValidPNG(at: fullscreenTripleURL)

        // 4b. 16" 全屏三栏右翼空态 + 生成音眸入口（1728x1117）
        let fullscreenTripleEmptyURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_fullscreen_triple_empty_1728x1117.png",
            size: CGSize(width: 1728, height: 1117),
            isWindowFullscreen: true,
            nowPlaying: sampleTrack,
            lines: bilingualLines,
            highlightedIndex: 2,
            insights: [],
            selectedTab: .lyrics,
            isInsightPaneExpanded: true,
            insightActionState: MacNowPlayingInsightActionState(
                generationState: .idle,
                statusMessage: nil,
                activeModelLabel: nil,
                isEnabled: true
            ),
            onGenerateInsight: {}
        )
        assertValidPNG(at: fullscreenTripleEmptyURL)

        // 5. 16" 全屏无歌词有音眸深度聚焦（1728x1117，多版本切换）
        let fullscreenInsightOnlyURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_fullscreen_insight_only_1728x1117.png",
            size: CGSize(width: 1728, height: 1117),
            isWindowFullscreen: true,
            nowPlaying: sampleTrack,
            lines: [],
            highlightedIndex: nil,
            insights: [sampleInsight, sampleSecondaryInsight],
            selectedTab: .lyrics,
            isInsightPaneExpanded: true
        )
        assertValidPNG(at: fullscreenInsightOnlyURL)

        // 6. 2K/5K 超宽屏三栏剧场（2560x1440）
        let ultrawideTripleURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_ultrawide_triple_2560x1440.png",
            size: CGSize(width: 2560, height: 1440),
            isWindowFullscreen: true,
            nowPlaying: sampleTrack,
            lines: bilingualLines,
            highlightedIndex: 2,
            insights: [sampleInsight],
            selectedTab: .lyrics,
            isInsightPaneExpanded: true
        )
        assertValidPNG(at: ultrawideTripleURL)
    }

    func testRenderCompact900x700StageSnapshots() throws {
        let trackJSON = """
        {
          "artist": "Pink Floyd",
          "album": "The Wall",
          "title": "Mother",
          "duration": 334,
          "position": 47,
          "position_ms": 47000,
          "genre": "Rock",
          "track_number": 6,
          "disc_number": 1,
          "apple_music": true,
          "lastfm": true,
          "favorite_state": "favorited"
        }
        """
        let insightJSON = """
        {
          "id": 9101,
          "artist": "Pink Floyd",
          "album": "The Wall",
          "track": "Mother",
          "analysis_summary": "《Mother》是 Pink Floyd 最具心理深度的杰作之一。它不仅是一首关于母爱的悲歌，更是一次对过度保护如何摧毁个体独立性的深刻批判。亮点在于：1. 极其精妙的对话式作词，展现了母子间扭曲的权力动力学；2. 大卫·吉尔摩那段被公认为史上最伟大的吉他独奏之一，在情感上补足了文字无法言说的哀恸；3. 深刻的主题立意，将个人成长与宏大的政治隐喻（筑墙）完美结合。",
          "lyrics_translation": "<original>Mother do you think they'll drop the bomb?</original><translation>妈妈，你觉得他们会投下炸弹吗？</translation><explain>开篇以孩童般的不安发问切入，映射冷战焦虑与家庭保护伞的窒息感。</explain>",
          "analysis_by_section": {
            "literary_analysis": "通篇以母子对话推进，从家庭庇护逐步转向政治监控与自我囚禁。"
          },
          "llm_provider": "gemini:models/gemini-2.5-pro-preview-06-05",
          "created_at": "2026-12-08T05:24:29+08:00",
          "total_score": 95
        }
        """
        let sampleTrack = try JSONDecoder().decode(NowPlaying.self, from: Data(trackJSON.utf8))
        let longProviderInsight = try JSONDecoder().decode(Insight.self, from: Data(insightJSON.utf8))
        let secondaryInsight = try sampleFluidStageSecondaryInsight()
        let lines = sampleBilingualLyrics()

        let compact900LyricsURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_compact_900x700_lyrics.png",
            size: CGSize(width: 900, height: 700),
            isWindowFullscreen: false,
            nowPlaying: sampleTrack,
            lines: lines,
            highlightedIndex: 2,
            insights: [longProviderInsight, secondaryInsight],
            selectedTab: .lyrics,
            isInsightPaneExpanded: false
        )
        assertValidPNG(at: compact900LyricsURL)

        let compact900InsightsURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_compact_900x700_insights.png",
            size: CGSize(width: 900, height: 700),
            isWindowFullscreen: false,
            nowPlaying: sampleTrack,
            lines: lines,
            highlightedIndex: 2,
            insights: [longProviderInsight, secondaryInsight],
            selectedTab: .insights,
            isInsightPaneExpanded: false,
            insightActionState: MacNowPlayingInsightActionState(
                generationState: .idle,
                statusMessage: nil,
                activeModelLabel: nil,
                isEnabled: true
            ),
            onGenerateInsight: {}
        )
        assertValidPNG(at: compact900InsightsURL)

        let compact900InsightsEmptyURL = try renderFluidStageSnapshot(
            named: "now_playing_macos_compact_900x700_insights_empty.png",
            size: CGSize(width: 900, height: 700),
            isWindowFullscreen: false,
            nowPlaying: sampleTrack,
            lines: lines,
            highlightedIndex: 2,
            insights: [],
            selectedTab: .insights,
            isInsightPaneExpanded: false,
            insightActionState: MacNowPlayingInsightActionState(
                generationState: .idle,
                statusMessage: nil,
                activeModelLabel: nil,
                isEnabled: true
            ),
            onGenerateInsight: {}
        )
        assertValidPNG(at: compact900InsightsEmptyURL)
    }

    private func renderFluidStageSnapshot(
        named filename: String,
        size: CGSize,
        isWindowFullscreen: Bool,
        nowPlaying: NowPlaying,
        lines: [LyricLine],
        highlightedIndex: Int?,
        insights: [Insight],
        selectedTab: MacNowPlayingTab,
        isInsightPaneExpanded: Bool,
        insightActionState: MacNowPlayingInsightActionState = .idle,
        onGenerateInsight: (() -> Void)? = nil
    ) throws -> URL {
        let hasLyrics = !lines.isEmpty
        let hasInsights = !insights.isEmpty
        let metrics = MacNowPlayingLayoutMetrics.resolve(
            canvasSize: size,
            isWindowFullscreen: isWindowFullscreen,
            hasLyrics: hasLyrics,
            hasInsights: hasInsights,
            isInsightPaneExpanded: isInsightPaneExpanded
        )
        let showsArtworkColumn = !(metrics.stageMode == .compactDual && selectedTab == .insights)
        let showsLyricsInPrimary = metrics.stageMode == .wideTheaterTriple
            || metrics.stageMode == .wideTheaterDual
            || (metrics.stageMode == .compactDual && selectedTab == .lyrics)
        let topBarReserve: CGFloat = 38
        let overlayProgressClearance: CGFloat = showsArtworkColumn ? 0 : 34
        let effectiveBottomPadding = metrics.bottomPadding + overlayProgressClearance
        let viewportHeight = max(360, size.height - metrics.topPadding - effectiveBottomPadding - 22 - topBarReserve)
        let stageHeight = metrics.preferredStageMaxHeight.map { min(viewportHeight, $0) } ?? viewportHeight
        let activeID = highlightedIndex.flatMap { lines.indices.contains($0) ? lines[$0].id : nil }
        let favoriteStatus = NowPlayingFavoriteStatus(projection: nowPlaying.favoriteProjection)

        return try SnapshotRenderer.render(
            ZStack {
                NowPlayingLiquidBackground(
                    palette: .fallback,
                    animate: .constant(false),
                    isWindowFullscreen: isWindowFullscreen
                )

                VStack(spacing: 22) {
                    NowPlayingTopBar(
                        favoriteStatus: favoriteStatus,
                        favoriteActionLoading: false,
                        favoriteActionNotice: nil,
                        lyricsFollowMode: .constant(true),
                        selectedTab: .constant(selectedTab),
                        stageMode: metrics.stageMode,
                        hasLyrics: hasLyrics,
                        hasInsights: hasInsights,
                        isGeneratingInsight: insightActionState.generationState == .generating,
                        isInsightPaneExpanded: .constant(isInsightPaneExpanded),
                        hidesLeadingTitle: metrics.hidesLeadingTitle,
                        statusBannerText: nil,
                        leftColumnWidth: metrics.leftColumnWidth,
                        columnSpacing: metrics.columnSpacing,
                        primaryContentLeadingInset: metrics.lyricsStyle.horizontalPadding,
                        onFavorite: {},
                        onClose: {}
                    )
                    .frame(maxWidth: metrics.contentMaxWidth, alignment: .leading)
                    .frame(maxWidth: .infinity, alignment: .center)

                    VStack(spacing: 0) {
                        Spacer(minLength: 0)

                        HStack(alignment: .top, spacing: metrics.columnSpacing) {
                            Group {
                                if showsArtworkColumn {
                                    NowPlayingLeftPanel(
                                        nowPlaying: nowPlaying,
                                        artworkSize: metrics.artworkSize,
                                        artworkCornerRadius: metrics.artworkCornerRadius,
                                        titleFontSize: metrics.stageMode == .wideTheaterDual ? 32 : 28,
                                        subtitleFontSize: metrics.stageMode == .wideTheaterDual ? 17 : 15,
                                        favoriteStatusTagText: favoriteStatus.badgeTitle,
                                        favoriteStatusTagTone: .success,
                                        staticProgress: (96, 292),
                                        compactInsightHint: metrics.stageMode == .compactDual ? insights.primaryInsight?.teaserText : nil,
                                        onTapInsightHint: metrics.stageMode == .compactDual ? {} : nil,
                                        availableHeight: stageHeight,
                                        verticallyCentered: false
                                    )
                                } else {
                                    NowPlayingSideLyricsPanel(
                                        lines: lines,
                                        currentLineID: activeID,
                                        highlightedIndex: highlightedIndex,
                                        followMode: .constant(true),
                                        trackHeader: nowPlaying,
                                        onExpandToMain: {}
                                    )
                                    .padding(.bottom, 4)
                                }
                            }
                            .frame(width: metrics.leftColumnWidth, height: stageHeight, alignment: .topLeading)

                            if !showsArtworkColumn {
                                Rectangle()
                                    .fill(Color.white.opacity(0.10))
                                    .frame(width: 1)
                                    .padding(.vertical, 6)
                            }

                            Group {
                                if showsLyricsInPrimary {
                                    NowPlayingLyricsPanel(
                                        lines: lines,
                                        currentLineID: activeID,
                                        highlightedIndex: highlightedIndex,
                                        followMode: .constant(true),
                                        style: metrics.lyricsStyle,
                                        viewportHeight: stageHeight,
                                        staticSweepProgress: 0.62
                                    )
                                    .frame(maxWidth: metrics.primaryMaxReadableWidth, maxHeight: .infinity, alignment: .topLeading)
                                } else {
                                    MacNowPlayingInsightPanel(
                                        items: insights,
                                        selectedInsightIndex: .constant(0),
                                        insightViewMode: .constant(.current),
                                        actionState: insightActionState,
                                        isCompactStage: metrics.stageMode == .compactDual,
                                        onGenerateInsight: onGenerateInsight
                                    )
                                    .frame(maxWidth: metrics.insightMaxReadableWidth, maxHeight: .infinity, alignment: .topLeading)
                                }
                            }
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)

                            if metrics.stageMode == .wideTheaterTriple, let rightWidth = metrics.rightColumnWidth {
                                HStack(alignment: .top, spacing: 20) {
                                    Rectangle()
                                        .fill(Color.white.opacity(0.10))
                                        .frame(width: 1)
                                        .padding(.vertical, 6)

                                    MacNowPlayingTheaterInsightColumn(
                                        items: insights,
                                        selectedInsightIndex: .constant(0),
                                        insightViewMode: .constant(.current),
                                        actionState: insightActionState,
                                        onGenerateInsight: onGenerateInsight,
                                        onCollapse: {}
                                    )
                                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                                }
                                .frame(width: rightWidth, height: stageHeight, alignment: .topLeading)
                            }
                        }
                        .frame(height: stageHeight, alignment: .topLeading)
                        .frame(maxWidth: metrics.contentMaxWidth, alignment: .topLeading)
                        .frame(maxWidth: .infinity, alignment: .center)

                        Spacer(minLength: 0)
                    }
                    .frame(maxWidth: .infinity, maxHeight: viewportHeight, alignment: .center)
                }
                .padding(.horizontal, metrics.horizontalPadding)
                .padding(.top, metrics.topPadding)
                .padding(.bottom, effectiveBottomPadding)

                if !showsArtworkColumn {
                    VStack {
                        Spacer()
                        NowPlayingBottomProgressBar(
                            currentTime: 96,
                            duration: 292,
                            progress: 96.0 / 292.0
                        )
                        .padding(.horizontal, 22)
                        .padding(.bottom, 10)
                    }
                }
            },
            named: filename,
            size: size,
            appearance: .dark
        )
    }

    private func sampleFluidStageInsight() throws -> Insight {
        let json = """
        {
          "id": 9001,
          "artist": "马条",
          "album": "魔鬼城 (feat. SAYNO 尹彦博)",
          "track": "魔鬼城 (feat. 尹卓文 Sayno)",
          "analysis_summary": "作品将西北戈壁的苍茫地貌化作精神隐喻：马条粗糙沙哑的民谣叙事与说唱段落冷峻交织，拒绝随波逐流，在荒原与城市之间划出一条清醒的精神边界。",
          "lyrics_translation": "我不去魔鬼城 / 那儿根本没有鬼\\n我只去戈壁滩 / 和大风一起舞",
          "analysis_by_section": {
            "literary_analysis": "“魔鬼城”与“戈壁滩”构成双层空间意象：前者象征喧嚣却虚妄的现代景观，后者指向荒芜却坦荡的自我坚守。",
            "musical_analysis": "低频贝斯与干涩木吉他搭建出风沙质感的声场，副歌切入说唱时形成张力十足的呼吸落差。"
          },
          "background_info": "歌曲创作取材于新疆克拉玛依雅丹地貌（乌尔禾魔鬼城），延续了马条作品中一贯的边疆人文视角。",
          "era_context": "独立民谣与本土说唱跨界融合的代表性尝试。",
          "llm_provider": "Gemini · SonicLens",
          "created_at": "2026-11-30",
          "total_score": 92
        }
        """
        return try JSONDecoder().decode(Insight.self, from: Data(json.utf8))
    }

    private func sampleFluidStageSecondaryInsight() throws -> Insight {
        let json = """
        {
          "id": 9002,
          "artist": "马条",
          "album": "魔鬼城 (feat. SAYNO 尹彦博)",
          "track": "魔鬼城 (feat. 尹卓文 Sayno)",
          "analysis_summary": "历史版本：侧重于西北城市化进程与民间音乐母题的对比分析。",
          "llm_provider": "doubao-seed-2-0-pro",
          "created_at": "2026-11-28",
          "total_score": 86
        }
        """
        return try JSONDecoder().decode(Insight.self, from: Data(json.utf8))
    }

    func testNowPlayingActivityStateThresholds() {
        let baseDate = Date()
        let activeTrack = NowPlaying(
            artist: "蔡健雅",
            album: "天使与魔鬼的对话",
            track: "十万毫升泪水",
            duration: 267,
            position: 53,
            positionMs: 53_000,
            sampleRate: 44_100,
            artwork: nil,
            isAppleMusicFav: nil,
            isLastFmFav: nil,
            appleMusicState: nil,
            lastfmState: nil,
            favoriteState: nil,
            trackNumber: 5,
            discNumber: 1,
            receivedAt: baseDate.addingTimeInterval(-6)
        )
        XCTAssertEqual(activeTrack.playbackActivityState(at: baseDate), .active)

        let pausedTrack = NowPlaying(
            artist: "蔡健雅",
            album: "天使与魔鬼的对话",
            track: "十万毫升泪水",
            duration: 267,
            position: 53,
            positionMs: 53_000,
            sampleRate: 44_100,
            artwork: nil,
            isAppleMusicFav: nil,
            isLastFmFav: nil,
            appleMusicState: nil,
            lastfmState: nil,
            favoriteState: nil,
            trackNumber: 5,
            discNumber: 1,
            receivedAt: baseDate.addingTimeInterval(-12)
        )
        XCTAssertEqual(pausedTrack.playbackActivityState(at: baseDate), .pausedStale)

        let inactiveTrack = NowPlaying(
            artist: "蔡健雅",
            album: "天使与魔鬼的对话",
            track: "十万毫升泪水",
            duration: 267,
            position: 53,
            positionMs: 53_000,
            sampleRate: 44_100,
            artwork: nil,
            isAppleMusicFav: nil,
            isLastFmFav: nil,
            appleMusicState: nil,
            lastfmState: nil,
            favoriteState: nil,
            trackNumber: 5,
            discNumber: 1,
            receivedAt: baseDate.addingTimeInterval(-25)
        )
        XCTAssertEqual(inactiveTrack.playbackActivityState(at: baseDate), .inactive)
    }

    func testPlayerViewModelReanchorsWhenRecoveringFromPausedStale() {
        let vm = PlayerViewModel()
        defer { vm.stopProgress() }

        let staleDate = Date().addingTimeInterval(-13)
        vm.startProgress(position: 45, positionMs: 45_000, receivedAt: staleDate)
        XCTAssertEqual(vm.playbackState, .pausedStale)
        XCTAssertFalse(vm.lyricTimelineAnchor.isPlaying)

        let freshDate = Date()
        vm.syncProgress(position: 45, positionMs: 45_000, receivedAt: freshDate)
        XCTAssertEqual(vm.playbackState, .active)
        XCTAssertEqual(vm.currentTime, 45.0, accuracy: 0.001)
        XCTAssertTrue(vm.lyricTimelineAnchor.isPlaying)
        XCTAssertEqual(vm.lyricTimelineAnchor.baseTime, 45.0, accuracy: 0.001)
    }

    func testPlayerViewModelDoesNotEmitObjectWillChangeOnSteadyProgressOrSameState() async {
        let vm = PlayerViewModel()
        defer { vm.stopProgress() }

        vm.startProgress(position: 10, positionMs: 10_000, receivedAt: Date())
        XCTAssertEqual(vm.playbackState, .active)
        XCTAssertEqual(vm.progressState.currentTime, 10.0, accuracy: 0.001)

        var objectWillChangeCount = 0
        let cancellable = vm.objectWillChange.sink { _ in
            objectWillChangeCount += 1
        }
        defer { cancellable.cancel() }

        // 同状态、微差进度 syncProgress 不应触发 PlayerViewModel.objectWillChange
        vm.syncProgress(position: 10, positionMs: 10_150, receivedAt: Date())
        XCTAssertEqual(objectWillChangeCount, 0)

        // 等待超过 1 秒让 0.35s 定时器跨整秒刷新 progressState.currentTime
        try? await Task.sleep(nanoseconds: 1_250_000_000)

        XCTAssertEqual(vm.playbackState, .active)
        XCTAssertGreaterThan(vm.progressState.currentTime, 10.8)
        XCTAssertEqual(vm.currentTime, vm.progressState.currentTime, accuracy: 0.001)
        XCTAssertEqual(objectWillChangeCount, 0)

        // 持续播放中再次收到同状态心跳，也不应触发 objectWillChange
        let currentMs = Int(vm.progressState.currentTime * 1000)
        vm.syncProgress(position: nil, positionMs: currentMs + 80, receivedAt: Date())
        XCTAssertEqual(objectWillChangeCount, 0)
    }

    func testNowPlayingArtworkPendingTagSnapshot() throws {
        let url = try SnapshotRenderer.render(
            ZStack {
                NowPlayingLiquidBackground(
                    palette: .fallback,
                    animate: .constant(false),
                    isWindowFullscreen: false
                )

                VStack(spacing: 22) {
                    NowPlayingArtwork(
                        artworkURL: nil,
                        fallbackTitle: "妈妈，女儿，镜子",
                        badgeText: "96 kHz",
                        genreText: "Indie Rock",
                        statusTagText: "收藏已记录，等待归因",
                        statusTagTone: .pending
                    )

                    NowPlayingArtworkStatusTag(
                        text: "收藏已记录，等待归因",
                        tone: .pending
                    )
                }
                .padding(32)
            },
            named: "now_playing_artwork_pending_tag.png",
            size: CGSize(width: 760, height: 560),
            appearance: .dark
        )
        assertValidPNG(at: url)
    }

    private func sampleChineseLyrics() -> [LyricLine] {
        let raw = """
        [00:10.00]换取饮食
        [00:15.00]背叛能让你获得自由
        [00:20.00]停电之后 暂时摆脱了
        [00:25.00]坚硬的时刻 倒转的河
        [00:31.00]肥胖的城市
        [00:36.00]驱赶着所有 拒绝沉没的人
        [00:42.00]那首疯狂的歌又响起
        [00:48.00]电灯熄灭 物换星移 泥牛入海
        [00:54.00]黑暗好像 一颗巨石 按在胸口
        """
        return LRCParser.parseLyrics(raw, hasLRC: true)
    }

    @ViewBuilder
    private func snapshotChineseBackdrop<Content: View>(@ViewBuilder content: () -> Content) -> some View {
        ZStack {
            LinearGradient(
                colors: [
                    Color(red: 0.16, green: 0.15, blue: 0.08),
                    Color(red: 0.12, green: 0.11, blue: 0.06),
                    Color(red: 0.08, green: 0.08, blue: 0.05)
                ],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
            content()
                .padding(18)
        }
    }

    private func sampleBilingualLyrics() -> [LyricLine] {
        let raw = """
        [00:10.00]City lights fade softly behind the glass
        [00:10.00]城市微光在窗玻璃后温柔褪去
        [00:15.00]Shadows stretch across the empty avenue
        [00:15.00]夜影沿着空旷林荫道悄然延展
        [00:21.00]We were chasing silver echoes through the midnight rain
        [00:21.00]我们在午夜骤雨中追逐银白色的回声
        [00:28.00]Every chord remembers what we left unsaid
        [00:28.00]每一个和弦都记得那些未曾出口的话
        [00:34.00]Stay until the static turns to gold
        [00:34.00]请停留直到杂音化作金色余晖
        [00:40.00]Morning finds us floating on a quiet frequency
        [00:40.00]清晨将我们托举在宁静的频率之上
        """
        return LRCParser.parseLyrics(raw, hasLRC: true)
    }

    @ViewBuilder
    private func snapshotLyricsBackdrop<Content: View>(@ViewBuilder content: () -> Content) -> some View {
        ZStack {
            LinearGradient(
                colors: [
                    Color(red: 0.08, green: 0.13, blue: 0.24),
                    Color(red: 0.14, green: 0.09, blue: 0.22),
                    Color(red: 0.04, green: 0.06, blue: 0.12)
                ],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
            RadialGradient(
                colors: [Color.cyan.opacity(0.24), .clear],
                center: .topTrailing,
                startRadius: 20,
                endRadius: 360
            )
            content()
                .padding(18)
        }
    }

    private func assertValidPNG(at url: URL) {
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path), "未生成快照: \(url.lastPathComponent)")
        let data = try? Data(contentsOf: url)
        XCTAssertGreaterThan(data?.count ?? 0, 2_000, "快照文件过小: \(url.lastPathComponent)")
    }

    func testRenderPlaybackBarGlassSnapshots() throws {
        let model = PlaybackBarContentModel()
        let json = """
        {
          "artist": "回春丹",
          "album": "大把时间璀璨",
          "title": "鲜花 (I'm Going To Remember U)",
          "duration": 341,
          "position": 103,
          "position_ms": 103000
        }
        """
        let nowPlaying = try JSONDecoder().decode(NowPlaying.self, from: Data(json.utf8))
        model.update(nowPlaying: nowPlaying, performanceModeEnabled: false)

        let darkURL = try SnapshotRenderer.render(
            playbackBarSnapshotScene(model: model, isDark: true),
            named: "playback_bar_macos_dark_glass.png",
            size: CGSize(width: 960, height: 260),
            appearance: .dark
        )
        assertValidPNG(at: darkURL)

        let lightURL = try SnapshotRenderer.render(
            playbackBarSnapshotScene(model: model, isDark: false),
            named: "playback_bar_macos_light_glass.png",
            size: CGSize(width: 960, height: 260),
            appearance: .light
        )
        assertValidPNG(at: lightURL)

        model.update(nowPlaying: nowPlaying.withPaused(true), performanceModeEnabled: false)
        let pausedDarkURL = try SnapshotRenderer.render(
            playbackBarSnapshotScene(model: model, isDark: true),
            named: "playback_bar_macos_paused_dark_glass.png",
            size: CGSize(width: 960, height: 260),
            appearance: .dark
        )
        assertValidPNG(at: pausedDarkURL)

        let pausedLightURL = try SnapshotRenderer.render(
            playbackBarSnapshotScene(model: model, isDark: false),
            named: "playback_bar_macos_paused_light_glass.png",
            size: CGSize(width: 960, height: 260),
            appearance: .light
        )
        assertValidPNG(at: pausedLightURL)

        let fullFavoritedJSON = """
        {
          "artist": "白象",
          "album": "如意里",
          "title": "路口左拐就是如意里",
          "duration": 194,
          "position": 17,
          "position_ms": 17000,
          "apple_music_state": "favorited",
          "lastfm_state": "favorited",
          "favorite_state": "favorited"
        }
        """
        let fullFavoritedNowPlaying = try JSONDecoder().decode(NowPlaying.self, from: Data(fullFavoritedJSON.utf8))
        model.update(nowPlaying: fullFavoritedNowPlaying, performanceModeEnabled: false)

        let favoritedDarkURL = try SnapshotRenderer.render(
            playbackBarSnapshotScene(model: model, isDark: true),
            named: "playback_bar_macos_favorited_dark_glass.png",
            size: CGSize(width: 960, height: 260),
            appearance: .dark
        )
        assertValidPNG(at: favoritedDarkURL)

        let favoritedLightURL = try SnapshotRenderer.render(
            playbackBarSnapshotScene(model: model, isDark: false),
            named: "playback_bar_macos_favorited_light_glass.png",
            size: CGSize(width: 960, height: 260),
            appearance: .light
        )
        assertValidPNG(at: favoritedLightURL)

        let partialFavoritedJSON = """
        {
          "artist": "万能青年旅店",
          "album": "冀西南林路行",
          "title": "采石",
          "duration": 389,
          "position": 96,
          "position_ms": 96000,
          "apple_music_state": "favorited",
          "lastfm_state": "not_favorited",
          "favorite_state": "favorited"
        }
        """
        let partialFavoritedNowPlaying = try JSONDecoder().decode(NowPlaying.self, from: Data(partialFavoritedJSON.utf8))
        model.update(nowPlaying: partialFavoritedNowPlaying, performanceModeEnabled: false)

        let partialLightURL = try SnapshotRenderer.render(
            playbackBarSnapshotScene(model: model, isDark: false),
            named: "playback_bar_macos_partial_favorite_light_glass.png",
            size: CGSize(width: 960, height: 260),
            appearance: .light
        )
        assertValidPNG(at: partialLightURL)

        model.update(nowPlaying: fullFavoritedNowPlaying, performanceModeEnabled: false)
        let compactFavoritedDarkURL = try SnapshotRenderer.render(
            playbackBarSnapshotScene(model: model, isDark: true, style: .compact),
            named: "playback_bar_compact_favorited_dark_glass.png",
            size: CGSize(width: 390, height: 180),
            appearance: .dark
        )
        assertValidPNG(at: compactFavoritedDarkURL)
    }

    func testPlaybackBarContentModelSyncsFavoriteStatusAndLoadingState() throws {
        let model = PlaybackBarContentModel()

        let baseJSON = """
        {
          "artist": "白象",
          "album": "如意里",
          "title": "路口左拐就是如意里",
          "duration": 194,
          "position": 17,
          "position_ms": 17000,
          "is_paused": true
        }
        """
        let baseNowPlaying = try JSONDecoder().decode(NowPlaying.self, from: Data(baseJSON.utf8))
        model.update(nowPlaying: baseNowPlaying, performanceModeEnabled: false)
        XCTAssertEqual(model.favoriteStatus, .none)
        XCTAssertFalse(model.isFavoriteActionLoading)

        let partialJSON = """
        {
          "artist": "白象",
          "album": "如意里",
          "title": "路口左拐就是如意里",
          "duration": 194,
          "position": 17,
          "position_ms": 17000,
          "is_paused": true,
          "apple_music_state": "favorited",
          "lastfm_state": "not_favorited",
          "favorite_state": "favorited"
        }
        """
        let partialNowPlaying = try JSONDecoder().decode(NowPlaying.self, from: Data(partialJSON.utf8))
        model.update(nowPlaying: partialNowPlaying, performanceModeEnabled: false, isFavoriteActionLoading: true)
        XCTAssertEqual(model.favoriteStatus, .partial)
        XCTAssertTrue(model.isFavoriteActionLoading)

        let fullJSON = """
        {
          "artist": "白象",
          "album": "如意里",
          "title": "路口左拐就是如意里",
          "duration": 194,
          "position": 17,
          "position_ms": 17000,
          "is_paused": true,
          "apple_music_state": "favorited",
          "lastfm_state": "favorited",
          "favorite_state": "favorited"
        }
        """
        let fullNowPlaying = try JSONDecoder().decode(NowPlaying.self, from: Data(fullJSON.utf8))
        model.update(nowPlaying: fullNowPlaying, performanceModeEnabled: false, isFavoriteActionLoading: false)
        XCTAssertEqual(model.favoriteStatus, .full)
        XCTAssertFalse(model.isFavoriteActionLoading)

        let pendingJSON = """
        {
          "artist": "白象",
          "album": "如意里",
          "title": "路口左拐就是如意里",
          "duration": 194,
          "position": 17,
          "position_ms": 17000,
          "is_paused": true,
          "favorite_state": "favorite_pending"
        }
        """
        let pendingNowPlaying = try JSONDecoder().decode(NowPlaying.self, from: Data(pendingJSON.utf8))
        model.update(nowPlaying: pendingNowPlaying, performanceModeEnabled: false)
        XCTAssertEqual(model.favoriteStatus, .pending)
    }

    @ViewBuilder
    private func playbackBarSnapshotScene(
        model: PlaybackBarContentModel,
        isDark: Bool,
        style: PlaybackBarStyle = .regular
    ) -> some View {
        ZStack(alignment: .bottom) {
            (isDark ? Color(red: 0.08, green: 0.09, blue: 0.11) : Color(red: 0.94, green: 0.95, blue: 0.97))

            HStack(spacing: 18) {
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .fill(isDark ? Color(red: 0.16, green: 0.14, blue: 0.10) : Color(red: 0.99, green: 0.92, blue: 0.78))
                    .overlay(alignment: .bottomLeading) {
                        HStack(spacing: 14) {
                            RoundedRectangle(cornerRadius: 12, style: .continuous)
                                .fill(Color.pink.opacity(0.9))
                                .frame(width: 92, height: 92)
                            VStack(alignment: .leading, spacing: 6) {
                                Text("银河 (Orchestra Version)")
                                    .font(.headline.bold())
                                Text("大象体操 · 世界 · 6 次播放")
                                    .font(.subheadline)
                                    .foregroundStyle(.secondary)
                            }
                        }
                        .padding(18)
                    }

                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .fill(isDark ? Color(red: 0.12, green: 0.14, blue: 0.17) : Color.white)
                    .overlay(alignment: .bottomLeading) {
                        VStack(alignment: .leading, spacing: 10) {
                            Text("大石碎胸口 · 万能青年旅店")
                                .font(.headline)
                            Text("杀死那个石家庄人 · 6m 前")
                                .font(.subheadline)
                            Text("在这颗行星所有的酒馆 · 14m 前")
                                .font(.subheadline)
                            Text("十万嬉皮 · 万能青年旅店 · 19m 前")
                                .font(.subheadline)
                        }
                        .padding(18)
                    }
            }
            .padding(20)

            PlaybackBarSurface(
                style: style,
                height: style == .compact ? PlaybackBarView.compactHeight : PlaybackBarView.regularHeight,
                performanceModeEnabled: false
            ) {
                PlaybackBarContentView(
                    model: model,
                    style: style,
                    onActivate: {},
                    onFavorite: {},
                    onTogglePlayPause: {}
                )
            }
            .padding(.horizontal, style == .compact ? 12 : 16)
            .padding(.bottom, style == .compact ? 8 : 12)
        }
    }

    func testTrackLyricsResponseBackwardCompatibleDecoding() throws {
        let legacyEmpty = try JSONDecoder().decode(
            TrackLyricsResponse.self,
            from: Data(#"{"lyrics":"","has_lrc":false}"#.utf8)
        )
        XCTAssertEqual(legacyEmpty.status, .notFound)

        let legacyReady = try JSONDecoder().decode(
            TrackLyricsResponse.self,
            from: Data(#"{"lyrics":"[00:05.00]Hello","has_lrc":true}"#.utf8)
        )
        XCTAssertEqual(legacyReady.status, .ready)
        XCTAssertTrue(legacyReady.hasLRC)

        let asyncPending = try JSONDecoder().decode(
            TrackLyricsResponse.self,
            from: Data(#"{"lyrics":"","has_lrc":false,"status":"pending"}"#.utf8)
        )
        XCTAssertEqual(asyncPending.status, .pending)
    }

    func testTrackLyricsUpdatePayloadMatchesTrackIdentity() {
        let payload = TrackLyricsUpdatePayload(
            artist: "Gracie Abrams",
            album: "Good Riddance",
            track: "Full machine",
            status: .ready,
            lyrics: "[00:10.00]Line",
            hasLRC: true
        )

        XCTAssertTrue(payload.matches(artist: " gracie abrams ", album: "Good Riddance", track: "full machine"))
        XCTAssertTrue(payload.matches(artist: "Gracie Abrams", album: nil, track: "Full machine"))
        XCTAssertFalse(payload.matches(artist: "Gracie Abrams", album: "Minor", track: "Full machine"))
        XCTAssertFalse(payload.matches(artist: "Other Artist", album: "Good Riddance", track: "Full machine"))
    }

    func testPayloadStoreAppliesWSUpdateAndMarksPendingIncomplete() async throws {
        await NowPlayingPayloadStore.shared.reset()
        let server = ServerConfig(name: "Test", host: "127.0.0.1", port: 8082)
        let pendingSnapshot = NowPlayingPayloadSnapshot(
            lyricsResponse: TrackLyricsResponse(lyrics: "", hasLRC: false, status: .pending),
            lyricLines: [],
            insightResponse: TrackInsightResponse(insights: [], recommendedInsightID: nil)
        )
        XCTAssertFalse(pendingSnapshot.isComplete)

        let payload = TrackLyricsUpdatePayload(
            artist: "Gracie Abrams",
            album: "Good Riddance",
            track: "Full machine",
            status: .ready,
            lyrics: "[00:05.00]I'm a shameless caller\n[00:15.00]I almost lost it",
            hasLRC: true
        )
        await NowPlayingPayloadStore.shared.applyLyricsUpdate(payload, for: server)

        let request = NowPlayingPayloadRequest(
            serverBaseURL: server.baseURL.absoluteString,
            artist: "Gracie Abrams",
            album: "Good Riddance",
            track: "Full machine",
            trackNumber: 3,
            discNumber: 1
        )
        let fetched = try await NowPlayingPayloadStore.shared.fetchLyricsOnly(using: server, request: request)
        XCTAssertEqual(fetched.response.status, .ready)
        XCTAssertEqual(fetched.lines.count, 2)
        XCTAssertEqual(fetched.lines[1].text, "I almost lost it")
        await NowPlayingPayloadStore.shared.reset()
    }

    func testPlayerViewModelAppliesAsyncLyricsPushAndIgnoresOtherTracks() async throws {
        await NowPlayingPayloadStore.shared.reset()
        let center = NotificationCenter()
        let viewModel = PlayerViewModel(notificationCenter: center)
        let server = ServerConfig(name: "Test", host: "127.0.0.1", port: 8082)

        // 先通过推送预热一条空白 pending 以外的普通测试：先启动播放进度并加载目标曲目上下文
        viewModel.startProgress(position: 16, positionMs: 16_000, receivedAt: Date())
        await NowPlayingPayloadStore.shared.applyLyricsUpdate(
            TrackLyricsUpdatePayload(
                artist: "Gracie Abrams",
                album: "Good Riddance",
                track: "Full machine",
                status: .ready,
                lyrics: "[00:05.00]First line",
                hasLRC: true
            ),
            for: server
        )
        // 用独立通道仅设置 activeTrackContext：先装载，再模拟收到新推送更新
        await viewModel.load(
            using: server,
            artist: "Gracie Abrams",
            album: "Good Riddance",
            track: "Full machine",
            trackNumber: 3,
            discNumber: 1
        )
        XCTAssertFalse(viewModel.isLoadingLyrics)
        XCTAssertEqual(viewModel.lyricLines.count, 1)

        // 模拟不匹配曲目的 WS 推送，不应覆盖当前歌词
        let unrelatedPayload = TrackLyricsUpdatePayload(
            artist: "Other Artist",
            album: "Other Album",
            track: "Other Track",
            status: .ready,
            lyrics: "[00:01.00]Wrong track",
            hasLRC: true
        )
        viewModel.handleLyricsUpdate(unrelatedPayload)
        XCTAssertEqual(viewModel.lyricLines.first?.text, "First line")

        // 模拟匹配当前曲目的新歌词推送，应后台解析并同步定位到第 2 行
        let updatedPayload = TrackLyricsUpdatePayload(
            artist: "Gracie Abrams",
            album: "Good Riddance",
            track: "Full machine",
            status: .ready,
            lyrics: "[00:05.00]I'm a shameless caller\n[00:15.00]I almost lost it",
            hasLRC: true
        )
        center.post(name: .trackLyricsDidUpdate, object: updatedPayload)

        let deadline = Date().addingTimeInterval(2.0)
        while Date() < deadline && viewModel.lyricLines.count < 2 {
            try? await Task.sleep(nanoseconds: 20_000_000)
        }

        XCTAssertFalse(viewModel.isLoadingLyrics)
        XCTAssertEqual(viewModel.lyricLines.count, 2)
        XCTAssertEqual(viewModel.currentLineIndex, 1)
        XCTAssertEqual(viewModel.currentLineID, viewModel.lyricLines[1].id)
        viewModel.stopProgress()
        await NowPlayingPayloadStore.shared.reset()
    }

    func testPlayerViewModelIgnoresSubThresholdHeartbeatDriftAndReanchorsOnSeek() async throws {
        let vm = PlayerViewModel()
        defer { vm.stopProgress() }

        let initialDate = Date()
        vm.startProgress(position: 10, positionMs: 10_000, receivedAt: initialDate)
        let initialAnchor = vm.lyricTimelineAnchor

        try await Task.sleep(nanoseconds: 450_000_000)

        var willChangeCount = 0
        let cancellable = vm.objectWillChange.sink { _ in
            willChangeCount += 1
        }
        defer { cancellable.cancel() }

        // 450ms 后预期时间约 10.45s，与整秒 currentTime(10.0) 相差 > 0.35s，但与真实锚点预期时间差 < 0.6s
        vm.syncProgress(position: 10, positionMs: 10_480, receivedAt: Date())
        XCTAssertEqual(willChangeCount, 0)
        XCTAssertEqual(vm.lyricTimelineAnchor, initialAnchor)

        // 模拟用户拖动进度条（偏差 > 0.6s），应立即更新锚点与当前进度
        vm.syncProgress(position: 32, positionMs: 32_500, receivedAt: Date())
        XCTAssertGreaterThan(willChangeCount, 0)
        XCTAssertNotEqual(vm.lyricTimelineAnchor, initialAnchor)
        XCTAssertEqual(vm.progressState.currentTime, 32.5, accuracy: 0.01)
    }

    func testPlaybackBarContentModelDoesNotEmitObjectWillChangeOnSameTrackProgressSync() throws {
        let model = PlaybackBarContentModel()
        defer { model.stop() }

        let firstJSON = """
        {
          "artist": "万能青年旅店",
          "album": "冀西南林路行",
          "title": "采石",
          "duration": 410,
          "position": 10,
          "position_ms": 10000
        }
        """
        let first = try JSONDecoder().decode(NowPlaying.self, from: Data(firstJSON.utf8))
        model.update(nowPlaying: first, performanceModeEnabled: false)

        var willChangeCount = 0
        let cancellable = model.objectWillChange.sink { _ in
            willChangeCount += 1
        }
        defer { cancellable.cancel() }

        // 同曲目仅推进进度位置，不应触发外层毛玻璃模型重绘
        let heartbeatJSON = """
        {
          "artist": "万能青年旅店",
          "album": "冀西南林路行",
          "title": "采石",
          "duration": 410,
          "position": 11,
          "position_ms": 11200
        }
        """
        let heartbeat = try JSONDecoder().decode(NowPlaying.self, from: Data(heartbeatJSON.utf8))
        model.update(nowPlaying: heartbeat, performanceModeEnabled: false)
        XCTAssertEqual(willChangeCount, 0)

        // 切歌时应立即触发更新
        let nextTrackJSON = """
        {
          "artist": "万能青年旅店",
          "album": "冀西南林路行",
          "title": "郊眠寺",
          "duration": 380,
          "position": 0,
          "position_ms": 0
        }
        """
        let nextTrack = try JSONDecoder().decode(NowPlaying.self, from: Data(nextTrackJSON.utf8))
        model.update(nowPlaying: nextTrack, performanceModeEnabled: false)
        XCTAssertGreaterThan(willChangeCount, 0)
    }

    func testLyricSweepLineLayoutCacheComputesSingleAndMultiLineBands() {
        let shortBands = LyricSweepLineLayoutCache.bands(
            for: "坚硬的时刻",
            fontSize: 32,
            lineSpacing: 3,
            containerWidth: 680,
            containerHeight: 42
        )
        XCTAssertEqual(shortBands.count, 1)
        XCTAssertGreaterThan(shortBands[0].width, 10)

        let multiLineText = "We were chasing silver echoes through the midnight rain"
        let firstMulti = LyricSweepLineLayoutCache.bands(
            for: multiLineText,
            fontSize: 32,
            lineSpacing: 3,
            containerWidth: 420,
            containerHeight: 88
        )
        let secondMulti = LyricSweepLineLayoutCache.bands(
            for: multiLineText,
            fontSize: 32,
            lineSpacing: 3,
            containerWidth: 420,
            containerHeight: 88
        )
        XCTAssertGreaterThan(firstMulti.count, 1)
        XCTAssertEqual(firstMulti, secondMulti)
    }

    func testPlaybackBarActivationWorksEvenWhenCachedSnapshotReceivedAtIsOld() throws {
        // 复现问题：PlaybackBarContentModel 去重冻结后，cached nowPlaying.receivedAt 会停在开播时刻；
        // 播放超过 20 秒后点击控制条仍必须能够打开正在播放页。
        let staleNowPlayingJSON = """
        {
          "artist": "We Are Various",
          "album": "Overflowing",
          "title": "Overflowing",
          "duration": 240,
          "position": 45,
          "position_ms": 45000,
          "received_at": "2020-01-01T00:00:00Z"
        }
        """
        let model = PlaybackBarContentModel()
        defer { model.stop() }
        let staleSnapshot = try JSONDecoder().decode(NowPlaying.self, from: Data(staleNowPlayingJSON.utf8))
        model.update(nowPlaying: staleSnapshot, performanceModeEnabled: false)

        // 模拟 PlaybackStore 持有最新活跃心跳，而 contentModel 保持激活态或旧快照
        XCTAssertTrue(
            PlaybackBarActivationPolicy.canExpand(
                hasActiveStoreNowPlaying: true,
                cachedNowPlayingExists: model.nowPlaying != nil,
                cachedPlaybackState: .inactive
            )
        )
        // 若当前确实无活跃播放且状态也已 inactive，则仍正确拦截
        XCTAssertFalse(
            PlaybackBarActivationPolicy.canExpand(
                hasActiveStoreNowPlaying: false,
                cachedNowPlayingExists: model.nowPlaying != nil,
                cachedPlaybackState: .inactive
            )
        )
    }

    func testPlayerViewModelPreciselyTransitionsRapidTimestampedMySQLSample() async throws {
        await NowPlayingPayloadStore.shared.reset()
        let center = NotificationCenter()
        let vm = PlayerViewModel(notificationCenter: center)
        defer { vm.stopProgress() }

        let server = ServerConfig(name: "Test", host: "127.0.0.1", port: 8082)
        // 来自 MySQL track_lyrics(id=4056, 张三弥 - Floating) 真实密集时间戳片段
        let floatingSnippet = """
        [00:53.690]It doesn't matter
        [00:55.740]I'm floating floating
        [00:55.900]Lost in this fighting
        [01:00.830]Floating I'm floating
        """
        await NowPlayingPayloadStore.shared.applyLyricsUpdate(
            TrackLyricsUpdatePayload(
                artist: "张三弥",
                album: "Floating",
                track: "Floating",
                status: .ready,
                lyrics: floatingSnippet,
                hasLRC: true
            ),
            for: server
        )
        await vm.load(using: server, artist: "张三弥", album: "Floating", track: "Floating")
        XCTAssertEqual(vm.lyricLines.count, 4)

        // 从 55.60s 起播，下一句在 55.74s（140ms 后），传统 0.35s±0.12s 轮询往往会滞后跳过 55.74s；
        // 精准预约定时器应在 ~140-200ms 内准确先切换到第 1 行，再很快切换到第 2 行。
        vm.startProgress(position: 55, positionMs: 55_600, receivedAt: Date())
        XCTAssertEqual(vm.currentLineIndex, 0)

        try await Task.sleep(nanoseconds: 230_000_000)
        XCTAssertGreaterThanOrEqual(vm.currentLineIndex ?? -1, 1)

        try await Task.sleep(nanoseconds: 250_000_000)
        XCTAssertEqual(vm.currentLineIndex, 2)
        await NowPlayingPayloadStore.shared.reset()
    }

    func testTrailingLyricsScrollDoesNotJumpOrDoubleScrollInHostScrollView() async throws {
        // 使用 MySQL 真实带时间戳样本 track_lyrics(id=4050, We Are Various - Overflowing) 闭环验证尾部滚动
        let overflowingLRC = """
        [00:42.550]Am I over my head
        [00:45.610]Is that something you said
        [00:48.660]Am I losing my breath
        [00:51.670]Going crazy
        [00:54.800]Heart's all over the place
        [00:57.910]Oh that smile on your face
        [01:00.970]Why can't I stare away
        [01:04.070]Is this magic
        [01:07.060]I can't explain
        [01:10.190]How I'm feeling
        [01:12.100]This way
        [01:13.270]Holding on to last emotions
        [01:19.390]I can't expect
        [01:22.460]That you look in
        [01:24.450]My way
        [01:25.480]In a way I'm losing senses
        [01:31.650]I don't know it's a start or the end if you ask
        [01:37.840]In a way they are the same
        [01:40.900]And I would do it again
        [01:43.990]I don't care what you say if you leave or you stay
        [01:50.110]Any case I'll admit I'm not going away
        [01:56.290]I'm flowing now falling in and out floating in slow motions
        [02:08.710]I'm flowing now falling in and out floating in slow motions
        [02:33.320]Did I drive you away
        [02:36.280]All the mess that I made
        [02:39.340]Watching you slip away
        [02:42.430]I'd rather be dead
        [02:45.550]I don't know it's a start
        [02:48.600]Or the end if you ask
        [02:51.660]In a way they are the same
        [02:54.730]And I would do it again
        [02:57.810]I don't care what you say
        [03:00.880]If you leave or you stay
        [03:03.930]Any case I'll admit I'm not going away
        [03:10.060]I'm afraid it's too late that I may've missed my train
        [03:16.220]Any day I will wait I won't lose you again
        [03:22.480]I'm flowing now falling in and out floating in slow motions
        [03:34.770]I'm flowing now falling in and out floating in slow motions
        """
        let lines = LRCParser.parseLyrics(overflowingLRC, hasLRC: true)
        XCTAssertGreaterThan(lines.count, 30)

        @MainActor
        final class HostBox: ObservableObject {
            @Published var currentIndex: Int
            @Published var anchor: LyricTimelineAnchor
            let lines: [LyricLine]

            init(lines: [LyricLine], initialIndex: Int) {
                self.lines = lines
                self.currentIndex = initialIndex
                self.anchor = LyricTimelineAnchor(
                    baseTime: lines[initialIndex].time ?? 0,
                    syncedAt: Date(),
                    isPlaying: true
                )
            }
        }

        struct HostView: View {
            @ObservedObject var box: HostBox
            var body: some View {
                NowPlayingLyricsPanel(
                    lines: box.lines,
                    currentLineID: box.lines[box.currentIndex].id,
                    highlightedIndex: box.currentIndex,
                    followMode: .constant(true),
                    style: .immersiveMain,
                    timelineAnchor: box.anchor,
                    viewportHeight: 580
                )
                .frame(width: 680, height: 580)
                .background(Color.black)
            }
        }

        let startTailIndex = lines.count - 4
        let box = HostBox(lines: lines, initialIndex: startTailIndex)
        let hostingView = NSHostingView(rootView: HostView(box: box))
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 680, height: 580),
            styleMask: [.titled],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.contentView = hostingView
        window.layoutIfNeeded()
        defer { window.orderOut(nil) }

        func findScrollView(in view: NSView) -> NSScrollView? {
            if let sv = view as? NSScrollView { return sv }
            for sub in view.subviews {
                if let found = findScrollView(in: sub) { return found }
            }
            return nil
        }

        try await Task.sleep(nanoseconds: 550_000_000)
        window.layoutIfNeeded()

        guard let scrollView = findScrollView(in: hostingView) else {
            XCTFail("未找到歌词面板底层的 NSScrollView")
            return
        }

        let initialDocHeight = scrollView.documentView?.frame.height ?? 0
        XCTAssertGreaterThan(initialDocHeight, 580)

        // 先连续从倒数第 6 行切到倒数第 3 行，验证统一字号排版下整个连续切行过程中文档总高度恒定锁死（变化 <= 1.0pt）
        for idx in max(0, lines.count - 6)..<(lines.count - 2) {
            box.currentIndex = idx
            box.anchor = LyricTimelineAnchor(
                baseTime: lines[idx].time ?? 0,
                syncedAt: Date(),
                isPlaying: true
            )
            try await Task.sleep(nanoseconds: 80_000_000)
            window.layoutIfNeeded()
            let currentDocHeight = scrollView.documentView?.frame.height ?? 0
            XCTAssertEqual(currentDocHeight, initialDocHeight, accuracy: 1.0, "切行过程出现行高变化引发二次滚动")
        }

        // 依次切入倒数第 2 行（含 12.29s 长间奏窗口）和最后 1 行，采样滚动位置和文档高度变化
        let penultIndex = lines.count - 2
        box.currentIndex = penultIndex
        box.anchor = LyricTimelineAnchor(
            baseTime: (lines[penultIndex].time ?? 0) + 0.1,
            syncedAt: Date(),
            isPlaying: true
        )

        var sampledDocHeights: [CGFloat] = []
        var sampledOffsets: [CGFloat] = []
        for _ in 0..<18 {
            try await Task.sleep(nanoseconds: 50_000_000)
            window.layoutIfNeeded()
            let h = scrollView.documentView?.frame.height ?? 0
            XCTAssertEqual(h, initialDocHeight, accuracy: 1.0, "倒数第 2 行切入期间文档高度发生跳变")
            sampledDocHeights.append(h)
            sampledOffsets.append(scrollView.contentView.bounds.origin.y)
        }

        // 模拟整句进入到后半程间奏窗口（触发 TrailingInterludeContainer 显影），文档高度不应突增撑高
        box.anchor = LyricTimelineAnchor(
            baseTime: (lines[penultIndex].time ?? 0) + 7.5,
            syncedAt: Date(),
            isPlaying: true
        )
        try await Task.sleep(nanoseconds: 200_000_000)
        window.layoutIfNeeded()
        let postInterludeDocHeight = scrollView.documentView?.frame.height ?? 0
        let postInterludeOffsetY = scrollView.contentView.bounds.origin.y

        if let settledOffsetY = sampledOffsets.last {
            XCTAssertEqual(postInterludeDocHeight, sampledDocHeights.last ?? postInterludeDocHeight, accuracy: 2.0)
            XCTAssertEqual(postInterludeOffsetY, settledOffsetY, accuracy: 2.0)
        }

        // 验证切入倒数第 2 行过程中的滚动采样满足单向趋势且无二次起跳
        if let firstY = sampledOffsets.first, let lastY = sampledOffsets.last {
            let delta = lastY - firstY
            if abs(delta) > 2.0 {
                let sign: CGFloat = delta > 0 ? 1 : -1
                for i in 1..<sampledOffsets.count {
                    let step = (sampledOffsets[i] - sampledOffsets[i - 1]) * sign
                    XCTAssertGreaterThanOrEqual(step, -2.5, "尾部滚动途中出现明显反向回跳: \(sampledOffsets)")
                }
                // 确认一旦连续停稳（连续 2 次变化 < 0.5pt），后续不再发生二次大步跳跃
                var settledIndex: Int?
                for i in 2..<sampledOffsets.count {
                    if abs(sampledOffsets[i] - sampledOffsets[i - 1]) < 0.5 &&
                       abs(sampledOffsets[i - 1] - sampledOffsets[i - 2]) < 0.5 &&
                       abs(sampledOffsets[i] - firstY) > 4.0 {
                        settledIndex = i
                        break
                    }
                }
                if let settledIndex {
                    for j in settledIndex..<sampledOffsets.count {
                        XCTAssertLessThanOrEqual(
                            abs(sampledOffsets[j] - sampledOffsets[settledIndex]),
                            1.5,
                            "尾部歌词停稳后再次发生二次滚动: \(sampledOffsets)"
                        )
                    }
                }
            }
        }

        // 切入最后一行，验证尾部仍有足够 bottomPadding 使其能顺利滚动，不会撞底回弹
        let lastIndex = lines.count - 1
        let preLastOffsetY = scrollView.contentView.bounds.origin.y
        box.currentIndex = lastIndex
        box.anchor = LyricTimelineAnchor(
            baseTime: lines[lastIndex].time ?? 0,
            syncedAt: Date(),
            isPlaying: true
        )
        try await Task.sleep(nanoseconds: 700_000_000)
        window.layoutIfNeeded()
        let finalOffsetY = scrollView.contentView.bounds.origin.y
        let finalDocHeight = scrollView.documentView?.frame.height ?? 0
        XCTAssertEqual(finalDocHeight, initialDocHeight, accuracy: 1.0)
        XCTAssertNotEqual(finalOffsetY, preLastOffsetY, accuracy: 1.0)
    }

    func testPlayerViewModelDoesNotBounceBackLineOnDelayedWSHeartbeat() async throws {
        await NowPlayingPayloadStore.shared.reset()
        let center = NotificationCenter()
        let vm = PlayerViewModel(notificationCenter: center)
        defer { vm.stopProgress() }

        let server = ServerConfig(name: "Test", host: "127.0.0.1", port: 8082)
        // 来自 MySQL track_lyrics(id=4056, 张三弥 - Floating) 密集时间戳片段
        let floatingSnippet = """
        [00:53.690]It doesn't matter
        [00:55.740]I'm floating floating
        [00:55.900]Lost in this fighting
        [01:00.830]Floating I'm floating
        """
        await NowPlayingPayloadStore.shared.applyLyricsUpdate(
            TrackLyricsUpdatePayload(
                artist: "张三弥",
                album: "Floating",
                track: "Floating",
                status: .ready,
                lyrics: floatingSnippet,
                hasLRC: true
            ),
            for: server
        )
        await vm.load(using: server, artist: "张三弥", album: "Floating", track: "Floating")

        // 从 55.66s 起播，等待切入第 1 行 (55.74s)
        vm.startProgress(position: 55, positionMs: 55_660, receivedAt: Date())
        try await Task.sleep(nanoseconds: 140_000_000)
        XCTAssertGreaterThanOrEqual(vm.currentLineIndex ?? -1, 1)
        let lockedIndex = vm.currentLineIndex ?? 1

        // 模拟收到带 250ms 与 700ms 延迟的后端 WS 心跳（时间略早于 55.74s）：绝不允许把高亮行拉回第 0 行
        vm.syncProgress(position: 55, positionMs: 55_550, receivedAt: Date())
        XCTAssertGreaterThanOrEqual(vm.currentLineIndex ?? -1, lockedIndex)

        vm.syncProgress(position: 55, positionMs: 55_100, receivedAt: Date())
        XCTAssertGreaterThanOrEqual(vm.currentLineIndex ?? -1, lockedIndex)

        // 只有真正的向后拖动 Seek（>= 1.5s）才允许回退到第 0 行
        vm.syncProgress(position: 53, positionMs: 53_800, receivedAt: Date())
        XCTAssertEqual(vm.currentLineIndex, 0)
        await NowPlayingPayloadStore.shared.reset()
    }
}
