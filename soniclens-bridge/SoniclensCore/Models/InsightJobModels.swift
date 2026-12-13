import Foundation

enum InsightJobStepStatus: String, Codable, Hashable {
    case pending
    case running
    case completed
    case skipped
    case degraded
    case failed

    var isDone: Bool {
        switch self {
        case .completed, .skipped, .degraded:
            return true
        default:
            return false
        }
    }

    var displayLabel: String {
        switch self {
        case .pending:
            return "待执行"
        case .running:
            return "进行中"
        case .completed:
            return "已完成"
        case .skipped:
            return "已跳过"
        case .degraded:
            return "已降级"
        case .failed:
            return "失败"
        }
    }
}

struct InsightAnalysisJobStep: Codable, Identifiable, Hashable {
    let index: Int
    let code: String
    let label: String
    let status: InsightJobStepStatus
    let note: String?
    let attempt: Int?
    let startedAt: String?
    let finishedAt: String?
    let durationMs: Int64?

    var id: String { "\(index)-\(code)" }

    enum CodingKeys: String, CodingKey {
        case index
        case code
        case label
        case status
        case note
        case attempt
        case startedAt = "started_at"
        case finishedAt = "finished_at"
        case durationMs = "duration_ms"
    }

    init(
        index: Int,
        code: String,
        label: String,
        status: InsightJobStepStatus,
        note: String? = nil,
        attempt: Int? = nil,
        startedAt: String? = nil,
        finishedAt: String? = nil,
        durationMs: Int64? = nil
    ) {
        self.index = index
        self.code = code
        self.label = label
        self.status = status
        self.note = note
        self.attempt = attempt
        self.startedAt = startedAt
        self.finishedAt = finishedAt
        self.durationMs = durationMs
    }

    var formattedDuration: String? {
        guard let durationMs, durationMs > 0 else { return nil }
        if durationMs < 1000 {
            return "\(durationMs)ms"
        }
        return String(format: "%.1fs", Double(durationMs) / 1000.0)
    }
}

struct InsightJobProgressSummary: Hashable {
    let percent: Int
    let currentIndex: Int
    let totalSteps: Int
    let doneSteps: Int
    let remainingSteps: Int
    let stepRatioText: String?
    let remainingText: String?
    let currentStepLabel: String
    let steps: [InsightAnalysisJobStep]
    let hasStructuredProgress: Bool
}

struct InsightAnalysisJob: Codable, Identifiable, Hashable {
    let id: String
    let targetType: InsightTargetType
    let albumID: Int64?
    let artist: String
    let album: String
    let track: String
    let trackNumber: Int?
    let discNumber: Int?
    let provider: String
    let model: String
    let providerDisplayName: String?
    let modelDisplayName: String?
    let clientPlatform: String?
    let resultInsightID: Int64?
    let phase: InsightJobPhase
    let resultAvailable: Bool
    let currentStepCode: String?
    let currentStep: String?
    let currentStepIndex: Int?
    let totalSteps: Int?
    let progress: Int?
    let steps: [InsightAnalysisJobStep]?
    let errorMessage: String?
    let startedAt: String?
    let finishedAt: String?
    let updatedAt: String?
    let createdAt: String?

    enum CodingKeys: String, CodingKey {
        case id
        case targetType = "analysis_target_type"
        case albumID = "album_id"
        case artist
        case album
        case track
        case trackNumber = "track_number"
        case discNumber = "disc_number"
        case provider
        case model
        case providerDisplayName = "provider_display_name"
        case modelDisplayName = "model_display_name"
        case clientPlatform = "client_platform"
        case resultInsightID = "result_insight_id"
        case phase = "status"
        case resultAvailable = "result_available"
        case currentStepCode = "current_step_code"
        case currentStep = "current_step"
        case currentStepIndex = "current_step_index"
        case totalSteps = "total_steps"
        case progress
        case steps
        case errorMessage = "error_message"
        case startedAt = "started_at"
        case finishedAt = "finished_at"
        case updatedAt = "updated_at"
        case createdAt = "created_at"
    }

