import Foundation

struct Album: Codable, Identifiable, Hashable {
    let id: Int64
    let name: String
    let nameSubtitle: String?
    let artist: String
    let releaseDate: String?
    let coverArtURL: String?
    let coverArtMime: String?
    let coverArtObjectKey: String?
    let hasInsight: Bool
    let genre: String?
    let totalDiscs: Int?
    let playCount: Int?
    let createdAt: String?
    let updatedAt: String?

    enum CodingKeys: String, CodingKey {
        case id
        case name
        case nameSubtitle = "name_subtitle"
        case artist
        case releaseDate = "release_date"
        case coverArtURL = "cover_art_url"
        case coverArtMime = "cover_art_mime"
        case coverArtObjectKey = "cover_art_object_key"
        case hasInsight = "has_insight"
        case genre
        case totalDiscs = "total_discs"
        case playCount = "play_count"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(Int64.self, forKey: .id)
        name = try container.decode(String.self, forKey: .name)
        nameSubtitle = try container.decodeIfPresent(String.self, forKey: .nameSubtitle)
        artist = try container.decode(String.self, forKey: .artist)
        releaseDate = try container.decodeIfPresent(String.self, forKey: .releaseDate)
        coverArtURL = try container.decodeIfPresent(String.self, forKey: .coverArtURL)
        coverArtMime = try container.decodeIfPresent(String.self, forKey: .coverArtMime)
        coverArtObjectKey = try container.decodeIfPresent(String.self, forKey: .coverArtObjectKey)
        hasInsight = try container.decodeIfPresent(Bool.self, forKey: .hasInsight) ?? false
        genre = try container.decodeIfPresent(String.self, forKey: .genre)
        totalDiscs = try container.decodeIfPresent(Int.self, forKey: .totalDiscs)
        playCount = try container.decodeIfPresent(Int.self, forKey: .playCount)
        createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt)
        updatedAt = try container.decodeIfPresent(String.self, forKey: .updatedAt)
    }

    init(
        id: Int64,
        name: String,
        nameSubtitle: String? = nil,
        artist: String,
        releaseDate: String?,
        coverArtURL: String? = nil,
        coverArtMime: String? = nil,
        coverArtObjectKey: String? = nil,
        hasInsight: Bool = false,
        genre: String?,
        totalDiscs: Int?,
        playCount: Int? = nil,
        createdAt: String? = nil,
        updatedAt: String? = nil
    ) {
        self.id = id
        self.name = name
        self.nameSubtitle = nameSubtitle
        self.artist = artist
        self.releaseDate = releaseDate
        self.coverArtURL = coverArtURL
        self.coverArtMime = coverArtMime
        self.coverArtObjectKey = coverArtObjectKey
        self.hasInsight = hasInsight
        self.genre = genre
        self.totalDiscs = totalDiscs
        self.playCount = playCount
        self.createdAt = createdAt
        self.updatedAt = updatedAt
    }

    var displayName: String {
        let subtitle = nameSubtitle?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard !subtitle.isEmpty else { return name }
        return "\(name) (\(subtitle))"
    }
}

struct Track: Codable, Identifiable, Hashable {
    let id: Int64
    let artist: String
    let album: String
    let albumID: Int64?
    let track: String
    let playCount: Int
    let trackNumber: Int?
    let discNumber: Int?
    let duration: Int64?
    let genre: String?
    let isAppleMusicFav: Bool?
    let isLastFmFav: Bool?
    let hasInsight: Bool
    let createdAt: String?
    let updatedAt: String?

