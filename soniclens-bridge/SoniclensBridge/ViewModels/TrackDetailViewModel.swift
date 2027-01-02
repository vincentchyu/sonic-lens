import Foundation
import OSLog

@MainActor
final class TrackDetailViewModel: ObservableObject {
    @Published var resolvedArtworkURL: String?
    @Published var resolvedArtworkResource: ResolvedArtworkResource?
    @Published var lyrics: TrackLyricsResponse?
    @Published var lyricLines: [LyricLine] = []
    @Published var insights: [Insight] = []
    @Published var isLoadingLyrics: Bool = false
    @Published var lyricsLoadFailed: Bool = false
    @Published var insightsLoadFailed: Bool = false
    @Published var isLoading: Bool = false
    @Published var errorMessage: String?
    @Published var insightGenerationState: InsightGenerationState = .idle
    @Published var selectedInsightIndex: Int = 0
    @Published var insightViewMode: InsightViewMode = .current
    @Published var availableAIPlatforms: [AIPlatformOption] = []
    @Published var availableAIModels: [AIModelOption] = []
    @Published var selectedAIPlatform: String = ""
    @Published var selectedAIModel: String = ""
    @Published var isModelPickerPresented: Bool = false
    @Published var generationStatusMessage: String?
    @Published private(set) var activeInsightJob: InsightAnalysisJob?
    @Published var localLibraryTrack: Track?
    @Published private(set) var resolvedAlbumID: Int64?
    @Published private(set) var resolvedAlbumTitle: String?

    private struct ActiveLyricsContext {
        let server: ServerConfig
        let artist: String
        let album: String?
        let track: String
        let trackNumber: Int?
        let discNumber: Int?
    }

    private let indexStore = LibraryIndexStore.shared
    private let artworkResolveService = ArtworkResolveService.shared
    private var artworkRequestKey: String = ""
    private var lyricsLoadSequence: UInt64 = 0
    private var activeLyricsContext: ActiveLyricsContext?
    nonisolated(unsafe) private var pendingLyricsReconcileTask: Task<Void, Never>?
    nonisolated(unsafe) private var lyricsParseTask: Task<Void, Never>?
    nonisolated(unsafe) private var insightJobReconcileTask: Task<Void, Never>?
    private let notificationCenter: NotificationCenter
    nonisolated(unsafe) private var lyricsUpdateObserver: NSObjectProtocol?
    private let modelSelectionStore = InsightModelSelectionStore.shared
    private let logger = Logger(subsystem: "com.vincentchyu.soniclens-bridge", category: "TrackDetailViewModel")
    private var lastHandledJobPhaseKey: String?

    init(notificationCenter: NotificationCenter = .default) {
        self.notificationCenter = notificationCenter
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
        pendingLyricsReconcileTask?.cancel()
        lyricsParseTask?.cancel()
        insightJobReconcileTask?.cancel()
        if let lyricsUpdateObserver {
            notificationCenter.removeObserver(lyricsUpdateObserver)
        }
    }

