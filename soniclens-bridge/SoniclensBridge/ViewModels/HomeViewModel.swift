import Foundation

@MainActor
final class HomeViewModel: ObservableObject {
    @Published var stats: DashboardStats?
    @Published var topArtistsByPlays: [TopArtist] = []
    @Published var topArtistsByTracks: [TopArtist] = []
    @Published var playSourceCounts: [String: Int64] = [:]
    @Published var topAlbums: [TopAlbum] = []
    @Published var topGenres: [TopGenre] = []
    @Published var topTracks: [TopTrack] = []
    @Published var recentPlays: [RecentPlayRecord] = []
    @Published var trendPoints: [TrendPoint] = []
    @Published var hourlyData: [HourlyData] = []
    @Published var featuredInsights: [InsightSummary] = []
    @Published private(set) var recentPlayArtworkURLs: [Int64: String] = [:]
    @Published private(set) var featuredInsightArtworkURLs: [Int64: String] = [:]
    @Published private(set) var hotModulePresentation: HomeHotModulePresentation = .empty
    @Published private(set) var trendSnapshot: HomeTrendSnapshot = .empty
    @Published private(set) var journalPulseSnapshot: HomeTrendSnapshot = .empty
    @Published private(set) var journalNarrative: HomeJournalNarrative = .empty
    @Published private(set) var listeningClock: HomeListeningClockSummary = .empty
    
    // 过滤与搜索状态
    @Published var selectedTrendRange: Int
    @Published var topAlbumsDays: Int = 30 // Web 默认通常是 30 或 7
    @Published var rankingPeriod: String = "month" // 保留给旧排行页兼容，不再驱动首页热门曲目
    @Published var rankingSearchKeyword: String = ""
    
    @Published var isLoading: Bool = false
    @Published var errorMessage: String?

    private let cache = SnapshotCache()
    private let defaultTrendRange: Int
    private var loadRevision: Int = 0
    private var periodRevision: Int = 0
    private var activeLoadRevision: Int = 0
    private var activeLoadServer: ServerConfig?
    private var queuedLoadServer: ServerConfig?
    private var recentPlayArtworkWarmupRevision: Int = 0
    private var recentPlayArtworkWarmupTask: Task<Void, Never>?
    private var featuredInsightArtworkWarmupTask: Task<Void, Never>?
    private var recentPlayArtworkCache: [String: String] = [:]
    private var recentPlayArtworkMissingKeys: Set<String> = []

    init(defaultTrendRange: Int = 90) {
        self.defaultTrendRange = defaultTrendRange
        self.selectedTrendRange = defaultTrendRange
    }

    func loadOfflineCache() {
        if stats == nil && topAlbums.isEmpty {
            loadCache()
        }
        errorMessage = nil
        isLoading = false
    }

    func load(using server: ServerConfig) async {
        #if DEBUG
        if UIVerificationLaunchConfig.current.isEnabled {
            applyUIVerificationFixture(UIVerificationLaunchConfig.current.fixtureKind)
            return
        }
        #endif
        if stats == nil && topAlbums.isEmpty {
            loadCache()
        }
        if isLoading {
            if activeLoadServer == server || queuedLoadServer == server {
                return
            }
            loadRevision &+= 1
            queuedLoadServer = server
            return
        }

        await performLoad(using: server)

        while let nextServer = queuedLoadServer {
            queuedLoadServer = nil
            await performLoad(using: nextServer)
        }
    }

    func selectJournalPeriod(_ days: Int, using server: ServerConfig?) async {
        guard topAlbumsDays != days else { return }
        topAlbumsDays = days
        refreshDerivedState()

        #if DEBUG
        if UIVerificationLaunchConfig.current.isEnabled {
            return
        }
        #endif

        guard let server else { return }
        if trendPoints.count < days || hourlyData.count < days {
            periodRevision &+= 1
            let revision = periodRevision
            async let refreshTask: Void = updateTopAlbums(using: server, days: days, revision: revision)
            async let trendTask = fetchTrendSnapshot(using: server, rangeDays: max(days, selectedTrendRange))
            await refreshTask
            guard periodRevision == revision else { return }
            if let fetchedTrend = await trendTask {
                guard periodRevision == revision else { return }
                self.trendPoints = fetchedTrend.points
                self.hourlyData = fetchedTrend.hourlyData
                self.selectedTrendRange = fetchedTrend.rangeDays
                refreshDerivedState()
                saveCache()
            }
        } else {
            await updateTopAlbums(using: server, days: days)
        }
    }