    enum CodingKeys: String, CodingKey {
        case id
        case artist
        case album
        case albumID = "album_id"
        case track
        case playCount = "play_count"
        case trackNumber = "track_number"
        case discNumber = "disc_number"
        case duration
        case genre
        case isAppleMusicFav = "is_apple_music_fav"
        case isLastFmFav = "is_last_fm_fav"
        case hasInsight = "has_insight"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(Int64.self, forKey: .id)
        artist = try container.decode(String.self, forKey: .artist)
        album = try container.decode(String.self, forKey: .album)
        albumID = try container.decodeIfPresent(Int64.self, forKey: .albumID)
        track = try container.decode(String.self, forKey: .track)
        playCount = try container.decode(Int.self, forKey: .playCount)
        trackNumber = try container.decodeIfPresent(Int.self, forKey: .trackNumber)
        discNumber = try container.decodeIfPresent(Int.self, forKey: .discNumber)
        duration = try container.decodeIfPresent(Int64.self, forKey: .duration)
        genre = try container.decodeIfPresent(String.self, forKey: .genre)
        isAppleMusicFav = try container.decodeIfPresent(Bool.self, forKey: .isAppleMusicFav)
        isLastFmFav = try container.decodeIfPresent(Bool.self, forKey: .isLastFmFav)
        hasInsight = try container.decodeIfPresent(Bool.self, forKey: .hasInsight) ?? false
        createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt)
        updatedAt = try container.decodeIfPresent(String.self, forKey: .updatedAt)
    }

    init(
        id: Int64,
        artist: String,
        album: String,
        albumID: Int64? = nil,
        track: String,
        playCount: Int,
        trackNumber: Int?,
        discNumber: Int?,
        duration: Int64?,
        genre: String? = nil,
        isAppleMusicFav: Bool? = nil,
        isLastFmFav: Bool? = nil,
        hasInsight: Bool = false,
        createdAt: String? = nil,
        updatedAt: String? = nil
    ) {
        self.id = id
        self.artist = artist
        self.album = album
        self.albumID = albumID
        self.track = track
        self.playCount = playCount
        self.trackNumber = trackNumber
        self.discNumber = discNumber
        self.duration = duration
        self.genre = genre
        self.isAppleMusicFav = isAppleMusicFav
        self.isLastFmFav = isLastFmFav
        self.hasInsight = hasInsight
        self.createdAt = createdAt
        self.updatedAt = updatedAt
    }

    /// 返回绑定到权威专辑上下文的曲目副本，避免携带脏 `track.album` 字符串跳转或渲染。
    func withAlbumContext(albumID: Int64?, albumTitle: String?) -> Track {
        let resolvedID = (albumID ?? 0) > 0 ? albumID : self.albumID
        let trimmedTitle = albumTitle?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let resolvedTitle = trimmedTitle.isEmpty ? self.album : trimmedTitle
        return Track(
            id: id,
            artist: artist,
            album: resolvedTitle,
            albumID: resolvedID,
            track: track,
            playCount: playCount,
            trackNumber: trackNumber,
            discNumber: discNumber,
            duration: duration,
            genre: genre,
            isAppleMusicFav: isAppleMusicFav,
            isLastFmFav: isLastFmFav,
            hasInsight: hasInsight,
            createdAt: createdAt,
            updatedAt: updatedAt
        )
    }

    var isFavorited: Bool {
        (isAppleMusicFav ?? false) || (isLastFmFav ?? false)
    }
}

struct PaginatedAlbums: Codable {
    let albums: [Album]
    let total: Int64
    let limit: Int
    let offset: Int
}

struct PaginatedTracks: Codable {
    let tracks: [Track]
    let total: Int64
    let limit: Int
    let offset: Int
}

enum InsightTargetType: String, Codable, Hashable {
    case track
    case album
}

enum InsightViewMode: String, CaseIterable, Identifiable {
    case current = "当前版本"
    case history = "历史版本"

    var id: String { rawValue }
}

struct ResolveArtworkResponse: Codable {
    let exists: Bool
    let coverArtURL: String?
    let coverArtObjectKey: String?

    enum CodingKeys: String, CodingKey {
        case exists
        case coverArtURL = "cover_art_url"
        case coverArtObjectKey = "cover_art_object_key"
    }
}

struct LibrarySyncResponse: Codable {
    let syncVersion: Int64
    let generatedAt: String
    let albums: [Album]
    let tracks: [Track]
    let deletedAlbumIDs: [Int64]
    let deletedTrackIDs: [Int64]

