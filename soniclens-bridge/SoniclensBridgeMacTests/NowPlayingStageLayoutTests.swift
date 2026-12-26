import XCTest
@testable import SoniclensBridgeMac

final class NowPlayingStageLayoutTests: XCTestCase {
    func testCompactWindowUsesCompactDualMode() {
        let metrics = MacNowPlayingLayoutMetrics.resolve(
            canvasSize: CGSize(width: 1240, height: 820),
            isWindowFullscreen: false,
            hasLyrics: true,
            hasInsights: true,
            isInsightPaneExpanded: true
        )

        XCTAssertEqual(metrics.stageMode, .compactDual)
        XCTAssertNil(metrics.rightColumnWidth)
        XCTAssertNil(metrics.preferredStageMaxHeight)
        XCTAssertFalse(metrics.hidesLeadingTitle)
        XCTAssertFalse(metrics.allowsQuietChrome)
        XCTAssertGreaterThanOrEqual(metrics.artworkSize, 270)
        XCTAssertLessThanOrEqual(metrics.artworkSize, 350)
        XCTAssertEqual(metrics.lyricsStyle, .immersiveMain)
    }

    func testFullscreenWithoutInsightExpandsIntoWideTheaterDual() throws {
        let metrics = MacNowPlayingLayoutMetrics.resolve(
            canvasSize: CGSize(width: 1728, height: 1117),
            isWindowFullscreen: true,
            hasLyrics: true,
            hasInsights: false,
            isInsightPaneExpanded: false
        )

        XCTAssertEqual(metrics.stageMode, .wideTheaterDual)
        XCTAssertNil(metrics.rightColumnWidth)
        let preferredHeight = try XCTUnwrap(metrics.preferredStageMaxHeight)
        XCTAssertGreaterThanOrEqual(preferredHeight, 660)
        XCTAssertLessThanOrEqual(preferredHeight, 920)
        XCTAssertGreaterThan(metrics.contentMaxWidth, 1240)
        XCTAssertGreaterThanOrEqual(metrics.artworkSize, 360)
        XCTAssertLessThanOrEqual(metrics.artworkSize, 460)
        XCTAssertTrue(metrics.hidesLeadingTitle)
        XCTAssertTrue(metrics.allowsQuietChrome)
        XCTAssertEqual(metrics.lyricsStyle, .immersiveTheater)
    }

    func testFullscreenWithLyricsAndInsightExpandsIntoWideTheaterTriple() throws {
        let metrics = MacNowPlayingLayoutMetrics.resolve(
            canvasSize: CGSize(width: 1728, height: 1117),
            isWindowFullscreen: true,
            hasLyrics: true,
            hasInsights: true,
            isInsightPaneExpanded: true
        )

        XCTAssertEqual(metrics.stageMode, .wideTheaterTriple)
        let rightWidth = try XCTUnwrap(metrics.rightColumnWidth)
        XCTAssertGreaterThanOrEqual(rightWidth, 380)
        XCTAssertGreaterThanOrEqual(metrics.leftColumnWidth, 310)
        let centerBudget = metrics.availableContentWidth - metrics.leftColumnWidth - rightWidth - metrics.columnSpacing * 2
        XCTAssertGreaterThanOrEqual(centerBudget, 420)
        XCTAssertTrue(metrics.hidesLeadingTitle)
        XCTAssertTrue(metrics.allowsQuietChrome)
        XCTAssertEqual(metrics.lyricsStyle, .immersiveMain)
    }

    func testFullscreenWithoutLyricsWithInsightSwitchesToWideInsightFocus() {
        let metrics = MacNowPlayingLayoutMetrics.resolve(
            canvasSize: CGSize(width: 1728, height: 1117),
            isWindowFullscreen: true,
            hasLyrics: false,
            hasInsights: true,
            isInsightPaneExpanded: true
        )

        XCTAssertEqual(metrics.stageMode, .wideInsightFocus)
        XCTAssertNil(metrics.rightColumnWidth)
        XCTAssertGreaterThanOrEqual(metrics.primaryMaxReadableWidth, 720)
        XCTAssertGreaterThanOrEqual(metrics.artworkSize, 360)
    }

