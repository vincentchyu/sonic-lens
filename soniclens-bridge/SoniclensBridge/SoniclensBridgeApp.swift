import SwiftUI

#if os(macOS)
import AppKit
import ServiceManagement

extension Notification.Name {
    static let sonicMenuNavigateToTab = Notification.Name("sonicMenuNavigateToTab")
    static let sonicMenuGoBack = Notification.Name("sonicMenuGoBack")
    static let sonicMenuGoForward = Notification.Name("sonicMenuGoForward")
    static let sonicMenuToggleSidebar = Notification.Name("sonicMenuToggleSidebar")
    static let sonicMenuToggleNowPlaying = Notification.Name("sonicMenuToggleNowPlaying")
    static let sonicMenuTogglePlayback = Notification.Name("sonicMenuTogglePlayback")
    static let sonicMenuQuickFavorite = Notification.Name("sonicMenuQuickFavorite")
    static let sonicMenuLocateCurrent = Notification.Name("sonicMenuLocateCurrent")
}

@main
struct SoniclensBridgeApp: App {
    @StateObject private var store = AppStore()

    init() {
        SonicImagePipeline.configureIfNeeded()
        #if DEBUG
        if !UIVerificationLaunchConfig.current.isEnabled {
            MacMenuAgentLauncher.ensureRunning()
        }
        #else
        MacMenuAgentLauncher.ensureRunning()
        #endif
    }

    var body: some Scene {
        WindowGroup {
            RootView()
                .environmentObject(store)
                .environment(store.playbackStore)
                .environment(store.favoriteStore)
                .environment(store.favoriteActionStore)
                .environment(store.connectionRecoveryStore)
                .environment(store.mobileScrobbleCoordinator)
                .environmentObject(store.insightCoordinator)
                #if DEBUG
                .preferredColorScheme(UIVerificationLaunchConfig.current.preferredColorScheme)
                #endif
        }
        #if os(macOS)
        .defaultSize(width: 1360, height: 880)
        .windowStyle(.hiddenTitleBar)
        #else
        .defaultSize(width: 1200, height: 800)
        #endif
        .commands {
            SonicMacMenuCommands(store: store)
        }

        Settings {
            SonicMacSettingsView()
                .environmentObject(store)
        }

    }
}

/// 主应用启动时打开菜单进程，登录启动由系统登录项设置决定。
@MainActor
private enum MacMenuAgentLauncher {
    static let identifier = "com.vincentchyu.soniclens-bridge.mac.menu"

    static var isRunning: Bool {
        !NSRunningApplication.runningApplications(withBundleIdentifier: identifier).isEmpty
    }

    static func ensureRunning(completion: ((Bool) -> Void)? = nil) {
        guard !isRunning else {
            completion?(true)
            return
        }
        let url = Bundle.main.bundleURL.appendingPathComponent("Contents/Library/LoginItems/SoniclensMenuAgent.app")
        guard FileManager.default.fileExists(atPath: url.path) else {
            completion?(false)
            return
        }
        let configuration = NSWorkspace.OpenConfiguration()
        configuration.activates = false
        NSWorkspace.shared.openApplication(at: url, configuration: configuration) { _, error in
            if let error {
                NSLog("启动菜单栏进程失败：%@", error.localizedDescription)
            }
            DispatchQueue.main.async {
                completion?(error == nil && isRunning)
            }
        }
    }

    static func terminate() {
        for app in NSRunningApplication.runningApplications(withBundleIdentifier: identifier) {
            app.terminate()
        }
    }
}

/// 负责在设置页同步菜单栏代理的实时显隐状态，内部按需启停进程但不影响本机后端。
@MainActor
private final class MacMenuAgentController: ObservableObject {
    @Published private(set) var isVisible: Bool = MacMenuAgentLauncher.isRunning

    func refresh() {
        isVisible = MacMenuAgentLauncher.isRunning
    }

    func setVisible(_ visible: Bool) {
        if visible {
            isVisible = true
            MacMenuAgentLauncher.ensureRunning { [weak self] _ in
                self?.refresh()
            }
        } else {
            MacMenuAgentLauncher.terminate()
            isVisible = false
            // 等待辅助进程优雅退出后再次对齐真实运行态。
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) { [weak self] in
                self?.refresh()
            }
        }
    }
}

@MainActor
private final class MacMenuLoginItem: ObservableObject {
    private let service = SMAppService.loginItem(identifier: MacMenuAgentLauncher.identifier)
    @Published private(set) var status: SMAppService.Status = .notRegistered
    @Published private(set) var errorMessage: String?

    init() { refresh() }

    func refresh() { status = service.status }

    var enabled: Bool { status == .enabled || status == .requiresApproval }

    func setEnabled(_ enabled: Bool) {
        errorMessage = nil
        do {
            if enabled {
                try service.register()
            } else {
                try service.unregister()
            }
        } catch {
            errorMessage = "更新登录启动设置失败：\(error.localizedDescription)"
        }
        refresh()
    }

    func openSystemSettings() { SMAppService.openSystemSettingsLoginItems() }
}