    enum CodingKeys: String, CodingKey {
        case syncVersion = "sync_version"
        case generatedAt = "generated_at"
        case albums
        case tracks
        case deletedAlbumIDs = "deleted_album_ids"
        case deletedTrackIDs = "deleted_track_ids"
    }
}

struct TrackIdentityDetailResponse: Decodable {
    let albumID: Int64?
    let album: String?

    enum CodingKeys: String, CodingKey {
        case albumID = "album_id"
        case album
    }
}

struct Insight: Codable, Identifiable, Hashable {
    let id: Int64
    let artist: String
    let album: String
    let albumID: Int64?
    let track: String
    let analysisSummary: String?
    let lyricsTranslation: String?
    let analysisBySection: InsightAnalysisSections
    let backgroundInfo: String?
    let eraContext: String?
    let llmProvider: String?
    let metadata: String?
    let createdAt: String?
    let totalScore: Int?

    enum CodingKeys: String, CodingKey {
        case id
        case artist
        case album
        case albumID = "album_id"
        case track
        case analysisSummary = "analysis_summary"
        case lyricsTranslation = "lyrics_translation"
        case analysisBySection = "analysis_by_section"
        case backgroundInfo = "background_info"
        case eraContext = "era_context"
        case llmProvider = "llm_provider"
        case metadata
        case createdAt = "created_at"
        case totalScore = "total_score"
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(Int64.self, forKey: .id)
        artist = try container.decode(String.self, forKey: .artist)
        album = try container.decode(String.self, forKey: .album)
        albumID = try container.decodeIfPresent(Int64.self, forKey: .albumID)
        track = try container.decode(String.self, forKey: .track)
        analysisSummary = try container.decodeIfPresent(String.self, forKey: .analysisSummary)
        lyricsTranslation = try container.decodeIfPresent(String.self, forKey: .lyricsTranslation)
        analysisBySection = try container.decodeIfPresent(InsightAnalysisSections.self, forKey: .analysisBySection) ?? .empty
        backgroundInfo = try container.decodeIfPresent(String.self, forKey: .backgroundInfo)
        eraContext = try container.decodeIfPresent(String.self, forKey: .eraContext)
        llmProvider = try container.decodeIfPresent(String.self, forKey: .llmProvider)
        metadata = try container.decodeIfPresent(String.self, forKey: .metadata)
        createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt)
        totalScore = try container.decodeIfPresent(Int.self, forKey: .totalScore)
    }

    var displayBlocks: [InsightDisplayBlock] {
        var blocks: [InsightDisplayBlock] = []

        if let summary = analysisSummary?.trimmedOrNil {
            blocks.append(.text(id: "summary", title: "曲目解读", text: summary))
        }
        if let translation = lyricsTranslation?.trimmedOrNil {
            blocks.append(.text(id: "lyrics_translation", title: "歌词对照", text: translation))
        }
        let sectionBlocks = analysisBySection.orderedBlocks
        if !sectionBlocks.isEmpty {
            blocks.append(.sections(id: "analysis_by_section", title: "分段解析", sections: sectionBlocks))
        }
        if let background = backgroundInfo?.trimmedOrNil {
            blocks.append(.text(id: "background_info", title: "背景信息", text: background))
        }
        if let era = eraContext?.trimmedOrNil {
            blocks.append(.text(id: "era_context", title: "时代语境", text: era))
        }

        return blocks
    }

    var hasDisplayContent: Bool {
        !displayBlocks.isEmpty
    }

    var teaserText: String? {
        analysisSummary?.trimmedOrNil ?? eraContext?.trimmedOrNil
    }

    var providerLine: String? {
        let provider = llmProvider?.trimmedOrNil
        let createdAt = createdAt?.trimmedOrNil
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
}

struct PaginatedInsights: Codable {
    let insights: [InsightSummary]
    let total: Int64
    let limit: Int
    let offset: Int
    let recommendedInsightID: Int64?

    enum CodingKeys: String, CodingKey {
        case insights
        case total
        case limit
        case offset
        case recommendedInsightID = "recommended_insight_id"
    }
}

