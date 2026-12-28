import Foundation

struct ReleaseCandidate: Codable, Identifiable {
    let id: Int64
    let mbid: String
    let albumID: Int64
    let name: String?
    let jsonData: String?

    enum CodingKeys: String, CodingKey {
        case id
        case mbid
        case albumID = "album_id"
        case name
        case jsonData = "json_data"
    }
}

struct AlbumReleaseMBLink: Codable {
    let id: Int64
    let albumID: Int64
    let releaseMBID: Int64
    let mbid: String
    let confirmed: Bool

    enum CodingKeys: String, CodingKey {
        case id
        case albumID = "album_id"
        case releaseMBID = "release_mb_id"
        case mbid
        case confirmed
    }
}

struct LinkAlbumRequest: Encodable {
    let albumID: Int64
    let releaseMBID: Int64
    let mbid: String

    enum CodingKeys: String, CodingKey {
        case albumID = "album_id"
        case releaseMBID = "release_mb_id"
        case mbid
    }
}

struct AlbumDetail: Codable, Identifiable {
    let id: Int64
    let name: String
    let nameSubtitle: String?
    let artist: String
    let releaseDate: String?
    let originalReleaseDate: String?
    let coverArtURL: String?
    let coverArtMime: String?
    let coverArtObjectKey: String?
    let genre: String?
    let totalDiscs: Int?
    let tracks: [Track]
    let releaseMB: AlbumReleaseMBLink?
    let releaseType: String?

    enum CodingKeys: String, CodingKey {
        case id
        case name
        case nameSubtitle = "name_subtitle"
        case artist
        case releaseDate = "release_date"
        case originalReleaseDate = "original_release_date"
        case coverArtURL = "cover_art_url"
        case coverArtMime = "cover_art_mime"
        case coverArtObjectKey = "cover_art_object_key"
        case genre
        case totalDiscs = "total_discs"
        case tracks
        case releaseMB = "release_mb"
        case releaseType = "release_type"
    }

    var displayName: String {
        let subtitle = nameSubtitle?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard !subtitle.isEmpty else { return name }
        return "\(name) (\(subtitle))"
    }

    init(
        id: Int64,
        name: String,
        nameSubtitle: String? = nil,
        artist: String,
        releaseDate: String?,
        originalReleaseDate: String? = nil,
        coverArtURL: String?,
        coverArtMime: String?,
        coverArtObjectKey: String?,
        genre: String?,
        totalDiscs: Int?,
        tracks: [Track],
        releaseMB: AlbumReleaseMBLink?,
        releaseType: String? = nil
    ) {
        self.id = id
        self.name = name
        self.nameSubtitle = nameSubtitle
        self.artist = artist
        self.releaseDate = releaseDate
        self.originalReleaseDate = originalReleaseDate
        self.coverArtURL = coverArtURL
        self.coverArtMime = coverArtMime
        self.coverArtObjectKey = coverArtObjectKey
        self.genre = genre
        self.totalDiscs = totalDiscs
        self.tracks = tracks
        self.releaseMB = releaseMB
        self.releaseType = releaseType
    }
}

struct AlbumInsight: Codable, Identifiable, Hashable {
    let id: Int64
    let albumID: Int64?
    let artist: String
    let album: String
    let analysisSummary: String?
    let analysisBySection: InsightAnalysisSections
    let backgroundInfo: String?
    let eraContext: String?
    let llmProvider: String?
    let metadata: AlbumInsightMetadata?
    let createdAt: String?

