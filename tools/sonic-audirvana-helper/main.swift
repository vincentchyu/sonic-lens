import AppKit
import Foundation

// MARK: - NDJSON 输出模型

struct AudirvanaHelperTrack: Encodable {
    let title: String
    let album: String
    let artist: String
    let duration: Double
    let position: Double
    let url: String

    func withPosition(_ newPosition: Double) -> AudirvanaHelperTrack {
        AudirvanaHelperTrack(
            title: title,
            album: album,
            artist: artist,
            duration: duration,
            position: newPosition,
            url: url
        )
    }
}

struct AudirvanaHelperEvent: Encodable {
    let event: String
    let reason: String
    let timestampMs: Int64
    let running: Bool
    let appName: String
    let state: String
    let track: AudirvanaHelperTrack?

    enum CodingKeys: String, CodingKey {
        case event
        case reason
        case timestampMs = "timestamp_ms"
        case running
        case appName = "app_name"
        case state
        case track
    }
}

// MARK: - Audirvana 采集器

final class AudirvanaHelper {
    private static let studioAppName = "Audirvana Studio"
    private static let originAppName = "Audirvana Origin"
    private static let studioBundleID = "com.audirvana.Audirvana-Studio"
    private static let originBundleID = "com.audirvana.Audirvana-Origin"

    private static let heartbeatInterval: TimeInterval = 30.0
    private static let heartbeatSilenceThreshold: TimeInterval = 25.0
    private static let fieldSeparator = "\u{1F}"

    private let pollInterval: TimeInterval
    private let encoder: JSONEncoder = {
        let enc = JSONEncoder()
        enc.outputFormatting = []
        return enc
    }()

    private var pollTimer: Timer?
    private var heartbeatTimer: Timer?
    private var stdinSource: DispatchSourceRead?
    private var signalSources: [DispatchSourceSignal] = []

    private var lastEmitAt: Date = .distantPast
    private var lastSignature: String = ""
    private var compiledScripts: [String: NSAppleScript] = [:]

    init(pollInterval: TimeInterval) {
        self.pollInterval = max(1.0, pollInterval)
    }

    func runOnceAndExit() -> Never {
        let event = collectSnapshot(reason: "once")
        writeEvent(event)
        exit(0)
    }

    func start() -> Never {
        setupSignalHandlers()
        setupParentWatchdog()
        setupWorkspaceObservers()
        setupHeartbeatTimer()

        let startup = collectSnapshot(reason: "startup")
        writeEvent(startup)
        lastSignature = signature(for: startup)
        syncPollTimer(running: startup.running)

        RunLoop.main.run()
        exit(0)
    }

    // MARK: - 进程与脚本采集

    private func resolveRunningAppName() -> String? {
        let apps = NSWorkspace.shared.runningApplications
        if apps.contains(where: { $0.bundleIdentifier == Self.studioBundleID || $0.localizedName == Self.studioAppName }) {
            return Self.studioAppName
        }
        if apps.contains(where: { $0.bundleIdentifier == Self.originBundleID || $0.localizedName == Self.originAppName }) {
            return Self.originAppName
        }
        return nil
    }

