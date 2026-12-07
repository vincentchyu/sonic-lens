import Foundation

enum TrackLyricsStatus: String, Decodable, Equatable {
    case ready
    case pending
    case notFound = "not_found"
    case failed
}

struct TrackLyricsResponse: Decodable, Equatable {
    let lyrics: String
    let hasLRC: Bool
    let status: TrackLyricsStatus

    enum CodingKeys: String, CodingKey {
        case lyrics
        case hasLRC = "has_lrc"
        case status
    }

    init(lyrics: String, hasLRC: Bool, status: TrackLyricsStatus = .ready) {
        self.lyrics = lyrics
        self.hasLRC = hasLRC
        self.status = status
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        let lyrics = try container.decodeIfPresent(String.self, forKey: .lyrics) ?? ""
        let hasLRC = try container.decodeIfPresent(Bool.self, forKey: .hasLRC) ?? false
        let decodedStatus = try container.decodeIfPresent(TrackLyricsStatus.self, forKey: .status)
        self.lyrics = lyrics
        self.hasLRC = hasLRC
        self.status = decodedStatus ?? (lyrics.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? .notFound : .ready)
    }
}

struct TrackLyricsUpdatedMessage: Decodable {
    let type: String
    let data: TrackLyricsUpdatePayload
}

struct TrackLyricsUpdatePayload: Decodable, Equatable {
    let artist: String
    let album: String
    let track: String
    let trackNumber: Int?
    let discNumber: Int?
    let status: TrackLyricsStatus
    let lyrics: String?
    let hasLRC: Bool
    let source: String?
    let error: String?

    enum CodingKeys: String, CodingKey {
        case artist
        case album
        case track
        case trackNumber = "track_number"
        case discNumber = "disc_number"
        case status
        case lyrics
        case hasLRC = "has_lrc"
        case source
        case error
    }

    init(
        artist: String,
        album: String,
        track: String,
        trackNumber: Int? = nil,
        discNumber: Int? = nil,
        status: TrackLyricsStatus,
        lyrics: String? = nil,
        hasLRC: Bool = false,
        source: String? = nil,
        error: String? = nil
    ) {
        self.artist = artist
        self.album = album
        self.track = track
        self.trackNumber = trackNumber
        self.discNumber = discNumber
        self.status = status
        self.lyrics = lyrics
        self.hasLRC = hasLRC
        self.source = source
        self.error = error
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        artist = try container.decodeIfPresent(String.self, forKey: .artist) ?? ""
        album = try container.decodeIfPresent(String.self, forKey: .album) ?? ""
        track = try container.decodeIfPresent(String.self, forKey: .track) ?? ""
        trackNumber = try container.decodeIfPresent(Int.self, forKey: .trackNumber)
        discNumber = try container.decodeIfPresent(Int.self, forKey: .discNumber)
        status = try container.decodeIfPresent(TrackLyricsStatus.self, forKey: .status) ?? .failed
        lyrics = try container.decodeIfPresent(String.self, forKey: .lyrics)
        hasLRC = try container.decodeIfPresent(Bool.self, forKey: .hasLRC) ?? false
        source = try container.decodeIfPresent(String.self, forKey: .source)
        error = try container.decodeIfPresent(String.self, forKey: .error)
    }

    func matches(artist: String, album: String?, track: String) -> Bool {
        let lhsArtist = Self.normalizedComponent(self.artist)
        let rhsArtist = Self.normalizedComponent(artist)
        let lhsTrack = Self.normalizedComponent(self.track)
        let rhsTrack = Self.normalizedComponent(track)
        guard !lhsArtist.isEmpty, !lhsTrack.isEmpty,
              lhsArtist == rhsArtist, lhsTrack == rhsTrack else {
            return false
        }
        let lhsAlbum = Self.normalizedComponent(self.album)
        let rhsAlbum = Self.normalizedComponent(album ?? "")
        return lhsAlbum.isEmpty || rhsAlbum.isEmpty || lhsAlbum == rhsAlbum
    }

    private static func normalizedComponent(_ raw: String) -> String {
        raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }
}

struct LyricLine: Identifiable {
    let id = UUID()
    let time: TimeInterval?
    let text: String
    let secondaryText: String?
    let endTime: TimeInterval?
    let isSectionLabel: Bool

