#if os(macOS)
import AppKit
import Darwin
import SwiftUI

/// 将 launchctl 的执行结果与菜单状态分开，便于在不操作真实服务的情况下验证行为。
struct MacLaunchResult {
    let status: Int32
    let output: String
}

enum MacLaunchCommand {
    static func run(_ arguments: [String]) async throws -> MacLaunchResult {
        try await withCheckedThrowingContinuation { continuation in
            DispatchQueue.global(qos: .utility).async {
                let process = Process()
                let pipe = Pipe()
                process.executableURL = URL(fileURLWithPath: "/bin/launchctl")
                process.arguments = arguments
                process.standardOutput = pipe
                process.standardError = pipe
                do {
                    try process.run()
                    let data = pipe.fileHandleForReading.readDataToEndOfFile()
                    process.waitUntilExit()
                    continuation.resume(returning: MacLaunchResult(
                        status: process.terminationStatus,
                        output: String(decoding: data, as: UTF8.self)
                    ))
                } catch {
                    continuation.resume(throwing: error)
                }
            }
        }
    }
}

enum MacBackendState: Equatable {
    case checking
    case running
    case stopped
    case notInstalled
    case unavailable

    var title: String {
        switch self {
        case .checking: return "状态检查中"
        case .running: return "运行中"
        case .stopped: return "已停止"
        case .notInstalled: return "未安装"
        case .unavailable: return "状态异常"
        }
    }

    /// 供 VoiceOver 等辅助功能读取的完整状态描述。
    var accessibilityDescription: String {
        "SonicLens，本机后端\(title)"
    }
}

/// 以静态环形包裹声波图标，零持续动画，避免 WindowServer 常驻重绘。
enum MacBackendStatusIcon {
    static let canvasSize = NSSize(width: 18, height: 18)

    static func image(for state: MacBackendState, isDarkAppearance: Bool) -> NSImage {
        let usesTemplate = (state != .unavailable)
        let image = NSImage(size: canvasSize, flipped: false) { bounds in
            let center = NSPoint(x: bounds.midX, y: bounds.midY)
            let ringRadius: CGFloat = 7.4
            let ringLineWidth: CGFloat = 1.35
            let ringRect = NSRect(
                x: center.x - ringRadius,
                y: center.y - ringRadius,
                width: ringRadius * 2,
                height: ringRadius * 2
            )

            let primaryColor: NSColor = usesTemplate
                ? .black
                : (isDarkAppearance ? .white : .black)

            let waveformAlpha: CGFloat
            switch state {
            case .running:
                waveformAlpha = 1.0
                let ring = NSBezierPath(ovalIn: ringRect)
                ring.lineWidth = ringLineWidth
                primaryColor.setStroke()
                ring.stroke()

            case .stopped:
                waveformAlpha = 0.62
                let ring = NSBezierPath(ovalIn: ringRect)
                ring.lineWidth = ringLineWidth
                ring.lineCapStyle = .round
                var pattern: [CGFloat] = [3.2, 2.7]
                ring.setLineDash(&pattern, count: pattern.count, phase: 0)
                primaryColor.withAlphaComponent(0.78).setStroke()
                ring.stroke()

            case .notInstalled:
                waveformAlpha = 0.50

            case .checking:
                waveformAlpha = 0.72
                let arc = NSBezierPath()
                arc.appendArc(
                    withCenter: center,
                    radius: ringRadius,
                    startAngle: 90,
                    endAngle: -110,
                    clockwise: true
                )
                arc.lineWidth = ringLineWidth
                arc.lineCapStyle = .round
                primaryColor.withAlphaComponent(0.8).setStroke()
                arc.stroke()

            case .unavailable:
                waveformAlpha = 1.0
                let ring = NSBezierPath(ovalIn: ringRect)
                ring.lineWidth = ringLineWidth + 0.15
                NSColor.systemRed.setStroke()
                ring.stroke()
            }

            if let symbol = makeWaveformSymbol(color: primaryColor.withAlphaComponent(waveformAlpha)) {
                let symbolSize = symbol.size
                let targetRect = NSRect(
                    x: center.x - symbolSize.width / 2,
                    y: center.y - symbolSize.height / 2,
                    width: symbolSize.width,
                    height: symbolSize.height
                )
                symbol.draw(in: targetRect, from: .zero, operation: .sourceOver, fraction: 1.0)
            }

            return true
        }
        image.isTemplate = usesTemplate
        return image
    }