    // 独立拉取函数，方便局部刷新当前周期内的全维度榜单
    func updateTopAlbums(using server: ServerConfig, days: Int, revision explicitRevision: Int? = nil) async {
        let revision: Int
        if let explicitRevision {
            revision = explicitRevision
        } else {
            periodRevision &+= 1
            revision = periodRevision
        }
        self.topAlbumsDays = days
        do {
            async let albumsReq = fetchTopAlbums(server: server)
            async let tracksReq = fetchRanking(server: server)
            async let genresReq = fetchTopGenres(server: server)
            async let sourcesReq = fetchPlaySourceCounts(server: server)
            let (albums, tracks, genres, sources) = try await (albumsReq, tracksReq, genresReq, sourcesReq)
            guard periodRevision == revision else { return }
            self.topAlbums = albums
            self.topTracks = tracks
            self.topGenres = genres
            self.playSourceCounts = sources
            refreshDerivedState()
            saveCache()
        } catch {
            print("Failed to update top albums: \(error)")
        }
    }

    func refreshRecentPlays(using server: ServerConfig) async {
        do {
            let recentPlays = try await fetchRecentPlays(server: server)
            self.recentPlays = recentPlays
            self.recentPlayArtworkURLs = directRecentPlayArtworkURLs(for: recentPlays, server: server)
            refreshDerivedState()
            saveCache()
            loadRevision &+= 1
            let revision = loadRevision
            recentPlayArtworkWarmupRevision = revision
            scheduleRecentPlayArtworkWarmup(for: recentPlays, using: server, revision: revision)
        } catch {
            errorMessage = "最近播放刷新失败"
        }
    }

    func updateRanking(using server: ServerConfig, period: String, keyword: String = "") async {
        self.rankingPeriod = period
        self.rankingSearchKeyword = keyword
        do {
            self.topTracks = try await fetchRanking(server: server)
            refreshDerivedState()
        } catch {
            print("Failed to update ranking: \(error)")
        }
    }

    private func performLoad(using server: ServerConfig) async {
        loadRevision &+= 1
        let revision = loadRevision
        activeLoadRevision = revision
        activeLoadServer = server
        recentPlayArtworkWarmupRevision = revision
        recentPlayArtworkWarmupTask?.cancel()
        featuredInsightArtworkWarmupTask?.cancel()
        isLoading = true
        errorMessage = nil

        defer {
            if activeLoadRevision == revision {
                isLoading = false
                activeLoadRevision = 0
                activeLoadServer = nil
            }
        }

        do {
            async let statsReq = fetchStats(server: server)
            async let topArtistsPlaysReq = fetchTopArtistsPlays(server: server)
            async let topArtistsTracksReq = fetchTopArtistsTracks(server: server)
            async let playSourceReq = fetchPlaySourceCounts(server: server)
            async let topAlbumsReq = fetchTopAlbums(server: server)
            async let topGenresReq = fetchTopGenres(server: server)
            async let topTracksReq = fetchRanking(server: server)
            async let recentPlaysReq = fetchRecentPlays(server: server)
            async let trendReq = fetchTrendSnapshot(using: server, rangeDays: defaultTrendRange)
            async let insightsReq = fetchFeaturedInsights(using: server)

            let (s, tap, tat, sourceCounts, tal, tg, tt, rp, trend, insights) = try await (
                statsReq,
                topArtistsPlaysReq,
                topArtistsTracksReq,
                playSourceReq,
                topAlbumsReq,
                topGenresReq,
                topTracksReq,
                recentPlaysReq,
                trendReq,
                insightsReq
            )

            guard activeLoadRevision == revision, loadRevision == revision else {
                return
            }

            self.stats = s
            self.topArtistsByPlays = tap
            self.topArtistsByTracks = tat
            self.playSourceCounts = sourceCounts
            self.topAlbums = tal
            self.topGenres = tg
            self.topTracks = tt
            self.recentPlays = rp
            self.featuredInsights = insights
            self.recentPlayArtworkURLs = directRecentPlayArtworkURLs(for: rp, server: server)

            if let trend {
                self.trendPoints = trend.points
                self.hourlyData = trend.hourlyData
                self.selectedTrendRange = trend.rangeDays
            }

            refreshDerivedState()
            saveCache()
            scheduleRecentPlayArtworkWarmup(for: rp, using: server, revision: revision)
            scheduleFeaturedInsightArtworkWarmup(for: insights, using: server, revision: revision)
        } catch {
            guard activeLoadRevision == revision, loadRevision == revision else {
                return
            }
            errorMessage = "主页数据加载失败"
        }
    }

