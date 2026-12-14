import AppKit
import Foundation
import ScriptingBridge

// MARK: - ScriptingBridge 协议映射

@objc protocol MusicApplicationProtocol {
    @objc optional var playerState: AEKeyword { get }
    @objc optional var playerPosition: Double { get }
    @objc optional var currentTrack: SBObject? { get }
}

@objc protocol MusicTrackProtocol {
    @objc optional var name: AnyObject? { get }
    @objc optional var album: AnyObject? { get }
    @objc optional var artist: AnyObject? { get }
    @objc optional var albumArtist: AnyObject? { get }
    @objc optional var compilation: Bool { get }
    @objc optional var duration: Double { get }
    @objc optional var databaseID: Int { get }
    @objc optional var composer: AnyObject? { get }
    @objc optional var discCount: Int { get }
    @objc optional var discNumber: Int { get }
    @objc optional var genre: AnyObject? { get }
    @objc optional var kind: AnyObject? { get }
    @objc optional var favorited: Bool { get }
    @objc optional var releaseDate: AnyObject? { get }
    @objc optional var sampleRate: Int { get }
    @objc optional var trackCount: Int { get }
    @objc optional var trackNumber: Int { get }
    @objc optional var year: Int { get }
}

extension SBApplication: MusicApplicationProtocol {}
extension SBObject: MusicTrackProtocol {}

// MARK: - NDJSON 输出模型

struct HelperTrack: Encodable {
    let name: String
    let album: String
    let artist: String
    let albumArtist: String
    let duration: Double
    let playerPosition: Double
    let databaseID: Int
    let composer: String
    let discCount: Int
    let discNumber: Int
    let genre: String
    let kind: String
    let favorited: Bool
    let releaseDate: String
    let sampleRate: Int
    let trackCount: Int
    let trackNumber: Int
    let year: Int

    enum CodingKeys: String, CodingKey {
        case name
        case album
        case artist
        case albumArtist = "album_artist"
        case duration
        case playerPosition = "player_position"
        case databaseID = "database_id"
        case composer
        case discCount = "disc_count"
        case discNumber = "disc_number"
        case genre
        case kind
        case favorited
        case releaseDate = "release_date"
        case sampleRate = "sample_rate"
        case trackCount = "track_count"
        case trackNumber = "track_number"
        case year
    }

    func withPlayerPosition(_ position: Double) -> HelperTrack {
        HelperTrack(
            name: name,
            album: album,
            artist: artist,
            albumArtist: albumArtist,
            duration: duration,
            playerPosition: position,
            databaseID: databaseID,
            composer: composer,
            discCount: discCount,
            discNumber: discNumber,
            genre: genre,
            kind: kind,
            favorited: favorited,
            releaseDate: releaseDate,
            sampleRate: sampleRate,
            trackCount: trackCount,
            trackNumber: trackNumber,
            year: year
        )
    }
}

struct HelperEvent: Encodable {
    let event: String
    let reason: String
    let timestampMs: Int64
    let running: Bool
    let state: String
    let track: HelperTrack?

    enum CodingKeys: String, CodingKey {
        case event
        case reason
        case timestampMs = "timestamp_ms"
        case running
        case state
        case track
    }
}

// MARK: - 主监视器

final class AppleMusicWatcher {
    private static let musicBundleID = "com.apple.Music"
    private static let metadataRefreshInterval: TimeInterval = 15.0
    private static let heartbeatInterval: TimeInterval = 30.0
    private static let heartbeatSilenceThreshold: TimeInterval = 25.0

    private let pollInterval: TimeInterval
    private let encoder: JSONEncoder = {
        let encoder = JSONEncoder()
        encoder.outputFormatting = []
        return encoder
    }()
    private let isoFormatter: ISO8601DateFormatter = {
        let formatter = ISO8601DateFormatter()
        formatter.timeZone = TimeZone(secondsFromGMT: 0)
        formatter.formatOptions = [.withInternetDateTime]
        return formatter
    }()

    private var cachedMusicApp: SBApplication?
    private var cachedTrack: HelperTrack?
    private var cachedTrackDatabaseID: Int = 0
    private var lastFullMetadataFetchAt: Date = .distantPast
    private var lastEmitAt: Date = .distantPast