    enum CodingKeys: String, CodingKey {
        case id
        case albumID = "album_id"
        case artist
        case album
        case analysisSummary = "analysis_summary"
        case analysisBySection = "analysis_by_section"
        case backgroundInfo = "background_info"
        case eraContext = "era_context"
        case llmProvider = "llm_provider"
        case metadata
        case createdAt = "created_at"
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(Int64.self, forKey: .id)
        albumID = try container.decodeIfPresent(Int64.self, forKey: .albumID)
        artist = try container.decode(String.self, forKey: .artist)
        album = try container.decode(String.self, forKey: .album)
        analysisSummary = try container.decodeIfPresent(String.self, forKey: .analysisSummary)
        analysisBySection = try container.decodeIfPresent(InsightAnalysisSections.self, forKey: .analysisBySection) ?? .empty
        backgroundInfo = try container.decodeIfPresent(String.self, forKey: .backgroundInfo)
        eraContext = try container.decodeIfPresent(String.self, forKey: .eraContext)
        llmProvider = try container.decodeIfPresent(String.self, forKey: .llmProvider)
        metadata = try container.decodeIfPresent(AlbumInsightMetadata.self, forKey: .metadata)
        createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt)
    }

    var orderedSections: [InsightSectionBlock] {
        analysisBySection.albumOrderedBlocks
    }

    var providerLine: String? {
        let provider = llmProvider?.trimmedNonEmpty
        let createdAt = createdAt?.trimmedNonEmpty
        switch (provider, createdAt) {
        case let (.some(provider), .some(createdAt)):
            return "\(provider) · \(createdAt)"
        case let (.some(provider), nil):
            return provider
        case let (nil, .some(createdAt)):
            return createdAt
        default:
            return nil
        }
    }

    var hasDisplayContent: Bool {
        analysisSummary?.trimmedNonEmpty != nil
            || !orderedSections.isEmpty
            || backgroundInfo?.trimmedNonEmpty != nil
            || eraContext?.trimmedNonEmpty != nil
    }
}

indirect enum JSONValue: Codable, Hashable {
    case string(String)
    case number(Double)
    case bool(Bool)
    case object([String: JSONValue])
    case array([JSONValue])
    case null

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()

        if container.decodeNil() {
            self = .null
        } else if let bool = try? container.decode(Bool.self) {
            self = .bool(bool)
        } else if let intValue = try? container.decode(Int.self) {
            self = .number(Double(intValue))
        } else if let doubleValue = try? container.decode(Double.self) {
            self = .number(doubleValue)
        } else if let stringValue = try? container.decode(String.self) {
            self = .string(stringValue)
        } else if let objectValue = try? container.decode([String: JSONValue].self) {
            self = .object(objectValue)
        } else if let arrayValue = try? container.decode([JSONValue].self) {
            self = .array(arrayValue)
        } else {
            throw DecodingError.dataCorruptedError(in: container, debugDescription: "Unsupported JSON value")
        }
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        switch self {
        case let .string(value):
            try container.encode(value)
        case let .number(value):
            try container.encode(value)
        case let .bool(value):
            try container.encode(value)
        case let .object(value):
            try container.encode(value)
        case let .array(value):
            try container.encode(value)
        case .null:
            try container.encodeNil()
        }
    }

    fileprivate var foundationObject: Any {
        switch self {
        case let .string(value):
            return value
        case let .number(value):
            return value
        case let .bool(value):
            return value
        case let .object(value):
            return value.mapValues(\.foundationObject)
        case let .array(value):
            return value.map(\.foundationObject)
        case .null:
            return NSNull()
        }
    }
}

enum AlbumInsightMetadata: Codable, Hashable {
    case text(String)
    case json(JSONValue)

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()

        if container.decodeNil() {
            self = .text("")
            return
        }

        if let rawString = try? container.decode(String.self) {
            let trimmed = rawString.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else {
                self = .text("")
                return
            }

            if let data = trimmed.data(using: .utf8),
               let decoded = try? JSONDecoder().decode(JSONValue.self, from: data) {
                self = .json(decoded)
            } else {
                self = .text(trimmed)
            }
            return
        }

        let value = try JSONValue(from: decoder)
        self = .json(value)
    }

    func encode(to encoder: Encoder) throws {
        switch self {
        case let .text(value):
            var container = encoder.singleValueContainer()
            try container.encode(value)
        case let .json(value):
            try value.encode(to: encoder)
        }
    }

    var displayText: String? {
        switch self {
        case let .text(value):
            return value.trimmedNonEmpty
        case let .json(value):
            if case .null = value {
                return nil
            }
            guard JSONSerialization.isValidJSONObject(value.foundationObject),
                  let data = try? JSONSerialization.data(withJSONObject: value.foundationObject, options: [.prettyPrinted, .sortedKeys]),
                  let string = String(data: data, encoding: .utf8) else {
                return nil
            }
            return string.trimmedNonEmpty
        }
    }

    /// 提取专辑音眸 metadata.external_context 中的 NeoDB 溯源摘要。
    var externalContextSummary: String? {
        guard case let .json(.object(root)) = self,
              case let .object(ext)? = root["external_context"],
              case let .string(source)? = ext["source"],
              source == "neodb" else {
            return nil
        }
        let commentCount: Int = {
            if case let .number(value)? = ext["comment_count"] { return Int(value) }
            return 0
        }()
        let reviewCount: Int = {
            if case let .number(value)? = ext["review_count"] { return Int(value) }
            return 0
        }()
        if commentCount > 0 || reviewCount > 0 {
            return "参考了 NeoDB 中文资料 · \(commentCount) 条短评 / \(reviewCount) 篇长评"
        }
        return "参考了 NeoDB 中文资料"
    }
}