    // 私有辅助拉取方法
    private func fetchStats(server: ServerConfig) async throws -> DashboardStats {
        let client = APIClient(baseURL: server.baseURL)
        return try await client.getJSON(path: APIPath.dashboardStats)
    }

    private func fetchTopArtistsPlays(server: ServerConfig) async throws -> [TopArtist] {
        let client = APIClient(baseURL: server.baseURL)
        return try await client.getJSON(path: APIPath.topArtistsPlays)
    }

    private func fetchTopArtistsTracks(server: ServerConfig) async throws -> [TopArtist] {
        let client = APIClient(baseURL: server.baseURL)
        return try await client.getJSON(path: APIPath.topArtistsTracks)
    }

    private func fetchPlaySourceCounts(server: ServerConfig) async throws -> [String: Int64] {
        let client = APIClient(baseURL: server.baseURL)
        return try await client.getJSON(
            path: APIPath.playCountsBySource,
            queryItems: [URLQueryItem(name: "days", value: "\(topAlbumsDays)")]
        )
    }

    private func fetchTopAlbums(server: ServerConfig) async throws -> [TopAlbum] {
        let client = APIClient(baseURL: server.baseURL)
        return try await client.getJSON(
            path: APIPath.topAlbums,
            queryItems: [URLQueryItem(name: "days", value: "\(topAlbumsDays)"), URLQueryItem(name: "limit", value: "10")]
        )
    }

    private func fetchTopGenres(server: ServerConfig) async throws -> [TopGenre] {
        let client = APIClient(baseURL: server.baseURL)
        return try await client.getJSON(
            path: APIPath.topGenres,
            queryItems: [
                URLQueryItem(name: "days", value: "\(topAlbumsDays)"),
                URLQueryItem(name: "limit", value: "50")
            ]
        )
    }

    private func fetchRanking(server: ServerConfig) async throws -> [TopTrack] {
        let client = APIClient(baseURL: server.baseURL)
        return try await client.getJSON(
            path: APIPath.topTracks,
            queryItems: [
                URLQueryItem(name: "days", value: "\(topAlbumsDays)"),
                URLQueryItem(name: "limit", value: "10")
            ]
        )
    }

    private func fetchRecentPlays(server: ServerConfig) async throws -> [RecentPlayRecord] {
        let client = APIClient(baseURL: server.baseURL)
        return try await client.getJSON(path: APIPath.recentPlays, queryItems: [URLQueryItem(name: "limit", value: "20")])
    }

    private func fetchTrendSnapshot(using server: ServerConfig, rangeDays: Int) async -> HomeTrendSnapshot? {
        let client = APIClient(baseURL: server.baseURL)
        do {
            let response: TrendResponse = try await client.getJSON(
                path: APIPath.dashboardTrend,
                queryItems: [URLQueryItem(name: "range", value: "\(rangeDays)")]
            )
            let points = response.daily.map { TrendPoint(date: $0.key, count: $0.value) }
            let hourly = response.hourly.map { HourlyData(date: $0.key, hourly: $0.value.hourly) }
            return HomeTrendSnapshot(
                rangeDays: rangeDays,
                points: points.sorted { $0.date < $1.date },
                hourlyData: hourly.sorted { $0.date < $1.date }
            )
        } catch {
            return nil
        }
    }

    private func fetchFeaturedInsights(using server: ServerConfig) async -> [InsightSummary] {
        let client = APIClient(baseURL: server.baseURL)
        do {
            let page: PaginatedInsights = try await client.getJSON(
                path: APIPath.insights,
                queryItems: [
                    URLQueryItem(name: "limit", value: "4"),
                    URLQueryItem(name: "offset", value: "0"),
                    URLQueryItem(name: "analysis_target_type", value: InsightTargetType.track.rawValue)
                ]
            )
            return page.insights.filter { $0.isDisabled != true }
        } catch {
            return []
        }
    }

    private func cacheKey() -> String {
        "soniclens.home.snapshot"
    }