    private static func makeWaveformSymbol(color: NSColor) -> NSImage? {
        let baseConfig = NSImage.SymbolConfiguration(pointSize: 9.2, weight: .semibold)
        let colorConfig = NSImage.SymbolConfiguration(paletteColors: [color])
        guard let raw = NSImage(systemSymbolName: "waveform", accessibilityDescription: nil) else {
            return nil
        }
        let configured = raw.withSymbolConfiguration(baseConfig.applying(colorConfig)) ?? raw
        configured.isTemplate = false
        return configured
    }
}

/// 从 `launchctl print` 输出与进程启动时间提取的服务运行详情。
struct MacBackendServiceInfo: Equatable {
    var pid: Int32?
    var runs: Int?
    var lastExitCode: String?
    var program: String?
    var startedAt: Date?

    private static let startTimeFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "zh_CN")
        formatter.dateFormat = "MM-dd HH:mm:ss"
        return formatter
    }()

    static func parse(launchctlOutput: String, processStartTime: (Int32) -> Date? = defaultProcessStartTime) -> MacBackendServiceInfo {
        var info = MacBackendServiceInfo()
        for rawLine in launchctlOutput.split(separator: "\n") {
            let line = rawLine.trimmingCharacters(in: .whitespaces)
            if line.hasPrefix("pid = "), let value = Int32(line.dropFirst("pid = ".count)) {
                info.pid = value
            } else if line.hasPrefix("runs = "), let value = Int(line.dropFirst("runs = ".count)) {
                info.runs = value
            } else if line.hasPrefix("last exit code = ") {
                let raw = String(line.dropFirst("last exit code = ".count)).trimmingCharacters(in: .whitespaces)
                info.lastExitCode = (raw == "(never exited)") ? "尚未退出" : raw
            } else if line.hasPrefix("program = ") {
                let raw = String(line.dropFirst("program = ".count)).trimmingCharacters(in: .whitespaces)
                if !raw.isEmpty { info.program = raw }
            }
        }
        if let pid = info.pid {
            info.startedAt = processStartTime(pid)
        }
        return info
    }

    /// 直接通过 Darwin sysctl 读取进程启动时间，零子进程开销。
    static func defaultProcessStartTime(pid: Int32) -> Date? {
        var mib: [Int32] = [CTL_KERN, KERN_PROC, KERN_PROC_PID, pid]
        var kinfo = kinfo_proc()
        var size = MemoryLayout<kinfo_proc>.stride
        let result = mib.withUnsafeMutableBufferPointer { buffer in
            sysctl(buffer.baseAddress, u_int(buffer.count), &kinfo, &size, nil, 0)
        }
        guard result == 0, size >= MemoryLayout<kinfo_proc>.stride else { return nil }
        let start = kinfo.kp_proc.p_un.__p_starttime
        guard start.tv_sec > 0 else { return nil }
        return Date(timeIntervalSince1970: TimeInterval(start.tv_sec) + TimeInterval(start.tv_usec) / 1_000_000)
    }

    func uptimeText(now: Date = Date()) -> String? {
        guard let startedAt else { return nil }
        let elapsed = max(0, Int(now.timeIntervalSince(startedAt)))
        let days = elapsed / 86_400
        let hours = (elapsed % 86_400) / 3_600
        let minutes = (elapsed % 3_600) / 60
        let seconds = elapsed % 60
        if days > 0 { return "\(days)天 \(hours)小时" }
        if hours > 0 { return "\(hours)小时 \(minutes)分" }
        if minutes > 0 { return "\(minutes)分 \(seconds)秒" }
        return "\(seconds)秒"
    }

    var formattedStartTime: String? {
        guard let startedAt else { return nil }
        return Self.startTimeFormatter.string(from: startedAt)
    }

    func summaryLine(now: Date = Date()) -> String? {
        if let pid {
            if let uptime = uptimeText(now: now) {
                return "PID \(pid) · 已运行 \(uptime)"
            }
            return "PID \(pid)"
        }
        if let lastExitCode {
            return "上次退出码：\(lastExitCode)"
        }
        return nil
    }

    func diagnosticText(label: String, state: MacBackendState, now: Date = Date()) -> String {
        var lines = [
            "服务标签：\(label)",
            "状态：\(state.title)"
        ]
        if let pid { lines.append("PID：\(pid)") }
        if let uptime = uptimeText(now: now) { lines.append("已运行：\(uptime)") }
        if let formattedStartTime { lines.append("启动时间：\(formattedStartTime)") }
        if let runs { lines.append("累计启动：\(runs) 次") }
        if let lastExitCode { lines.append("上次退出码：\(lastExitCode)") }
        if let program { lines.append("程序路径：\(program)") }
        return lines.joined(separator: "\n")
    }
}