/// 专辑关联的 NeoDB 中文条目快照信息。
struct AlbumNeoDBInfo: Codable, Hashable {
    let albumID: Int64
    let neodbUUID: String
    let neodbURL: String?
    let confirmed: Bool
    let title: String?
    let description: String?
    let company: String?
    let releaseDate: String?
    let rating: Double?
    let ratingCount: Int?
    let ratingDistribution: [Int]?
    let tags: [String]?
    let externalResources: [String]?
    let trackList: String?
    /// 本地确认「已听」标记时间原始串（后端 ISO8601 带时区偏移）；nil 表示尚未标记。
    /// 保持 String 而非 Date，避免依赖默认解码器的日期策略导致整个响应解码失败。
    let listenedMarkedAt: String?

    enum CodingKeys: String, CodingKey {
        case albumID = "album_id"
        case neodbUUID = "neodb_uuid"
        case neodbURL = "neodb_url"
        case confirmed
        case title
        case description
        case company
        case releaseDate = "release_date"
        case rating
        case ratingCount = "rating_count"
        case ratingDistribution = "rating_distribution"
        case tags
        case externalResources = "external_resources"
        case trackList = "track_list"
        case listenedMarkedAt = "listened_marked_at"
    }

    var trimmedDescription: String? {
        description?.trimmedNonEmpty
    }

    var trimmedCompany: String? {
        company?.trimmedNonEmpty
    }

    var normalizedTags: [String] {
        (tags ?? []).compactMap(\.trimmedNonEmpty)
    }

    var formattedRating: String? {
        guard let rating, rating > 0 else { return nil }
        let formattedScore = String(format: "%.1f", rating)
        if let ratingCount, ratingCount > 0 {
            return "★ \(formattedScore) · \(ratingCount)人"
        }
        return "★ \(formattedScore)"
    }

    /// 已标记已听的展示文案：「✓ 已听 YYYY-MM-DD」；未标记返回 nil。
    var formattedListenedMarked: String? {
        guard let raw = listenedMarkedAt?.trimmedNonEmpty else { return nil }
        // 后端返回 ISO8601（可能带毫秒与时区偏移），按「YYYY-MM-DDT」前缀直接截取日期部分。
        if raw.count >= 10, raw.hasPrefix("20"), raw[raw.index(raw.startIndex, offsetBy: 4)] == "-" {
            let datePart = String(raw.prefix(10))
            return "✓ 已听 \(datePart)"
        }
        let isoWithFraction = ISO8601DateFormatter()
        isoWithFraction.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let isoStandard = ISO8601DateFormatter()
        isoStandard.formatOptions = [.withInternetDateTime]
        if let date = isoWithFraction.date(from: raw) ?? isoStandard.date(from: raw) {
            let formatter = DateFormatter()
            formatter.locale = Locale(identifier: "zh_CN")
            formatter.dateFormat = "yyyy-MM-dd"
            return "✓ 已听 \(formatter.string(from: date))"
        }
        return "✓ 已听"
    }

    var webURL: URL? {
        if let raw = neodbURL?.trimmedNonEmpty, let url = URL(string: raw) {
            return url
        }
        guard let cleanUUID = neodbUUID.trimmedNonEmpty,
              cleanUUID.rangeOfCharacter(from: .whitespacesAndNewlines) == nil
        else { return nil }
        return URL(string: "https://neodb.social/album/\(cleanUUID)")
    }
}

/// 专辑 NeoDB 社区短评或长评条目。
struct AlbumNeoDBPost: Codable, Identifiable, Hashable {
    let postID: String
    let kind: String
    let author: String
    let authorAcct: String?
    let content: String
    let rating: Int?
    let hasRating: Bool
    let favouritesCount: Int
    let reblogsCount: Int
    let repliesCount: Int

