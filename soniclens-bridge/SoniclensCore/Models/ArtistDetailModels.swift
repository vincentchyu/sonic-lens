import Foundation

/// 面向客户端的轻量艺术家详情汇总统计。
struct ArtistPublicStats: Codable, Equatable, Sendable {
    let albumCount: Int64
    let trackCount: Int64
    let playCount: Int64
    let favoriteTrackCount: Int64

    enum CodingKeys: String, CodingKey {
        case albumCount = "album_count"
        case trackCount = "track_count"
        case playCount = "play_count"
        case favoriteTrackCount = "favorite_track_count"
    }
}

/// 面向客户端的艺术家关联专辑摘要。
struct ArtistPublicAlbum: Codable, Identifiable, Equatable, Hashable, Sendable {
    let id: Int64
    let name: String
    let nameSubtitle: String?
    let artist: String
    let releaseDate: String?
    let originalReleaseDate: String?
    let genre: String?
    let releaseType: String?
    let playCount: Int64
    let coverArtURL: String?

    enum CodingKeys: String, CodingKey {
        case id
        case name
        case nameSubtitle = "name_subtitle"
        case artist
        case releaseDate = "release_date"
        case originalReleaseDate = "original_release_date"
        case genre
        case releaseType = "release_type"
        case playCount = "play_count"
        case coverArtURL = "cover_art_url"
    }

    var displayYear: String? {
        let raw = (originalReleaseDate?.isEmpty == false ? originalReleaseDate : releaseDate)?
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard let raw, !raw.isEmpty else { return nil }
        return String(raw.prefix(4))
    }
}

/// 面向客户端的艺术家热门曲目摘要。
struct ArtistPublicTrack: Codable, Identifiable, Equatable, Hashable, Sendable {
    let id: Int64
    let artist: String
    let album: String
    let albumSubtitle: String?
    let track: String
    let duration: Int64
    let playCount: Int
    let trackNumber: Int8?
    let discNumber: Int8?
    let genre: String?
    let isAppleMusicFav: Bool?
    let isLastFmFav: Bool?
    let isListenBrainzFav: Bool?

    enum CodingKeys: String, CodingKey {
        case id
        case artist
        case album
        case albumSubtitle = "album_subtitle"
        case track
        case duration
        case playCount = "play_count"
        case trackNumber = "track_number"
        case discNumber = "disc_number"
        case genre
        case isAppleMusicFav = "is_apple_music_fav"
        case isLastFmFav = "is_last_fm_fav"
        case isListenBrainzFav = "is_listenbrainz_fav"
    }

    var isFavorited: Bool {
        (isAppleMusicFav ?? false) || (isLastFmFav ?? false) || (isListenBrainzFav ?? false)
    }

    func toTrack() -> Track {
        Track(
            id: id,
            artist: artist,
            album: album,
            track: track,
            playCount: playCount,
            trackNumber: trackNumber.map(Int.init),
            discNumber: discNumber.map(Int.init),
            duration: duration,
            genre: genre,
            isAppleMusicFav: isAppleMusicFav,
            isLastFmFav: isLastFmFav,
            hasInsight: false
        )
    }
}

/// 从 Wikipedia 右侧信息框提取的结构化艺术家档案。
struct ArtistInfobox: Codable, Equatable, Sendable {
    let type: String?
    let aliases: [String]?
    let nationality: String?
    let origin: String?
    let genres: [String]?
    let instruments: [String]?
    let yearsActive: String?
    let labels: [String]?
    let currentMembers: [String]?
    let pastMembers: [String]?

    enum CodingKeys: String, CodingKey {
        case type
        case aliases
        case nationality
        case origin
        case genres
        case instruments
        case yearsActive = "years_active"
        case labels
        case currentMembers = "current_members"
        case pastMembers = "past_members"
    }

    var isEmpty: Bool {
        (type?.isEmpty ?? true)
            && (aliases?.isEmpty ?? true)
            && (nationality?.isEmpty ?? true)
            && (origin?.isEmpty ?? true)
            && (genres?.isEmpty ?? true)
            && (instruments?.isEmpty ?? true)
            && (yearsActive?.isEmpty ?? true)
            && (labels?.isEmpty ?? true)
            && (currentMembers?.isEmpty ?? true)
            && (pastMembers?.isEmpty ?? true)
    }
}