    func load(
        using server: ServerConfig,
        artist: String,
        album: String?,
        track: String,
        trackNumber: Int? = nil,
        discNumber: Int? = nil,
        trackID: Int64? = nil,
        albumID: Int64? = nil
    ) async {
        lyricsLoadSequence &+= 1
        let requestToken = lyricsLoadSequence
        pendingLyricsReconcileTask?.cancel()
        pendingLyricsReconcileTask = nil
        lyricsParseTask?.cancel()
        lyricsParseTask = nil
        insightJobReconcileTask?.cancel()
        insightJobReconcileTask = nil
        activeLyricsContext = ActiveLyricsContext(
            server: server,
            artist: artist,
            album: album,
            track: track,
            trackNumber: trackNumber,
            discNumber: discNumber
        )

        isLoading = true
        isLoadingLyrics = true
        errorMessage = nil
        lyricsLoadFailed = false
        insightsLoadFailed = false
        let initialAlbumID = (albumID ?? 0) > 0 ? albumID : nil
        resolvedAlbumID = initialAlbumID
        resolvedAlbumTitle = nil
        let client = APIClient(baseURL: server.baseURL)
        let requestKeyParts: [String] = [
            String(trackID ?? 0),
            String(initialAlbumID ?? 0),
            artist,
            album ?? "",
            track,
            String(trackNumber ?? 0),
            String(discNumber ?? 0)
        ]
        let requestKey = requestKeyParts.joined(separator: "•")
        artworkRequestKey = requestKey

        applyResolvedArtwork(nil)
        resolveArtworkInBackground(
            using: server,
            requestKey: requestKey,
            albumID: initialAlbumID,
            artist: artist,
            album: album
        )

        let payloadRequest = NowPlayingPayloadRequest(
            serverBaseURL: server.baseURL.absoluteString,
            artist: artist,
            album: album,
            track: track,
            trackNumber: trackNumber,
            discNumber: discNumber
        )

        async let lyricsTask: (TrackLyricsResponse?, [LyricLine], Bool) = {
            do {
                let (resp, lines) = try await NowPlayingPayloadStore.shared.fetchLyricsOnly(
                    using: server,
                    request: payloadRequest
                )
                return (resp, lines, false)
            } catch {
                return (nil, [], true)
            }
        }()

        async let insightsTask: (TrackInsightResponse?, Bool) = {
            do {
                let resp = try await fetchTrackInsights(
                    using: client,
                    trackID: trackID,
                    artist: artist,
                    album: album,
                    track: track,
                    trackNumber: trackNumber,
                    discNumber: discNumber
                )
                return (resp, false)
            } catch {
                return (nil, true)
            }
        }()

        async let identityTask: (albumID: Int64?, albumTitle: String?) = fetchTrackIdentity(
            using: client,
            trackID: trackID,
            artist: artist,
            album: album,
            track: track,
            trackNumber: trackNumber,
            discNumber: discNumber
        )

        let (fetchedLyrics, fetchedLines, lyricsFailed) = await lyricsTask
        let (fetchedInsightResponse, insightsFailed) = await insightsTask
        let fetchedIdentity = await identityTask
        guard !Task.isCancelled, requestToken == lyricsLoadSequence else { return }

        let nextAlbumID: Int64?
        if let fetchedAlbumID = fetchedIdentity.albumID, fetchedAlbumID > 0 {
            nextAlbumID = fetchedAlbumID
        } else if let initialAlbumID, initialAlbumID > 0 {
            nextAlbumID = initialAlbumID
        } else if let insightAlbumID = fetchedInsightResponse?.insights.first(where: { ($0.albumID ?? 0) > 0 })?.albumID {
            nextAlbumID = insightAlbumID
        } else {
            nextAlbumID = nil
        }
        let trimmedIdentityAlbum = fetchedIdentity.albumTitle?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        resolvedAlbumID = nextAlbumID
        resolvedAlbumTitle = trimmedIdentityAlbum.isEmpty ? nil : trimmedIdentityAlbum

        if initialAlbumID == nil, let nextAlbumID, nextAlbumID > 0 {
            resolveArtworkInBackground(
                using: server,
                requestKey: requestKey,
                albumID: nextAlbumID,
                artist: artist,
                album: resolvedAlbumTitle ?? album
            )
        }

        insightsLoadFailed = insightsFailed

        if lyricsFailed {
            isLoadingLyrics = false
            lyricsLoadFailed = true
            lyrics = nil
            lyricLines = []
            logger.warning("曲目歌词加载失败 艺人=\(artist, privacy: .public) 曲目=\(track, privacy: .public)")
            ToastManager.shared.show("歌词装载失败，请检查网络", style: .warning)
        } else if let fetchedLyrics {
            applyFetchedLyrics(
                fetchedLyrics,
                lines: fetchedLines,
                requestToken: requestToken,
                server: server,
                request: payloadRequest
            )
        } else {
            isLoadingLyrics = false
            lyricsLoadFailed = false
            lyrics = nil
            lyricLines = []
        }

        if let fetchedInsightResponse {
            insights = fetchedInsightResponse.insights
            selectedInsightIndex = Self.recommendedInsightIndex(
                in: insights,
                recommendedInsightID: fetchedInsightResponse.recommendedInsightID
            )
            insightViewMode = .current
        } else {
            insights = []
            selectedInsightIndex = 0
        }

        if let local = try? await indexStore.findTrack(
            artist: artist,
            album: album ?? "",
            track: track,
            trackNumber: trackNumber,
            discNumber: discNumber
        ) {
            self.localLibraryTrack = local
        } else {
            self.localLibraryTrack = nil
        }

        isLoading = false
    }