    private var pollTimer: Timer?
    private var heartbeatTimer: Timer?
    private var pendingTrackFollowupWorkItem: DispatchWorkItem?
    private var stdinSource: DispatchSourceRead?
    private var signalSources: [DispatchSourceSignal] = []

    init(pollInterval: TimeInterval) {
        self.pollInterval = max(0.5, pollInterval)
    }

    func emitOnce() {
        let event = collectSnapshot(reason: "startup", forceMetadataRefresh: true)
        writeEvent(event)
    }

    func runDaemon() {
        setupParentWatchdog()
        setupSignalHandlers()
        subscribeNotifications()
        setupHeartbeatTimer()

        let startup = collectSnapshot(reason: "startup", forceMetadataRefresh: true)
        writeEvent(startup)
        syncPollTimer(forState: startup.state, running: startup.running)

        RunLoop.main.run()
    }

    // MARK: - 状态采集

    private func isMusicRunning() -> Bool {
        if let app = cachedMusicApp, app.isRunning {
            return true
        }
        let runningApps = NSRunningApplication.runningApplications(withBundleIdentifier: Self.musicBundleID)
        let running = !runningApps.isEmpty
        if !running {
            resetMusicState()
        }
        return running
    }

    private func musicApp() -> SBApplication? {
        guard isMusicRunning() else {
            return nil
        }
        if let cached = cachedMusicApp, cached.isRunning {
            return cached
        }
        guard let created = SBApplication(bundleIdentifier: Self.musicBundleID), created.isRunning else {
            cachedMusicApp = nil
            return nil
        }
        cachedMusicApp = created
        return created
    }

    private func resetMusicState() {
        cachedMusicApp = nil
        cachedTrack = nil
        cachedTrackDatabaseID = 0
        lastFullMetadataFetchAt = .distantPast
    }

    private func collectSnapshot(reason: String, forceMetadataRefresh: Bool) -> HelperEvent {
        let now = Date()
        let timestampMs = Int64(now.timeIntervalSince1970 * 1000.0)

        guard let app = musicApp() else {
            return HelperEvent(
                event: "snapshot",
                reason: reason,
                timestampMs: timestampMs,
                running: false,
                state: "stopped",
                track: nil
            )
        }

        let music = app as MusicApplicationProtocol
        let rawState = music.playerState ?? 0
        let state = mapPlayerState(rawState)

        guard state == "playing" else {
            if state == "stopped" {
                cachedTrack = nil
                cachedTrackDatabaseID = 0
                lastFullMetadataFetchAt = .distantPast
            }
            return HelperEvent(
                event: "snapshot",
                reason: reason,
                timestampMs: timestampMs,
                running: true,
                state: state,
                track: nil
            )
        }

        let position = sanitizedDouble(music.playerPosition)
        guard let rawTrack = music.currentTrack ?? nil else {
            cachedTrack = nil
            cachedTrackDatabaseID = 0
            return HelperEvent(
                event: "snapshot",
                reason: reason,
                timestampMs: timestampMs,
                running: true,
                state: state,
                track: nil
            )
        }

        let trackProxy: MusicTrackProtocol = rawTrack
        let dbID = trackProxy.databaseID ?? 0
        let needMetadataRefresh = forceMetadataRefresh
            || cachedTrack == nil
            || dbID == 0
            || dbID != cachedTrackDatabaseID
            || now.timeIntervalSince(lastFullMetadataFetchAt) >= Self.metadataRefreshInterval

        let resolvedTrack: HelperTrack?
        if needMetadataRefresh {
            resolvedTrack = readFullTrack(from: trackProxy, databaseID: dbID, position: position)
            cachedTrack = resolvedTrack
            cachedTrackDatabaseID = resolvedTrack?.databaseID ?? 0
            lastFullMetadataFetchAt = resolvedTrack != nil ? now : .distantPast
        } else if let cached = cachedTrack {
            resolvedTrack = cached.withPlayerPosition(position)
            cachedTrack = resolvedTrack
        } else {
            resolvedTrack = nil
        }

        return HelperEvent(
            event: "snapshot",
            reason: reason,
            timestampMs: timestampMs,
            running: true,
            state: state,
            track: resolvedTrack
        )
    }