    func applyUIVerificationFixture(_ kind: UIVerificationFixtureKind = .dense) {
        let snapshot = UIVerificationFixtures.homeSnapshot(days: defaultTrendRange, kind: kind)
        stats = snapshot.stats
        topArtistsByPlays = snapshot.topArtistsByPlays
        topArtistsByTracks = snapshot.topArtistsByTracks
        playSourceCounts = snapshot.playSourceCounts ?? [:]
        topAlbums = snapshot.topAlbums
        topGenres = snapshot.topGenres
        topTracks = snapshot.topTracks
        recentPlays = snapshot.recentPlays
        recentPlayArtworkURLs = [:]
        trendPoints = snapshot.trendPoints
        hourlyData = snapshot.hourlyData
        featuredInsights = snapshot.featuredInsights ?? []
        selectedTrendRange = snapshot.selectedTrendRange
        isLoading = false
        errorMessage = nil
        refreshDerivedState()
    }

    private func loadCache() {
        guard let snapshot = cache.load(HomeSnapshot.self, key: cacheKey()) else { return }
        stats = snapshot.stats
        topArtistsByPlays = snapshot.topArtistsByPlays
        topArtistsByTracks = snapshot.topArtistsByTracks
        playSourceCounts = snapshot.playSourceCounts ?? [:]
        topAlbums = snapshot.topAlbums
        topGenres = snapshot.topGenres
        topTracks = snapshot.topTracks
        recentPlays = snapshot.recentPlays
        recentPlayArtworkURLs = [:]
        trendPoints = snapshot.trendPoints
        hourlyData = snapshot.hourlyData
        featuredInsights = snapshot.featuredInsights ?? []
        selectedTrendRange = defaultTrendRange
        refreshDerivedState()
    }

    private func saveCache() {
        let snapshot = HomeSnapshot(
            stats: stats,
            topArtistsByPlays: topArtistsByPlays,
            topArtistsByTracks: topArtistsByTracks,
            playSourceCounts: playSourceCounts,
            topAlbums: topAlbums,
            topGenres: topGenres,
            topTracks: topTracks,
            recentPlays: recentPlays,
            trendPoints: trendPoints,
            hourlyData: hourlyData,
            selectedTrendRange: selectedTrendRange,
            featuredInsights: featuredInsights
        )
        cache.save(snapshot, key: cacheKey())
    }

    private func refreshDerivedState() {
        hotModulePresentation = HomeHotModulePresentation(
            topGenres: topGenres,
            topArtists: topArtistsByPlays,
            topArtistsByTracks: topArtistsByTracks,
            topAlbums: topAlbums,
            topTracks: topTracks,
            playSourceCounts: playSourceCounts,
            stats: stats,
            recentPlays: recentPlays
        )
        let periodDays = topAlbumsDays
        let periodPoints = Self.filterRecentItems(trendPoints, days: periodDays, dateOf: \.date)
        let periodHourly = Self.filterRecentItems(hourlyData, days: periodDays, dateOf: \.date)
        trendSnapshot = HomeTrendSnapshot(
            rangeDays: selectedTrendRange,
            points: trendPoints,
            hourlyData: hourlyData
        )
        journalPulseSnapshot = HomeTrendSnapshot(
            rangeDays: periodDays,
            points: periodPoints,
            hourlyData: periodHourly
        )
        journalNarrative = HomeJournalNarrative.build(
            periodDays: periodDays,
            stats: stats,
            points: periodPoints,
            hourlyData: periodHourly,
            genres: hotModulePresentation.genres
        )
        let clockPoints = Self.filterRecentItems(trendPoints, days: 90, dateOf: \.date)
        let clockHourly = Self.filterRecentItems(hourlyData, days: 90, dateOf: \.date)
        listeningClock = HomeListeningClockSummary.build(
            points: clockPoints,
            hourlyData: clockHourly
        )
    }

    private func directRecentPlayArtworkURLs(for plays: [RecentPlayRecord], server: ServerConfig) -> [Int64: String] {
        var urls: [Int64: String] = [:]
        for item in plays.prefix(10) {
            if let direct = ArtworkURLResolver.resolveArtworkPath(item.coverArtPath, artworkBaseURL: server.artworkBaseURL, apiBaseURL: server.baseURL) {
                urls[item.id] = direct
                continue
            }
            let cacheKey = recentPlayArtworkCacheKey(for: item, server: server)
            if let cached = recentPlayArtworkCache[cacheKey] {
                urls[item.id] = cached
            }
        }
        return urls
    }