    func reloadLyrics(
        using server: ServerConfig,
        artist: String,
        album: String?,
        track: String,
        trackNumber: Int? = nil,
        discNumber: Int? = nil
    ) async {
        lyricsLoadSequence &+= 1
        let requestToken = lyricsLoadSequence
        pendingLyricsReconcileTask?.cancel()
        pendingLyricsReconcileTask = nil
        activeLyricsContext = ActiveLyricsContext(
            server: server,
            artist: artist,
            album: album,
            track: track,
            trackNumber: trackNumber,
            discNumber: discNumber
        )
        isLoadingLyrics = true
        lyricsLoadFailed = false

        let request = NowPlayingPayloadRequest(
            serverBaseURL: server.baseURL.absoluteString,
            artist: artist,
            album: album,
            track: track,
            trackNumber: trackNumber,
            discNumber: discNumber
        )
        do {
            let (resp, lines) = try await NowPlayingPayloadStore.shared.fetchLyricsOnly(
                using: server,
                request: request,
                force: true
            )
            guard !Task.isCancelled, requestToken == lyricsLoadSequence else { return }
            applyFetchedLyrics(resp, lines: lines, requestToken: requestToken, server: server, request: request)
            switch resp.status {
            case .ready:
                ToastManager.shared.show("歌词加载成功", style: .success)
            case .pending:
                ToastManager.shared.show("正在重新获取歌词…", style: .info)
            case .notFound:
                ToastManager.shared.show("暂未找到该曲目歌词", style: .info)
            case .failed:
                ToastManager.shared.show("歌词重新加载失败", style: .error)
            }
        } catch {
            guard requestToken == lyricsLoadSequence else { return }
            isLoadingLyrics = false
            lyricsLoadFailed = true
            ToastManager.shared.show("歌词重新加载失败", style: .error)
        }
    }

    private func applyFetchedLyrics(
        _ resp: TrackLyricsResponse,
        lines: [LyricLine],
        requestToken: UInt64,
        server: ServerConfig,
        request: NowPlayingPayloadRequest
    ) {
        switch resp.status {
        case .ready:
            lyrics = resp
            lyricLines = lines
            isLoadingLyrics = false
            lyricsLoadFailed = false
        case .pending:
            lyrics = resp
            lyricLines = []
            isLoadingLyrics = true
            lyricsLoadFailed = false
            schedulePendingLyricsReconciliation(requestToken: requestToken, server: server, request: request)
        case .notFound:
            lyrics = resp
            lyricLines = []
            isLoadingLyrics = false
            lyricsLoadFailed = false
        case .failed:
            lyrics = resp
            lyricLines = []
            isLoadingLyrics = false
            lyricsLoadFailed = true
        }
    }

