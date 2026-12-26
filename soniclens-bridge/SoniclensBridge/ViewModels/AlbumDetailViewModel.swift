import Foundation
import OSLog

struct AlbumDiscGroup: Identifiable, Equatable {
    let discNumber: Int?
    let tracks: [Track]

    var id: String {
        discNumber.map { "disc-\($0)" } ?? "disc-unknown"
    }

    var title: String {
        if let discNumber {
            return "光盘 \(discNumber)"
        }
        return "未标记光盘"
    }
}

struct AlbumTrackPresentation: Equatable {
    let discGroups: [AlbumDiscGroup]
    let trackCount: Int
    let analyzedTrackCount: Int
    let totalDuration: Int64

    static let empty = AlbumTrackPresentation(discGroups: [], trackCount: 0, analyzedTrackCount: 0, totalDuration: 0)

    static func build(from tracks: [Track]) -> AlbumTrackPresentation {
        let grouped = Dictionary(grouping: tracks) { track in
            track.discNumber
        }

        let discGroups = grouped
            .map { discNumber, tracks in
                AlbumDiscGroup(discNumber: discNumber, tracks: tracks.sorted(by: trackOrder))
            }
            .sorted { lhs, rhs in
                switch (lhs.discNumber, rhs.discNumber) {
                case let (l?, r?):
                    return l < r
                case (_?, nil):
                    return true
                case (nil, _?):
                    return false
                case (nil, nil):
                    return false
                }
            }

        let analyzedTrackCount = tracks.filter(\.hasInsight).count
        let totalDuration = tracks.compactMap(\.duration).reduce(0, +)
        return AlbumTrackPresentation(
            discGroups: discGroups,
            trackCount: tracks.count,
            analyzedTrackCount: analyzedTrackCount,
            totalDuration: totalDuration
        )
    }

    private static func trackOrder(_ lhs: Track, _ rhs: Track) -> Bool {
        let lhsTrack = lhs.trackNumber ?? Int.max
        let rhsTrack = rhs.trackNumber ?? Int.max
        if lhsTrack != rhsTrack {
            return lhsTrack < rhsTrack
        }
        return lhs.id < rhs.id
    }
}

@MainActor
final class AlbumDetailViewModel: ObservableObject {
    @Published var detail: AlbumDetail?
    @Published var resolvedArtworkURL: String?
    @Published var resolvedArtworkResource: ResolvedArtworkResource?
    @Published var candidates: [ReleaseCandidate] = []
    @Published var albumInsights: [AlbumInsight] = []
    @Published var neodbContext: AlbumNeoDBContextPreview?
    @Published var listeningStats: AlbumListeningStats?
    @Published var isLoadingNeoDB: Bool = false
    @Published var isLoadingNeoDBComments: Bool = false
    @Published var didAttemptNeoDBAutoMatch: Bool = false
    @Published var neodbCandidates: [AlbumNeoDBCandidate] = []
    @Published var isSearchingNeoDBCandidates: Bool = false
    @Published var isMutatingNeoDB: Bool = false
    @Published var neodbErrorMessage: String?
    @Published var favoriteTrackIDs: Set<Int64> = []
    @Published var trackPresentation: AlbumTrackPresentation = .empty
    @Published var isLoading: Bool = false
    @Published var isSearchingCandidates: Bool = false
    @Published var errorMessage: String?
    @Published var albumInsightGenerationState: InsightGenerationState = .idle
    @Published var selectedInsightIndex: Int = 0
    @Published var insightViewMode: InsightViewMode = .current
    @Published var availableAIPlatforms: [AIPlatformOption] = []
    @Published var availableAIModels: [AIModelOption] = []
    @Published var selectedAIPlatform: String = ""
    @Published var selectedAIModel: String = ""
    @Published var isModelPickerPresented: Bool = false
    @Published var generationStatusMessage: String?
    @Published private(set) var activeInsightJob: InsightAnalysisJob?
    private let artworkResolveService = ArtworkResolveService.shared
    private var artworkRequestAlbumID: Int64 = 0
    private var neodbLoadTask: Task<Void, Never>?
    private var neodbRequestAlbumID: Int64 = 0
    private var listeningStatsTask: Task<Void, Never>?
    private var listeningStatsAlbumID: Int64 = 0
    private var favoriteObserver: NSObjectProtocol?
    private static var aiPlatformCache: [String: [AIPlatformOption]] = [:]
    private static var aiModelCache: [String: [String: [AIModelOption]]] = [:]
    private let preferredPlatformStoragePrefix = "soniclens.bridge.preferred_album_ai_platform."
    private let preferredModelStoragePrefix = "soniclens.bridge.preferred_album_ai_model."
    private let legacyPreferredModelStoragePrefix = "soniclens.bridge.preferred_album_ai_model_legacy."
    private var lastHandledJobPhaseKey: String?
    private let logger = Logger(subsystem: "com.vincentchyu.soniclens-bridge", category: "AlbumDetailViewModel")

