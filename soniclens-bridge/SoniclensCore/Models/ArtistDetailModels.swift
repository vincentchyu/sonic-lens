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

/// 面向三端客户端（macOS / iPadOS / iOS）的轻量艺术家详情视图模型。
struct ArtistPublicDetail: Codable, Equatable, Sendable {
    let artistName: String
    let hasProfile: Bool
    let profileID: Int64?
    let artistMBID: String?
    let avatarURL: String?
    let stats: ArtistPublicStats
    let aliases: [String]
    let albums: [ArtistPublicAlbum]
    let topTracks: [ArtistPublicTrack]

    enum CodingKeys: String, CodingKey {
        case artistName = "artist_name"
        case hasProfile = "has_profile"
        case profileID = "profile_id"
        case artistMBID = "artist_mbid"
        case avatarURL = "avatar_url"
        case stats
        case aliases
        case albums
        case topTracks = "top_tracks"
    }
}

/// 艺术家画廊列表项，直接映射 `GET /api/artist-profiles`（仅已确认建档的 `artist_profile`）。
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

struct ArtistProfilesResponse: Codable, Sendable {
    let items: [ArtistProfileListItem]
    let total: Int64
}