    func testUltrawideClampsMaxCanvasWidthAndPreservesQuietChromeOnlyInFullscreen() throws {
        let fullscreenMetrics = MacNowPlayingLayoutMetrics.resolve(
            canvasSize: CGSize(width: 2560, height: 1440),
            isWindowFullscreen: true,
            hasLyrics: true,
            hasInsights: true,
            isInsightPaneExpanded: true
        )
        XCTAssertEqual(fullscreenMetrics.stageMode, .wideTheaterTriple)
        XCTAssertLessThanOrEqual(fullscreenMetrics.contentMaxWidth, 2080)
        XCTAssertGreaterThan(fullscreenMetrics.contentMaxWidth, 1800)
        XCTAssertNotNil(fullscreenMetrics.rightColumnWidth)
        XCTAssertTrue(fullscreenMetrics.allowsQuietChrome)

        let windowedWideMetrics = MacNowPlayingLayoutMetrics.resolve(
            canvasSize: CGSize(width: 1600, height: 960),
            isWindowFullscreen: false,
            hasLyrics: true,
            hasInsights: true,
            isInsightPaneExpanded: false
        )
        XCTAssertEqual(windowedWideMetrics.stageMode, .wideTheaterDual)
        XCTAssertTrue(windowedWideMetrics.hidesLeadingTitle)
        XCTAssertFalse(windowedWideMetrics.allowsQuietChrome)
    }

    func testInsightTaggedContentParserCacheConsistency() throws {
        let plainText = "纯粹无标签文本段落\\n支持多行换行显示。"
        XCTAssertNil(InsightTaggedContentParser.parse(plainText))
        XCTAssertNil(InsightTaggedContentParser.parse(plainText))

        let taggedText = """
        <original>The wall on which the prophets wrote</original>
        <translation>先知曾刻下预言的高墙</translation>
        <explain>以宏大隐喻揭示危机感。</explain>
        """
        let first = try XCTUnwrap(InsightTaggedContentParser.parse(taggedText))
        let second = try XCTUnwrap(InsightTaggedContentParser.parse(taggedText))
        XCTAssertEqual(first.count, 2)
        XCTAssertEqual(second.count, 2)

        if case let .rows(rowsFirst) = first[0], case let .rows(rowsSecond) = second[0] {
            XCTAssertEqual(rowsFirst, rowsSecond)
            XCTAssertEqual(rowsFirst.first?.original, "The wall on which the prophets wrote")
            XCTAssertEqual(rowsFirst.first?.translation, "先知曾刻下预言的高墙")
        } else {
            XCTFail("首段应为双语对照行")
        }

        if case let .explain(explainFirst) = first[1], case let .explain(explainSecond) = second[1] {
            XCTAssertEqual(explainFirst, explainSecond)
            XCTAssertEqual(explainFirst, "以宏大隐喻揭示危机感。")
        } else {
            XCTFail("次段应为解析说明")
        }
    }

    func testNowPlayingPayloadStoreUpdateCachedInsightsOverridesEmptyCache() async throws {
        await NowPlayingPayloadStore.shared.reset()
        let server = ServerConfig(name: "Test", host: "127.0.0.1", port: 8082)
        let request = NowPlayingPayloadRequest(
            serverBaseURL: server.baseURL.absoluteString,
            artist: "周杰伦",
            album: "七里香",
            track: "七里香",
            trackNumber: 2,
            discNumber: 1
        )

        await NowPlayingPayloadStore.shared.applyLyricsUpdate(
            TrackLyricsUpdatePayload(
                artist: "周杰伦",
                album: "七里香",
                track: "七里香",
                status: .ready,
                lyrics: "[00:10.000]窗外的麻雀在电线杆上多嘴",
                hasLRC: true
            ),
            for: server
        )

        let emptyInsightResp = TrackInsightResponse(insights: [], recommendedInsightID: nil)
        await NowPlayingPayloadStore.shared.updateCachedInsights(for: request, response: emptyInsightResp)

        let initialSnapshot = await NowPlayingPayloadStore.shared.snapshot(using: server, request: request)
        XCTAssertEqual(initialSnapshot?.insightResponse?.insights.count, 0)

        let insightJSON = """
        {
          "id": 9101,
          "artist": "周杰伦",
          "album": "七里香",
          "track": "七里香",
          "analysis_summary": "盛夏田园抒情诗。",
          "llm_provider": "Gemini",
          "created_at": "2026-12-02",
          "total_score": 90
        }
        """
        let generatedInsight = try JSONDecoder().decode(Insight.self, from: Data(insightJSON.utf8))
        let updatedResp = TrackInsightResponse(insights: [generatedInsight], recommendedInsightID: 9101)
        await NowPlayingPayloadStore.shared.updateCachedInsights(for: request, response: updatedResp)

        let refreshedSnapshot = await NowPlayingPayloadStore.shared.snapshot(using: server, request: request)
        XCTAssertEqual(refreshedSnapshot?.insightResponse?.insights.map(\.id), [9101])
        await NowPlayingPayloadStore.shared.reset()
    }