    private func readFullTrack(from track: MusicTrackProtocol, databaseID: Int, position: Double) -> HelperTrack? {
        let name = sanitizedString(track.name)
        if databaseID == 0 && name.isEmpty {
            return nil
        }
        let releaseDateString: String
        if let releaseDate = sanitizedDate(track.releaseDate) {
            releaseDateString = isoFormatter.string(from: releaseDate)
        } else {
            releaseDateString = ""
        }

        let rawAlbumArtist = sanitizedString(track.albumArtist)
        let resolvedAlbumArtist = rawAlbumArtist.isEmpty && (track.compilation ?? false)
            ? "Various Artists"
            : rawAlbumArtist

        return HelperTrack(
            name: name,
            album: sanitizedString(track.album),
            artist: sanitizedString(track.artist),
            albumArtist: resolvedAlbumArtist,
            duration: sanitizedDouble(track.duration),
            playerPosition: sanitizedDouble(position),
            databaseID: databaseID,
            composer: sanitizedString(track.composer),
            discCount: max(0, track.discCount ?? 0),
            discNumber: max(0, track.discNumber ?? 0),
            genre: sanitizedString(track.genre),
            kind: sanitizedString(track.kind),
            favorited: track.favorited ?? false,
            releaseDate: releaseDateString,
            sampleRate: max(0, track.sampleRate ?? 0),
            trackCount: max(0, track.trackCount ?? 0),
            trackNumber: max(0, track.trackNumber ?? 0),
            year: max(0, track.year ?? 0)
        )
    }

    private func sanitizedString(_ value: AnyObject??) -> String {
        guard let raw = value ?? nil, let str = raw as? String else { return "" }
        return str
    }

    private func sanitizedDate(_ value: AnyObject??) -> Date? {
        guard let raw = value ?? nil else { return nil }
        return raw as? Date
    }

    private func sanitizedDouble(_ value: Double?) -> Double {
        guard let value, value.isFinite, value > 0 else { return 0 }
        return value
    }

    private func mapPlayerState(_ keyword: AEKeyword) -> String {
        switch keyword {
        case 0x6b505350: // 'kPSP'
            return "playing"
        case 0x6b505370: // 'kPSp'
            return "paused"
        case 0x6b505353, 0: // 'kPSS'
            return "stopped"
        case 0x6b505346: // 'kPSF'
            return "fast_forwarding"
        case 0x6b505352: // 'kPSR'
            return "rewinding"
        default:
            return "stopped"
        }
    }

    // MARK: - 通知订阅与定时器

    private func subscribeNotifications() {
        DistributedNotificationCenter.default().addObserver(
            forName: NSNotification.Name("com.apple.Music.playerInfo"),
            object: nil,
            queue: .main
        ) { [weak self] notification in
            self?.handlePlayerInfoNotification(notification)
        }

        let workspaceCenter = NSWorkspace.shared.notificationCenter
        workspaceCenter.addObserver(
            forName: NSWorkspace.didTerminateApplicationNotification,
            object: nil,
            queue: .main
        ) { [weak self] notification in
            guard let app = notification.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication,
                  app.bundleIdentifier == Self.musicBundleID else {
                return
            }
            self?.handleMusicTerminated()
        }

        workspaceCenter.addObserver(
            forName: NSWorkspace.didLaunchApplicationNotification,
            object: nil,
            queue: .main
        ) { [weak self] notification in
            guard let app = notification.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication,
                  app.bundleIdentifier == Self.musicBundleID else {
                return
            }
            self?.handleMusicLaunched()
        }
    }

