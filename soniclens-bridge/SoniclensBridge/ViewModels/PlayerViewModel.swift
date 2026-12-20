import Foundation
import Observation
import OSLog

/// 播放页高频进度独立状态仓，隔离每秒/亚秒级进度更新以免触发整页 ObservableObject 重绘。
@MainActor
@Observable
final class PlayerProgressState {
    var currentTime: TimeInterval = 0
}

@MainActor
final class PlayerViewModel: ObservableObject {
    @Published var lyrics: TrackLyricsResponse?
    @Published var isLoadingLyrics: Bool = false
    @Published var insights: [Insight] = []
    @Published var lyricLines: [LyricLine] = []
    @Published var currentLineID: UUID?
    @Published var currentLineIndex: Int?
    let progressState = PlayerProgressState()
    var currentTime: TimeInterval {
        get { progressState.currentTime }
        set {
            if progressState.currentTime != newValue {
                progressState.currentTime = newValue
            }
        }
    }
    @Published var playbackState: PlaybackActivityState = .inactive
    @Published private(set) var lyricTimelineAnchor: LyricTimelineAnchor = .inactive
    @Published var selectedInsightIndex: Int = 0
    @Published var insightViewMode: InsightViewMode = .current
    @Published var insightGenerationState: InsightGenerationState = .idle
    @Published var availableAIPlatforms: [AIPlatformOption] = []
    @Published var availableAIModels: [AIModelOption] = []
    @Published var selectedAIPlatform: String = ""
    @Published var selectedAIModel: String = ""
    @Published var isModelPickerPresented: Bool = false
    @Published var generationStatusMessage: String?
    @Published var activeInsightModelLabel: String?
    @Published private(set) var activeInsightJob: InsightAnalysisJob?

    private struct ActiveTrackContext {
        let server: ServerConfig
        let artist: String
        let album: String?
        let track: String
        let trackNumber: Int?
        let discNumber: Int?
    }

    nonisolated(unsafe) private var timer: Timer?
    nonisolated(unsafe) private var nextLyricTimer: Timer?
    private var progressAnchorDate: Date?
    private var progressAnchorTime: TimeInterval = 0
    private var lastSyncDate: Date?
    private var loadSequence: UInt64 = 0
    private var timedLyricMoments: [TimedLyricMoment] = []
    private var activeTrackContext: ActiveTrackContext?
    nonisolated(unsafe) private var pendingLyricsReconcileTask: Task<Void, Never>?
    nonisolated(unsafe) private var lyricsParseTask: Task<Void, Never>?
    nonisolated(unsafe) private var insightJobReconcileTask: Task<Void, Never>?
    private let notificationCenter: NotificationCenter
    nonisolated(unsafe) private var lyricsUpdateObserver: NSObjectProtocol?
    private let reconciliationDelaysNanoseconds: [UInt64]
    private let modelSelectionStore: InsightModelSelectionStore
    private let logger = Logger(subsystem: "com.vincentchyu.soniclens-bridge", category: "PlayerViewModel")
    private var lastHandledInsightJobPhaseKey: String?

    init(
        notificationCenter: NotificationCenter = .default,
        reconciliationDelaysNanoseconds: [UInt64] = [25_000_000_000, 20_000_000_000],
        modelSelectionStore: InsightModelSelectionStore? = nil
    ) {
        self.notificationCenter = notificationCenter
        self.reconciliationDelaysNanoseconds = reconciliationDelaysNanoseconds
        self.modelSelectionStore = modelSelectionStore ?? .shared
        self.lyricsUpdateObserver = notificationCenter.addObserver(
            forName: .trackLyricsDidUpdate,
            object: nil,
            queue: .main
        ) { [weak self] notification in
            guard let payload = notification.object as? TrackLyricsUpdatePayload else { return }
            Task { @MainActor [weak self] in
                self?.handleLyricsUpdate(payload)
            }
        }
    }