    @MainActor
    func testPlayerViewModelInsightJobIsolationAndReset() async throws {
        let vm = PlayerViewModel(notificationCenter: NotificationCenter())
        let coordinator = InsightAnalysisCoordinator()
        let server = ServerConfig(name: "Test", host: "127.0.0.1", port: 8082)
        let currentNowPlaying = NowPlaying(
            artist: "周杰伦",
            album: "七里香",
            track: "七里香",
            duration: 299,
            position: 30,
            positionMs: 30_000,
            sampleRate: 48_000,
            artwork: nil,
            isAppleMusicFav: nil,
            isLastFmFav: nil,
            appleMusicState: nil,
            lastfmState: nil,
            favoriteState: nil,
            trackNumber: 2,
            discNumber: 1
        )

        let otherJobJSON = """
        {
          "id": "job-other-1",
          "analysis_target_type": "track",
          "artist": "万能青年旅店",
          "album": "冀西南林路行",
          "track": "河北墨麒麟",
          "track_number": 7,
          "disc_number": 1,
          "provider": "openai",
          "model": "gpt-5",
          "status": "running",
          "result_available": false
        }
        """
        let otherJob = try JSONDecoder().decode(InsightAnalysisJob.self, from: Data(otherJobJSON.utf8))
        await vm.syncInsightJob(otherJob, using: server, nowPlaying: currentNowPlaying, coordinator: coordinator)
        XCTAssertEqual(vm.insightGenerationState, .idle)
        XCTAssertNil(vm.generationStatusMessage)

        let queuedJobJSON = """
        {
          "id": "job-match-1",
          "analysis_target_type": "track",
          "artist": "周杰伦",
          "album": "七里香",
          "track": "七里香",
          "track_number": 2,
          "disc_number": 1,
          "provider": "gemini",
          "model": "gemini-2.5-pro",
          "provider_display_name": "Gemini",
          "model_display_name": "Gemini 2.5 Pro",
          "status": "queued",
          "result_available": false
        }
        """
        let queuedJob = try JSONDecoder().decode(InsightAnalysisJob.self, from: Data(queuedJobJSON.utf8))
        await vm.syncInsightJob(queuedJob, using: server, nowPlaying: currentNowPlaying, coordinator: coordinator)
        XCTAssertEqual(vm.insightGenerationState, .generating)
        XCTAssertEqual(vm.activeInsightModelLabel, "Gemini · Gemini 2.5 Pro")
        XCTAssertFalse(vm.generationStatusMessage?.contains("灵动岛") ?? true)

        let failedJobJSON = """
        {
          "id": "job-match-1",
          "analysis_target_type": "track",
          "artist": "周杰伦",
          "album": "七里香",
          "track": "七里香",
          "track_number": 2,
          "disc_number": 1,
          "provider": "gemini",
          "model": "gemini-2.5-pro",
          "status": "failed",
          "result_available": false,
          "error_message": "模型额度不足"
        }
        """
        let failedJob = try JSONDecoder().decode(InsightAnalysisJob.self, from: Data(failedJobJSON.utf8))
        await vm.syncInsightJob(failedJob, using: server, nowPlaying: currentNowPlaying, coordinator: coordinator)
        XCTAssertEqual(vm.insightGenerationState, .error)
        XCTAssertEqual(vm.generationStatusMessage, "模型额度不足")

        vm.resetPayload()
        XCTAssertEqual(vm.insightGenerationState, .idle)
        XCTAssertNil(vm.generationStatusMessage)
        XCTAssertNil(vm.activeInsightModelLabel)
        XCTAssertFalse(vm.isModelPickerPresented)
    }