    init() {
        favoriteObserver = NotificationCenter.default.addObserver(
            forName: .libraryFavoriteDidChange,
            object: nil,
            queue: .main
        ) { [weak self] notification in
            guard let change = notification.object as? LibraryFavoriteChange else { return }
            Task { @MainActor [weak self] in
                self?.handleFavoriteChange(change)
            }
        }
    }

    deinit {
        if let favoriteObserver {
            NotificationCenter.default.removeObserver(favoriteObserver)
        }
    }

    func refreshTracks(using server: ServerConfig, albumID: Int64, favoriteKeys: Set<String> = []) async {
        let client = APIClient(baseURL: server.baseURL)
        do {
            let loadedDetail: AlbumDetail = try await client.getJSON(path: "/api/albums/\(albumID)")
            detail = loadedDetail
            favoriteTrackIDs = Self.makeFavoriteTrackIDs(detail: loadedDetail, favoriteKeys: favoriteKeys)
            trackPresentation = AlbumTrackPresentation.build(from: loadedDetail.tracks)
            let refreshedArtwork = ResolvedArtworkResource(
                remoteURL: ArtworkURLResolver.resolveArtworkPath(loadedDetail.coverArtURL, artworkBaseURL: server.artworkBaseURL, apiBaseURL: server.baseURL),
                coverArtObjectKey: loadedDetail.coverArtObjectKey
            )
            if !refreshedArtwork.isEmpty {
                applyResolvedArtwork(refreshedArtwork)
            }
            startListeningStatsLoad(using: server, albumID: albumID)
        } catch {
            logger.debug("静默刷新专辑曲目列表失败 album_id=\(albumID, privacy: .public) error=\(error.localizedDescription, privacy: .public)")
        }
    }

