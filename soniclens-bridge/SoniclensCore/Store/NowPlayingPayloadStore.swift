import Foundation

struct NowPlayingPayloadRequest: Hashable {
    let serverBaseURL: String
    let artist: String
    let album: String?
    let track: String
    let trackNumber: Int?
    let discNumber: Int?

    init(server: ServerConfig, nowPlaying: NowPlaying) {
        self.init(
            serverBaseURL: server.baseURL.absoluteString,
            artist: nowPlaying.artist,
            album: nowPlaying.album,
            track: nowPlaying.track,
            trackNumber: nowPlaying.trackNumber,
            discNumber: nowPlaying.discNumber
        )
    }

    init(
        serverBaseURL: String,
        artist: String,
        album: String?,
        track: String,
        trackNumber: Int?,
        discNumber: Int?
    ) {
        self.serverBaseURL = serverBaseURL
        self.artist = artist
        self.album = album
        self.track = track
        self.trackNumber = trackNumber
        self.discNumber = discNumber
    }

    var requestKey: String {
        [
            serverBaseURL,
            artist,
            album ?? "",
            track,
            String(trackNumber ?? 0),
            String(discNumber ?? 0)
        ].joined(separator: "•")
    }

    var lyricsLookupKey: String {
        Self.makeLyricsLookupKey(serverBaseURL: serverBaseURL, artist: artist, album: album, track: track)
    }

    static func makeLyricsLookupKey(
        serverBaseURL: String,
        artist: String,
        album: String?,
        track: String
    ) -> String {
        [
            serverBaseURL,
            artist.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
            (album ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
            track.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        ].joined(separator: "•")
    }
}

struct NowPlayingPayloadSnapshot {
    let lyricsResponse: TrackLyricsResponse?
    let lyricLines: [LyricLine]
    let insightResponse: TrackInsightResponse?

    var isComplete: Bool {
        lyricsResponse?.status == .ready && insightResponse != nil
    }
}

private struct CachedSnapshotEntry {
    let request: NowPlayingPayloadRequest
    let snapshot: NowPlayingPayloadSnapshot
}

private struct PushedLyricsEntry {
    let response: TrackLyricsResponse
    let lines: [LyricLine]
}

actor NowPlayingPayloadStore {
    static let shared = NowPlayingPayloadStore()

    private static let maxPushedLyricsCacheCount = 64
    private static let maxSnapshotCacheCount = 48

    private var cache: [String: CachedSnapshotEntry] = [:]
    private var snapshotCacheOrder: [String] = []
    private var inFlight: [String: Task<NowPlayingPayloadSnapshot?, Never>] = [:]
    private var pushedLyricsCache: [String: PushedLyricsEntry] = [:]
    private var pushedLyricsOrder: [String] = []

    var cachedSnapshotCount: Int {
        cache.count
    }

    var cachedSnapshotOrderKeys: [String] {
        snapshotCacheOrder
    }

    func snapshot(
        using server: ServerConfig,
        request: NowPlayingPayloadRequest
    ) async -> NowPlayingPayloadSnapshot? {
        let key = request.requestKey
        if let cached = cache[key] {
            touchCachedSnapshotKey(key)
            return cached.snapshot
        }
        if let running = inFlight[key] {
            return await running.value
        }

        let prefetchedLyrics = cachedPushedLyrics(for: request)
        let task = Task<NowPlayingPayloadSnapshot?, Never> {
            await Self.loadSnapshot(using: server, request: request, prefetchedLyrics: prefetchedLyrics)
        }
        inFlight[key] = task

        let resolved = await task.value
        inFlight.removeValue(forKey: key)
        if let resolved {
            if resolved.lyricsResponse?.status == .ready,
               let lyricsResp = resolved.lyricsResponse {
                storePushedLyrics(
                    response: lyricsResp,
                    lines: resolved.lyricLines,
                    key: request.lyricsLookupKey
                )
            }
            if resolved.isComplete {
                storeCachedSnapshot(CachedSnapshotEntry(request: request, snapshot: resolved), forKey: key)
            }
        }
        return resolved
    }

    func prefetch(
        using server: ServerConfig,
        request: NowPlayingPayloadRequest
    ) async {
        _ = await snapshot(using: server, request: request)
    }

    /// 兜底对账请求单曲歌词，并在拿到 `.ready` 结果时同步预热本地缓存。
    func fetchLyricsOnly(
        using server: ServerConfig,
        request: NowPlayingPayloadRequest,
        force: Bool = false
    ) async throws -> (response: TrackLyricsResponse, lines: [LyricLine]) {
        if !force, let cached = cachedPushedLyrics(for: request) {
            return (cached.response, cached.lines)
        }

        let client = APIClient(baseURL: server.baseURL)
        var queryItems = Self.makeQueryItems(for: request)
        if force {
            queryItems.append(URLQueryItem(name: "force", value: "true"))
        }

        let resp: TrackLyricsResponse = try await client.getJSON(
            path: APIPath.trackLyrics,
            queryItems: queryItems,
            timeout: 10
        )

        let lines: [LyricLine]
        if resp.status == .ready, !resp.lyrics.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            lines = await Task.detached(priority: .userInitiated) {
                LRCParser.parseLyrics(resp.lyrics, hasLRC: resp.hasLRC)
            }.value
            storePushedLyrics(response: resp, lines: lines, key: request.lyricsLookupKey)
            updateCachedSnapshots(
                serverBaseURL: server.baseURL.absoluteString,
                artist: request.artist,
                album: request.album,
                track: request.track,
                response: resp,
                lines: lines
            )
        } else {
            lines = []
        }

        return (resp, lines)
    }