    private func scheduleFeaturedInsightArtworkWarmup(
        for insights: [InsightSummary],
        using server: ServerConfig,
        revision: Int
    ) {
        let visibleInsights = Array(insights.prefix(5))
        guard !visibleInsights.isEmpty else {
            featuredInsightArtworkURLs = [:]
            return
        }

        let localLookup = SonicJournalInsightMagazineSection.buildArtworkLookup(
            albums: hotModulePresentation.albums,
            recentPlays: recentPlays
        )
        var initialURLs: [Int64: String] = [:]
        var pendingItems: [InsightSummary] = []

        for item in visibleInsights {
            let pairKey = "\(item.artist.trimmingCharacters(in: .whitespacesAndNewlines).lowercased())::\(item.album.trimmingCharacters(in: .whitespacesAndNewlines).lowercased())"
            let albumKey = item.album.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if let raw = localLookup[pairKey] ?? localLookup[albumKey],
               let resolved = ArtworkURLResolver.resolveArtworkPath(raw, artworkBaseURL: server.artworkBaseURL, apiBaseURL: server.baseURL) {
                initialURLs[item.id] = resolved
                continue
            }
            let cacheKey = "\(server.id.uuidString)|insight|\(pairKey)|\(item.albumID ?? 0)"
            if let cached = recentPlayArtworkCache[cacheKey] {
                initialURLs[item.id] = cached
                continue
            }
            if !recentPlayArtworkMissingKeys.contains(cacheKey) {
                pendingItems.append(item)
            }
        }

        featuredInsightArtworkURLs = initialURLs
        guard !pendingItems.isEmpty else { return }

        featuredInsightArtworkWarmupTask = Task { [weak self] in
            guard let self else { return }
            var resolvedByInsightID: [Int64: String] = [:]
            var cacheEntries: [(cacheKey: String, url: String?)] = []

            await withTaskGroup(of: (Int64, String, String?).self) { group in
                for item in pendingItems {
                    let pairKey = "\(item.artist.trimmingCharacters(in: .whitespacesAndNewlines).lowercased())::\(item.album.trimmingCharacters(in: .whitespacesAndNewlines).lowercased())"
                    let cacheKey = "\(server.id.uuidString)|insight|\(pairKey)|\(item.albumID ?? 0)"
                    group.addTask {
                        let url = await ArtworkResolveService.shared.resolveArtworkURL(
                            using: server,
                            albumID: item.albumID,
                            albumArtist: nil,
                            artist: item.artist,
                            album: item.album,
                            artworkKey: nil
                        )
                        return (item.id, cacheKey, url)
                    }
                }
                for await (insightID, cacheKey, url) in group {
                    cacheEntries.append((cacheKey, url))
                    if let url {
                        resolvedByInsightID[insightID] = url
                    }
                }
            }

            guard !Task.isCancelled else { return }
            await MainActor.run {
                guard self.recentPlayArtworkWarmupRevision == revision else { return }
                for entry in cacheEntries {
                    if let url = entry.url {
                        self.recentPlayArtworkCache[entry.cacheKey] = url
                    } else {
                        self.recentPlayArtworkMissingKeys.insert(entry.cacheKey)
                    }
                }
                var merged = self.featuredInsightArtworkURLs
                for (insightID, url) in resolvedByInsightID {
                    merged[insightID] = url
                }
                self.featuredInsightArtworkURLs = merged
            }
        }
    }