/// 面向三端客户端（macOS / iPadOS / iOS）的轻量艺术家详情视图模型。
struct ArtistPublicDetail: Codable, Equatable, Sendable {
    let artistName: String
    let hasProfile: Bool
    let profileID: Int64?
    let artistMBID: String?
    let avatarURL: String?
    let bio: String?
    let bioSource: String?
    let bioSourceURL: String?
    let bioMeta: ArtistInfobox?
    let stats: ArtistPublicStats
    let aliases: [String]
    let albums: [ArtistPublicAlbum]
    let topTracks: [ArtistPublicTrack]

    init(
        artistName: String,
        hasProfile: Bool,
        profileID: Int64?,
        artistMBID: String?,
        avatarURL: String?,
        bio: String? = nil,
        bioSource: String? = nil,
        bioSourceURL: String? = nil,
        bioMeta: ArtistInfobox? = nil,
        stats: ArtistPublicStats,
        aliases: [String],
        albums: [ArtistPublicAlbum],
        topTracks: [ArtistPublicTrack]
    ) {
        self.artistName = artistName
        self.hasProfile = hasProfile
        self.profileID = profileID
        self.artistMBID = artistMBID
        self.avatarURL = avatarURL
        self.bio = bio
        self.bioSource = bioSource
        self.bioSourceURL = bioSourceURL
        self.bioMeta = bioMeta
        self.stats = stats
        self.aliases = aliases
        self.albums = albums
        self.topTracks = topTracks
    }

    enum CodingKeys: String, CodingKey {
        case artistName = "artist_name"
        case hasProfile = "has_profile"
        case profileID = "profile_id"
        case artistMBID = "artist_mbid"
        case avatarURL = "avatar_url"
        case bio
        case bioSource = "bio_source"
        case bioSourceURL = "bio_source_url"
        case bioMeta = "bio_meta"
        case stats
        case aliases
        case albums
        case topTracks = "top_tracks"
    }

    var trimmedBio: String? {
        guard let raw = bio?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        return raw
    }

    var bioSourceDisplayName: String? {
        switch bioSource?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "wikipedia_zh": return "Wikipedia 中文"
        case "wikipedia_en": return "Wikipedia 英文"
        case "theaudiodb": return "TheAudioDB"
        case "manual": return "手动编辑"
        case let other? where !other.isEmpty: return other
        default: return nil
        }
    }

    /// 判断当前艺术家是否已建档或至少在曲库中存在关联专辑/曲目。
    var existsInLibraryOrProfile: Bool {
        hasProfile
            || stats.albumCount > 0
            || stats.trackCount > 0
            || !albums.isEmpty
            || !topTracks.isEmpty
    }
}

/// 艺术家画廊列表项，直接映射客户端专用快照接口 `GET /api/artists`（仅已确认建档的 `artist_profile`）。
struct ArtistProfileListItem: Codable, Identifiable, Equatable, Hashable, Sendable {
    let id: Int64
    let artistName: String
    let normalizedArtistKey: String
    let artistMBID: String?
    let avatarURL: String?

    var hasAvatar: Bool {
        guard let avatarURL = avatarURL?.trimmingCharacters(in: .whitespacesAndNewlines) else { return false }
        return !avatarURL.isEmpty
    }

    var hasMBID: Bool {
        guard let mbid = artistMBID?.trimmingCharacters(in: .whitespacesAndNewlines) else { return false }
        return !mbid.isEmpty
    }

    enum CodingKeys: String, CodingKey {
        case id
        case artistName = "artist_name"
        case normalizedArtistKey = "normalized_artist_key"
        case artistMBID = "artist_mbid"
        case avatarURL = "avatar_url"
    }
}

/// 客户端专用轻量艺术家目录快照响应（`GET /api/artists`）。
struct ArtistCatalogResponse: Codable, Sendable {
    let version: String
    let total: Int64
    let avatarCount: Int64
    let items: [ArtistProfileListItem]

    enum CodingKeys: String, CodingKey {
        case version
        case total
        case avatarCount = "avatar_count"
        case items
    }
}