    init(
        time: TimeInterval?,
        text: String,
        secondaryText: String? = nil,
        endTime: TimeInterval? = nil,
        isSectionLabel: Bool = false
    ) {
        self.time = time
        self.text = text
        self.secondaryText = secondaryText
        self.endTime = endTime
        self.isSectionLabel = isSectionLabel
    }
}

/// 低频同步的歌词时间锚点，供当前行局部 TimelineView 插值驱动流光扫过与间奏动画。
struct LyricTimelineAnchor: Equatable {
    let baseTime: TimeInterval
    let syncedAt: Date
    let isPlaying: Bool

    static let inactive = LyricTimelineAnchor(baseTime: 0, syncedAt: .distantPast, isPlaying: false)

    func interpolatedTime(at date: Date = Date()) -> TimeInterval {
        guard isPlaying else { return baseTime }
        return baseTime + max(0, date.timeIntervalSince(syncedAt))
    }
}

/// 播放活动状态，用于区分“仍在更新”“已显式暂停”“已暂停/已停止更新”和“无活动播放”。
enum PlaybackActivityState: Equatable {
    case active
    case paused
    case pausedStale
    case inactive

    var isActive: Bool {
        self == .active
    }

    var isPaused: Bool {
        self == .paused || self == .pausedStale
    }

    var isTransportVisible: Bool {
        self == .active
    }

    var bannerText: String? {
        switch self {
        case .active:
            return nil
        case .paused:
            return "已暂停"
        case .pausedStale:
            return "已暂停/已停止更新"
        case .inactive:
            return nil
        }
    }

    var isInactive: Bool {
        self == .inactive
    }
}

enum PlaybackControlAction: String, Encodable, Equatable {
    case play
    case pause
    case togglePlayPause = "toggle_play_pause"
}

struct PlaybackControlRequest: Encodable, Equatable {
    let action: String
    let source: String?

    init(action: PlaybackControlAction = .togglePlayPause, source: String? = nil) {
        self.action = action.rawValue
        self.source = source
    }
}

struct PlaybackControlResponse: Decodable, Equatable {
    let controlled: Bool
    let source: String?
    let action: String?
    let state: String?
    let reason: String?
    let activeBundleID: String?
    let message: String?
    let error: String?

    enum CodingKeys: String, CodingKey {
        case controlled
        case source
        case action
        case state
        case reason
        case activeBundleID = "active_bundle_id"
        case message
        case error
    }
}

/// 收敛播放进度同步触发键，避免同一条 WS 更新被 position / positionMs 重复驱动两次。
struct PlaybackProgressSyncToken: Equatable {
    let trackKey: String
    let position: Int?
    let positionMs: Int?
    let receivedAt: Date?
    let isPaused: Bool

    init(nowPlaying: NowPlaying?) {
        trackKey = [
            nowPlaying?.artist ?? "",
            nowPlaying?.album ?? "",
            nowPlaying?.track ?? "",
            String(nowPlaying?.duration ?? 0)
        ].joined(separator: "•")
        position = nowPlaying?.position
        positionMs = nowPlaying?.positionMs
        receivedAt = nowPlaying?.receivedAt
        isPaused = nowPlaying?.isPaused ?? false
    }
}

enum LRCParser {
    static func parseLyrics(_ raw: String, hasLRC: Bool) -> [LyricLine] {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return [] }

        let shouldParseTimedLyrics = hasLRC || containsTimedLyrics(trimmed)
        if !shouldParseTimedLyrics {
            return trimmed
                .components(separatedBy: .newlines)
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                .filter { !$0.isEmpty }
                .map { LyricLine(time: nil, text: $0, isSectionLabel: false) }
        }

        let pattern = #"\[(\d{1,2}):(\d{2})(?:\.(\d{1,3}))?\]"#
        guard let regex = try? NSRegularExpression(pattern: pattern, options: []) else {
            return []
        }