struct InsightSummary: Codable, Identifiable, Hashable {
    let id: Int64
    let analysisTargetType: InsightTargetType
    let trackID: Int64?
    let albumID: Int64?
    let artist: String
    let album: String
    let track: String
    let analysisSummary: String?
    let llmProvider: String?
    let likeCount: Int?
    let dislikeCount: Int?
    let latestFeedbackScore: Int?
    let createdAt: String?
    let isDisabled: Bool?

    enum CodingKeys: String, CodingKey {
        case id
        case analysisTargetType = "analysis_target_type"
        case trackID = "track_id"
        case albumID = "album_id"
        case artist
        case album
        case track
        case analysisSummary = "analysis_summary"
        case llmProvider = "llm_provider"
        case likeCount = "like_count"
        case dislikeCount = "dislike_count"
        case latestFeedbackScore = "latest_feedback_score"
        case createdAt = "created_at"
        case isDisabled = "is_disabled"
    }

    init(
        id: Int64,
        analysisTargetType: InsightTargetType = .track,
        trackID: Int64? = nil,
        albumID: Int64? = nil,
        artist: String,
        album: String,
        track: String,
        analysisSummary: String? = nil,
        llmProvider: String? = nil,
        likeCount: Int? = nil,
        dislikeCount: Int? = nil,
        latestFeedbackScore: Int? = nil,
        createdAt: String? = nil,
        isDisabled: Bool? = nil
    ) {
        self.id = id
        self.analysisTargetType = analysisTargetType
        self.trackID = trackID
        self.albumID = albumID
        self.artist = artist
        self.album = album
        self.track = track
        self.analysisSummary = analysisSummary
        self.llmProvider = llmProvider
        self.likeCount = likeCount
        self.dislikeCount = dislikeCount
        self.latestFeedbackScore = latestFeedbackScore
        self.createdAt = createdAt
        self.isDisabled = isDisabled
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(Int64.self, forKey: .id)
        analysisTargetType = try container.decodeIfPresent(InsightTargetType.self, forKey: .analysisTargetType) ?? .track
        trackID = try container.decodeIfPresent(Int64.self, forKey: .trackID)
        albumID = try container.decodeIfPresent(Int64.self, forKey: .albumID)
        artist = try container.decode(String.self, forKey: .artist)
        album = try container.decode(String.self, forKey: .album)
        track = try container.decode(String.self, forKey: .track)
        analysisSummary = try container.decodeIfPresent(String.self, forKey: .analysisSummary)
        llmProvider = try container.decodeIfPresent(String.self, forKey: .llmProvider)
        likeCount = try container.decodeIfPresent(Int.self, forKey: .likeCount)
        dislikeCount = try container.decodeIfPresent(Int.self, forKey: .dislikeCount)
        latestFeedbackScore = try container.decodeIfPresent(Int.self, forKey: .latestFeedbackScore)
        createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt)
        isDisabled = try container.decodeIfPresent(Bool.self, forKey: .isDisabled)
    }

    var isAlbum: Bool {
        analysisTargetType == .album
    }

    var isTrack: Bool {
        analysisTargetType == .track
    }

    var displayTitle: String {
        isAlbum ? album : track
    }

    var displaySubtitle: String {
        isAlbum ? artist : "\(artist) · \(album)"
    }

    var badgeText: String {
        isAlbum ? "专辑" : "曲目"
    }

    var feedbackStatusText: String {
        if latestFeedbackScore == -1 {
            return "待修正"
        }
        if latestFeedbackScore == 1 {
            return "已认可"
        }
        return "未评价"
    }

    var totalScore: Int {
        (likeCount ?? 0) - (dislikeCount ?? 0)
    }
}

struct UnscrobbledRecord: Codable, Identifiable {
    let id: Int64
    let artist: String
    let album: String
    let albumSubtitle: String?
    let track: String
    let playTime: String
    let source: String

    enum CodingKeys: String, CodingKey {
        case id
        case artist
        case album
        case albumSubtitle = "album_subtitle"
        case track
        case playTime = "play_time"
        case source
    }