    private func scheduleRecentPlayArtworkWarmup(
        for plays: [RecentPlayRecord],
        using server: ServerConfig,
        revision: Int
    ) {
        let visiblePlays = Array(plays.prefix(10))
        let requests = visiblePlays.compactMap { item -> RecentPlayArtworkRequest? in
            guard ArtworkURLResolver.resolveArtworkPath(item.coverArtPath, artworkBaseURL: server.artworkBaseURL, apiBaseURL: server.baseURL) == nil else {
                return nil
            }
            let cacheKey = recentPlayArtworkCacheKey(for: item, server: server)
            guard recentPlayArtworkCache[cacheKey] == nil else { return nil }
            guard !recentPlayArtworkMissingKeys.contains(cacheKey) else { return nil }
            return RecentPlayArtworkRequest(
                cacheKey: cacheKey,
                artist: item.artist,
                album: item.album
            )
        }

        guard !requests.isEmpty else { return }

        let deduplicatedRequests = Array(
            Dictionary(
                requests.map { ($0.cacheKey, $0) },
                uniquingKeysWith: { first, _ in first }
            ).values
        )

        recentPlayArtworkWarmupTask = Task { [weak self] in
            guard let self else { return }
            let resolvedByCacheKey = await Self.resolveRecentPlayArtworkURLs(
                requests: deduplicatedRequests,
                using: server,
                maxConcurrent: 3
            )
            guard !Task.isCancelled else { return }
            await MainActor.run {
                guard self.recentPlayArtworkWarmupRevision == revision else { return }

                for request in deduplicatedRequests {
                    if let resolved = resolvedByCacheKey[request.cacheKey] {
                        self.recentPlayArtworkCache[request.cacheKey] = resolved
                    } else {
                        self.recentPlayArtworkMissingKeys.insert(request.cacheKey)
                    }
                }

                var merged = self.recentPlayArtworkURLs
                for item in visiblePlays {
                    let cacheKey = self.recentPlayArtworkCacheKey(for: item, server: server)
                    if let cached = self.recentPlayArtworkCache[cacheKey] {
                        merged[item.id] = cached
                    }
                }
                self.recentPlayArtworkURLs = merged
            }
        }
    }

    private func recentPlayArtworkCacheKey(for item: RecentPlayRecord, server: ServerConfig) -> String {
        [
            server.id.uuidString,
            item.artist,
            item.album,
            item.coverArtPath ?? ""
        ].joined(separator: "|")
    }

    private static func resolveRecentPlayArtworkURLs(
        requests: [RecentPlayArtworkRequest],
        using server: ServerConfig,
        maxConcurrent: Int
    ) async -> [String: String] {
        guard !requests.isEmpty else { return [:] }

        return await withTaskGroup(of: (String, String?).self, returning: [String: String].self) { group in
            var nextIndex = 0
            let initialCount = min(maxConcurrent, requests.count)

            for _ in 0..<initialCount {
                let request = requests[nextIndex]
                nextIndex += 1
                group.addTask {
                    let url = await ArtworkResolveService.shared.resolveArtworkURL(
                        using: server,
                        albumID: nil,
                        albumArtist: nil,
                        artist: request.artist,
                        album: request.album,
                        artworkKey: nil
                    )
                    return (request.cacheKey, url)
                }
            }

            var results: [String: String] = [:]
            while let (cacheKey, resolvedURL) = await group.next() {
                if let resolvedURL {
                    results[cacheKey] = resolvedURL
                }

                if nextIndex < requests.count {
                    let request = requests[nextIndex]
                    nextIndex += 1
                    group.addTask {
                        let url = await ArtworkResolveService.shared.resolveArtworkURL(
                            using: server,
                            albumID: nil,
                            albumArtist: nil,
                            artist: request.artist,
                            album: request.album,
                            artworkKey: nil
                        )
                        return (request.cacheKey, url)
                    }
                }
            }

            return results
        }
    }

    private static let dayParserFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd"
        return formatter
    }()

    fileprivate static func filterRecentItems<T>(_ items: [T], days: Int, dateOf: (T) -> String) -> [T] {
        guard !items.isEmpty, days > 0 else { return items }
        let sorted = items.sorted { dateOf($0) < dateOf($1) }
        guard let lastDateString = sorted.last.map(dateOf),
              let lastDate = dayParserFormatter.date(from: lastDateString),
              let cutoffDate = Calendar(identifier: .gregorian).date(byAdding: .day, value: -(days - 1), to: lastDate) else {
            return Array(sorted.suffix(days))
        }
        let cutoffString = dayParserFormatter.string(from: cutoffDate)
        return sorted.filter { dateOf($0) >= cutoffString }
    }
}

private struct RecentPlayArtworkRequest {
    let cacheKey: String
    let artist: String
    let album: String
}

struct HomeTrendSnapshot: Equatable {
    let rangeDays: Int
    let points: [TrendPoint]
    let hourlyData: [HourlyData]

    static let empty = HomeTrendSnapshot(rangeDays: 0, points: [], hourlyData: [])
}

/// 纯客户端本地派生的个人声音志叙事摘要（复用现有趋势与流派接口，0 新增后端请求）
struct HomeJournalNarrative: Equatable {
    let periodDays: Int
    let eyebrowText: String
    let headline: String
    let summaryLine: String
    let streakDays: Int
    let peakWindowText: String?