/// 只管理当前用户的 SonicLens LaunchAgent，状态以 launchd 的任务信息为准。
@MainActor
final class MacBackendManager: ObservableObject {
    enum BusyAction: Equatable {
        case refreshing
        case starting
        case stopping
    }

    static let label = "com.vincent.sonic-lens.job"
    private let domain: String
    private let plist: String
    private let fileExists: (String) -> Bool
    private let run: ([String]) async throws -> MacLaunchResult
    private let processStartTime: (Int32) -> Date?
    private let reconcileDelay: UInt64
    private var registered = false

    @Published private(set) var state: MacBackendState = .checking
    @Published private(set) var serviceInfo: MacBackendServiceInfo?
    @Published private(set) var busyAction: BusyAction?
    @Published private(set) var errorMessage: String?

    var isBusy: Bool { busyAction != nil }

    /// 静默刷新期间保留上次状态文案，仅在主动启停时切换为过渡文案。
    var statusSummary: String {
        switch busyAction {
        case .starting: return "正在启动…"
        case .stopping: return "正在停止…"
        case .refreshing, .none: return state.title
        }
    }

    init(
        domain: String = "gui/\(getuid())",
        plist: String = FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent("Library/LaunchAgents/com.vincent.sonic-lens.job.plist").path,
        fileExists: @escaping (String) -> Bool = { FileManager.default.fileExists(atPath: $0) },
        run: @escaping ([String]) async throws -> MacLaunchResult = MacLaunchCommand.run,
        processStartTime: @escaping (Int32) -> Date? = MacBackendServiceInfo.defaultProcessStartTime,
        reconcileDelay: UInt64 = 200_000_000
    ) {
        self.domain = domain
        self.plist = plist
        self.fileExists = fileExists
        self.run = run
        self.processStartTime = processStartTime
        self.reconcileDelay = reconcileDelay
    }

    private var service: String { "\(domain)/\(Self.label)" }

    func refresh() async {
        guard !isBusy else { return }
        busyAction = .refreshing
        defer { busyAction = nil }
        await readState()
    }

    func start() async {
        guard !isBusy, state == .stopped else { return }
        guard fileExists(plist) else {
            state = .notInstalled
            return
        }
        let arguments = registered ? ["kickstart", service] : ["bootstrap", domain, plist]
        await perform(arguments, action: .starting, failure: "启动后端失败")
    }

    func stop() async {
        guard !isBusy, state == .running else { return }
        await perform(["bootout", service], action: .stopping, failure: "停止后端失败")
    }

    private func perform(_ arguments: [String], action: BusyAction, failure: String) async {
        busyAction = action
        errorMessage = nil
        defer { busyAction = nil }
        do {
            let result = try await run(arguments)
            if result.status != 0 {
                errorMessage = "\(failure)（退出码 \(result.status)）：\(result.output.trimmingCharacters(in: .whitespacesAndNewlines))"
            }
        } catch {
            errorMessage = "\(failure)：\(error.localizedDescription)"
        }
        let expectsStopped = (arguments[0] == "bootout")
        let maxAttempts = errorMessage == nil ? 5 : 1
        for attempt in 0..<maxAttempts {
            await readState(preserveError: true)
            let reached = expectsStopped
                ? (state == .stopped || state == .notInstalled)
                : (state == .running)
            if reached { return }
            if attempt + 1 < maxAttempts && reconcileDelay > 0 {
                try? await Task.sleep(nanoseconds: reconcileDelay)
            }
        }
        if errorMessage == nil {
            errorMessage = "\(failure)，请检查 launchd 状态。"
        }
    }