    /// 音眸生成完成后刷新曲目音眸列表并回写缓存，防止再次打开正在播放时命中旧的空音眸快照。
    func fetchInsightsOnly(
        using server: ServerConfig,
        request: NowPlayingPayloadRequest
    ) async throws -> TrackInsightResponse {
        let client = APIClient(baseURL: server.baseURL)
        let queryItems = Self.makeQueryItems(for: request)
        let response: TrackInsightResponse = try await client.getJSON(
            path: APIPath.trackInsight,
            queryItems: queryItems
        )
        updateCachedInsights(for: request, response: response)
        return response
    }

    /// 音眸生成完成后回写本地快照缓存，避免再次打开正在播放时命中旧的空音眸快照。
    func updateCachedInsights(
        for request: NowPlayingPayloadRequest,
        response: TrackInsightResponse
    ) {
        var didUpdateExisting = false
        for (key, entry) in cache where matchesCachedEntry(
            entry,
            serverBaseURL: request.serverBaseURL,
            artist: request.artist,
            album: request.album,
            track: request.track
        ) {
            let updatedSnapshot = NowPlayingPayloadSnapshot(
                lyricsResponse: entry.snapshot.lyricsResponse,
                lyricLines: entry.snapshot.lyricLines,
                insightResponse: response
            )
            storeCachedSnapshot(CachedSnapshotEntry(request: entry.request, snapshot: updatedSnapshot), forKey: key)
            didUpdateExisting = true
        }

        if !didUpdateExisting, let pushedLyrics = cachedPushedLyrics(for: request) {
            let updatedSnapshot = NowPlayingPayloadSnapshot(
                lyricsResponse: pushedLyrics.response,
                lyricLines: pushedLyrics.lines,
                insightResponse: response
            )
            storeCachedSnapshot(CachedSnapshotEntry(request: request, snapshot: updatedSnapshot), forKey: request.requestKey)
        }
    }

    /// 消费 WebSocket 广播的 `track_lyrics_updated` 事件，预热缓存并回填已有完整快照。
    func applyLyricsUpdate(_ payload: TrackLyricsUpdatePayload, for server: ServerConfig) async {
        let lookupKey = NowPlayingPayloadRequest.makeLyricsLookupKey(
            serverBaseURL: server.baseURL.absoluteString,
            artist: payload.artist,
            album: payload.album,
            track: payload.track
        )

        guard payload.status == .ready,
              let rawLyrics = payload.lyrics,
              !rawLyrics.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            if payload.status == .notFound || payload.status == .failed {
                removePushedLyrics(forKey: lookupKey)
            }
            return
        }

        let lines = await Task.detached(priority: .userInitiated) {
            LRCParser.parseLyrics(rawLyrics, hasLRC: payload.hasLRC)
        }.value
        let response = TrackLyricsResponse(lyrics: rawLyrics, hasLRC: payload.hasLRC, status: .ready)

