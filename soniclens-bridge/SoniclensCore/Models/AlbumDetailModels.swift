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

private extension String {
    var trimmedNonEmpty: String? {
        let trimmed = trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }
}