    static let empty = HomeJournalNarrative(
        periodDays: 30,
        eyebrowText: "SONIC JOURNAL · 近 30 天声音切片",
        headline: "开启你的个人声音志",
        summaryLine: "同步播放记录后，这里会自动沉淀你的声景节律与常听唱片。",
        streakDays: 0,
        peakWindowText: nil
    )

    static func build(
        periodDays: Int,
        stats: DashboardStats?,
        points: [TrendPoint],
        hourlyData: [HourlyData],
        genres: [HomeHotGenrePresentationItem]
    ) -> HomeJournalNarrative {
        let periodLabel = periodDays >= 365 ? "近 1 年" : "近 \(periodDays) 天"
        let eyebrow = "SONIC JOURNAL · \(periodLabel)声音切片"
        let periodPlays: Int64 = {
            if !points.isEmpty {
                return Int64(points.reduce(0) { $0 + max($1.count, 0) })
            }
            if !hourlyData.isEmpty {
                let sum = hourlyData.reduce(0) { partial, day in
                    partial + day.hourly.values.reduce(0) { $0 + max($1, 0) }
                }
                return Int64(sum)
            }
            return stats?.totalPlays ?? 0
        }()
        let streak = computeStreakDays(from: points)
        let peakWindow = computePeakWindow(from: hourlyData)

        guard periodPlays > 0 || !genres.isEmpty else {
            return HomeJournalNarrative(
                periodDays: periodDays,
                eyebrowText: eyebrow,
                headline: "开启你的个人声音志",
                summaryLine: "同步播放记录后，这里会自动沉淀你的声景节律与常听唱片。",
                streakDays: 0,
                peakWindowText: nil
            )
        }

        let topGenreNames = genres.prefix(2).map(\.title)
        let moodPrefix = peakWindow?.moodWord ?? "日常"
        let headline: String
        if topGenreNames.count >= 2 {
            headline = "你的\(moodPrefix)\(topGenreNames[0])与\(topGenreNames[1])时刻"
        } else if let firstGenre = topGenreNames.first {
            headline = "你的\(moodPrefix)\(firstGenre)时刻"
        } else {
            headline = "你的\(moodPrefix)聆听时刻"
        }

        var summaryParts: [String] = ["\(periodLabel)累计 \(periodPlays.formatted()) 次聆听"]
        if streak > 0 {
            summaryParts.append("连续活跃 \(streak) 天")
        }
        if let peakRange = peakWindow?.rangeText {
            summaryParts.append("黄金时段 \(peakRange)")
        }

        return HomeJournalNarrative(
            periodDays: periodDays,
            eyebrowText: eyebrow,
            headline: headline,
            summaryLine: summaryParts.joined(separator: " · "),
            streakDays: streak,
            peakWindowText: peakWindow?.rangeText
        )
    }

    private static func computeStreakDays(from points: [TrendPoint]) -> Int {
        guard !points.isEmpty else { return 0 }
        let sorted = points.sorted { $0.date > $1.date }
        var streak = 0
        var started = false
        for point in sorted {
            if point.count > 0 {
                streak += 1
                started = true
            } else if started {
                break
            } else {
                // 允许今天尚未听歌时从昨天起算连续天数
                if streak == 0 && point.date == sorted.first?.date {
                    continue
                }
                break
            }
        }
        return streak
    }

    private static func computePeakWindow(from hourlyData: [HourlyData]) -> (rangeText: String, moodWord: String)? {
        guard !hourlyData.isEmpty else { return nil }
        var hourTotals = Array(repeating: 0, count: 24)
        for day in hourlyData {
            for (hour, count) in day.hourly where (0..<24).contains(hour) {
                hourTotals[hour] += count
            }
        }
        let grandTotal = hourTotals.reduce(0, +)
        guard grandTotal > 0 else { return nil }

        var bestStartHour = 0
        var bestSum = -1
        for startHour in 0..<24 {
            let sum = hourTotals[startHour]
                + hourTotals[(startHour + 1) % 24]
                + hourTotals[(startHour + 2) % 24]
            if sum > bestSum {
                bestSum = sum
                bestStartHour = startHour
            }
        }

        let endHour = (bestStartHour + 3) % 24
        let rangeText = String(format: "%02d:00–%02d:00", bestStartHour, endHour)
        let moodWord: String
        switch bestStartHour {
        case 0...5:
            moodWord = "凌晨"
        case 6...11:
            moodWord = "清晨"
        case 12...17:
            moodWord = "午后"
        case 18...20:
            moodWord = "傍晚"
        default:
            moodWord = "深夜"
        }
        return (rangeText, moodWord)
    }
}