    var displayAlbum: String {
        let subtitle = albumSubtitle?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard !subtitle.isEmpty else { return album }
        return "\(album) (\(subtitle))"
    }
}

struct UnscrobbledCountResponse: Codable {
    let count: Int
}

struct InsightAnalysisSections: Codable, Hashable {
    static let empty = InsightAnalysisSections(values: [:])

    let values: [String: String]

    init(values: [String: String]) {
        self.values = values
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()

        if let values = try? container.decode([String: String].self) {
            self.values = values
            return
        }

        if let rawString = try? container.decode(String.self) {
            let trimmed = rawString.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else {
                values = [:]
                return
            }

            if let data = trimmed.data(using: .utf8),
               let decoded = try? JSONDecoder().decode([String: String].self, from: data) {
                values = decoded
            } else {
                values = ["appreciate_analysis": trimmed]
            }
            return
        }

        values = [:]
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(values)
    }

    var orderedBlocks: [InsightSectionBlock] {
        let titleMap: [String: String] = [
            "literary_analysis": "文学解读",
            "musical_analysis": "乐评分析",
            "cultural_context": "文化背景",
            "translation_notes": "翻译说明",
            "appreciate_analysis": "分句赏析"
        ]
        let orderedKeys = [
            "literary_analysis",
            "musical_analysis",
            "cultural_context",
            "translation_notes",
            "appreciate_analysis"
        ]

        var blocks: [InsightSectionBlock] = orderedKeys.compactMap { key in
            guard let value = values[key]?.trimmedOrNil else { return nil }
            return InsightSectionBlock(id: key, title: titleMap[key] ?? key, content: value)
        }

        let unknownKeys = values.keys
            .filter { !orderedKeys.contains($0) }
            .sorted()

        blocks.append(
            contentsOf: unknownKeys.compactMap { key in
                guard let value = values[key]?.trimmedOrNil else { return nil }
                return InsightSectionBlock(id: key, title: titleMap[key] ?? key, content: value)
            }
        )

        return blocks
    }

    var albumOrderedBlocks: [InsightSectionBlock] {
        orderedBlocks(
            orderedKeys: AlbumInsightSectionCatalog.orderedKeys,
            titleMap: AlbumInsightSectionCatalog.titleMap
        )
    }

    private func orderedBlocks(
        orderedKeys: [String],
        titleMap: [String: String]
    ) -> [InsightSectionBlock] {
        var blocks: [InsightSectionBlock] = orderedKeys.compactMap { key in
            guard let value = values[key]?.trimmedOrNil else { return nil }
            return InsightSectionBlock(id: key, title: titleMap[key] ?? key, content: value)
        }

        let unknownKeys = values.keys
            .filter { !orderedKeys.contains($0) }
            .sorted()

        blocks.append(
            contentsOf: unknownKeys.compactMap { key in
                guard let value = values[key]?.trimmedOrNil else { return nil }
                return InsightSectionBlock(id: key, title: titleMap[key] ?? key, content: value)
            }
        )

        return blocks
    }
}

enum AlbumInsightSectionCatalog {
    static let orderedKeys = [
        "album_positioning",
        "theme_and_narrative",
        "literary_analysis",
        "musical_analysis",
        "author_motivation",
        "philosophical_reflection",
        "key_tracks",
        "listening_guide"
    ]

    static let titleMap: [String: String] = [
        "album_positioning": "专辑定位",
        "theme_and_narrative": "主题与叙事",
        "literary_analysis": "文学解读",
        "musical_analysis": "音乐分析",
        "author_motivation": "创作动机",
        "philosophical_reflection": "哲学反思",
        "key_tracks": "关键曲目",
        "listening_guide": "聆听指南"
    ]
}

struct InsightSectionBlock: Hashable, Identifiable {
    let id: String
    let title: String
    let content: String
}

enum InsightDisplayBlock: Hashable, Identifiable {
    case text(id: String, title: String, text: String)
    case sections(id: String, title: String, sections: [InsightSectionBlock])