    private func collectSnapshot(reason: String) -> AudirvanaHelperEvent {
        let nowMs = Int64(Date().timeIntervalSince1970 * 1000)
        guard let appName = resolveRunningAppName() else {
            return AudirvanaHelperEvent(
                event: "snapshot",
                reason: reason,
                timestampMs: nowMs,
                running: false,
                appName: "",
                state: "stopped",
                track: nil
            )
        }

        guard let raw = executeSnapshotScript(for: appName) else {
            return AudirvanaHelperEvent(
                event: "snapshot",
                reason: reason,
                timestampMs: nowMs,
                running: true,
                appName: appName,
                state: "stopped",
                track: nil
            )
        }

        let parts = raw.components(separatedBy: Self.fieldSeparator)
        let rawState = (parts.first ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let mappedState: String
        switch rawState {
        case "playing":
            mappedState = "playing"
        case "paused":
            mappedState = "paused"
        default:
            mappedState = "stopped"
        }

        guard mappedState == "playing", parts.count >= 7 else {
            return AudirvanaHelperEvent(
                event: "snapshot",
                reason: reason,
                timestampMs: nowMs,
                running: true,
                appName: appName,
                state: mappedState,
                track: nil
            )
        }

        let title = parts[1].trimmingCharacters(in: .whitespacesAndNewlines)
        let album = parts[2].trimmingCharacters(in: .whitespacesAndNewlines)
        let artist = parts[3].trimmingCharacters(in: .whitespacesAndNewlines)
        let durationStr = parts[4].trimmingCharacters(in: .whitespacesAndNewlines).replacingOccurrences(of: ",", with: ".")
        let positionStr = parts[5].trimmingCharacters(in: .whitespacesAndNewlines).replacingOccurrences(of: ",", with: ".")
        let rawURL = parts[6].trimmingCharacters(in: .whitespacesAndNewlines)

        let duration = Double(durationStr) ?? 0
        let position = Double(positionStr) ?? 0
        let decodedURL = rawURL.removingPercentEncoding ?? rawURL

        let track = AudirvanaHelperTrack(
            title: title,
            album: album,
            artist: artist,
            duration: duration,
            position: position,
            url: decodedURL
        )

        return AudirvanaHelperEvent(
            event: "snapshot",
            reason: reason,
            timestampMs: nowMs,
            running: true,
            appName: appName,
            state: "playing",
            track: track
        )
    }

    private func executeSnapshotScript(for appName: String) -> String? {
        let scriptObj: NSAppleScript
        if let cached = compiledScripts[appName] {
            scriptObj = cached
        } else {
            let escapedApp = appName.replacingOccurrences(of: "\"", with: "\\\"")
            let source = """
            tell application "\(escapedApp)"
                set sep to ASCII character 31
                set audirvanaState to (get player state) as string
                if audirvanaState is "Playing" then
                    set playingTrack to playing track title
                    set playingAlbum to playing track album
                    set playingArtist to playing track artist
                    set playingDuration to (playing track duration) as string
                    set playingPosition to (player position) as string
                    set playingUrl to playing track url
                    return audirvanaState & sep & playingTrack & sep & playingAlbum & sep & playingArtist & sep & playingDuration & sep & playingPosition & sep & playingUrl
                end if
                return audirvanaState
            end tell
            """
            guard let compiled = NSAppleScript(source: source) else {
                return nil
            }
            compiledScripts[appName] = compiled
            scriptObj = compiled
        }

        var errorInfo: NSDictionary?
        let descriptor = scriptObj.executeAndReturnError(&errorInfo)
        if errorInfo != nil {
            return nil
        }
        return descriptor.stringValue ?? ""
    }

    // MARK: - 监听与定时器调度

    private func setupWorkspaceObservers() {
        let center = NSWorkspace.shared.notificationCenter
        center.addObserver(
            forName: NSWorkspace.didLaunchApplicationNotification,
            object: nil,
            queue: .main
        ) { [weak self] notification in
            guard let self,
                  let app = notification.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication,
                  self.isTargetApp(app) else { return }
            let event = self.collectSnapshot(reason: "launched")
            self.emitIfChangedOrRequired(event, force: true)
            self.syncPollTimer(running: event.running)
        }

        center.addObserver(
            forName: NSWorkspace.didTerminateApplicationNotification,
            object: nil,
            queue: .main
        ) { [weak self] notification in
            guard let self,
                  let app = notification.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication,
                  self.isTargetApp(app) else { return }
            let event = self.collectSnapshot(reason: "terminated")
            self.emitIfChangedOrRequired(event, force: true)
            self.syncPollTimer(running: event.running)
        }
    }

    private func isTargetApp(_ app: NSRunningApplication) -> Bool {
        if let bundleID = app.bundleIdentifier,
           bundleID == Self.studioBundleID || bundleID == Self.originBundleID {
            return true
        }
        if let name = app.localizedName,
           name == Self.studioAppName || name == Self.originAppName {
            return true
        }
        return false
    }

    private func syncPollTimer(running: Bool) {
        if running {
            guard pollTimer == nil else { return }
            let timer = Timer(timeInterval: pollInterval, repeats: true) { [weak self] _ in
                guard let self else { return }
                let event = self.collectSnapshot(reason: "poll")
                self.emitIfChangedOrRequired(event, force: event.state == "playing")
                self.syncPollTimer(running: event.running)
            }
            timer.tolerance = 0.2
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
                let event = self.collectSnapshot(reason: "heartbeat")
                self.writeEvent(event)
                self.lastSignature = self.signature(for: event)
                self.syncPollTimer(running: event.running)
            }
        }
        timer.tolerance = 1.0
        RunLoop.main.add(timer, forMode: .common)
        heartbeatTimer = timer
    }

    private func emitIfChangedOrRequired(_ event: AudirvanaHelperEvent, force: Bool) {
        let sig = signature(for: event)
        if force || sig != lastSignature {
            lastSignature = sig
            writeEvent(event)
        }
    }

    private func signature(for event: AudirvanaHelperEvent) -> String {
        let trackSig = event.track.map { "\($0.title)|\($0.album)|\($0.artist)|\($0.url)" } ?? ""
        return "\(event.running)|\(event.appName)|\(event.state)|\(trackSig)"
    }

    // MARK: - 输出与生命周期保护

    private func writeEvent(_ event: AudirvanaHelperEvent) {
        guard let jsonData = try? encoder.encode(event) else { return }
        var line = Data(capacity: jsonData.count + 1)
        line.append(jsonData)
        line.append(0x0A)
        do {
            try FileHandle.standardOutput.write(contentsOf: line)
            lastEmitAt = Date()
        } catch {
            exit(0)
        }
    }

    private func setupParentWatchdog() {
        let source = DispatchSource.makeReadSource(fileDescriptor: STDIN_FILENO, queue: .main)
        source.setEventHandler {
            var buf = [UInt8](repeating: 0, count: 64)
            let bytesRead = read(STDIN_FILENO, &buf, buf.count)
            if bytesRead == 0 {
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

let helper = AudirvanaHelper(pollInterval: pollInterval)
if runOnce {
    helper.runOnceAndExit()
} else {
    helper.start()
}