    @MainActor
    func testInsightModelSelectionStorePreferredPersistence() throws {
        let suiteName = "soniclens.tests.insight_model_selection.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
        defer { defaults.removePersistentDomain(forName: suiteName) }

        let store = InsightModelSelectionStore(userDefaults: defaults)
        let server = ServerConfig(name: "Test", host: "127.0.0.1", port: 8082)
        let platformsJSON = """
        [
          {"id": "openai", "display_name": "OpenAI", "default_model": "gpt-5"},
          {"id": "gemini", "display_name": "Gemini", "default_model": "gemini-2.5-pro"}
        ]
        """
        let modelsJSON = """
        [
          {"id": "gemini-2.5-flash", "display_name": "Flash", "is_default": false},
          {"id": "gemini-2.5-pro", "display_name": "Pro", "is_default": true}
        ]
        """
        let platforms = try JSONDecoder().decode([AIPlatformOption].self, from: Data(platformsJSON.utf8))
        let models = try JSONDecoder().decode([AIModelOption].self, from: Data(modelsJSON.utf8))

        XCTAssertEqual(store.resolvePreferredPlatform(using: server, platforms: platforms), "openai")
        store.savePreferredSelections(platformID: "gemini", modelID: "gemini-2.5-flash", for: server)
        XCTAssertEqual(store.resolvePreferredPlatform(using: server, platforms: platforms), "gemini")
        XCTAssertEqual(
            store.resolvePreferredModel(using: server, platformID: "gemini", platforms: platforms, models: models),
            "gemini-2.5-flash"
        )
    }