    func load(using server: ServerConfig, albumID: Int64, favoriteKeys: Set<String> = []) async {
        isLoading = true
        errorMessage = nil
        generationStatusMessage = nil
        neodbLoadTask?.cancel()
        neodbLoadTask = nil
        neodbRequestAlbumID = albumID
        listeningStatsTask?.cancel()
        listeningStatsTask = nil
        listeningStatsAlbumID = albumID
        listeningStats = nil
        isLoadingNeoDB = false
        isLoadingNeoDBComments = false
        didAttemptNeoDBAutoMatch = false
        neodbContext = nil
        neodbCandidates = []
        neodbErrorMessage = nil
        artworkRequestAlbumID = albumID
        let client = APIClient(baseURL: server.baseURL)
        do {
            let loadedDetail: AlbumDetail = try await client.getJSON(path: "/api/albums/\(albumID)")
            detail = loadedDetail
            favoriteTrackIDs = Self.makeFavoriteTrackIDs(detail: loadedDetail, favoriteKeys: favoriteKeys)
            trackPresentation = AlbumTrackPresentation.build(from: loadedDetail.tracks)
            applyResolvedArtwork(
                ResolvedArtworkResource(
                    remoteURL: ArtworkURLResolver.resolveArtworkPath(loadedDetail.coverArtURL, artworkBaseURL: server.artworkBaseURL, apiBaseURL: server.baseURL),
                    coverArtObjectKey: loadedDetail.coverArtObjectKey
                )
            )
            logger.debug(
                "专辑详情初始封面已解析 album_id=\(albumID, privacy: .public) 专辑=\(loadedDetail.displayName, privacy: .public) 封面=\(self.describeArtworkURL(self.resolvedArtworkURL), privacy: .public)"
            )
            isLoading = false
            resolveArtworkInBackground(using: server, detail: loadedDetail)
            startNeoDBContextLoad(using: server, albumID: albumID)
            startListeningStatsLoad(using: server, albumID: albumID)
            async let candidateRequest: [ReleaseCandidate] = (try? await client.getJSON(path: "\(APIPath.musicBrainzCandidates)/\(albumID)")) ?? []
            async let insightRequest: AlbumInsightResponse? = (try? await fetchAlbumInsights(using: client, albumID: albumID))
            candidates = await candidateRequest
            let insightResponse = await insightRequest
            albumInsights = insightResponse?.insights ?? []
            selectedInsightIndex = Self.recommendedInsightIndex(
                in: albumInsights,
                recommendedInsightID: insightResponse?.recommendedInsightID
            )
            insightViewMode = .current
        } catch {
            errorMessage = "专辑详情加载失败"
            trackPresentation = .empty
            albumInsights = []
            isLoading = false
        }
    }

    private func startNeoDBContextLoad(using server: ServerConfig, albumID: Int64) {
        neodbLoadTask?.cancel()
        neodbRequestAlbumID = albumID
        let client = APIClient(baseURL: server.baseURL)
        neodbLoadTask = Task { [weak self] in
            // 阶段 1：优先读取本地数据库已绑定的 NeoDB 资料（纯查库毫秒级返回），避免被远端评论外呼阻塞渲染
            let snapshot: AlbumNeoDBMutationResponse? = try? await client.getJSON(
                path: APIPath.albumNeoDB(albumID: albumID)
            )
            guard !Task.isCancelled else { return }

            if let snapshot, snapshot.bound == true, let boundAlbum = snapshot.data {
                await MainActor.run {
                    guard let self, self.neodbRequestAlbumID == albumID else { return }
                    self.isLoadingNeoDB = false
                    self.didAttemptNeoDBAutoMatch = false
                    self.neodbContext = AlbumNeoDBContextPreview(
                        albumID: albumID,
                        bound: true,
                        album: boundAlbum,
                        comments: [],
                        reviews: [],
                        filteredSelfCount: 0
                    )
                    self.isLoadingNeoDBComments = true
                }

                // 阶段 2：仅在后台异步补充社区短评，失败或超时时完整保留已渲染的简介与评分
                let loadedComments: AlbumNeoDBContextPreview? = try? await client.getJSON(
                    path: APIPath.albumNeoDBContextPreview(albumID: albumID),
                    queryItems: [
                        URLQueryItem(name: "comment_limit", value: "5"),
                        URLQueryItem(name: "review_limit", value: "0"),
                        URLQueryItem(name: "auto_match", value: "0")
                    ]
                )
                guard !Task.isCancelled else { return }
                await MainActor.run {
                    guard let self, self.neodbRequestAlbumID == albumID else { return }
                    self.isLoadingNeoDBComments = false
                    if let loadedComments, loadedComments.bound, loadedComments.album != nil {
                        self.neodbContext = loadedComments
                    }
                }
                return
            }

            // 本地未绑定：才尝试服务端按需高置信度自动匹配（超过 150ms 时展示顶部轻量加载胶囊）
            let delayIndicatorTask = Task { [weak self] in
                try? await Task.sleep(nanoseconds: 150_000_000)
                guard !Task.isCancelled else { return }
                await MainActor.run {
                    guard let self, self.neodbRequestAlbumID == albumID else { return }
                    if self.neodbContext == nil {
                        self.isLoadingNeoDB = true
                    }
                }
            }

            let loadedNeoDB: AlbumNeoDBContextPreview? = try? await client.getJSON(
                path: APIPath.albumNeoDBContextPreview(albumID: albumID),
                queryItems: [
                    URLQueryItem(name: "comment_limit", value: "5"),
                    URLQueryItem(name: "review_limit", value: "0"),
                    URLQueryItem(name: "auto_match", value: "1")
                ]
            )
            delayIndicatorTask.cancel()

            guard !Task.isCancelled else { return }
            await MainActor.run {
                guard let self, self.neodbRequestAlbumID == albumID else { return }
                self.isLoadingNeoDB = false
                self.isLoadingNeoDBComments = false
                if let loadedNeoDB, loadedNeoDB.bound, loadedNeoDB.album != nil {
                    self.neodbContext = loadedNeoDB
                    self.didAttemptNeoDBAutoMatch = false
                } else {
                    self.neodbContext = nil
                    if loadedNeoDB != nil {
                        self.didAttemptNeoDBAutoMatch = true
                    }
                }
            }
        }
    }