    private func handlePlayerInfoNotification(_ notification: Notification) {
        pendingTrackFollowupWorkItem?.cancel()
        pendingTrackFollowupWorkItem = nil

        let event = collectSnapshot(reason: "notification", forceMetadataRefresh: true)
        writeEvent(event)
        syncPollTimer(forState: event.state, running: event.running)

        // 若切歌瞬间收到通知但 ScriptingBridge 属性尚未就绪，安排一次 180ms 补采防竞态
        let notifiedState = notification.userInfo?["Player State"] as? String ?? ""
        let notifiedName = notification.userInfo?["Name"] as? String ?? ""
        if notifiedState == "Playing",
           !notifiedName.isEmpty,
           (event.track == nil || event.track?.name != notifiedName) {
            let work = DispatchWorkItem { [weak self] in
                guard let self else { return }
                let refreshed = self.collectSnapshot(reason: "notification", forceMetadataRefresh: true)
                self.writeEvent(refreshed)
                self.syncPollTimer(forState: refreshed.state, running: refreshed.running)
            }
            pendingTrackFollowupWorkItem = work
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.18, execute: work)
        }
    }

    private func handleMusicTerminated() {
        pendingTrackFollowupWorkItem?.cancel()
        pendingTrackFollowupWorkItem = nil
        resetMusicState()
        syncPollTimer(forState: "stopped", running: false)
        let timestampMs = Int64(Date().timeIntervalSince1970 * 1000.0)
        writeEvent(
            HelperEvent(
                event: "snapshot",
                reason: "terminated",
                timestampMs: timestampMs,
                running: false,
                state: "stopped",
                track: nil
            )
        )
    }

    private func handleMusicLaunched() {
        let event = collectSnapshot(reason: "notification", forceMetadataRefresh: true)
        writeEvent(event)
        syncPollTimer(forState: event.state, running: event.running)
    }

    private func syncPollTimer(forState state: String, running: Bool) {
        if running && state == "playing" {
            guard pollTimer == nil else { return }
            let timer = Timer(timeInterval: pollInterval, repeats: true) { [weak self] _ in
                guard let self else { return }
                let event = self.collectSnapshot(reason: "poll", forceMetadataRefresh: false)
                self.writeEvent(event)
                if !event.running || event.state != "playing" {
                    self.syncPollTimer(forState: event.state, running: event.running)
                }
            }
            timer.tolerance = min(0.25, pollInterval * 0.1)
            RunLoop.main.add(timer, forMode: .common)
            pollTimer = timer
        } else {
            pollTimer?.invalidate()
            pollTimer = nil
        }
    }

    private func setupHeartbeatTimer() {
        let timer = Timer(timeInterval: Self.heartbeatInterval, repeats: true) { [weak self] _ in
            guard let self else { return }
            if Date().timeIntervalSince(self.lastEmitAt) >= Self.heartbeatSilenceThreshold {
                let event = self.collectSnapshot(reason: "heartbeat", forceMetadataRefresh: false)
                self.writeEvent(event)
                self.syncPollTimer(forState: event.state, running: event.running)
            }
        }
        timer.tolerance = 1.0
        RunLoop.main.add(timer, forMode: .common)
        heartbeatTimer = timer
    }

    // MARK: - 输出与生命周期保护

    private func writeEvent(_ event: HelperEvent) {
        guard let jsonData = try? encoder.encode(event) else { return }
        var line = Data(capacity: jsonData.count + 1)
        line.append(jsonData)
        line.append(0x0A)
        do {
            try FileHandle.standardOutput.write(contentsOf: line)
            lastEmitAt = Date()
        } catch {
            // 父进程 stdout 管道已关闭时静默退出，避免未捕获 ObjC 异常生成崩溃报告
            exit(0)
        }
    }

    private func setupParentWatchdog() {
        let source = DispatchSource.makeReadSource(fileDescriptor: STDIN_FILENO, queue: .main)
        source.setEventHandler {
            var buf = [UInt8](repeating: 0, count: 64)
            let bytesRead = read(STDIN_FILENO, &buf, buf.count)
            if bytesRead == 0 {
                // 父进程已关闭管道（退出或崩溃），Helper 立即自动退出防止孤儿进程残留
                exit(0)
            }
        }
        source.resume()
        stdinSource = source
    }

    private func setupSignalHandlers() {
        signal(SIGPIPE, SIG_IGN)
        signal(SIGTERM, SIG_IGN)
        signal(SIGINT, SIG_IGN)
        for sig in [SIGTERM, SIGINT] {
            let source = DispatchSource.makeSignalSource(signal: sig, queue: .main)
            source.setEventHandler {
                exit(0)
            }
            source.resume()
            signalSources.append(source)
        }
    }
}

// MARK: - CLI 入口

setbuf(stdout, nil)

var runOnce = false
var pollInterval: TimeInterval = 2.0

let args = Array(CommandLine.arguments.dropFirst())
var index = 0
while index < args.count {
    switch args[index] {
    case "--once":
        runOnce = true
    case "--interval":
        if index + 1 < args.count, let parsed = Double(args[index + 1]) {
            pollInterval = parsed
            index += 1
        }
    default:
        break
    }
    index += 1
}

let watcher = AppleMusicWatcher(pollInterval: pollInterval)
if runOnce {
    watcher.emitOnce()
} else {
    watcher.runDaemon()
}