    init(
        id: String,
        targetType: InsightTargetType,
        albumID: Int64? = nil,
        artist: String,
        album: String,
        track: String,
        trackNumber: Int? = nil,
        discNumber: Int? = nil,
        provider: String,
        model: String,
        providerDisplayName: String? = nil,
        modelDisplayName: String? = nil,
        clientPlatform: String? = nil,
        resultInsightID: Int64? = nil,
        phase: InsightJobPhase,
        resultAvailable: Bool = false,
        currentStepCode: String? = nil,
        currentStep: String? = nil,
        currentStepIndex: Int? = nil,
        totalSteps: Int? = nil,
        progress: Int? = nil,
        steps: [InsightAnalysisJobStep]? = nil,
        errorMessage: String? = nil,
        startedAt: String? = nil,
        finishedAt: String? = nil,
        updatedAt: String? = nil,
        createdAt: String? = nil
    ) {
        self.id = id
        self.targetType = targetType
        self.albumID = albumID
        self.artist = artist
        self.album = album
        self.track = track
        self.trackNumber = trackNumber
        self.discNumber = discNumber
        self.provider = provider
        self.model = model
        self.providerDisplayName = providerDisplayName
        self.modelDisplayName = modelDisplayName
        self.clientPlatform = clientPlatform
        self.resultInsightID = resultInsightID
        self.phase = phase
        self.resultAvailable = resultAvailable
        self.currentStepCode = currentStepCode
        self.currentStep = currentStep
        self.currentStepIndex = currentStepIndex
        self.totalSteps = totalSteps
        self.progress = progress
        self.steps = steps
        self.errorMessage = errorMessage
        self.startedAt = startedAt
        self.finishedAt = finishedAt
        self.updatedAt = updatedAt
        self.createdAt = createdAt
    }

    var progressSyncToken: String {
        let stepText = currentStep ?? ""
        return "\(id)::\(phase.rawValue)::\(progress ?? 0)::\(currentStepIndex ?? 0)::\(stepText)::\(updatedAt ?? "")"
    }

    var progressSummary: InsightJobProgressSummary {
        let resolvedSteps = steps ?? []
        let resolvedTotal = max(totalSteps ?? 0, resolvedSteps.count)
        let doneCount = resolvedSteps.filter(\.status.isDone).count

        var resolvedIndex = currentStepIndex ?? 0
        if resolvedIndex <= 0, !resolvedSteps.isEmpty {
            if let active = resolvedSteps.first(where: { $0.status == .running || $0.status == .failed }) {
                resolvedIndex = active.index
            } else {
                resolvedIndex = doneCount
            }
        }
        if phase == .completed, resolvedTotal > 0 {
            resolvedIndex = resolvedTotal
        }

        let rawPercent = progress ?? 0
        let resolvedPercent: Int
        switch phase {
        case .completed:
            resolvedPercent = 100
        default:
            resolvedPercent = min(max(rawPercent, 0), 100)
        }

        let remainingSteps = resolvedTotal > 0
            ? max(0, resolvedTotal - (phase == .completed ? resolvedTotal : doneCount))
            : 0

        let stepRatioText: String? = resolvedTotal > 0
            ? (phase == .completed
                ? "\(resolvedTotal)/\(resolvedTotal)"
                : "\(min(resolvedTotal, max(resolvedIndex, phase == .queued ? 0 : 1)))/\(resolvedTotal)")
            : nil

        let remainingText: String?
        switch phase {
        case .completed:
            remainingText = "已全部完成"
        case .failed:
            remainingText = resolvedTotal > 0 ? "停在第 \(max(1, resolvedIndex))/\(resolvedTotal) 步" : "执行未完成"
        case .canceled:
            remainingText = "已取消"
        default:
            if resolvedTotal > 0 {
                switch remainingSteps {
                case 0:
                    remainingText = "即将完成"
                case 1:
                    remainingText = "最后 1 步"
                default:
                    remainingText = "还剩 \(remainingSteps) 步"
                }
            } else {
                remainingText = nil
            }
        }

        let trimmedStep = currentStep?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let currentStepLabel: String
        if !trimmedStep.isEmpty {
            currentStepLabel = trimmedStep
        } else {
            switch phase {
            case .queued:
                currentStepLabel = "等待任务调度"
            case .running:
                currentStepLabel = targetType == .album ? "正在聚合专辑音眸" : "正在执行深度分析"
            case .completed:
                currentStepLabel = "解析完成"
            case .failed:
                currentStepLabel = "分析未完成"
            case .canceled:
                currentStepLabel = "任务已取消"
            }
        }

        return InsightJobProgressSummary(
            percent: resolvedPercent,
            currentIndex: resolvedIndex,
            totalSteps: resolvedTotal,
            doneSteps: doneCount,
            remainingSteps: remainingSteps,
            stepRatioText: stepRatioText,
            remainingText: remainingText,
            currentStepLabel: currentStepLabel,
            steps: resolvedSteps,
            hasStructuredProgress: resolvedTotal > 0 || !resolvedSteps.isEmpty || rawPercent > 0 || !trimmedStep.isEmpty
        )
    }