    var id: String { postID }

    enum CodingKeys: String, CodingKey {
        case postID = "post_id"
        case kind
        case author
        case authorAcct = "author_acct"
        case content
        case rating
        case hasRating = "has_rating"
        case favouritesCount = "favourites_count"
        case reblogsCount = "reblogs_count"
        case repliesCount = "replies_count"
    }

    var trimmedAuthor: String {
        author.trimmedNonEmpty ?? "匿名听众"
    }

    var trimmedContent: String? {
        content.trimmedNonEmpty
    }

    var formattedRating: String? {
        guard hasRating, let rating, rating > 0 else { return nil }
        return "\(rating)/10"
    }
}

/// 专辑 NeoDB 中文资料与社区评价聚合响应。
struct AlbumNeoDBContextPreview: Codable, Hashable {
    let albumID: Int64
    let bound: Bool
    let album: AlbumNeoDBInfo?
    let comments: [AlbumNeoDBPost]
    let reviews: [AlbumNeoDBPost]
    let filteredSelfCount: Int

    enum CodingKeys: String, CodingKey {
        case albumID = "album_id"
        case bound
        case album
        case comments
        case reviews
        case filteredSelfCount = "filtered_self_count"
    }

    init(
        albumID: Int64,
        bound: Bool,
        album: AlbumNeoDBInfo?,
        comments: [AlbumNeoDBPost] = [],
        reviews: [AlbumNeoDBPost] = [],
        filteredSelfCount: Int = 0
    ) {
        self.albumID = albumID
        self.bound = bound
        self.album = album
        self.comments = comments
        self.reviews = reviews
        self.filteredSelfCount = filteredSelfCount
    }
}

/// NeoDB 候选检索条目。
struct AlbumNeoDBCandidate: Codable, Identifiable, Hashable {
    let uuid: String
    let title: String?
    let displayTitle: String?
    let neodbURL: String?
    let coverImageURL: String?
    let rating: Double?
    let ratingCount: Int
    let brief: String?
    let score: Double
    let matchReasons: [String]

    var id: String { uuid }

    enum CodingKeys: String, CodingKey {
        case uuid
        case title
        case displayTitle = "display_title"
        case neodbURL = "neodb_url"
        case coverImageURL = "cover_image_url"
        case rating
        case ratingCount = "rating_count"
        case brief
        case score
        case matchReasons = "match_reasons"
    }

    var displayHeading: String {
        displayTitle?.trimmedNonEmpty ?? title?.trimmedNonEmpty ?? uuid
    }

    var trimmedBrief: String? {
        brief?.trimmedNonEmpty
    }

    var formattedRating: String? {
        guard let rating, rating > 0 else { return nil }
        let formatted = String(format: "%.1f", rating)
        if ratingCount > 0 {
            return "★ \(formatted) · \(ratingCount)人"
        }
        return "★ \(formatted)"
    }

    var formattedScore: String {
        String(format: "匹配 %.0f", score)
    }

    var webURL: URL? {
        if let raw = neodbURL?.trimmedNonEmpty, let url = URL(string: raw) {
            return url
        }
        guard let cleanUUID = uuid.trimmedNonEmpty,
              cleanUUID.rangeOfCharacter(from: .whitespacesAndNewlines) == nil
        else { return nil }
        return URL(string: "https://neodb.social/album/\(cleanUUID)")
    }
}

struct AlbumNeoDBCandidatesResponse: Codable {
    let candidates: [AlbumNeoDBCandidate]
}

struct BindAlbumNeoDBRequest: Encodable {
    let neodbURL: String

    enum CodingKeys: String, CodingKey {
        case neodbURL = "neodb_url"
    }
}

struct AlbumNeoDBMutationResponse: Codable {
    let bound: Bool?
    let status: String?
    let data: AlbumNeoDBInfo?
}

struct AlbumListeningMonthBucket: Codable, Equatable, Identifiable {
    let month: String
    let count: Int

    var id: String { month }

    var shortMonthLabel: String {
        let parts = month.split(separator: "-")
        guard parts.count == 2 else { return month }
        return "\(parts[1])月"
    }
}

struct AlbumListeningRecentPlay: Codable, Equatable, Identifiable {
    let id: Int64
    let track: String
    let artist: String
    let source: String
    let playTime: String
    let duration: Int64

