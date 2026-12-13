import SwiftUI

#if os(macOS)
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
        .defaultSize(width: 1200, height: 800)
    }
}
#endif