    private func readState(preserveError: Bool = false) async {
        if !preserveError { errorMessage = nil }
        do {
            let result = try await run(["print", service])
            if result.status == 0 {
                registered = true
                let stateLine = result.output.split(separator: "\n")
                    .map { $0.trimmingCharacters(in: .whitespaces) }
                    .first { $0.hasPrefix("state = ") }
                guard let stateLine else {
                    state = .unavailable
                    serviceInfo = nil
                    if errorMessage == nil { errorMessage = "无法读取 launchd 任务状态。" }
                    return
                }
                let nextState: MacBackendState = stateLine == "state = running" ? .running : (fileExists(plist) ? .stopped : .notInstalled)
                state = nextState
                serviceInfo = MacBackendServiceInfo.parse(
                    launchctlOutput: result.output,
                    processStartTime: processStartTime
                )
            } else if result.status == 113 || result.output.contains("Could not find service") {
                registered = false
                serviceInfo = nil
                state = fileExists(plist) ? .stopped : .notInstalled
            } else {
                registered = false
                serviceInfo = nil
                state = .unavailable
                if errorMessage == nil {
                    errorMessage = "查询后端状态失败（退出码 \(result.status)）：\(result.output.trimmingCharacters(in: .whitespacesAndNewlines))"
                }
            }
        } catch {
            registered = false
            serviceInfo = nil
            state = .unavailable
            if errorMessage == nil { errorMessage = "查询后端状态失败：\(error.localizedDescription)" }
        }
    }
}

/// 原生 macOS 菜单栏内容，直接由 `.menuBarExtraStyle(.menu)` 托管系统外观、悬停高亮与键盘导航。
struct MacBackendMenu: View {
    @ObservedObject var manager: MacBackendManager
    var openApp: (() -> Void)? = nil
    var quit: (() -> Void)? = nil
    var openError: String? = nil

    var body: some View {
        Text("本机后端：\(manager.statusSummary)")
            .accessibilityIdentifier(UIAccessibilityID.backendMenuStatus)

        if let summary = manager.serviceInfo?.summaryLine() {
            Text(summary)
        }

        if let info = manager.serviceInfo {
            Menu("服务详情") {
                Text("服务标签：\(MacBackendManager.label)")
                if let pid = info.pid {
                    Text("PID：\(pid)")
                }
                if let uptime = info.uptimeText() {
                    Text("已运行：\(uptime)")
                }
                if let startTime = info.formattedStartTime {
                    Text("启动时间：\(startTime)")
                }
                if let runs = info.runs {
                    Text("累计启动：\(runs) 次")
                }
                if let lastExitCode = info.lastExitCode {
                    Text("上次退出码：\(lastExitCode)")
                }
                if let program = info.program {
                    Text("程序路径：\(program)")
                }
                Divider()
                Button("复制服务信息", systemImage: "doc.on.doc") {
                    let pasteboard = NSPasteboard.general
                    pasteboard.clearContents()
                    pasteboard.setString(
                        info.diagnosticText(label: MacBackendManager.label, state: manager.state),
                        forType: .string
                    )
                }
            }
        }

        if manager.state == .notInstalled {
            Text("请先在项目目录执行 make init")
        }

        if let error = manager.errorMessage {
            Text(error)
        }

        Divider()

        Button("启动后端", systemImage: "play.fill") {
            Task { await manager.start() }
        }
        .disabled(manager.isBusy || manager.state != .stopped)
        .accessibilityIdentifier(UIAccessibilityID.backendMenuStart)

        Button("停止后端", systemImage: "stop.fill") {
            Task { await manager.stop() }
        }
        .disabled(manager.isBusy || manager.state != .running)
        .accessibilityIdentifier(UIAccessibilityID.backendMenuStop)

        Button("刷新状态", systemImage: "arrow.clockwise") {
            Task { await manager.refresh() }
        }
        .keyboardShortcut("r")
        .disabled(manager.isBusy)

        if let openApp {
            Divider()
            Button("打开 SonicLens Bridge", systemImage: "macwindow", action: openApp)
                .keyboardShortcut("o")
        }

        if let openError {
            Text(openError)
        }

        if let quit {
            Divider()
            Button("退出菜单栏", systemImage: "power", action: quit)
                .keyboardShortcut("q")
        }
    }
}
#endif