    @MainActor
    func testInsightJobMultiStepProgressDecodingAndMonotonicMerge() async throws {
        let legacyJSON = """
        {
          "id": "job-legacy-1",
          "analysis_target_type": "track",
          "artist": "周杰伦",
          "album": "七里香",
          "track": "七里香",
          "provider": "gemini",
          "model": "gemini-2.5-pro",
          "status": "running",
          "result_available": false
        }
        """
        let legacyJob = try JSONDecoder().decode(InsightAnalysisJob.self, from: Data(legacyJSON.utf8))
        XCTAssertFalse(legacyJob.progressSummary.hasStructuredProgress)
        XCTAssertEqual(legacyJob.progressSummary.percent, 0)
        XCTAssertNil(legacyJob.progressSummary.stepRatioText)

        let stepJSON = """
        {
          "id": "job-multi-1",
          "analysis_target_type": "track",
          "artist": "周杰伦",
          "album": "七里香",
          "track": "七里香",
          "track_number": 2,
          "disc_number": 1,
          "provider": "gemini",
          "model": "gemini-4-hydrogen",
          "provider_display_name": "Gemini",
          "model_display_name": "Gemini 4 Hydrogen",
          "status": "running",
          "result_available": false,
          "current_step_code": "step2_appreciation",
          "current_step": "分段赏析解读",
          "current_step_index": 3,
          "total_steps": 5,
          "progress": 47,
          "steps": [
            {"index": 1, "code": "prepare_track", "label": "准备曲目与歌词", "status": "completed", "duration_ms": 1200},
            {"index": 2, "code": "step1_translation", "label": "歌词翻译与整理", "status": "skipped", "note": "纯中文歌词"},
            {"index": 3, "code": "step2_appreciation", "label": "分段赏析解读", "status": "running", "attempt": 1},
            {"index": 4, "code": "step3_deep_analysis", "label": "深度综合与元数据", "status": "pending"},
            {"index": 5, "code": "persist_result", "label": "保存解析结果", "status": "pending"}
          ]
        }
        """
        let stepJob = try JSONDecoder().decode(InsightAnalysisJob.self, from: Data(stepJSON.utf8))
        XCTAssertTrue(stepJob.progressSummary.hasStructuredProgress)
        XCTAssertEqual(stepJob.progressSummary.percent, 47)
        XCTAssertEqual(stepJob.progressSummary.stepRatioText, "3/5")
        XCTAssertEqual(stepJob.progressSummary.remainingSteps, 3)
        XCTAssertEqual(stepJob.progressSummary.remainingText, "还剩 3 步")
        XCTAssertEqual(stepJob.progressSummary.steps.count, 5)
        XCTAssertEqual(stepJob.progressSummary.steps[0].formattedDuration, "1.2s")

        // 单调保护：迟到的低进度快照不应覆盖高进度
        let staleLowerJSON = """
        {
          "id": "job-multi-1",
          "analysis_target_type": "track",
          "artist": "周杰伦",
          "album": "七里香",
          "track": "七里香",
          "provider": "gemini",
          "model": "gemini-4-hydrogen",
          "status": "running",
          "result_available": false,
          "current_step": "准备曲目与歌词",
          "current_step_index": 1,
          "total_steps": 5,
          "progress": 7
        }
        """
        let staleLowerJob = try JSONDecoder().decode(InsightAnalysisJob.self, from: Data(staleLowerJSON.utf8))
        let merged = staleLowerJob.merged(withPrevious: stepJob)
        XCTAssertEqual(merged.progress, 47)
        XCTAssertEqual(merged.steps?.count, 5)
        XCTAssertEqual(merged.currentStep, "分段赏析解读")

        // PlayerViewModel 同步展示实时步数文案
        let server = ServerConfig(name: "Test", host: "127.0.0.1", port: 8082)
        let coordinator = InsightAnalysisCoordinator()
        let vm = PlayerViewModel()
        let nowPlaying = NowPlaying(
            artist: "周杰伦",
            album: "七里香",
            albumSubtitle: nil,
            track: "七里香",
            duration: 299,
            position: 30,
            positionMs: 30_000,
            sampleRate: nil,
            artwork: nil,
            isAppleMusicFav: true,
            isLastFmFav: true,
            appleMusicState: .favorited,
            lastfmState: .favorited,
            favoriteState: .favorited,
            trackNumber: 2,
            discNumber: 1
        )
        await vm.syncInsightJob(stepJob, using: server, nowPlaying: nowPlaying, coordinator: coordinator)
        XCTAssertEqual(vm.activeInsightJob?.id, "job-multi-1")
        XCTAssertEqual(vm.insightGenerationState, .generating)
        XCTAssertEqual(vm.generationStatusMessage, "第 3/5 步 · 分段赏析解读 · 还剩 3 步")
        XCTAssertFalse(vm.generationStatusMessage?.contains("灵动岛") ?? true)
    }
}

final class NowPlayingStopMessageTests: XCTestCase {
    @MainActor
    func testStopWithEmptyFavoriteStatesClearsPausedPlayback() async {
        let server = ServerConfig(name: "测试服务端", host: "127.0.0.1", port: 8082)
        let service = NowPlayingService(server: server)
        let store = PlaybackStore()
        service.onUpdate = { store.update(nowPlaying: $0, source: $1) }

        service.handle(.string(#"{"type":"paused","source":"Apple Music","data":{"artist":"测试艺人","title":"测试曲目"}}"#))
        XCTAssertEqual(store.nowPlaying?.track, "测试曲目")
        XCTAssertTrue(store.isPaused)
        XCTAssertTrue(store.hasActiveNowPlaying)

        service.handle(.string(#"{"type":"stop","source":"Apple Music","data":{"artist":"","title":"","apple_music_state":"","lastfm_state":"","favorite_state":""}}"#))
        XCTAssertNil(store.nowPlaying)
        XCTAssertNil(store.nowPlayingSource)
        XCTAssertFalse(store.hasActiveNowPlaying)

        // 无曲目数据的暂停帧不能再从缓存恢复已经停止的曲目或来源。
        service.handle(.string(#"{"type":"paused"}"#))
        XCTAssertNil(store.nowPlaying)
        XCTAssertNil(store.nowPlayingSource)
    }
}