    func merged(withPrevious previous: InsightAnalysisJob?) -> InsightAnalysisJob {
        guard let previous, previous.id == id else { return self }
        if previous.phase.isTerminal, !phase.isTerminal {
            return previous
        }

        let mergedSteps: [InsightAnalysisJobStep]? = {
            if let steps, !steps.isEmpty {
                return steps
            }
            return previous.steps
        }()

        let prevProgress = previous.progress ?? 0
        let nextProgress = progress ?? 0
        if !phase.isTerminal, prevProgress > nextProgress {
            return InsightAnalysisJob(
                id: id,
                targetType: targetType,
                albumID: albumID ?? previous.albumID,
                artist: artist,
                album: album,
                track: track,
                trackNumber: trackNumber ?? previous.trackNumber,
                discNumber: discNumber ?? previous.discNumber,
                provider: provider,
                model: model,
                providerDisplayName: providerDisplayName ?? previous.providerDisplayName,
                modelDisplayName: modelDisplayName ?? previous.modelDisplayName,
                clientPlatform: clientPlatform ?? previous.clientPlatform,
                resultInsightID: resultInsightID ?? previous.resultInsightID,
                phase: phase,
                resultAvailable: resultAvailable || previous.resultAvailable,
                currentStepCode: previous.currentStepCode ?? currentStepCode,
                currentStep: previous.currentStep ?? currentStep,
                currentStepIndex: previous.currentStepIndex ?? currentStepIndex,
                totalSteps: max(totalSteps ?? 0, previous.totalSteps ?? 0) > 0 ? max(totalSteps ?? 0, previous.totalSteps ?? 0) : nil,
                progress: prevProgress,
                steps: mergedSteps,
                errorMessage: errorMessage ?? previous.errorMessage,
                startedAt: startedAt ?? previous.startedAt,
                finishedAt: finishedAt ?? previous.finishedAt,
                updatedAt: updatedAt ?? previous.updatedAt,
                createdAt: createdAt ?? previous.createdAt
            )
        }

        return InsightAnalysisJob(
            id: id,
            targetType: targetType,
            albumID: albumID ?? previous.albumID,
            artist: artist,
            album: album,
            track: track,
            trackNumber: trackNumber ?? previous.trackNumber,
            discNumber: discNumber ?? previous.discNumber,
            provider: provider,
            model: model,
            providerDisplayName: providerDisplayName ?? previous.providerDisplayName,
            modelDisplayName: modelDisplayName ?? previous.modelDisplayName,
            clientPlatform: clientPlatform ?? previous.clientPlatform,
            resultInsightID: resultInsightID ?? previous.resultInsightID,
            phase: phase,
            resultAvailable: resultAvailable || previous.resultAvailable,
            currentStepCode: currentStepCode ?? previous.currentStepCode,
            currentStep: currentStep ?? previous.currentStep,
            currentStepIndex: currentStepIndex ?? previous.currentStepIndex,
            totalSteps: totalSteps ?? previous.totalSteps,
            progress: progress ?? previous.progress,
            steps: mergedSteps,
            errorMessage: errorMessage ?? previous.errorMessage,
            startedAt: startedAt ?? previous.startedAt,
            finishedAt: finishedAt ?? previous.finishedAt,
            updatedAt: updatedAt ?? previous.updatedAt,
            createdAt: createdAt ?? previous.createdAt
        )
    }