    private func handleLyricsUpdate(_ payload: TrackLyricsUpdatePayload) {
        guard let context = activeLyricsContext,
              payload.matches(artist: context.artist, album: context.album, track: context.track) else {
            return
        }

        let token = lyricsLoadSequence
        pendingLyricsReconcileTask?.cancel()
        pendingLyricsReconcileTask = nil

        switch payload.status {
        case .ready:
            guard let raw = payload.lyrics,
                  !raw.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
                isLoadingLyrics = false
                lyricsLoadFailed = false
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
                    guard let self, self.lyricsLoadSequence == token else { return }
                    self.lyrics = response
                    self.lyricLines = parsedLines
                    self.isLoadingLyrics = false
                    self.lyricsLoadFailed = false
                }
            }
        case .pending:
            isLoadingLyrics = true
            lyricsLoadFailed = false
        case .notFound:
            lyrics = TrackLyricsResponse(lyrics: "", hasLRC: false, status: .notFound)
            lyricLines = []
            isLoadingLyrics = false
            lyricsLoadFailed = false
        case .failed:
            lyrics = TrackLyricsResponse(lyrics: "", hasLRC: false, status: .failed)
            lyricLines = []
            isLoadingLyrics = false
            lyricsLoadFailed = true
        }
    }

    private func schedulePendingLyricsReconciliation(
        requestToken: UInt64,
        server: ServerConfig,
        request: NowPlayingPayloadRequest
    ) {
        pendingLyricsReconcileTask?.cancel()
        let delays: [UInt64] = [25_000_000_000, 20_000_000_000]
        pendingLyricsReconcileTask = Task { [weak self] in
            guard let self else { return }
            for delay in delays {
                try? await Task.sleep(nanoseconds: delay)
                guard !Task.isCancelled else { return }
                let stillWaiting = await MainActor.run {
                    self.lyricsLoadSequence == requestToken && self.isLoadingLyrics
                }
                guard stillWaiting else { return }

                do {
                    let (resp, lines) = try await NowPlayingPayloadStore.shared.fetchLyricsOnly(
                        using: server,
                        request: request
                    )
                    guard !Task.isCancelled else { return }
                    let keepWaiting = await MainActor.run { () -> Bool in
                        guard self.lyricsLoadSequence == requestToken, self.isLoadingLyrics else { return false }
                        switch resp.status {
                        case .ready:
                            self.lyrics = resp
                            self.lyricLines = lines
                            self.isLoadingLyrics = false
                            self.lyricsLoadFailed = false
                            return false
                        case .pending:
                            return true
                        case .notFound:
                            self.lyrics = resp
                            self.lyricLines = []
                            self.isLoadingLyrics = false
                            self.lyricsLoadFailed = false
                            return false
                        case .failed:
                            self.lyrics = resp
                            self.lyricLines = []
                            self.isLoadingLyrics = false
                            self.lyricsLoadFailed = true
                            return false
                        }
                    }
                    if !keepWaiting {
                        return
                    }
                } catch {
                    // 等待下一次兜底对账或最终收口
                }
            }

            await MainActor.run {
                if self.lyricsLoadSequence == requestToken {
                    self.isLoadingLyrics = false
                }
            }
        }
    }

    func beginInsightGeneration(
        using server: ServerConfig,
        artist: String,
        album: String?,
        track: String,
        trackNumber: Int? = nil,
        discNumber: Int? = nil
    ) async {
        guard insightGenerationState != .loadingModels, insightGenerationState != .generating else { return }
        generationStatusMessage = nil
        insightGenerationState = .loadingModels

        do {
            let platforms = try await fetchAIPlatforms(using: server)
            guard !platforms.isEmpty else {
                insightGenerationState = .error
                generationStatusMessage = "当前服务器没有可用平台"
                return
            }

            availableAIPlatforms = platforms
            let preferredPlatform = resolvePreferredPlatform(using: server, platforms: platforms)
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

    func dismissModelPicker() {
        isModelPickerPresented = false
        if insightGenerationState == .selectingModel {
            insightGenerationState = .idle
        }
    }

    func selectAIPlatform(_ platformID: String, using server: ServerConfig) async throws {
        let normalized = platformID.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !normalized.isEmpty else { return }

        let models = try await fetchAIModels(using: server, platformID: normalized)
        selectedAIPlatform = normalized
        availableAIModels = models
        selectedAIModel = resolvePreferredModel(using: server, platformID: normalized, models: models)
    }

    func confirmInsightGeneration(
        using server: ServerConfig,
        coordinator: InsightAnalysisCoordinator,
        track: Track
    ) async {
        guard !selectedAIPlatform.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            insightGenerationState = .error
            generationStatusMessage = "请选择平台后再生成"
            return
        }
        guard !selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            insightGenerationState = .error
            generationStatusMessage = "请选择模型后再生成"
            return
        }
        guard insightGenerationState != .generating else { return }

        generationStatusMessage = nil
        isModelPickerPresented = false
        insightGenerationState = .generating

        do {
            logger.info("确认曲目音眸生成 曲目=\(track.track, privacy: .public) 封面=\(self.describeArtworkURL(self.resolvedArtworkURL), privacy: .public)")
            let job = try await coordinator.startTrackInsightJob(
                using: server,
                track: track,
                artworkResource: resolvedArtworkResource,
                provider: selectedAIPlatform,
                model: selectedAIModel
            )
            savePreferredSelections(platformID: selectedAIPlatform, modelID: selectedAIModel, for: server)
            await syncInsightJob(job, using: server, track: track, coordinator: coordinator, forceRefresh: false)
        } catch {
            insightGenerationState = .error
            generationStatusMessage = "音眸任务启动失败，请稍后重试"
        }
    }

    func syncInsightJob(
        _ job: InsightAnalysisJob?,
        using server: ServerConfig,
        track: Track,
        coordinator: InsightAnalysisCoordinator? = nil,
        forceRefresh: Bool = false
    ) async {
        guard let job, job.matches(track: track) else {
            insightJobReconcileTask?.cancel()
            insightJobReconcileTask = nil
            activeInsightJob = nil
            if insightGenerationState == .generating {
                insightGenerationState = .idle
            }
            return
        }

        activeInsightJob = job
        let phaseKey = "\(job.id)::\(job.phase.rawValue)"
        switch job.phase {
        case .queued, .running:
            insightGenerationState = .generating
            let summary = job.progressSummary
            if summary.hasStructuredProgress {
                let parts = [summary.stepRatioText.map { "第 \($0) 步" }, summary.currentStepLabel, summary.remainingText]
                    .compactMap { $0 }
                generationStatusMessage = parts.joined(separator: " · ")
            } else {
                generationStatusMessage = "音眸分析已进入后台任务，切到桌面后可在灵动岛查看进度。"
            }
            if let coordinator {
                scheduleInsightJobReconciliation(
                    using: server,
                    coordinator: coordinator,
                    jobID: job.id,
                    requestToken: lyricsLoadSequence
                )
            }
        case .completed:
            insightJobReconcileTask?.cancel()
            insightJobReconcileTask = nil
            insightGenerationState = .success
            generationStatusMessage = job.resultAvailable ? "音眸解析已完成" : "音眸任务已完成，当前暂无可展示内容"
            guard forceRefresh || lastHandledJobPhaseKey != phaseKey else { return }
            do {
                let client = APIClient(baseURL: server.baseURL)
                let response = try await fetchTrackInsights(
                    using: client,
                    trackID: track.id > 0 ? track.id : nil,
                    artist: track.artist,
                    album: resolvedAlbumTitle ?? track.album,
                    track: track.track,
                    trackNumber: track.trackNumber,
                    discNumber: track.discNumber
                )
                if !response.insights.isEmpty {
                    insights = response.insights
                    let preferredID = job.resultInsightID ?? response.recommendedInsightID
                    selectedInsightIndex = Self.recommendedInsightIndex(
                        in: insights,
                        recommendedInsightID: preferredID
                    )
                    insightViewMode = .current
                } else if let resultInsightID = job.resultInsightID {
                    let detail = try await fetchTrackInsightDetail(using: client, id: resultInsightID)
                    insights = [detail]
                    selectedInsightIndex = 0
                    insightViewMode = .current
                }
                lastHandledJobPhaseKey = phaseKey
            } catch {
                generationStatusMessage = "音眸任务已完成，但刷新内容失败"
            }
        case .failed, .canceled:
            insightJobReconcileTask?.cancel()
            insightJobReconcileTask = nil
            insightGenerationState = .error
            generationStatusMessage = job.errorMessage?.isEmpty == false ? job.errorMessage : "音眸任务未完成"
            lastHandledJobPhaseKey = phaseKey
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
            for _ in 0..<24 {
                try? await Task.sleep(nanoseconds: 10_000_000_000)
                guard !Task.isCancelled else { return }
                let stillActive = await MainActor.run {
                    self.lyricsLoadSequence == requestToken
                        && self.activeInsightJob?.id == jobID
                        && self.activeInsightJob?.phase.isTerminal == false
                }
                guard stillActive else { return }
                await coordinator.reconcileIfNeeded(using: server)
            }
        }
    }

    func currentLineID(forPreviewTime previewTime: TimeInterval) -> UUID? {
        guard lyricLines.contains(where: { $0.time != nil }) else { return nil }
        var current: LyricLine?
        for line in lyricLines {
            guard let time = line.time else { continue }
            if time <= previewTime {
                current = line
            } else {
                break
            }
        }
        return current?.id
    }

    private func resolveArtworkInBackground(
        using server: ServerConfig,
        requestKey: String,
        albumID: Int64?,
        artist: String,
        album: String?
    ) {
        let validAlbumID = (albumID ?? 0) > 0 ? albumID : nil
        let trimmedAlbum = album?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard validAlbumID != nil || !trimmedAlbum.isEmpty else { return }

        Task { [weak self] in
            guard let self else { return }
            let resolved = await artworkResolveService.resolveArtworkResource(
                using: server,
                albumID: validAlbumID,
                albumArtist: artist,
                artist: artist,
                album: trimmedAlbum,
                artworkKey: nil
            )
            guard self.artworkRequestKey == requestKey else { return }
            self.applyResolvedArtwork(resolved)
            self.logger.debug("解析曲目封面完成 艺人=\(artist, privacy: .public) 专辑=\(trimmedAlbum, privacy: .public) 封面=\(self.describeArtworkURL(resolved?.remoteURL), privacy: .public)")
        }
    }

    private func applyResolvedArtwork(_ resource: ResolvedArtworkResource?) {
        let normalized = resource?.isEmpty == true ? nil : resource
        resolvedArtworkResource = normalized
        resolvedArtworkURL = normalized?.remoteURL
        #if os(iOS)
        Task {
            _ = await LiveActivityArtworkStore.shared.prefetch(resource: normalized)
        }
        #endif
    }

    private func describeArtworkURL(_ artworkURL: String?) -> String {
        guard let artworkURL else { return "空" }
        let trimmed = artworkURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "空字符串" }
        guard let url = URL(string: trimmed) else { return "非法地址" }
        let host = url.host ?? "无主机"
        let file = url.lastPathComponent.isEmpty ? "无文件名" : url.lastPathComponent
        return "\(url.scheme ?? "无协议")://\(host)/\(file)"
    }

    private func fetchTrackInsights(
        using client: APIClient,
        trackID: Int64?,
        artist: String,
        album: String?,
        track: String,
        trackNumber: Int?,
        discNumber: Int?
    ) async throws -> TrackInsightResponse {
        var items: [URLQueryItem] = [
            URLQueryItem(name: "artist", value: artist),
            URLQueryItem(name: "album", value: album ?? ""),
            URLQueryItem(name: "track", value: track),
            URLQueryItem(name: "trackNumber", value: trackNumber.map(String.init)),
            URLQueryItem(name: "discNumber", value: discNumber.map(String.init))
        ]
        if let trackID, trackID > 0 {
            items.insert(URLQueryItem(name: "track_id", value: String(trackID)), at: 0)
        }
        return try await client.getJSON(
            path: APIPath.trackInsight,
            queryItems: items
        )
    }

    private func fetchTrackIdentity(
        using client: APIClient,
        trackID: Int64?,
        artist: String,
        album: String?,
        track: String,
        trackNumber: Int?,
        discNumber: Int?
    ) async -> (albumID: Int64?, albumTitle: String?) {
        let validTrackID = (trackID ?? 0) > 0 ? trackID : nil
        let trimmedAlbum = album?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if validTrackID == nil {
            guard !artist.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                  !trimmedAlbum.isEmpty,
                  !track.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
                return (nil, nil)
            }
        }

        var items: [URLQueryItem] = [
            URLQueryItem(name: "artist", value: artist),
            URLQueryItem(name: "album", value: trimmedAlbum),
            URLQueryItem(name: "trackName", value: track),
            URLQueryItem(name: "trackNumber", value: trackNumber.map(String.init)),
            URLQueryItem(name: "discNumber", value: discNumber.map(String.init))
        ]
        if let validTrackID {
            items.insert(URLQueryItem(name: "track_id", value: String(validTrackID)), at: 0)
        }

        do {
            let response: TrackIdentityDetailResponse = try await client.getJSON(
                path: APIPath.track,
                queryItems: items
            )
            let resolvedID = (response.albumID ?? 0) > 0 ? response.albumID : nil
            let trimmedTitle = response.album?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            return (resolvedID, trimmedTitle.isEmpty ? nil : trimmedTitle)
        } catch {
            return (nil, nil)
        }
    }

    private static func recommendedInsightIndex(in insights: [Insight], recommendedInsightID: Int64?) -> Int {
        guard let recommendedInsightID,
              let index = insights.firstIndex(where: { $0.id == recommendedInsightID }) else {
            return 0
        }
        return index
    }

    private func fetchTrackInsightDetail(using client: APIClient, id: Int64) async throws -> Insight {
        try await client.getJSON(
            path: APIPath.insightDetail(id: id),
            queryItems: [
                URLQueryItem(name: "analysis_target_type", value: InsightTargetType.track.rawValue)
            ]
        )
    }

    private func fetchAIPlatforms(using server: ServerConfig) async throws -> [AIPlatformOption] {
        try await modelSelectionStore.fetchPlatforms(using: server)
    }

    private func fetchAIModels(using server: ServerConfig, platformID: String) async throws -> [AIModelOption] {
        try await modelSelectionStore.fetchModels(using: server, platformID: platformID)
    }

    private func savePreferredSelections(platformID: String, modelID: String, for server: ServerConfig) {
        modelSelectionStore.savePreferredSelections(platformID: platformID, modelID: modelID, for: server)
    }

    private func resolvePreferredPlatform(using server: ServerConfig, platforms: [AIPlatformOption]) -> String {
        modelSelectionStore.resolvePreferredPlatform(using: server, platforms: platforms)
    }

    private func resolvePreferredModel(using server: ServerConfig, platformID: String, models: [AIModelOption]) -> String {
        modelSelectionStore.resolvePreferredModel(
            using: server,
            platformID: platformID,
            platforms: availableAIPlatforms,
            models: models
        )
    }
}