        let metadataRegex = try? NSRegularExpression(pattern: #"^\[[a-z]{1,8}:[^\]]*\]$"#, options: [.caseInsensitive])
        let sectionRegex = try? NSRegularExpression(
            pattern: #"^\[((?:verse|chorus|bridge|intro|outro|pre-chorus|post-chorus|hook|refrain|interlude))\]$"#,
            options: [.caseInsensitive]
        )
        let lines = trimmed.components(separatedBy: .newlines)
        var result: [LyricLine] = []

        for line in lines {
            let nsLine = line as NSString
            let range = NSRange(location: 0, length: nsLine.length)
            let matches = regex.matches(in: line, options: [], range: range)
            let cleaned = regex.stringByReplacingMatches(in: line, options: [], range: range, withTemplate: "")
                .trimmingCharacters(in: .whitespacesAndNewlines)

            if matches.isEmpty {
                guard !cleaned.isEmpty else { continue }
                if let metadataRegex,
                   metadataRegex.firstMatch(in: cleaned, options: [], range: NSRange(location: 0, length: (cleaned as NSString).length)) != nil {
                    continue
                }
                if let sectionRegex,
                   let match = sectionRegex.firstMatch(
                    in: cleaned,
                    options: [],
                    range: NSRange(location: 0, length: (cleaned as NSString).length)
                   ) {
                    let section = (cleaned as NSString).substring(with: match.range(at: 1))
                    result.append(LyricLine(time: nil, text: section, isSectionLabel: true))
                } else {
                    result.append(LyricLine(time: nil, text: cleaned, isSectionLabel: false))
                }
                continue
            }

            guard !cleaned.isEmpty else { continue }
            for match in matches {
                let minuteText = nsLine.substring(with: match.range(at: 1))
                let secondText = nsLine.substring(with: match.range(at: 2))
                let fractionText = match.range(at: 3).location != NSNotFound
                    ? nsLine.substring(with: match.range(at: 3))
                    : nil
                guard let time = parseTime(minuteText: minuteText, secondText: secondText, fractionText: fractionText) else {
                    continue
                }
                result.append(LyricLine(time: time, text: cleaned, isSectionLabel: false))
            }
        }

        return enrichTimedLyrics(result)
    }

    /// 对定时歌词执行稳定排序、同时间戳双语合并以及行结束时间推导。
    private static func enrichTimedLyrics(_ rawLines: [LyricLine]) -> [LyricLine] {
        guard !rawLines.isEmpty else { return [] }

        // 仅重排带时间戳的行，保持无时间戳段落标记在原始相对上下文附近。
        var indexedTimed: [(order: Int, line: LyricLine)] = []
        var prefixUntimed: [LyricLine] = []
        var suffixByTimedOrder: [Int: [LyricLine]] = [:]
        var lastTimedOrder: Int?

        for (order, line) in rawLines.enumerated() {
            if line.time != nil {
                indexedTimed.append((order: order, line: line))
                lastTimedOrder = order
            } else if let anchorOrder = lastTimedOrder {
                suffixByTimedOrder[anchorOrder, default: []].append(line)
            } else {
                prefixUntimed.append(line)
            }
        }

        let sortedTimed = indexedTimed.sorted { lhs, rhs in
            let lt = lhs.line.time ?? 0
            let rt = rhs.line.time ?? 0
            if abs(lt - rt) < 0.0005 {
                return lhs.order < rhs.order
            }
            return lt < rt
        }

        // 合并相邻同时间戳双语歌词（如原文 + 中文译文）。
        var mergedTimed: [(order: Int, line: LyricLine)] = []
        for entry in sortedTimed {
            if let last = mergedTimed.last,
               let prevTime = last.line.time,
               let currTime = entry.line.time,
               !last.line.isSectionLabel,
               !entry.line.isSectionLabel,
               abs(prevTime - currTime) < 0.05 {
                let prevText = last.line.text
                let currText = entry.line.text
                if prevText.caseInsensitiveCompare(currText) == .orderedSame {
                    continue
                }
                let combinedSecondary: String
                if let existingSecondary = last.line.secondaryText, !existingSecondary.isEmpty {
                    if existingSecondary.caseInsensitiveCompare(currText) == .orderedSame {
                        continue
                    }
                    combinedSecondary = "\(existingSecondary)\n\(currText)"
                } else {
                    combinedSecondary = currText
                }
                mergedTimed[mergedTimed.count - 1].line = LyricLine(
                    time: prevTime,
                    text: prevText,
                    secondaryText: combinedSecondary,
                    endTime: nil,
                    isSectionLabel: false
                )
                continue
            }
            mergedTimed.append(entry)
        }

        // 推导每条定时歌词的 endTime（下一条定时歌词开始时间）。
        for idx in mergedTimed.indices {
            let nextTime: TimeInterval? = idx + 1 < mergedTimed.count ? mergedTimed[idx + 1].line.time : nil
            let current = mergedTimed[idx].line
            mergedTimed[idx].line = LyricLine(
                time: current.time,
                text: current.text,
                secondaryText: current.secondaryText,
                endTime: nextTime,
                isSectionLabel: current.isSectionLabel
            )
        }

        var finalLines: [LyricLine] = prefixUntimed
        for entry in mergedTimed {
            finalLines.append(entry.line)
            if let trailing = suffixByTimedOrder[entry.order] {
                finalLines.append(contentsOf: trailing)
            }
        }
        return finalLines
    }