    var displayTitle: String {
        targetType == .album ? album : track
    }

    var subtitle: String {
        if targetType == .album {
            return artist
        }
        let parts = [artist, album].filter { !$0.isEmpty }
        return parts.joined(separator: " · ")
    }

    var fallbackTrack: Track? {
        guard targetType == .track, !artist.isEmpty, !track.isEmpty else { return nil }
        return Track(
            id: 0,
            artist: artist,
            album: album,
            track: track,
            playCount: 0,
            trackNumber: trackNumber,
            discNumber: discNumber,
            duration: nil,
            isAppleMusicFav: nil,
            isLastFmFav: nil,
            createdAt: nil,
            updatedAt: nil
        )
    }

    func matches(track candidate: Track) -> Bool {
        guard targetType == .track else { return false }
        let lhsArtist = Self.normalizedIdentityComponent(artist)
        let rhsArtist = Self.normalizedIdentityComponent(candidate.artist)
        let lhsTrack = Self.normalizedIdentityComponent(track)
        let rhsTrack = Self.normalizedIdentityComponent(candidate.track)
        guard !lhsArtist.isEmpty, !lhsTrack.isEmpty,
              lhsArtist == rhsArtist, lhsTrack == rhsTrack else {
            return false
        }

        let lhsAlbum = Self.normalizedAlbumIdentity(album)
        let rhsAlbum = Self.normalizedAlbumIdentity(candidate.album)
        if !lhsAlbum.isEmpty, !rhsAlbum.isEmpty, lhsAlbum != rhsAlbum {
            return false
        }

        if let lhsTrackNo = trackNumber, lhsTrackNo > 0,
           let rhsTrackNo = candidate.trackNumber, rhsTrackNo > 0,
           lhsTrackNo != rhsTrackNo {
            return false
        }

        if let lhsDiscNo = discNumber, lhsDiscNo > 0,
           let rhsDiscNo = candidate.discNumber, rhsDiscNo > 0,
           lhsDiscNo != rhsDiscNo {
            return false
        }

        return true
    }

    private static func normalizedIdentityComponent(_ raw: String) -> String {
        raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }

    private static func normalizedAlbumIdentity(_ raw: String) -> String {
        var value = normalizedIdentityComponent(raw)
        for suffix in [" - ep", " - single", " - lp"] {
            if value.hasSuffix(suffix) {
                value.removeLast(suffix.count)
                value = value.trimmingCharacters(in: .whitespacesAndNewlines)
                break
            }
        }
        return value
    }

    func matches(albumID candidate: Int64) -> Bool {
        guard targetType == .album else { return false }
        return albumID == candidate
    }
}

struct InsightJobCreateRequest: Encodable {
    let targetType: InsightTargetType
    let artist: String?
    let album: String?
    let track: String?
    let trackNumber: Int?
    let discNumber: Int?
    let albumID: Int64?
    let provider: String
    let model: String
    let clientPlatform: String