    enum CodingKeys: String, CodingKey {
        case id
        case track
        case artist
        case source
        case playTime = "play_time"
        case duration
    }
}

struct AlbumListeningClockSlot: Equatable, Identifiable {
    let id: String
    let title: String
    let rangeText: String
    let count: Int
    let share: Double
}

struct AlbumListeningStats: Codable, Equatable {
    let albumID: Int64
    let totalPlays: Int
    let totalDurationSeconds: Int64
    let firstPlayedAt: String?
    let lastPlayedAt: String?
    let peakMonth: String?
    let peakMonthCount: Int
    let monthlyCounts: [AlbumListeningMonthBucket]
    let hourlyCounts: [Int]
    let recentPlays: [AlbumListeningRecentPlay]

    enum CodingKeys: String, CodingKey {
        case albumID = "album_id"
        case totalPlays = "total_plays"
        case totalDurationSeconds = "total_duration_seconds"
        case firstPlayedAt = "first_played_at"
        case lastPlayedAt = "last_played_at"
        case peakMonth = "peak_month"
        case peakMonthCount = "peak_month_count"
        case monthlyCounts = "monthly_counts"
        case hourlyCounts = "hourly_counts"
        case recentPlays = "recent_plays"
    }

    var formattedTotalDuration: String? {
        guard totalDurationSeconds > 0 else { return nil }
        if totalDurationSeconds >= 3600 {
            let hours = Double(totalDurationSeconds) / 3600.0
            return String(format: "%.1f 小时", hours)
        }
        let minutes = max(1, Int((Double(totalDurationSeconds) / 60.0).rounded()))
        return "\(minutes) 分钟"
    }

    var clockSlots: [AlbumListeningClockSlot] {
        let defs: [(id: String, title: String, rangeText: String, hours: Range<Int>)] = [
            ("night", "凌晨", "00-06", 0..<6),
            ("morning", "上午", "06-12", 6..<12),
            ("afternoon", "午后", "12-18", 12..<18),
            ("evening", "深夜", "18-24", 18..<24)
        ]
        let slotCounts = defs.map { def in
            def.hours.reduce(0) { partial, hour in
                guard hourlyCounts.indices.contains(hour) else { return partial }
                return partial + max(0, hourlyCounts[hour])
            }
        }
        let total = max(slotCounts.reduce(0, +), 1)
        return zip(defs, slotCounts).map { def, count in
            AlbumListeningClockSlot(
                id: def.id,
                title: def.title,
                rangeText: def.rangeText,
                count: count,
                share: Double(count) / Double(total)
            )
        }
    }

    static func parseServerDate(_ raw: String?) -> Date? {
        guard let raw = raw?.trimmedNonEmpty else { return nil }
        let isoWithFraction = ISO8601DateFormatter()
        isoWithFraction.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let date = isoWithFraction.date(from: raw) {
            return date
        }
        let isoStandard = ISO8601DateFormatter()
        isoStandard.formatOptions = [.withInternetDateTime]
        if let date = isoStandard.date(from: raw) {
            return date
        }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd HH:mm:ss"
        return formatter.date(from: raw)
    }

    static func formatDateShort(_ raw: String?) -> String? {
        guard let date = parseServerDate(raw) else { return nil }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "zh_CN")
        formatter.dateFormat = "yyyy/MM/dd"
        return formatter.string(from: date)
    }

    static func formatRelativePlayTime(_ raw: String?, now: Date = Date()) -> String {
        guard let date = parseServerDate(raw) else { return "—" }
        let elapsed = max(0, now.timeIntervalSince(date))
        if elapsed < 60 {
            return "刚刚"
        }
        if elapsed < 3600 {
            return "\(Int(elapsed / 60)) 分钟前"
        }
        if elapsed < 86400 {
            return "\(Int(elapsed / 3600)) 小时前"
        }
        if elapsed < 86400 * 7 {
            return "\(Int(elapsed / 86400)) 天前"
        }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "zh_CN")
        formatter.dateFormat = Calendar.current.component(.year, from: date) == Calendar.current.component(.year, from: now)
            ? "MM/dd HH:mm"
            : "yyyy/MM/dd"
        return formatter.string(from: date)
    }
}

private extension String {
    var trimmedNonEmpty: String? {
        let trimmed = trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }
}