    deinit {
        timer?.invalidate()
        nextLyricTimer?.invalidate()
        pendingLyricsReconcileTask?.cancel()
        lyricsParseTask?.cancel()
        insightJobReconcileTask?.cancel()
        if let lyricsUpdateObserver {
            notificationCenter.removeObserver(lyricsUpdateObserver)
        }
    }

    func resetPayload() {
        pendingLyricsReconcileTask?.cancel()
        pendingLyricsReconcileTask = nil
        lyricsParseTask?.cancel()
        lyricsParseTask = nil
        insightJobReconcileTask?.cancel()
        insightJobReconcileTask = nil
        self.lyrics = nil
        self.lyricLines = []
        self.timedLyricMoments = []
        self.insights = []
        self.selectedInsightIndex = 0
        self.currentLineID = nil
        self.currentLineIndex = nil
        self.insightViewMode = .current
        self.insightGenerationState = .idle
        self.isModelPickerPresented = false
        self.generationStatusMessage = nil
        self.activeInsightModelLabel = nil
        self.activeInsightJob = nil
        self.lastHandledInsightJobPhaseKey = nil
    }

    func load(
        using server: ServerConfig,
        artist: String,
        album: String?,
        track: String,
        trackNumber: Int? = nil,
        discNumber: Int? = nil
    ) async {
        loadSequence &+= 1
        let requestToken = loadSequence
        resetPayload()
        activeTrackContext = ActiveTrackContext(
            server: server,
            artist: artist,
            album: album,
            track: track,
            trackNumber: trackNumber,
            discNumber: discNumber
        )
        isLoadingLyrics = true

        let request = NowPlayingPayloadRequest(
            serverBaseURL: server.baseURL.absoluteString,
            artist: artist,
            album: album,
            track: track,
            trackNumber: trackNumber,
            discNumber: discNumber
        )

        guard let snapshot = await NowPlayingPayloadStore.shared.snapshot(using: server, request: request) else {
            if requestToken == loadSequence {
                isLoadingLyrics = false
            }
            return
        }
        guard !Task.isCancelled, requestToken == loadSequence else { return }

        if let insightResponse = snapshot.insightResponse {
            insights = insightResponse.insights
            selectedInsightIndex = Self.recommendedInsightIndex(
                in: insights,
                recommendedInsightID: insightResponse.recommendedInsightID
            )
            insightViewMode = .current
        }

        guard let lyricsResponse = snapshot.lyricsResponse else {
            isLoadingLyrics = false
            return
        }

        switch lyricsResponse.status {
        case .ready:
            applyResolvedLyrics(response: lyricsResponse, lines: snapshot.lyricLines)
            isLoadingLyrics = false
        case .pending:
            self.lyrics = lyricsResponse
            isLoadingLyrics = true
            schedulePendingLyricsReconciliation(requestToken: requestToken, server: server, request: request)
        case .notFound, .failed:
            self.lyrics = lyricsResponse
            isLoadingLyrics = false
        }
    }

