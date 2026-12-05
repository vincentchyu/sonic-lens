import SwiftUI

#if os(iOS)
@main
struct SoniclensBridgePhoneApp: App {
    @StateObject private var store = AppStore()

    init() {
        SonicImagePipeline.configureIfNeeded()
    }

    var body: some Scene {
        WindowGroup {
            PhoneRootView()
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
    }
}
#endif