private struct SonicMacMenuCommands: Commands {
    @ObservedObject var store: AppStore

    var body: some Commands {
        CommandGroup(after: .sidebar) {
            Button("显示或隐藏侧边栏") {
                NotificationCenter.default.post(name: .sonicMenuToggleSidebar, object: nil)
            }
            .keyboardShortcut("b", modifiers: .command)
        }

        CommandMenu("前往") {
            ForEach(SidebarDestination.allCases, id: \.self) { destination in
                Button(destination.title) {
                    NotificationCenter.default.post(
                        name: .sonicMenuNavigateToTab,
                        object: destination.rawValue
                    )
                }
                .keyboardShortcut(destination.keyboardShortcutKey, modifiers: .control)
            }

            Divider()

            Button("后退") {
                NotificationCenter.default.post(name: .sonicMenuGoBack, object: nil)
            }
            .keyboardShortcut("[", modifiers: .command)

            Button("前进") {
                NotificationCenter.default.post(name: .sonicMenuGoForward, object: nil)
            }
            .keyboardShortcut("]", modifiers: .command)
        }

        CommandMenu("播放") {
            Button("播放 / 暂停（Space）") {
                NotificationCenter.default.post(name: .sonicMenuTogglePlayback, object: nil)
            }
            .disabled(store.currentServer == nil)

            Button("展开或收起正在播放") {
                NotificationCenter.default.post(name: .sonicMenuToggleNowPlaying, object: nil)
            }
            .keyboardShortcut("j", modifiers: .command)
            .disabled(store.currentServer == nil)

            Button("定位当前播放") {
                NotificationCenter.default.post(name: .sonicMenuLocateCurrent, object: nil)
            }
            .keyboardShortcut("l", modifiers: .command)
            .disabled(store.currentServer == nil)

            Button("收藏当前曲目（.）") {
                NotificationCenter.default.post(name: .sonicMenuQuickFavorite, object: nil)
            }
            .disabled(store.currentServer == nil)
        }
    }
}

private struct SonicMacSettingsView: View {
    @EnvironmentObject private var store: AppStore
    @StateObject private var menuAgent = MacMenuAgentController()
    @StateObject private var loginItem = MacMenuLoginItem()
    @AppStorage("soniclens.performanceMode") private var performanceModeEnabled: Bool = false
    @State private var showDisconnectConfirmation: Bool = false

    var body: some View {
        Form {
            Section("菜单栏") {
                Toggle("在菜单栏中显示图标", isOn: Binding(
                    get: { menuAgent.isVisible },
                    set: { menuAgent.setVisible($0) }
                ))
                Text("关闭后仅隐藏菜单栏图标并退出辅助进程，不会停止本机后端服务。")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Toggle("登录 macOS 时启动菜单栏", isOn: Binding(
                    get: { loginItem.enabled },
                    set: { loginItem.setEnabled($0) }
                ))
                switch loginItem.status {
                case .enabled:
                    Text("已启用：下次登录 macOS 时将自动启动菜单栏。")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                case .requiresApproval:
                    Text("等待系统批准：请在系统设置的登录项中允许 SonicLens 菜单栏。")
                        .font(.caption)
                        .foregroundStyle(.orange)
                    Button("打开登录项设置") { loginItem.openSystemSettings() }
                case .notFound:
                    Text("未找到菜单栏进程，请使用完整的 macOS 应用安装包。")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                case .notRegistered:
                    Text("当前未注册为登录项，开启后将在登录 macOS 时自动启动。")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                @unknown default:
                    EmptyView()
                }
                if let error = loginItem.errorMessage {
                    Text(error).font(.caption).foregroundStyle(.red)
                }
            }
            Section("显示与渲染") {
                Toggle("性能模式（极简渲染）", isOn: $performanceModeEnabled)
                Text("关闭动态光斑、模糊材质与重型阴影，适合高刷新列表浏览或低功耗场景。系统开启「降低透明度」或「减少动态效果」时也会自动生效。")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }

            Section("服务端连接") {
                if let server = store.currentServer {
                    LabeledContent("当前服务端", value: server.displayName)
                    LabeledContent("地址", value: "\(server.host):\(server.port)")

                    Button("断开当前服务端", role: .destructive) {
                        showDisconnectConfirmation = true
                    }
                    .confirmationDialog(
                        "确定断开当前服务端？",
                        isPresented: $showDisconnectConfirmation,
                        titleVisibility: .visible
                    ) {
                        Button("断开连接", role: .destructive) {
                            store.disconnect()
                        }
                        Button("取消", role: .cancel) {}
                    } message: {
                        Text("断开后将回到服务端选择页面，正在进行的本地播放同步将暂停。")
                    }
                } else {
                    Text("当前未连接服务端，请在主窗口选择或扫描局域网服务端。")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
        }
        .formStyle(.grouped)
        .frame(width: 460, height: 440)
        .onAppear {
            menuAgent.refresh()
            loginItem.refresh()
        }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            menuAgent.refresh()
            loginItem.refresh()
        }
        .navigationTitle("设置")
    }
}
#endif