    var id: String {
        switch self {
        case let .text(id, _, _):
            return id
        case let .sections(id, _, _):
            return id
        }
    }

    var title: String {
        switch self {
        case let .text(_, title, _):
            return title
        case let .sections(_, title, _):
            return title
        }
    }
}

enum InsightTaggedSegment: Hashable {
    case text(String)
    case rows([InsightTaggedRow])
    case explain(String)
}

struct InsightTaggedRow: Hashable {
    let original: String
    let translation: String
}

enum InsightTaggedContentParser {
    private final class CachedSegmentsBox: NSObject {
        let segments: [InsightTaggedSegment]?

        init(segments: [InsightTaggedSegment]?) {
            self.segments = segments
        }
    }

    private static let compiledRegex: NSRegularExpression? = {
        try? NSRegularExpression(pattern: #"<(original|translation|explain)>([\s\S]*?)<(?:/)?\1>"#, options: [.caseInsensitive])
    }()

    private static let cache: NSCache<NSString, CachedSegmentsBox> = {
        let store = NSCache<NSString, CachedSegmentsBox>()
        store.countLimit = 256
        return store
    }()

    static func parse(_ text: String) -> [InsightTaggedSegment]? {
        let cacheKey = text as NSString
        if let cached = cache.object(forKey: cacheKey) {
            return cached.segments
        }

        let cleaned = text.replacingOccurrences(of: "\\n", with: "\n")
        guard let regex = compiledRegex else {
            cache.setObject(CachedSegmentsBox(segments: nil), forKey: cacheKey)
            return nil
        }

        let nsText = cleaned as NSString
        let matches = regex.matches(in: cleaned, options: [], range: NSRange(location: 0, length: nsText.length))
        guard !matches.isEmpty else {
            cache.setObject(CachedSegmentsBox(segments: nil), forKey: cacheKey)
            return nil
        }

        var segments: [InsightTaggedSegment] = []
        var rows: [InsightTaggedRow] = []
        var lastIndex = 0

        func flushRows() {
            guard !rows.isEmpty else { return }
            segments.append(.rows(rows))
            rows.removeAll(keepingCapacity: true)
        }

        for match in matches {
            let beforeRange = NSRange(location: lastIndex, length: match.range.location - lastIndex)
            if beforeRange.length > 0 {
                let before = nsText.substring(with: beforeRange).trimmingCharacters(in: .whitespacesAndNewlines)
                if !before.isEmpty {
                    flushRows()
                    segments.append(.text(before))
                }
            }

            let tag = nsText.substring(with: match.range(at: 1)).lowercased()
            let content = nsText.substring(with: match.range(at: 2)).trimmingCharacters(in: .whitespacesAndNewlines)

            switch tag {
            case "original":
                rows.append(InsightTaggedRow(original: content, translation: ""))
            case "translation":
                if rows.isEmpty || !rows[rows.count - 1].translation.isEmpty {
                    rows.append(InsightTaggedRow(original: "", translation: content))
                } else {
                    let lastRow = rows.removeLast()
                    rows.append(InsightTaggedRow(original: lastRow.original, translation: content))
                }
            case "explain":
                flushRows()
                if !content.isEmpty {
                    segments.append(.explain(content))
                }
            default:
                break
            }

            lastIndex = match.range.location + match.range.length
        }

        let tailRange = NSRange(location: lastIndex, length: nsText.length - lastIndex)
        if tailRange.length > 0 {
            let tail = nsText.substring(with: tailRange).trimmingCharacters(in: .whitespacesAndNewlines)
            if !tail.isEmpty {
                flushRows()
                segments.append(.text(tail))
            } else {
                flushRows()
            }
        } else {
            flushRows()
        }

        cache.setObject(CachedSegmentsBox(segments: segments), forKey: cacheKey)
        return segments
    }
}

extension Collection where Element == Insight {
    var primaryInsight: Insight? {
        first
    }
}

extension Collection where Element == AlbumInsight {
    var primaryInsight: AlbumInsight? {
        first
    }
}

private extension String {
    var trimmedOrNil: String? {
        let trimmed = trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }
}
