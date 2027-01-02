import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class InsightJobProgressSnapshotTests: XCTestCase {
    func testImmersiveWideMultiStepProgressCard() throws {
        let job = Self.makeTrackMultiStepJob()
        let canvas = ZStack {
            LinearGradient(
                colors: [
                    Color(red: 0.08, green: 0.11, blue: 0.17),
                    Color(red: 0.05, green: 0.07, blue: 0.12),
                ],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
            InsightJobProgressCardView(job: job, style: .immersiveDark, compact: false)
                .padding(24)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "insight_progress_immersive_wide.png",
            size: CGSize(width: 520, height: 390),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testImmersiveInlineCompactProgressStrip() throws {
        let job = Self.makeTrackMultiStepJob()
        let canvas = ZStack {
            Color(red: 0.07, green: 0.09, blue: 0.14)
            VStack(alignment: .leading, spacing: 10) {
                Text("正在重新生成新版本")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.white.opacity(0.65))
                InsightJobCompactProgressStrip(job: job, style: .immersiveDark)
            }
            .padding(20)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "insight_progress_immersive_inline.png",
            size: CGSize(width: 480, height: 120),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testDetailStandardDarkLongModelAndNote() throws {
        let job = InsightAnalysisJob(
            id: "job-snap-detail-dark",
            targetType: .track,
            artist: "Don McLean",
            album: "American Pie",
            track: "American Pie",
            trackNumber: 1,
            discNumber: 1,
            provider: "omlx",
            model: "qwen3-next-80b-a3b-thinking-mlx-6bit-long-identifier",
            providerDisplayName: "OMLX Local Inference Cluster",
            modelDisplayName: "Qwen3-Next-80B-Thinking-6bit-Long-Display-Name",
            phase: .running,
            currentStepCode: "step2_appreciation",
            currentStep: "分段赏析解读（第 1 次重试中）",
            currentStepIndex: 3,
            totalSteps: 5,
            progress: 47,
            steps: Self.makeTrackMultiStepJob().steps
        )
        let canvas = ZStack {
            Color(nsColor: .windowBackgroundColor)
            InsightJobProgressCardView(job: job, style: .standard, compact: false)
                .padding(20)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "insight_progress_detail_dark.png",
            size: CGSize(width: 520, height: 390),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testDetailStandardLightAlbumFailureState() throws {
        let job = InsightAnalysisJob(
            id: "job-snap-album-light",
            targetType: .album,
            albumID: 4784,
            artist: "白象",
            album: "如意里",
            track: "",
            provider: "gemini",
            model: "gemini-4-neon",
            providerDisplayName: "Gemini",
            modelDisplayName: "Gemini 4 Neon",
            phase: .failed,
            currentStepCode: "album_synthesis",
            currentStep: "AI 整专脉络与美学综合失败",
            currentStepIndex: 2,
            totalSteps: 3,
            progress: 45,
            steps: [
                InsightAnalysisJobStep(
                    index: 1,
                    code: "aggregate_album",
                    label: "聚合曲目音眸上下文",
                    status: .completed,
                    note: "已聚合 12/12 首曲目音眸",
                    durationMs: 184
                ),
                InsightAnalysisJobStep(
                    index: 2,
                    code: "album_synthesis",
                    label: "AI 整专脉络与美学综合",
                    status: .failed,
                    note: "Upstream gateway timeout after 30s",
                    attempt: 2,
                    durationMs: 30120
                ),
                InsightAnalysisJobStep(
                    index: 3,
                    code: "persist_result",
                    label: "保存解析结果",
                    status: .pending
                )
            ],
            errorMessage: "模型请求超时（Upstream gateway timeout after 30s），请稍后重试。"
        )
        let canvas = ZStack {
            Color(nsColor: .windowBackgroundColor)
            InsightJobProgressCardView(job: job, style: .standard, compact: true)
                .padding(20)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "insight_progress_detail_light.png",
            size: CGSize(width: 460, height: 340),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testDetailStandardLightRunningState() throws {
        let job = Self.makeTrackMultiStepJob()
        let canvas = ZStack {
            SonicTheme.background
            InsightJobProgressCardView(job: job, style: .standard, compact: false)
                .padding(20)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "insight_progress_detail_running_light.png",
            size: CGSize(width: 520, height: 390),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testInsightModelPickerLightAndDarkSnapshots() throws {
        let platforms = [
            AIPlatformOption(id: "gemini", displayName: "Gemini", defaultModel: "gemini-2.5-pro"),
            AIPlatformOption(id: "omlx", displayName: "OMLX Local", defaultModel: "qwen3-next"),
            AIPlatformOption(id: "openai", displayName: "OpenAI", defaultModel: "gpt-4o")
        ]
        let models = [
            AIModelOption(id: "gemini-2.5-pro", displayName: "Gemini 2.5 Pro", isDefault: true),
            AIModelOption(id: "gemini-2.5-flash", displayName: "Gemini 2.5 Flash", isDefault: false)
        ]

        let canvas = ZStack {
            SonicTheme.contentSurface
            InsightModelPickerContent(
                subjectLabel: "专辑",
                selectedAIPlatform: .constant("gemini"),
                selectedAIModel: .constant("gemini-2.5-pro"),
                availableAIPlatforms: platforms,
                availableAIModels: models,
                isConfirmDisabled: false,
                onCancel: {},
                onConfirm: {}
            )
            .padding(24)
        }

        let lightURL = try SnapshotRenderer.render(
            canvas,
            named: "insight_model_picker_light.png",
            size: CGSize(width: 460, height: 320),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: lightURL.path))

        let darkURL = try SnapshotRenderer.render(
            canvas,
            named: "insight_model_picker_dark.png",
            size: CGSize(width: 460, height: 320),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: darkURL.path))
    }

    private static func makeTrackMultiStepJob() -> InsightAnalysisJob {
        InsightAnalysisJob(
            id: "job-snap-track",
            targetType: .track,
            artist: "白象",
            album: "如意里",
            track: "洞",
            trackNumber: 12,
            discNumber: 1,
            provider: "gemini",
            model: "gemini-4-hydrogen",
            providerDisplayName: "Gemini",
            modelDisplayName: "Gemini 4 Hydrogen",
            phase: .running,
            currentStepCode: "step2_appreciation",
            currentStep: "分段赏析解读（第 1 次重试中）",
            currentStepIndex: 3,
            totalSteps: 5,
            progress: 47,
            steps: [
                InsightAnalysisJobStep(
                    index: 1,
                    code: "prepare_track",
                    label: "准备曲目与歌词",
                    status: .completed,
                    durationMs: 1420
                ),
                InsightAnalysisJobStep(
                    index: 2,
                    code: "step1_translation",
                    label: "歌词翻译与整理",
                    status: .skipped,
                    note: "纯中文歌词，本地格式化完成",
                    durationMs: 8
                ),
                InsightAnalysisJobStep(
                    index: 3,
                    code: "step2_appreciation",
                    label: "分段赏析解读",
                    status: .running,
                    note: "第 1 次重试中",
                    attempt: 1
                ),
                InsightAnalysisJobStep(
                    index: 4,
                    code: "step3_deep_analysis",
                    label: "深度综合与元数据",
                    status: .pending
                ),
                InsightAnalysisJobStep(
                    index: 5,
                    code: "persist_result",
                    label: "保存解析结果",
                    status: .pending
                )
            ]
        )
    }

    @MainActor
    func testTrackJobMatchesNormalizedIdentityAndCoordinatorAdoptsNewJobAfterTerminal() async {
        let zeroNumberJob = InsightAnalysisJob(
            id: "job-zero-track-number",
            targetType: .track,
            artist: "声音玩具",
            album: "劳动之余",
            track: "你的城市",
            trackNumber: 0,
            discNumber: 0,
            provider: "gemini",
            model: "models/gemini-4-hydrogen",
            phase: .running
        )
        let nilTrack = Track(
            id: 225,
            artist: "声音玩具",
            album: "劳动之余",
            track: "你的城市",
            playCount: 18,
            trackNumber: nil,
            discNumber: nil,
            duration: nil
        )
        let libraryTrack = Track(
            id: 225,
            artist: "声音玩具",
            album: "劳动之余 - EP",
            track: "你的城市",
            playCount: 18,
            trackNumber: 2,
            discNumber: 1,
            duration: nil
        )
        XCTAssertTrue(zeroNumberJob.matches(track: nilTrack))
        XCTAssertTrue(zeroNumberJob.matches(track: libraryTrack))

        let specificJob = InsightAnalysisJob(
            id: "job-specific-track-number",
            targetType: .track,
            artist: "声音玩具",
            album: "劳动之余",
            track: "你的城市",
            trackNumber: 2,
            discNumber: 1,
            provider: "gemini",
            model: "models/gemini-4-hydrogen",
            phase: .running
        )
        let mismatchedTrack = Track(
            id: 226,
            artist: "声音玩具",
            album: "劳动之余",
            track: "你的城市",
            playCount: 1,
            trackNumber: 3,
            discNumber: 1,
            duration: nil
        )
        XCTAssertFalse(specificJob.matches(track: mismatchedTrack))

        let suiteName = "InsightJobProgressSnapshotTests.\(UUID().uuidString)"
        let testDefaults = UserDefaults(suiteName: suiteName)!
        addTeardownBlock {
            testDefaults.removePersistentDomain(forName: suiteName)
        }
        let coordinator = InsightAnalysisCoordinator(userDefaults: testDefaults)
        let oldCompletedJob = InsightAnalysisJob(
            id: "job-old-completed",
            targetType: .track,
            artist: "声音玩具",
            album: "劳动之余",
            track: "你的城市",
            trackNumber: 0,
            discNumber: 0,
            provider: "doubao",
            model: "doubao-seed",
            phase: .completed
        )
        coordinator.handleWebSocketJobUpdate(oldCompletedJob, using: nil)
        coordinator.handleWebSocketJobUpdate(zeroNumberJob, using: nil)
        XCTAssertEqual(coordinator.activeJob?.id, zeroNumberJob.id)
        XCTAssertEqual(coordinator.activeJob?.phase, .running)
    }

    @MainActor
    func testClearTerminalJobIfMatching() {
        let suiteName = "InsightJobProgressSnapshotTests.clear.\(UUID().uuidString)"
        let testDefaults = UserDefaults(suiteName: suiteName)!
        addTeardownBlock {
            testDefaults.removePersistentDomain(forName: suiteName)
        }
        let coordinator = InsightAnalysisCoordinator(userDefaults: testDefaults)

        // 1. 失败的专辑任务：不匹配时不清空，匹配时清空
        let failedAlbumJob = InsightAnalysisJob(
            id: "job-album-failed",
            targetType: .album,
            albumID: 1001,
            artist: "腰",
            album: "24'相见恨晚",
            track: "",
            provider: "omlx",
            model: "Qwen4-35B",
            phase: .failed,
            errorMessage: "save failed"
        )
        coordinator.handleWebSocketJobUpdate(failedAlbumJob, using: nil)
        coordinator.clearTerminalJobIfMatching(albumID: 2002)
        XCTAssertEqual(coordinator.activeJob?.id, failedAlbumJob.id)

        coordinator.clearTerminalJobIfMatching(albumID: 1001)
        XCTAssertNil(coordinator.activeJob)

        // 重新构造 coordinator 验证持久化也已清空
        let reloadedCoordinator = InsightAnalysisCoordinator(userDefaults: testDefaults)
        XCTAssertNil(reloadedCoordinator.activeJob)

        // 2. 进行中的专辑任务：退出页面时保留
        let runningAlbumJob = InsightAnalysisJob(
            id: "job-album-running",
            targetType: .album,
            albumID: 1001,
            artist: "腰",
            album: "24'相见恨晚",
            track: "",
            provider: "omlx",
            model: "Qwen4-35B",
            phase: .running
        )
        coordinator.handleWebSocketJobUpdate(runningAlbumJob, using: nil)
        coordinator.clearTerminalJobIfMatching(albumID: 1001)
        XCTAssertEqual(coordinator.activeJob?.id, runningAlbumJob.id)
    }
}
