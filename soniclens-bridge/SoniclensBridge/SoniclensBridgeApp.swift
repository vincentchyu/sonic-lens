import SwiftUI

#if os(macOS)
extension Notification.Name {
    static let sonicMenuNavigateToTab = Notification.Name("sonicMenuNavigateToTab")
    static let sonicMenuGoBack = Notification.Name("sonicMenuGoBack")
    static let sonicMenuGoForward = Notification.Name("sonicMenuGoForward")
    static let sonicMenuToggleSidebar = Notification.Name("sonicMenuToggleSidebar")
    static let sonicMenuToggleNowPlaying = Notification.Name("sonicMenuToggleNowPlaying")
    static let sonicMenuTogglePlayback = Notification.Name("sonicMenuTogglePlayback")
    static let sonicMenuQuickFavorite = Notification.Name("sonicMenuQuickFavorite")
}

@main
struct SoniclensBridgeApp: App {
    @StateObject private var store = AppStore()

    init() {
        SonicImagePipeline.configureIfNeeded()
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
            Button("播放 / 暂停") {
                NotificationCenter.default.post(name: .sonicMenuTogglePlayback, object: nil)
            }
            .disabled(store.currentServer == nil)

            Button("展开或收起正在播放") {
                NotificationCenter.default.post(name: .sonicMenuToggleNowPlaying, object: nil)
            }
            .keyboardShortcut("j", modifiers: .command)
            .disabled(store.currentServer == nil)

            Button("收藏当前曲目") {
                NotificationCenter.default.post(name: .sonicMenuQuickFavorite, object: nil)
            }
            .disabled(store.currentServer == nil)
        }
    }
}

private struct SonicMacSettingsView: View {
    @EnvironmentObject private var store: AppStore
    @AppStorage("soniclens.performanceMode") private var performanceModeEnabled: Bool = false
    @State private var showDisconnectConfirmation: Bool = false

    var body: some View {
        Form {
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
        .frame(width: 460, height: 280)
        .navigationTitle("设置")
    }
}
#endif