struct HomeListeningClockSlot: Identifiable, Equatable {
    let id: String
    let title: String
    let rangeText: String
    let count: Int
    let share: Double
}

struct HomeListeningClockSummary: Equatable {
    let slots: [HomeListeningClockSlot]
    let totalPlays: Int
    let dailyAverage: Int
    let activeDays: Int
    let peakDateLabel: String?
    let peakCount: Int
    let headline: String

    static let empty = HomeListeningClockSummary(
        slots: [
            HomeListeningClockSlot(id: "dawn", title: "凌晨", rangeText: "00–06", count: 0, share: 0),
            HomeListeningClockSlot(id: "morning", title: "上午", rangeText: "06–12", count: 0, share: 0),
            HomeListeningClockSlot(id: "afternoon", title: "午后", rangeText: "12–18", count: 0, share: 0),
            HomeListeningClockSlot(id: "night", title: "深夜", rangeText: "18–24", count: 0, share: 0)
        ],
        totalPlays: 0,
        dailyAverage: 0,
        activeDays: 0,
        peakDateLabel: nil,
        peakCount: 0,
        headline: ""
    )

    static func build(points: [TrendPoint], hourlyData: [HourlyData]) -> HomeListeningClockSummary {
        var bucketCounts = [0, 0, 0, 0]
        for day in hourlyData {
            for (hour, count) in day.hourly where (0..<24).contains(hour) && count > 0 {
                let idx = min(3, max(0, hour / 6))
                bucketCounts[idx] += count
            }
        }

        let hourlyTotal = bucketCounts.reduce(0, +)
        let metadata: [(id: String, title: String, rangeText: String)] = [
            ("dawn", "凌晨", "00–06"),
            ("morning", "上午", "06–12"),
            ("afternoon", "午后", "12–18"),
            ("night", "深夜", "18–24")
        ]

        let slots = metadata.enumerated().map { idx, meta in
            let count = bucketCounts[idx]
            let share = hourlyTotal > 0 ? Double(count) / Double(hourlyTotal) : 0
            return HomeListeningClockSlot(
                id: meta.id,
                title: meta.title,
                rangeText: meta.rangeText,
                count: count,
                share: share
            )
        }

        let totalFromPoints = points.reduce(0) { $0 + max($1.count, 0) }
        let totalPlays = totalFromPoints > 0 ? totalFromPoints : hourlyTotal
        let activeDays = points.filter { $0.count > 0 }.count
        let dailyAverage = activeDays > 0 ? Int((Double(totalPlays) / Double(activeDays)).rounded()) : 0

        let peakPoint = points.max { lhs, rhs in
            if lhs.count != rhs.count { return lhs.count < rhs.count }
            return lhs.date < rhs.date
        }
        let peakCount = max(peakPoint?.count ?? 0, 0)
        let peakDateLabel: String? = {
            guard peakCount > 0, let raw = peakPoint?.date else { return nil }
            return formatShortDate(raw)
        }()

        let headline: String
        if let dominant = slots.max(by: { $0.count < $1.count }), dominant.count > 0, hourlyTotal > 0 {
            let pct = Int((dominant.share * 100).rounded())
            if peakCount > 0 {
                headline = "你的 \(pct)% 聆听集中在\(dominant.title)，90 天单日峰值 \(peakCount) 次"
            } else {
                headline = "你的 \(pct)% 聆听集中在\(dominant.title)（\(dominant.rangeText)）"
            }
        } else if peakCount > 0 {
            headline = "90 天单日峰值 \(peakCount) 次，日均 \(dailyAverage) 次"
        } else {
            headline = ""
        }

        return HomeListeningClockSummary(
            slots: slots,
            totalPlays: totalPlays,
            dailyAverage: dailyAverage,
            activeDays: activeDays,
            peakDateLabel: peakDateLabel,
            peakCount: peakCount,
            headline: headline
        )
    }

    private static func formatShortDate(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        let parts = trimmed.split(separator: "-")
        if parts.count == 3 {
            return "\(parts[1])/\(parts[2])"
        }
        return trimmed
    }
}