    private func startListeningStatsLoad(using server: ServerConfig, albumID: Int64) {
        listeningStatsTask?.cancel()
        listeningStatsAlbumID = albumID
        let client = APIClient(baseURL: server.baseURL)
        listeningStatsTask = Task { [weak self] in
            do {
                let stats: AlbumListeningStats = try await client.getJSON(
                    path: APIPath.albumListeningStats(albumID: albumID)
                )
                guard !Task.isCancelled else { return }
                await MainActor.run {
                    guard let self, self.listeningStatsAlbumID == albumID else { return }
                    self.listeningStats = stats
                }
            } catch {
                guard !Task.isCancelled else { return }
                self?.logger.debug("加载专辑聆听统计失败 album_id=\(albumID, privacy: .public) error=\(error.localizedDescription, privacy: .public)")
            }
        }
    }

    func loadAlbumInsights(using server: ServerConfig, albumID: Int64) async {
        let client = APIClient(baseURL: server.baseURL)
        do {
            let response = try await fetchAlbumInsights(using: client, albumID: albumID)
            albumInsights = response.insights
            selectedInsightIndex = Self.recommendedInsightIndex(
                in: albumInsights,
                recommendedInsightID: response.recommendedInsightID
            )
        } catch {
            albumInsights = []
        }
    }

    func refreshCandidates(using server: ServerConfig, albumID: Int64) async {
        let client = APIClient(baseURL: server.baseURL)
        do {
            candidates = try await client.getJSON(path: "\(APIPath.musicBrainzCandidates)/\(albumID)")
        } catch {
            // ignore candidate errors
        }
    }

    func searchCandidates(using server: ServerConfig, albumID: Int64) async {
        guard !isSearchingCandidates else { return }
        isSearchingCandidates = true
        defer { isSearchingCandidates = false }
        let client = APIClient(baseURL: server.baseURL)
        do {
            struct Ok: Decodable { let status: String }
            _ = try await client.getJSON(path: "\(APIPath.musicBrainzSearchReleases)/\(albumID)") as Ok
            await refreshCandidates(using: server, albumID: albumID)
        } catch {
            // ignore search errors
        }
    }

    func confirmSelection(using server: ServerConfig, albumID: Int64, candidate: ReleaseCandidate) async {
        let client = APIClient(baseURL: server.baseURL)
        do {
            struct Ok: Decodable { let status: String }
            let req = LinkAlbumRequest(albumID: albumID, releaseMBID: candidate.id, mbid: candidate.mbid)
            _ = try await client.postJSON(path: APIPath.musicBrainzLinkAlbum, body: req) as Ok
            await load(using: server, albumID: albumID)
        } catch {
            // ignore link errors
        }
    }