    enum CodingKeys: String, CodingKey {
        case targetType = "target_type"
        case artist
        case album
        case track
        case trackNumber = "track_number"
        case discNumber = "disc_number"
        case albumID = "album_id"
        case provider
        case model
        case clientPlatform = "client_platform"
    }
}

struct InsightJobLiveActivityTokenRequest: Encodable {
    let token: String
}

struct InsightJobResponse: Decodable {
    let job: InsightAnalysisJob
    let existing: Bool?
}

struct InsightJobListResponse: Decodable {
    let jobs: [InsightAnalysisJob]
    let total: Int?
}

struct InsightJobUpdatedEnvelope: Decodable {
    let type: String
    let data: InsightAnalysisJob
}

struct InsightAnalysisRouteSnapshot: Codable, Hashable {
    let jobID: String
    let targetType: InsightTargetType
    let track: Track?
    let albumID: Int64?
    let artworkDescriptor: ResolvedArtworkResource?

    enum CodingKeys: String, CodingKey {
        case jobID
        case targetType
        case track
        case albumID
        case artworkDescriptor
        case legacyArtworkURL = "artworkURL"
    }

    init(
        jobID: String,
        targetType: InsightTargetType,
        track: Track?,
        albumID: Int64?,
        artworkDescriptor: ResolvedArtworkResource?
    ) {
        self.jobID = jobID
        self.targetType = targetType
        self.track = track
        self.albumID = albumID
        self.artworkDescriptor = artworkDescriptor?.isEmpty == true ? nil : artworkDescriptor
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        jobID = try container.decode(String.self, forKey: .jobID)
        targetType = try container.decode(InsightTargetType.self, forKey: .targetType)
        track = try container.decodeIfPresent(Track.self, forKey: .track)
        albumID = try container.decodeIfPresent(Int64.self, forKey: .albumID)
        if let descriptor = try container.decodeIfPresent(ResolvedArtworkResource.self, forKey: .artworkDescriptor) {
            artworkDescriptor = descriptor.isEmpty ? nil : descriptor
        } else if let legacyArtworkURL = try container.decodeIfPresent(String.self, forKey: .legacyArtworkURL) {
            let descriptor = ResolvedArtworkResource(remoteURL: legacyArtworkURL, coverArtObjectKey: nil)
            artworkDescriptor = descriptor.isEmpty ? nil : descriptor
        } else {
            artworkDescriptor = nil
        }
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(jobID, forKey: .jobID)
        try container.encode(targetType, forKey: .targetType)
        try container.encodeIfPresent(track, forKey: .track)
        try container.encodeIfPresent(albumID, forKey: .albumID)
        try container.encodeIfPresent(artworkDescriptor, forKey: .artworkDescriptor)
    }

    static func track(jobID: String, track: Track, artworkDescriptor: ResolvedArtworkResource?) -> InsightAnalysisRouteSnapshot {
        InsightAnalysisRouteSnapshot(jobID: jobID, targetType: .track, track: track, albumID: nil, artworkDescriptor: artworkDescriptor)
    }

    static func album(jobID: String, albumID: Int64, artworkDescriptor: ResolvedArtworkResource?) -> InsightAnalysisRouteSnapshot {
        InsightAnalysisRouteSnapshot(jobID: jobID, targetType: .album, track: nil, albumID: albumID, artworkDescriptor: artworkDescriptor)
    }

    static func fallback(from job: InsightAnalysisJob) -> InsightAnalysisRouteSnapshot? {
        switch job.targetType {
        case .track:
            guard let track = job.fallbackTrack else { return nil }
            return .track(jobID: job.id, track: track, artworkDescriptor: nil)
        case .album:
            guard let albumID = job.albumID else { return nil }
            return .album(jobID: job.id, albumID: albumID, artworkDescriptor: nil)
        }
    }
}

struct PersistedInsightAnalysisState: Codable {
    let job: InsightAnalysisJob
    let route: InsightAnalysisRouteSnapshot?
    let lastEventTimestamp: Double?
}