    /// 响应 WebSocket `track_lyrics_updated` 推送，在命中当前曲目时无感补全并高亮定位歌词。
    func handleLyricsUpdate(_ payload: TrackLyricsUpdatePayload) {
        guard let context = activeTrackContext,
              payload.matches(artist: context.artist, album: context.album, track: context.track) else {
            return
        }

        let token = loadSequence
        pendingLyricsReconcileTask?.cancel()
        pendingLyricsReconcileTask = nil

        switch payload.status {
        case .ready:
            guard let raw = payload.lyrics,
                  !raw.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
                isLoadingLyrics = false
                return
            }
            let response = TrackLyricsResponse(lyrics: raw, hasLRC: payload.hasLRC, status: .ready)
            lyricsParseTask?.cancel()
            lyricsParseTask = Task { [weak self] in
                let parsedLines = await Task.detached(priority: .userInitiated) {
                    LRCParser.parseLyrics(raw, hasLRC: payload.hasLRC)
                }.value
                guard !Task.isCancelled else { return }
                await MainActor.run {
                    guard let self, self.loadSequence == token else { return }
                    self.applyResolvedLyrics(response: response, lines: parsedLines)
                    self.isLoadingLyrics = false
                }
            }
        case .pending:
            isLoadingLyrics = true
        case .notFound, .failed:
            lyrics = TrackLyricsResponse(lyrics: "", hasLRC: false, status: payload.status)
            lyricLines = []
            timedLyricMoments = []
            isLoadingLyrics = false
        }
    }

    private func applyResolvedLyrics(response: TrackLyricsResponse, lines: [LyricLine]) {
        self.lyrics = response
        self.lyricLines = lines
        self.timedLyricMoments = Self.timedLyricMoments(from: lines)
        let effectiveTime = interpolatedPlaybackTime() ?? currentTime
        applyPlaybackState(time: effectiveTime, forceTimeUpdate: true, allowBackwardLineJump: true)
        scheduleNextLyricTransition(from: effectiveTime)
    }

    private func schedulePendingLyricsReconciliation(
        requestToken: UInt64,
        server: ServerConfig,
        request: NowPlayingPayloadRequest
    ) {
        pendingLyricsReconcileTask?.cancel()
        pendingLyricsReconcileTask = Task { [weak self] in
            guard let self else { return }
            for delay in self.reconciliationDelaysNanoseconds {
                try? await Task.sleep(nanoseconds: delay)
                guard !Task.isCancelled else { return }
                let stillActive = await MainActor.run {
                    self.loadSequence == requestToken && self.isLoadingLyrics
                }
                guard stillActive else { return }

                do {
                    let (response, lines) = try await NowPlayingPayloadStore.shared.fetchLyricsOnly(
                        using: server,
                        request: request
                    )
                    guard !Task.isCancelled else { return }
                    let shouldContinue = await MainActor.run { () -> Bool in
                        guard self.loadSequence == requestToken, self.isLoadingLyrics else { return false }
                        switch response.status {
                        case .ready:
                            self.applyResolvedLyrics(response: response, lines: lines)
                            self.isLoadingLyrics = false
                            return false
                        case .pending:
                            return true
                        case .notFound, .failed:
                            self.lyrics = response
                            self.isLoadingLyrics = false
                            return false
                        }
                    }
                    if !shouldContinue {
                        return
                    }
                } catch {
                    // 兜底查询失败时等待下一轮或最终超时收口
                }
            }

            await MainActor.run {
                if self.loadSequence == requestToken {
                    self.isLoadingLyrics = false
                }
            }
        }
    }

    private static func recommendedInsightIndex(in insights: [Insight], recommendedInsightID: Int64?) -> Int {
        guard let recommendedInsightID,
              let index = insights.firstIndex(where: { $0.id == recommendedInsightID }) else {
            return 0
        }
        return index
    }

    /// 构造与后端 `/api/insight-jobs` 身份匹配完全一致的曲目快照。
    static func trackSnapshot(from nowPlaying: NowPlaying) -> Track {
        Track(
            id: 0,
            artist: nowPlaying.artist,
            album: nowPlaying.album ?? "",
            track: nowPlaying.track,
            playCount: 0,
            trackNumber: nowPlaying.trackNumber,
            discNumber: nowPlaying.discNumber,
            duration: nowPlaying.duration.map(Int64.init),
            genre: nowPlaying.genre
        )
    }

    /// 读取可选 AI 平台与模型，弹出音眸模型选择器。
    func beginInsightGeneration(using server: ServerConfig) async {
        guard insightGenerationState != .loadingModels, insightGenerationState != .generating else { return }
        generationStatusMessage = nil
        insightGenerationState = .loadingModels

        do {
            let platforms = try await modelSelectionStore.fetchPlatforms(using: server)
            guard !platforms.isEmpty else {
                insightGenerationState = .error
                generationStatusMessage = "当前服务器没有可用平台"
                return
            }

            availableAIPlatforms = platforms
            let preferredPlatform = modelSelectionStore.resolvePreferredPlatform(using: server, platforms: platforms)
            try await selectAIPlatform(preferredPlatform, using: server)
            guard !availableAIModels.isEmpty else {
                insightGenerationState = .error
                generationStatusMessage = "当前平台没有可用模型"
                return
            }
            isModelPickerPresented = true
            insightGenerationState = .selectingModel
        } catch {
            insightGenerationState = .error
            generationStatusMessage = "加载模型列表失败"
        }
    }

    func selectAIPlatform(_ platformID: String, using server: ServerConfig) async throws {
        let normalized = platformID.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !normalized.isEmpty else { return }

        let models = try await modelSelectionStore.fetchModels(using: server, platformID: normalized)
        selectedAIPlatform = normalized
        availableAIModels = models
        selectedAIModel = modelSelectionStore.resolvePreferredModel(
            using: server,
            platformID: normalized,
            platforms: availableAIPlatforms,
            models: models
        )
    }

    func dismissModelPicker() {
        isModelPickerPresented = false
        if insightGenerationState == .selectingModel {
            insightGenerationState = .idle
        }
    }

    /// 提交当前播放曲目的异步音眸任务，并在弹窗关闭后立即切入后台生成反馈。
    func confirmInsightGeneration(
        using server: ServerConfig,
        coordinator: InsightAnalysisCoordinator,
        nowPlaying: NowPlaying
    ) async {
        let provider = selectedAIPlatform.trimmingCharacters(in: .whitespacesAndNewlines)
        let model = selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !provider.isEmpty else {
            insightGenerationState = .error
            generationStatusMessage = "请选择平台后再生成"
            return
        }
        guard !model.isEmpty else {
            insightGenerationState = .error
            generationStatusMessage = "请选择模型后再生成"
            return
        }
        guard insightGenerationState != .generating else { return }

        generationStatusMessage = nil
        isModelPickerPresented = false
        insightGenerationState = .generating
        activeInsightModelLabel = "\(provider) · \(model)"

        let trackSnapshot = Self.trackSnapshot(from: nowPlaying)
        let artworkDescriptor = ResolvedArtworkResource(remoteURL: nowPlaying.artwork, coverArtObjectKey: nil)
        let resolvedArtwork = artworkDescriptor.isEmpty ? nil : artworkDescriptor

        do {
            logger.info("正在播放页发起音眸生成 曲目=\(trackSnapshot.track, privacy: .public) 平台=\(provider, privacy: .public) 模型=\(model, privacy: .public)")
            let job = try await coordinator.startTrackInsightJob(
                using: server,
                track: trackSnapshot,
                artworkResource: resolvedArtwork,
                provider: provider,
                model: model
            )
            modelSelectionStore.savePreferredSelections(platformID: provider, modelID: model, for: server)
            await syncInsightJob(
                job,
                using: server,
                nowPlaying: nowPlaying,
                coordinator: coordinator,
                forceRefresh: false
            )
        } catch {
            logger.error("正在播放页启动音眸任务失败 error=\(error.localizedDescription, privacy: .public)")
            insightGenerationState = .error
            generationStatusMessage = "音眸任务启动失败，请稍后重试"
        }
    }

    /// 响应并同步当前曲目的后台音眸任务状态，绝不允许不匹配曲目串台。
    func syncInsightJob(
        _ job: InsightAnalysisJob?,
        using server: ServerConfig,
        nowPlaying: NowPlaying,
        coordinator: InsightAnalysisCoordinator,
        forceRefresh: Bool = false
    ) async {
        let trackSnapshot = Self.trackSnapshot(from: nowPlaying)
        guard let job, job.matches(track: trackSnapshot) else {
            insightJobReconcileTask?.cancel()
            insightJobReconcileTask = nil
            activeInsightJob = nil
            if insightGenerationState == .generating {
                insightGenerationState = .idle
                generationStatusMessage = nil
                activeInsightModelLabel = nil
            }
            return
        }

        let phaseKey = "\(job.id)::\(job.phase.rawValue)"
        activeInsightJob = job
        activeInsightModelLabel = Self.displayModelLabel(for: job)

        switch job.phase {
        case .queued, .running:
            insightGenerationState = .generating
            generationStatusMessage = Self.runningStatusMessage(for: job, fallback: "正在后台生成音眸，可先切回歌词继续聆听…")
            scheduleInsightJobReconciliation(
                using: server,
                coordinator: coordinator,
                jobID: job.id,
                requestToken: loadSequence
            )
        case .completed:
            insightJobReconcileTask?.cancel()
            insightJobReconcileTask = nil
            insightGenerationState = .success
            guard forceRefresh || lastHandledInsightJobPhaseKey != phaseKey else { return }

            let expectedToken = loadSequence
            let payloadRequest = NowPlayingPayloadRequest(server: server, nowPlaying: nowPlaying)
            do {
                let response = try await NowPlayingPayloadStore.shared.fetchInsightsOnly(
                    using: server,
                    request: payloadRequest
                )
                guard !Task.isCancelled, expectedToken == loadSequence else { return }

                if !response.insights.isEmpty {
                    insights = response.insights
                    let preferredID = job.resultInsightID ?? response.recommendedInsightID
                    selectedInsightIndex = Self.recommendedInsightIndex(in: insights, recommendedInsightID: preferredID)
                    insightViewMode = .current
                    generationStatusMessage = nil
                } else if let resultInsightID = job.resultInsightID {
                    let detail = try await fetchTrackInsightDetail(using: server, id: resultInsightID)
                    guard !Task.isCancelled, expectedToken == loadSequence else { return }
                    insights = [detail]
                    selectedInsightIndex = 0
                    insightViewMode = .current
                    let fallbackResponse = TrackInsightResponse(
                        insights: [detail],
                        recommendedInsightID: detail.id
                    )
                    await NowPlayingPayloadStore.shared.updateCachedInsights(for: payloadRequest, response: fallbackResponse)
                    generationStatusMessage = nil
                } else {
                    generationStatusMessage = job.resultAvailable
                        ? "音眸任务已完成，但暂未检索到内容"
                        : "音眸任务已完成，当前暂无可展示内容"
                }
                lastHandledInsightJobPhaseKey = phaseKey
            } catch {
                guard expectedToken == loadSequence else { return }
                generationStatusMessage = "音眸任务已完成，但刷新内容失败"
            }
        case .failed, .canceled:
            insightJobReconcileTask?.cancel()
            insightJobReconcileTask = nil
            insightGenerationState = .error
            generationStatusMessage = job.errorMessage?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false
                ? job.errorMessage
                : "音眸生成未完成，请稍后重试"
            lastHandledInsightJobPhaseKey = phaseKey
        }
    }

    private func scheduleInsightJobReconciliation(
        using server: ServerConfig,
        coordinator: InsightAnalysisCoordinator,
        jobID: String,
        requestToken: UInt64
    ) {
        insightJobReconcileTask?.cancel()
        insightJobReconcileTask = Task { [weak self] in
            guard let self else { return }
            // WS 正常推送时 coordinator.reconcileIfNeeded 会自动跳过，断链或休眠唤醒时每 10 秒兜底对账
            for _ in 0..<18 {
                try? await Task.sleep(nanoseconds: 10_000_000_000)
                guard !Task.isCancelled else { return }
                let shouldContinue = await MainActor.run {
                    self.loadSequence == requestToken
                        && self.insightGenerationState == .generating
                        && coordinator.activeJob?.id == jobID
                        && coordinator.activeJob?.phase.isTerminal == false
                }
                guard shouldContinue else { return }
                await coordinator.reconcileIfNeeded(using: server)
            }
        }
    }

    private func fetchTrackInsightDetail(using server: ServerConfig, id: Int64) async throws -> Insight {
        try await APIClient(baseURL: server.baseURL).getJSON(
            path: APIPath.insightDetail(id: id),
            queryItems: [
                URLQueryItem(name: "analysis_target_type", value: InsightTargetType.track.rawValue)
            ]
        )
    }

    private static func displayModelLabel(for job: InsightAnalysisJob) -> String? {
        let provider = (job.providerDisplayName ?? job.provider).trimmingCharacters(in: .whitespacesAndNewlines)
        let model = (job.modelDisplayName ?? job.model).trimmingCharacters(in: .whitespacesAndNewlines)
        let parts = [provider, model].filter { !$0.isEmpty }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    private static func runningStatusMessage(for job: InsightAnalysisJob, fallback: String) -> String {
        let summary = job.progressSummary
        if job.phase == .queued, !summary.hasStructuredProgress {
            return "音眸分析已排队，稍后将自动开始…"
        }
        guard summary.hasStructuredProgress else { return fallback }
        var parts: [String] = []
        if let ratio = summary.stepRatioText {
            parts.append("第 \(ratio) 步")
        }
        parts.append(summary.currentStepLabel)
        if let remaining = summary.remainingText {
            parts.append(remaining)
        }
        return parts.joined(separator: " · ")
    }

    func startProgress(position: Int?, positionMs: Int?, receivedAt: Date = Date(), isPaused: Bool = false) {
        stopProgress()
        let startTime = resolvedTime(position: position, positionMs: positionMs)
        let now = Date()
        progressAnchorTime = startTime
        progressAnchorDate = now
        lastSyncDate = receivedAt
        let nextState = isPaused ? .paused : activityState(for: receivedAt)
        setPlaybackState(nextState)
        updateTimelineAnchor(time: startTime, at: now, state: nextState)
        applyPlaybackState(time: startTime, forceTimeUpdate: true, allowBackwardLineJump: true)
        if nextState == .active {
            scheduleNextLyricTransition(from: startTime)
        }

        // 0.5s 仅用于推动整秒进度条与静默超时判定，歌词切行改由 nextLyricTimer 精确预约；暂停态不启动定时避免空转
        guard nextState != .paused else { return }
        timer = Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self] _ in
            Task { @MainActor in
                guard let self else { return }
                self.refreshCurrentTime()
            }
        }
        timer?.tolerance = 0.1
    }

    func stopProgress() {
        timer?.invalidate()
        timer = nil
        nextLyricTimer?.invalidate()
        nextLyricTimer = nil
        progressAnchorDate = nil
        lastSyncDate = nil
        setPlaybackState(.inactive)
        if lyricTimelineAnchor != .inactive {
            lyricTimelineAnchor = .inactive
        }
        currentTime = 0
        if currentLineID != nil {
            currentLineID = nil
        }
        if currentLineIndex != nil {
            currentLineIndex = nil
        }
    }

    func syncProgress(position: Int?, positionMs: Int?, receivedAt: Date = Date(), isPaused: Bool = false) {
        let incoming = resolvedTime(position: position, positionMs: positionMs)
        lastSyncDate = receivedAt
        if playbackState == .paused && isPaused {
            let now = Date()
            progressAnchorTime = incoming
            progressAnchorDate = now
            updateTimelineAnchor(time: incoming, at: now, state: .paused)
            applyPlaybackState(time: incoming, forceTimeUpdate: false, allowBackwardLineJump: true)
            return
        }
        if timer == nil || playbackState.isInactive {
            startProgress(position: position, positionMs: positionMs, receivedAt: receivedAt, isPaused: isPaused)
            return
        }
        let prevState = playbackState
        let nextState = isPaused ? .paused : activityState(for: receivedAt)
        setPlaybackState(nextState)
        let now = Date()
        if nextState == .paused {
            timer?.invalidate()
            timer = nil
            nextLyricTimer?.invalidate()
            nextLyricTimer = nil
            progressAnchorTime = incoming
            progressAnchorDate = now
            updateTimelineAnchor(time: incoming, at: now, state: .paused)
            applyPlaybackState(time: incoming, forceTimeUpdate: prevState != .paused, allowBackwardLineJump: true)
            return
        }
        let expectedTime: TimeInterval
        if let progressAnchorDate, prevState == .active {
            expectedTime = progressAnchorTime + now.timeIntervalSince(progressAnchorDate)
        } else {
            expectedTime = currentTime
        }
        let signedDelta = incoming - expectedTime
        if prevState != nextState || signedDelta <= -1.5 || signedDelta >= 0.6 {
            // 状态切换、真实向后 Seek (>=1.5s) 或显著前跳 (>=0.6s)：允许完整重锚点与双向切行
            progressAnchorTime = incoming
            progressAnchorDate = now
            updateTimelineAnchor(time: incoming, at: now, state: nextState)
            applyPlaybackState(time: incoming, forceTimeUpdate: true, allowBackwardLineJump: true)
            scheduleNextLyricTransition(from: incoming)
        } else if nextState == .active && signedDelta > 0.15 {
            // 播放器略微超前：静默前向对齐内部锚点与切行定时器，绝不重置扫光
            progressAnchorTime = incoming
            progressAnchorDate = now
            applyPlaybackState(time: incoming, forceTimeUpdate: false, allowBackwardLineJump: false)
            scheduleNextLyricTransition(from: incoming)
        } else if nextState == .active && signedDelta < -0.55 {
            // 播放器缓冲略微落后 (0.55s~1.5s)：温和减速等待，但时钟底线锁死不低于当前句起始时间，杜绝回闪上一句
            let currentLineFloor = currentLineIndex.flatMap { idx in
                lyricLines.indices.contains(idx) ? lyricLines[idx].time : nil
            } ?? 0
            let clamped = max(incoming, currentLineFloor)
            progressAnchorTime = clamped
            progressAnchorDate = now
            scheduleNextLyricTransition(from: clamped)
        }
    }

    private func setPlaybackState(_ next: PlaybackActivityState) {
        if playbackState != next {
            playbackState = next
        }
    }

    private func interpolatedPlaybackTime(at now: Date = Date()) -> TimeInterval? {
        guard let progressAnchorDate, playbackState == .active else { return nil }
        return progressAnchorTime + now.timeIntervalSince(progressAnchorDate)
    }

    private func applyPlaybackState(
        time: TimeInterval,
        forceTimeUpdate: Bool,
        allowBackwardLineJump: Bool = false
    ) {
        var resolvedLineIndex = currentLineIndex(for: time)
        if !allowBackwardLineJump,
           let existingIndex = currentLineIndex,
           let nextIndex = resolvedLineIndex,
           nextIndex < existingIndex {
            resolvedLineIndex = existingIndex
        }
        let nextLineID = resolvedLineIndex.flatMap { lyricLines.indices.contains($0) ? lyricLines[$0].id : nil }
        let secondChanged = Int(time.rounded(.down)) != Int(currentTime.rounded(.down))
        if forceTimeUpdate || secondChanged || nextLineID != currentLineID {
            currentTime = time
        }
        if resolvedLineIndex != currentLineIndex {
            currentLineIndex = resolvedLineIndex
        }
        if nextLineID != currentLineID {
            currentLineID = nextLineID
        }
    }

    /// 精确预约下一句歌词时间戳触发，避免固定轮询抖动引起切行和扫光忽快忽慢。
    private func scheduleNextLyricTransition(from time: TimeInterval) {
        nextLyricTimer?.invalidate()
        nextLyricTimer = nil

        guard playbackState == .active,
              let nextMoment = nextLyricMoment(after: time) else {
            return
        }

        let delay = max(0.012, nextMoment.time - time)
        let scheduled = Timer.scheduledTimer(withTimeInterval: delay, repeats: false) { [weak self] _ in
            Task { @MainActor [weak self] in
                self?.refreshCurrentTime()
            }
        }
        scheduled.tolerance = min(0.015, delay * 0.2)
        nextLyricTimer = scheduled
    }

    private func nextLyricMoment(after time: TimeInterval) -> TimedLyricMoment? {
        guard !timedLyricMoments.isEmpty else { return nil }
        var low = 0
        var high = timedLyricMoments.count - 1
        var candidate: TimedLyricMoment?
        let epsilon = 0.005

        while low <= high {
            let mid = (low + high) / 2
            let moment = timedLyricMoments[mid]
            if moment.time > time + epsilon {
                candidate = moment
                high = mid - 1
            } else {
                low = mid + 1
            }
        }
        return candidate
    }

    private func refreshCurrentTime() {
        if playbackState == .paused {
            return
        }
        guard let progressAnchorDate, let lastSyncDate else { return }
        let now = Date()
        let silence = now.timeIntervalSince(lastSyncDate)
        if silence >= NowPlaying.inactiveTimeout {
            setPlaybackState(.inactive)
            stopProgress()
            return
        }
        if silence >= NowPlaying.pauseStaleTimeout {
            if playbackState != .pausedStale {
                setPlaybackState(.pausedStale)
                nextLyricTimer?.invalidate()
                nextLyricTimer = nil
                let frozenTime = progressAnchorTime + now.timeIntervalSince(progressAnchorDate)
                self.progressAnchorTime = frozenTime
                self.progressAnchorDate = now
                applyPlaybackState(time: frozenTime, forceTimeUpdate: true)
                updateTimelineAnchor(time: frozenTime, at: now, state: .pausedStale)
            }
            return
        }
        let prevState = playbackState
        setPlaybackState(.active)
        if prevState != .active {
            self.progressAnchorTime = currentTime
            self.progressAnchorDate = now
            updateTimelineAnchor(time: currentTime, at: now, state: .active)
            applyPlaybackState(time: currentTime, forceTimeUpdate: false)
            scheduleNextLyricTransition(from: currentTime)
            return
        }
        let nextTime = progressAnchorTime + now.timeIntervalSince(progressAnchorDate)
        let prevLineID = currentLineID
        applyPlaybackState(time: nextTime, forceTimeUpdate: false)
        if nextLyricTimer == nil || currentLineID != prevLineID {
            scheduleNextLyricTransition(from: nextTime)
        }
    }

    private func updateTimelineAnchor(time: TimeInterval, at date: Date, state: PlaybackActivityState) {
        let nextAnchor = LyricTimelineAnchor(
            baseTime: max(0, time),
            syncedAt: date,
            isPlaying: state == .active
        )
        if lyricTimelineAnchor != nextAnchor {
            lyricTimelineAnchor = nextAnchor
        }
    }

    private func resolvedTime(position: Int?, positionMs: Int?) -> TimeInterval {
        if let positionMs {
            return TimeInterval(positionMs) / 1000
        }
        return TimeInterval(position ?? 0)
    }

    private func activityState(for receivedAt: Date) -> PlaybackActivityState {
        let silence = Date().timeIntervalSince(receivedAt)
        if silence >= NowPlaying.inactiveTimeout {
            return .inactive
        }
        if silence >= NowPlaying.pauseStaleTimeout {
            return .pausedStale
        }
        return .active
    }

    private func currentLineIndex(for time: TimeInterval) -> Int? {
        guard !timedLyricMoments.isEmpty else { return nil }

        var low = 0
        var high = timedLyricMoments.count - 1
        var candidate: Int?

        while low <= high {
            let mid = (low + high) / 2
            let moment = timedLyricMoments[mid]
            if moment.time <= time {
                candidate = moment.index
                low = mid + 1
            } else {
                high = mid - 1
            }
        }

        return candidate
    }

    private static func timedLyricMoments(from lines: [LyricLine]) -> [TimedLyricMoment] {
        lines.enumerated().compactMap { index, line in
            guard let time = line.time else { return nil }
            return TimedLyricMoment(time: time, index: index)
        }
    }
}

private struct TimedLyricMoment {
    let time: TimeInterval
    let index: Int
}