    func reloadNeoDBContext(using server: ServerConfig, albumID: Int64, autoMatch: Bool = false) async {
        let client = APIClient(baseURL: server.baseURL)
        do {
            var queryItems = [
                URLQueryItem(name: "comment_limit", value: "5"),
                URLQueryItem(name: "review_limit", value: "0")
            ]
            if autoMatch {
                queryItems.append(URLQueryItem(name: "auto_match", value: "1"))
            }
            let preview: AlbumNeoDBContextPreview = try await client.getJSON(
                path: APIPath.albumNeoDBContextPreview(albumID: albumID),
                queryItems: queryItems
            )
            if preview.bound && preview.album != nil {
                neodbContext = preview
                didAttemptNeoDBAutoMatch = false
            } else {
                neodbContext = nil
                didAttemptNeoDBAutoMatch = true
            }
        } catch {
            // 静默保持现状
        }
    }

    func searchNeoDBCandidates(using server: ServerConfig, albumID: Int64, query: String = "") async {
        guard !isSearchingNeoDBCandidates else { return }
        isSearchingNeoDBCandidates = true
        neodbErrorMessage = nil
        defer { isSearchingNeoDBCandidates = false }

        let client = APIClient(baseURL: server.baseURL)
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        let queryItems = trimmed.isEmpty ? [] : [URLQueryItem(name: "q", value: trimmed)]
        do {
            let response: AlbumNeoDBCandidatesResponse = try await client.getJSON(
                path: APIPath.albumNeoDBCandidates(albumID: albumID),
                queryItems: queryItems,
                timeout: 15
            )
            neodbCandidates = response.candidates
        } catch {
            neodbErrorMessage = "搜索 NeoDB 候选失败：\(error.localizedDescription)"
        }
    }

    @discardableResult
    func bindNeoDB(using server: ServerConfig, albumID: Int64, target: String) async -> Bool {
        let trimmed = target.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            neodbErrorMessage = "请输入 NeoDB 专辑链接或 UUID"
            return false
        }
        guard !isMutatingNeoDB else { return false }
        isMutatingNeoDB = true
        neodbErrorMessage = nil
        defer { isMutatingNeoDB = false }

