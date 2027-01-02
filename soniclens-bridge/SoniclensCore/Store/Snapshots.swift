import Foundation

struct HomeSnapshot: Codable {
    let stats: DashboardStats?
    let topArtistsByPlays: [TopArtist]
    let topArtistsByTracks: [TopArtist]
    let playSourceCounts: [String: Int64]?
    let topAlbums: [TopAlbum]
    let topGenres: [TopGenre]
    let topTracks: [TopTrack]
    let recentPlays: [RecentPlayRecord]
    let trendPoints: [TrendPoint]
    let hourlyData: [HourlyData]
    let selectedTrendRange: Int
    let featuredInsights: [InsightSummary]?

    init(
        stats: DashboardStats?,
        topArtistsByPlays: [TopArtist],
        topArtistsByTracks: [TopArtist],
        playSourceCounts: [String: Int64]?,
        topAlbums: [TopAlbum],
        topGenres: [TopGenre],
        topTracks: [TopTrack],
        recentPlays: [RecentPlayRecord],
        trendPoints: [TrendPoint],
        hourlyData: [HourlyData],
        selectedTrendRange: Int,
        featuredInsights: [InsightSummary]? = nil
    ) {
        self.stats = stats
        self.topArtistsByPlays = topArtistsByPlays
        self.topArtistsByTracks = topArtistsByTracks
        self.playSourceCounts = playSourceCounts
        self.topAlbums = topAlbums
        self.topGenres = topGenres
        self.topTracks = topTracks
        self.recentPlays = recentPlays
        self.trendPoints = trendPoints
        self.hourlyData = hourlyData
        self.selectedTrendRange = selectedTrendRange
        self.featuredInsights = featuredInsights
    }
}

struct LibrarySnapshot: Codable {
    let albums: [Album]
    let tracks: [Track]
    let insights: [InsightSummary]
    let unscrobbled: [UnscrobbledRecord]
}

struct ArtistCatalogSnapshot: Codable, Sendable {
    let version: String
    let etag: String?
    let total: Int64
    let avatarCount: Int64
    let items: [ArtistProfileListItem]
    let updatedAt: Date
}