        storePushedLyrics(response: response, lines: lines, key: lookupKey)
        updateCachedSnapshots(
            serverBaseURL: server.baseURL.absoluteString,
            artist: payload.artist,
            album: payload.album,
            track: payload.track,
            response: response,
            lines: lines
        )
    }

    func reset() {
        for task in inFlight.values {
            task.cancel()
        }
        inFlight = [:]
        cache = [:]
        snapshotCacheOrder = []
        pushedLyricsCache = [:]
        pushedLyricsOrder = []
    }

    private func cachedPushedLyrics(for request: NowPlayingPayloadRequest) -> PushedLyricsEntry? {
        if let exact = pushedLyricsCache[request.lyricsLookupKey] {
            return exact
        }
        // 当推送或请求缺少专辑名时，按 server + artist + track 回退匹配
        if (request.album ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            let emptyAlbumKey = NowPlayingPayloadRequest.makeLyricsLookupKey(
                serverBaseURL: request.serverBaseURL,
                artist: request.artist,
                album: "",
                track: request.track
            )
            return pushedLyricsCache[emptyAlbumKey]
        }
        return nil
    }

    private func touchCachedSnapshotKey(_ key: String) {
        if let existingIndex = snapshotCacheOrder.firstIndex(of: key) {
            snapshotCacheOrder.remove(at: existingIndex)
        }
        snapshotCacheOrder.append(key)
    }

    private func storeCachedSnapshot(_ entry: CachedSnapshotEntry, forKey key: String) {
        cache[key] = entry
        touchCachedSnapshotKey(key)
        while snapshotCacheOrder.count > Self.maxSnapshotCacheCount {
            let oldest = snapshotCacheOrder.removeFirst()
            cache.removeValue(forKey: oldest)
        }
    }

    private func storePushedLyrics(response: TrackLyricsResponse, lines: [LyricLine], key: String) {
        pushedLyricsCache[key] = PushedLyricsEntry(response: response, lines: lines)
        if let existingIndex = pushedLyricsOrder.firstIndex(of: key) {
            pushedLyricsOrder.remove(at: existingIndex)
        }
        pushedLyricsOrder.append(key)
        while pushedLyricsOrder.count > Self.maxPushedLyricsCacheCount {
            let oldest = pushedLyricsOrder.removeFirst()
            pushedLyricsCache.removeValue(forKey: oldest)
        }
    }

    private func removePushedLyrics(forKey key: String) {
        pushedLyricsCache.removeValue(forKey: key)
        if let existingIndex = pushedLyricsOrder.firstIndex(of: key) {
            pushedLyricsOrder.remove(at: existingIndex)
        }
    }

    private func matchesCachedEntry(
        _ entry: CachedSnapshotEntry,
        serverBaseURL: String,
        artist: String,
        album: String?,
        track: String
    ) -> Bool {
        guard entry.request.serverBaseURL == serverBaseURL else { return false }
        let targetArtist = artist.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let targetTrack = track.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let targetAlbum = (album ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let entryArtist = entry.request.artist.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let entryTrack = entry.request.track.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let entryAlbum = (entry.request.album ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return entryArtist == targetArtist
            && entryTrack == targetTrack
            && (targetAlbum.isEmpty || entryAlbum.isEmpty || entryAlbum == targetAlbum)
    }

    private func updateCachedSnapshots(
        serverBaseURL: String,
        artist: String,
        album: String?,
        track: String,
        response: TrackLyricsResponse,
        lines: [LyricLine]
    ) {
        for (key, entry) in cache where matchesCachedEntry(
            entry,
            serverBaseURL: serverBaseURL,
            artist: artist,
            album: album,
            track: track
        ) {
            let updatedSnapshot = NowPlayingPayloadSnapshot(
                lyricsResponse: response,
                lyricLines: lines,
                insightResponse: entry.snapshot.insightResponse
            )
            storeCachedSnapshot(CachedSnapshotEntry(request: entry.request, snapshot: updatedSnapshot), forKey: key)
        }
    }

    private static func makeQueryItems(for request: NowPlayingPayloadRequest) -> [URLQueryItem] {
        [
            URLQueryItem(name: "artist", value: request.artist),
            URLQueryItem(name: "album", value: request.album ?? ""),
            URLQueryItem(name: "track", value: request.track),
            URLQueryItem(name: "trackNumber", value: request.trackNumber.map(String.init)),
            URLQueryItem(name: "discNumber", value: request.discNumber.map(String.init))
        ]
    }

    private static func loadSnapshot(
        using server: ServerConfig,
        request: NowPlayingPayloadRequest,
        prefetchedLyrics: PushedLyricsEntry?
    ) async -> NowPlayingPayloadSnapshot? {
        let client = APIClient(baseURL: server.baseURL)
        let queryItems = makeQueryItems(for: request)

        async let lyricsResult: (response: TrackLyricsResponse?, lines: [LyricLine]) = {
            if let prefetchedLyrics {
                return (prefetchedLyrics.response, prefetchedLyrics.lines)
            }
            do {
                let resp: TrackLyricsResponse = try await client.getJSON(
                    path: APIPath.trackLyrics,
                    queryItems: queryItems,
                    timeout: 10
                )
                guard resp.status == .ready,
                      !resp.lyrics.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
                    return (resp, [])
                }
                let parsed = await Task.detached(priority: .userInitiated) {
                    LRCParser.parseLyrics(resp.lyrics, hasLRC: resp.hasLRC)
                }.value
                return (resp, parsed)
            } catch {
                return (nil, [])
            }
        }()

        async let insightResult: TrackInsightResponse? = {
            do {
                return try await client.getJSON(
                    path: APIPath.trackInsight,
                    queryItems: queryItems
                )
            } catch {
                return nil
            }
        }()

        let (lyrics, lyricLines) = await lyricsResult
        let insight = await insightResult
        guard lyrics != nil || insight != nil else {
            return nil
        }

        return NowPlayingPayloadSnapshot(
            lyricsResponse: lyrics,
            lyricLines: lyricLines,
            insightResponse: insight
        )
    }
}