        let client = APIClient(baseURL: server.baseURL)
        do {
            let _: AlbumNeoDBMutationResponse = try await client.postJSON(
                path: APIPath.albumNeoDBBind(albumID: albumID),
                body: BindAlbumNeoDBRequest(neodbURL: trimmed),
                timeout: 15
            )
            await reloadNeoDBContext(using: server, albumID: albumID)
            return true
        } catch {
            neodbErrorMessage = "绑定 NeoDB 失败：\(error.localizedDescription)"
            return false
        }
    }

    func refreshNeoDB(using server: ServerConfig, albumID: Int64) async {
        guard !isMutatingNeoDB else { return }
        isMutatingNeoDB = true
        neodbErrorMessage = nil
        defer { isMutatingNeoDB = false }

        let client = APIClient(baseURL: server.baseURL)
        do {
            let _: AlbumNeoDBMutationResponse = try await client.postJSON(
                path: APIPath.albumNeoDBRefresh(albumID: albumID),
                timeout: 15
            )
            await reloadNeoDBContext(using: server, albumID: albumID)
        } catch {
            neodbErrorMessage = "刷新 NeoDB 资料失败：\(error.localizedDescription)"
        }
    }

    func unbindNeoDB(using server: ServerConfig, albumID: Int64) async {
        guard !isMutatingNeoDB else { return }
        isMutatingNeoDB = true
        neodbErrorMessage = nil
        defer { isMutatingNeoDB = false }

        let client = APIClient(baseURL: server.baseURL)
        do {
            let _: AlbumNeoDBMutationResponse = try await client.deleteJSON(
                path: APIPath.albumNeoDB(albumID: albumID),
                timeout: 12
            )
            neodbContext = nil
            didAttemptNeoDBAutoMatch = true
            await searchNeoDBCandidates(using: server, albumID: albumID)
        } catch {
            neodbErrorMessage = "解除 NeoDB 绑定失败：\(error.localizedDescription)"
        }
    }

    func beginAlbumInsightGeneration(using server: ServerConfig) async {
        guard albumInsightGenerationState != .loadingModels, albumInsightGenerationState != .generating else { return }
        generationStatusMessage = nil
        albumInsightGenerationState = .loadingModels

        do {
            let platforms = try await fetchAIPlatforms(using: server)
            guard !platforms.isEmpty else {
                albumInsightGenerationState = .error
                generationStatusMessage = "当前服务器没有可用平台"
                return
            }

            availableAIPlatforms = platforms
            let preferredPlatform = resolvePreferredPlatform(using: server, platforms: platforms)
            try await selectAIPlatform(preferredPlatform, using: server)
            guard !availableAIModels.isEmpty else {
                albumInsightGenerationState = .error
                generationStatusMessage = "当前平台没有可用模型"
                return
            }
            isModelPickerPresented = true
            albumInsightGenerationState = .selectingModel
        } catch {
            albumInsightGenerationState = .error
            generationStatusMessage = "加载模型列表失败"
        }
    }

    func dismissModelPicker() {
        isModelPickerPresented = false
        if albumInsightGenerationState == .selectingModel {
            albumInsightGenerationState = .idle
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

    func confirmAlbumInsightGeneration(
        using server: ServerConfig,
        coordinator: InsightAnalysisCoordinator,
        albumID: Int64
    ) async {
        guard !selectedAIPlatform.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            albumInsightGenerationState = .error
            generationStatusMessage = "请选择平台后再生成"
            return
        }
        guard !selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            albumInsightGenerationState = .error
            generationStatusMessage = "请选择模型后再生成"
            return
        }
        guard albumInsightGenerationState != .generating else { return }

        generationStatusMessage = nil
        isModelPickerPresented = false
        albumInsightGenerationState = .generating

        do {
            logger.info("确认专辑音眸生成 album_id=\(albumID, privacy: .public) 专辑=\(self.detail?.name ?? "", privacy: .public) 封面=\(self.describeArtworkURL(self.resolvedArtworkURL), privacy: .public)")
            let job = try await coordinator.startAlbumInsightJob(
                using: server,
                albumID: albumID,
                artist: detail?.artist ?? "",
                album: detail?.name ?? "",
                artworkResource: resolvedArtworkResource,
                provider: selectedAIPlatform,
                model: selectedAIModel
            )
            savePreferredSelections(platformID: selectedAIPlatform, modelID: selectedAIModel, for: server)
            await syncInsightJob(job, using: server, albumID: albumID, forceRefresh: false)
        } catch {
            albumInsightGenerationState = .error
            generationStatusMessage = "专辑音眸任务启动失败，请稍后重试"
        }
    }

    func syncInsightJob(
        _ job: InsightAnalysisJob?,
        using server: ServerConfig,
        albumID: Int64,
        forceRefresh: Bool = false
    ) async {
        guard let job, job.matches(albumID: albumID) else {
            activeInsightJob = nil
            if albumInsightGenerationState == .generating {
                albumInsightGenerationState = .idle
            }
            return
        }

        activeInsightJob = job
        let phaseKey = "\(job.id)::\(job.phase.rawValue)"
        switch job.phase {
        case .queued, .running:
            albumInsightGenerationState = .generating
            let summary = job.progressSummary
            if summary.hasStructuredProgress {
                let parts = [summary.stepRatioText.map { "第 \($0) 步" }, summary.currentStepLabel, summary.remainingText]
                    .compactMap { $0 }
                generationStatusMessage = parts.joined(separator: " · ")
            } else {
                generationStatusMessage = "专辑音眸已进入后台任务，切到桌面后可在灵动岛查看进度。"
            }
        case .completed:
            albumInsightGenerationState = .success
            generationStatusMessage = job.resultAvailable ? "专辑音眸已完成" : "专辑音眸任务已完成，当前暂无可展示内容"
            guard forceRefresh || lastHandledJobPhaseKey != phaseKey else { return }
            do {
                let client = APIClient(baseURL: server.baseURL)
                if let resultInsightID = job.resultInsightID {
                    let detail = try await fetchAlbumInsightDetail(using: client, id: resultInsightID)
                    albumInsights = [detail]
                    selectedInsightIndex = 0
                } else {
                    let response = try await fetchAlbumInsights(using: client, albumID: albumID)
                    albumInsights = response.insights
                    selectedInsightIndex = Self.recommendedInsightIndex(
                        in: albumInsights,
                        recommendedInsightID: response.recommendedInsightID
                    )
                }
                lastHandledJobPhaseKey = phaseKey
            } catch {
                generationStatusMessage = "专辑音眸任务已完成，但刷新内容失败"
            }
        case .failed, .canceled:
            albumInsightGenerationState = .error
            generationStatusMessage = job.errorMessage?.isEmpty == false ? job.errorMessage : "专辑音眸任务未完成"
            lastHandledJobPhaseKey = phaseKey
        }
    }

    private func resolveArtworkInBackground(using server: ServerConfig, detail: AlbumDetail) {
        if let resource = resolvedArtworkResource, resource.remoteURL != nil, resource.coverArtObjectKey != nil {
            return
        }
        let requestedAlbumID = detail.id
        Task { [weak self] in
            guard let self else { return }
            let resolved = await artworkResolveService.resolveArtworkResource(
                using: server,
                albumID: detail.id,
                albumArtist: detail.artist,
                artist: detail.artist,
                album: detail.name,
                albumSubtitle: detail.nameSubtitle,
                artworkKey: detail.coverArtObjectKey
            )
            guard self.artworkRequestAlbumID == requestedAlbumID else { return }
            self.applyResolvedArtwork(resolved)
            self.logger.debug(
                "补全专辑封面完成 album_id=\(requestedAlbumID, privacy: .public) 专辑=\(detail.displayName, privacy: .public) 封面=\(self.describeArtworkURL(resolved?.remoteURL), privacy: .public)"
            )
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

    private func handleFavoriteChange(_ change: LibraryFavoriteChange) {
        guard let detail else { return }
        guard detail.artist == change.artist, detail.name == change.album else { return }

        let isFavorited = change.appleMusic || change.lastfm
        let matchingIDs = detail.tracks.compactMap { track -> Int64? in
            guard track.track == change.track,
                  track.trackNumber == change.trackNumber,
                  track.discNumber == change.discNumber else {
                return nil
            }
            return track.id
        }

        guard !matchingIDs.isEmpty else { return }
        if isFavorited {
            favoriteTrackIDs.formUnion(matchingIDs)
        } else {
            favoriteTrackIDs.subtract(matchingIDs)
        }
    }

    private static func makeFavoriteTrackIDs(detail: AlbumDetail, favoriteKeys: Set<String>) -> Set<Int64> {
        Set(detail.tracks.compactMap { track in
            if track.isFavorited {
                return track.id
            }
            let key = [track.artist, detail.name, track.track, String(track.trackNumber ?? 0), String(track.discNumber ?? 0)]
                .joined(separator: "•")
            return favoriteKeys.contains(key) ? track.id : nil
        })
    }

    private func fetchAlbumInsights(using client: APIClient, albumID: Int64) async throws -> AlbumInsightResponse {
        try await client.getJSON(
            path: APIPath.albumInsight,
            queryItems: [URLQueryItem(name: "albumID", value: String(albumID))]
        )
    }

    private static func recommendedInsightIndex(
        in insights: [AlbumInsight],
        recommendedInsightID: Int64?
    ) -> Int {
        guard let recommendedInsightID,
              let index = insights.firstIndex(where: { $0.id == recommendedInsightID }) else {
            return 0
        }
        return index
    }

    private func fetchAlbumInsightDetail(using client: APIClient, id: Int64) async throws -> AlbumInsight {
        try await client.getJSON(
            path: APIPath.insightDetail(id: id),
            queryItems: [
                URLQueryItem(name: "analysis_target_type", value: InsightTargetType.album.rawValue)
            ]
        )
    }

    private func fetchAIPlatforms(using server: ServerConfig) async throws -> [AIPlatformOption] {
        let cacheKey = server.baseURL.absoluteString
        if let cached = Self.aiPlatformCache[cacheKey], !cached.isEmpty {
            return cached
        }

        let client = APIClient(baseURL: server.baseURL)
        let response: AIPlatformListResponse = try await client.getJSON(path: APIPath.aiModels)
        let platforms = response.platforms
        Self.aiPlatformCache[cacheKey] = platforms
        return platforms
    }

    private func fetchAIModels(using server: ServerConfig, platformID: String) async throws -> [AIModelOption] {
        let cacheKey = server.baseURL.absoluteString
        if let cached = Self.aiModelCache[cacheKey]?[platformID], !cached.isEmpty {
            return cached
        }

        let client = APIClient(baseURL: server.baseURL)
        let response: AIModelListResponse = try await client.getJSON(path: APIPath.aiPlatformModels(platformID: platformID))
        let models = response.models
        var scopedCache = Self.aiModelCache[cacheKey] ?? [:]
        scopedCache[platformID] = models
        Self.aiModelCache[cacheKey] = scopedCache
        return models
    }

    private func preferredPlatformStorageKey(for server: ServerConfig) -> String {
        preferredPlatformStoragePrefix + server.baseURL.absoluteString
    }

    private func preferredModelStorageKey(for server: ServerConfig) -> String {
        preferredModelStoragePrefix + server.baseURL.absoluteString
    }

    private func legacyPreferredModelStorageKey(for server: ServerConfig) -> String {
        legacyPreferredModelStoragePrefix + server.baseURL.absoluteString
    }

    private func savePreferredSelections(platformID: String, modelID: String, for server: ServerConfig) {
        UserDefaults.standard.set(platformID, forKey: preferredPlatformStorageKey(for: server))
        UserDefaults.standard.set(modelID, forKey: preferredModelStorageKey(for: server))
    }

    private func resolvePreferredPlatform(using server: ServerConfig, platforms: [AIPlatformOption]) -> String {
        let stored = UserDefaults.standard.string(forKey: preferredPlatformStorageKey(for: server))?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if platforms.contains(where: { $0.id == stored }) {
            return stored
        }

        let legacy = UserDefaults.standard.string(forKey: preferredModelStorageKey(for: server))?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if platforms.contains(where: { $0.id == legacy }) {
            UserDefaults.standard.set(legacy, forKey: preferredPlatformStorageKey(for: server))
            UserDefaults.standard.set("", forKey: preferredModelStorageKey(for: server))
            UserDefaults.standard.set(legacy, forKey: legacyPreferredModelStorageKey(for: server))
            return legacy
        }

        return platforms.first?.id ?? ""
    }

    private func resolvePreferredModel(using server: ServerConfig, platformID: String, models: [AIModelOption]) -> String {
        let stored = UserDefaults.standard.string(forKey: preferredModelStorageKey(for: server))?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if models.contains(where: { $0.id == stored }) {
            return stored
        }

        if let platform = availableAIPlatforms.first(where: { $0.id == platformID }),
           let defaultModel = platform.defaultModel,
           models.contains(where: { $0.id == defaultModel }) {
            return defaultModel
        }
        if let defaultOption = models.first(where: \.isDefault) {
            return defaultOption.id
        }
        return models.first?.id ?? ""
    }
}
