import AppKit
import Darwin
import SwiftUI

/// 登录项注册会立即启动进程，使用文件锁避免与手动启动的实例重复显示菜单。
private enum MenuAgentInstance {
    private static let descriptor: Int32 = {
        do {
            let directory = try FileManager.default.url(
                for: .applicationSupportDirectory, in: .userDomainMask,
                appropriateFor: nil, create: true
            ).appendingPathComponent("com.vincentchyu.soniclens-bridge.mac.menu", isDirectory: true)
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            let path = directory.appendingPathComponent("instance.lock").path
            let fd = Darwin.open(path, O_CREAT | O_RDWR | O_CLOEXEC, S_IRUSR | S_IWUSR)
            guard fd >= 0 else {
                NSLog("无法打开菜单栏实例锁：%d", errno)
                return -1
            }
            guard flock(fd, LOCK_EX | LOCK_NB) == 0 else {
                let lockError = errno
                close(fd)
                if lockError != EWOULDBLOCK {
                    NSLog("无法获取菜单栏实例锁：%d", lockError)
                }
                return -1
            }
            // 文件描述符保留至进程退出，系统会自动释放锁。
            return fd
        } catch {
            NSLog("无法创建菜单栏实例目录：%@", error.localizedDescription)
            return -1
        }
    }()

    static func claim() -> Bool { descriptor >= 0 }
}

/// 菜单栏状态图标，静态渲染环形状态并订阅外观变化，避免后台持续动画重绘。
private struct MenuBarStatusLabel: View {
    @ObservedObject var backend: MacBackendManager
    @Environment(\.colorScheme) private var colorScheme
    private let refreshTimer = Timer.publish(every: 60, tolerance: 10, on: .main, in: .common).autoconnect()

    var body: some View {
        Image(nsImage: MacBackendStatusIcon.image(
            for: backend.state,
            isDarkAppearance: colorScheme == .dark
        ))
        .accessibilityLabel(backend.state.accessibilityDescription)
        .onAppear { Task { await backend.refresh() } }
        .onReceive(refreshTimer) { _ in
            Task { await backend.refresh() }
        }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            Task { await backend.refresh() }
        }
    }
}

/// 菜单栏进程独立运行，主窗口关闭后仍可查看本机后端。
@main
struct SoniclensMenuAgentApp: App {
    @StateObject private var backend = MacBackendManager()
    @State private var openError: String?

    init() {
        guard MenuAgentInstance.claim() else { exit(EXIT_SUCCESS) }
    }

    var body: some Scene {
        MenuBarExtra {
            MacBackendMenu(
                manager: backend,
                openApp: openMainApp,
                quit: { NSApp.terminate(nil) },
                openError: openError
            )
        } label: {
            MenuBarStatusLabel(backend: backend)
        }
        .menuBarExtraStyle(.menu)
    }

    private func openMainApp() {
        openError = nil
        let appURL = Bundle.main.bundleURL
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .deletingLastPathComponent()
        guard Bundle(url: appURL)?.bundleIdentifier == "com.vincentchyu.soniclens-bridge.mac" else {
            openError = "无法找到 SonicLens Bridge 主应用。"
            return
        }
        NSWorkspace.shared.openApplication(at: appURL, configuration: NSWorkspace.OpenConfiguration()) { _, error in
            if let error {
                DispatchQueue.main.async { openError = "打开主应用失败：\(error.localizedDescription)" }
            }
        }
    }
}