    private static func containsTimedLyrics(_ raw: String) -> Bool {
        let pattern = #"\[\d{1,2}:\d{2}(?:\.\d{1,3})?\]"#
        guard let regex = try? NSRegularExpression(pattern: pattern, options: []) else {
            return false
        }
        let range = NSRange(location: 0, length: (raw as NSString).length)
        return regex.firstMatch(in: raw, options: [], range: range) != nil
    }

    private static func parseTime(minuteText: String, secondText: String, fractionText: String?) -> TimeInterval? {
        guard let minutes = TimeInterval(minuteText),
              let seconds = TimeInterval(secondText),
              seconds >= 0, seconds < 60 else {
            return nil
        }

        let milliseconds: TimeInterval
        if let fractionText, !fractionText.isEmpty {
            let normalized = fractionText.padding(toLength: 3, withPad: "0", startingAt: 0)
            milliseconds = (TimeInterval(normalized) ?? 0) / 1000
        } else {
            milliseconds = 0
        }

        return minutes * 60 + seconds + milliseconds
    }
}

struct TrackInsightResponse: Decodable {
    let insights: [Insight]
    let recommendedInsightID: Int64?

    enum CodingKeys: String, CodingKey {
        case insights
        case recommendedInsightID = "recommended_insight_id"
    }
}

struct AlbumInsightResponse: Decodable {
    let insights: [AlbumInsight]
    let recommendedInsightID: Int64?

    enum CodingKeys: String, CodingKey {
        case insights
        case recommendedInsightID = "recommended_insight_id"
    }
}

struct AIPlatformOption: Decodable, Identifiable, Hashable {
    let id: String
    let displayName: String
    let defaultModel: String?

    enum CodingKeys: String, CodingKey {
        case id
        case displayName = "display_name"
        case defaultModel = "default_model"
    }
}

struct AIModelOption: Decodable, Identifiable, Hashable {
    let id: String
    let displayName: String
    let isDefault: Bool

    enum CodingKeys: String, CodingKey {
        case id
        case displayName = "display_name"
        case isDefault = "is_default"
    }
}

struct AIPlatformListResponse: Decodable {
    let platforms: [AIPlatformOption]
}

struct AIModelListResponse: Decodable {
    let models: [AIModelOption]
}

struct TrackInsightGenerateRequest: Encodable {
    let artist: String
    let album: String
    let track: String
    let trackNumber: Int?
    let discNumber: Int?
    let provider: String
    let model: String

    enum CodingKeys: String, CodingKey {
        case artist
        case album
        case track
        case trackNumber = "track_number"
        case discNumber = "disc_number"
        case provider
        case model
    }
}

struct TrackInsightGenerateResponse: Decodable {
    let insights: [Insight]
    let cached: Bool?
    let recommendedInsightID: Int64?

    enum CodingKeys: String, CodingKey {
        case insights
        case cached
        case recommendedInsightID = "recommended_insight_id"
    }
}

struct AlbumInsightGenerateRequest: Encodable {
    let albumID: Int64
    let provider: String
    let model: String

    enum CodingKeys: String, CodingKey {
        case albumID = "album_id"
        case provider
        case model
    }
}

struct AlbumInsightGenerateResponse: Decodable {
    let insights: [AlbumInsight]
    let cached: Bool?
    let recommendedInsightID: Int64?

    enum CodingKeys: String, CodingKey {
        case insights
        case cached
        case recommendedInsightID = "recommended_insight_id"
    }
}

struct HealthResponse: Decodable {
    let status: String
}

struct WebSocketEnvelope: Decodable {
    let type: String
}

struct LibraryUpdatedMessage: Decodable {
    let type: String
    let version: Int64
}

struct RecentPlaysUpdatedMessage: Decodable {
    let type: String
}
