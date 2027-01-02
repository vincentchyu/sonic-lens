#if os(macOS)
import SwiftUI
import AppKit
import Observation

@MainActor
final class PlaybackBarWindowOverlayController {
    private weak var window: NSWindow?
    private weak var hostView: NSView?
    private var overlayView: PlaybackBarWindowOverlayView?
    private let model = PlaybackBarContentModel()
    private var lastAppliedState: PlaybackBarOverlayRenderState?

    func attach(to window: NSWindow?) {
        guard self.window !== window else { return }
        detach()

        guard let window, let contentView = window.contentView else { return }
        let hostView = contentView.superview ?? contentView
        self.window = window
        self.hostView = hostView

        let overlayView = PlaybackBarWindowOverlayView(model: model)
        overlayView.translatesAutoresizingMaskIntoConstraints = false
        hostView.addSubview(overlayView, positioned: .above, relativeTo: contentView)

        NSLayoutConstraint.activate([
            overlayView.leadingAnchor.constraint(equalTo: hostView.leadingAnchor, constant: 16),
            overlayView.trailingAnchor.constraint(equalTo: hostView.trailingAnchor, constant: -16),
            overlayView.bottomAnchor.constraint(equalTo: hostView.bottomAnchor, constant: -10)
        ])

        self.overlayView = overlayView
    }

    func update(
        nowPlaying: NowPlaying?,
        performanceModeEnabled: Bool,
        isVisible: Bool,
        style: PlaybackBarStyle,
        onActivate: @escaping () -> Void
    ) {
        let state = PlaybackBarOverlayRenderState(
            nowPlaying: nowPlaying,
            performanceModeEnabled: performanceModeEnabled,
            isVisible: isVisible,
            style: style
        )
        guard lastAppliedState != state else {
            overlayView?.updateInteraction(onActivate: onActivate)
            return
        }
        lastAppliedState = state
        Task { @MainActor [weak self] in
            guard let self else { return }
            self.model.update(
                nowPlaying: nowPlaying,
                performanceModeEnabled: performanceModeEnabled
            )
        }
        overlayView?.update(
            style: style,
            performanceModeEnabled: performanceModeEnabled,
            isVisible: isVisible,
            onActivate: onActivate
        )
    }

    func detach() {
        model.stop()
        lastAppliedState = nil
        overlayView?.removeFromSuperview()
        overlayView = nil
        hostView = nil
        window = nil
    }
}

struct PlaybackBarWindowOverlayBridge: NSViewRepresentable {
    let controller: PlaybackBarWindowOverlayController
    let nowPlaying: NowPlaying?
    let performanceModeEnabled: Bool
    let isVisible: Bool
    let style: PlaybackBarStyle
    let onActivate: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(controller: controller)
    }

    func makeNSView(context: Context) -> NSView {
        let view = NSView(frame: .zero)
        view.isHidden = true
        return view
    }

    func updateNSView(_ nsView: NSView, context: Context) {
        context.coordinator.controller = controller
        context.coordinator.controller?.attach(to: nsView.window)
        context.coordinator.controller?.update(
            nowPlaying: nowPlaying,
            performanceModeEnabled: performanceModeEnabled,
            isVisible: isVisible,
            style: style,
            onActivate: onActivate
        )
    }

    static func dismantleNSView(_ nsView: NSView, coordinator: Coordinator) {
        coordinator.controller?.detach()
    }

    final class Coordinator {
        var controller: PlaybackBarWindowOverlayController?

        init(controller: PlaybackBarWindowOverlayController) {
            self.controller = controller
        }
    }
}

private final class PlaybackBarWindowOverlayView: NSView {
    private let model: PlaybackBarContentModel
    private let activationRelay = PlaybackBarActivationRelay()
    private let glassView = NSVisualEffectView()
    private let tintView = NSView()
    private let fallbackView = NSView()
    private let hostingView: NSHostingView<PlaybackBarWindowOverlayRootView>
    private var heightConstraint: NSLayoutConstraint?
    private var currentStyle: PlaybackBarStyle = .regular

    init(model: PlaybackBarContentModel) {
        self.model = model
        hostingView = NSHostingView(
            rootView: PlaybackBarWindowOverlayRootView(
                model: model,
                style: .regular,
                activationRelay: activationRelay
            )
        )
        super.init(frame: .zero)
        commonInit()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    func update(
        style: PlaybackBarStyle,
        performanceModeEnabled: Bool,
        isVisible: Bool,
        onActivate: @escaping () -> Void
    ) {
        activationRelay.onActivate = onActivate
        if currentStyle != style {
            currentStyle = style
            hostingView.rootView = PlaybackBarWindowOverlayRootView(
                model: model,
                style: style,
                activationRelay: activationRelay
            )
        }
        isHidden = !isVisible
        heightConstraint?.constant = style == .compact
        ? PlaybackBarView.compactHeight
        : PlaybackBarView.regularHeight

        glassView.isHidden = true
        tintView.isHidden = performanceModeEnabled
        fallbackView.isHidden = !performanceModeEnabled
        applySurfaceChrome(performanceModeEnabled: performanceModeEnabled)
        updateCornerRadius(for: style)
    }

    func updateInteraction(onActivate: @escaping () -> Void) {
        activationRelay.onActivate = onActivate
    }

    private func commonInit() {
        wantsLayer = true
        layer?.shadowColor = NSColor.black.withAlphaComponent(0.14).cgColor
        layer?.shadowOpacity = 1
        layer?.shadowRadius = 12
        layer?.shadowOffset = CGSize(width: 0, height: 4)

        glassView.translatesAutoresizingMaskIntoConstraints = false
        glassView.blendingMode = .withinWindow
        glassView.material = .headerView
        glassView.state = .active
        glassView.isEmphasized = false
        glassView.wantsLayer = true
        glassView.layer?.masksToBounds = true
        glassView.isHidden = true

        tintView.translatesAutoresizingMaskIntoConstraints = false
        tintView.wantsLayer = true
        tintView.layer?.masksToBounds = true

        fallbackView.translatesAutoresizingMaskIntoConstraints = false
        fallbackView.wantsLayer = true
        fallbackView.layer?.masksToBounds = true
        fallbackView.isHidden = true

        hostingView.translatesAutoresizingMaskIntoConstraints = false
        hostingView.wantsLayer = true
        hostingView.layer?.backgroundColor = NSColor.clear.cgColor

        addSubview(glassView)
        addSubview(tintView)
        addSubview(fallbackView)
        addSubview(hostingView)

        heightConstraint = heightAnchor.constraint(equalToConstant: PlaybackBarView.regularHeight)
        heightConstraint?.isActive = true

        NSLayoutConstraint.activate([
            glassView.leadingAnchor.constraint(equalTo: leadingAnchor),
            glassView.trailingAnchor.constraint(equalTo: trailingAnchor),
            glassView.topAnchor.constraint(equalTo: topAnchor),
            glassView.bottomAnchor.constraint(equalTo: bottomAnchor),

            tintView.leadingAnchor.constraint(equalTo: leadingAnchor),
            tintView.trailingAnchor.constraint(equalTo: trailingAnchor),
            tintView.topAnchor.constraint(equalTo: topAnchor),
            tintView.bottomAnchor.constraint(equalTo: bottomAnchor),

            fallbackView.leadingAnchor.constraint(equalTo: leadingAnchor),
            fallbackView.trailingAnchor.constraint(equalTo: trailingAnchor),
            fallbackView.topAnchor.constraint(equalTo: topAnchor),
            fallbackView.bottomAnchor.constraint(equalTo: bottomAnchor),

            hostingView.leadingAnchor.constraint(equalTo: leadingAnchor),
            hostingView.trailingAnchor.constraint(equalTo: trailingAnchor),
            hostingView.topAnchor.constraint(equalTo: topAnchor),
            hostingView.bottomAnchor.constraint(equalTo: bottomAnchor)
        ])

        updateCornerRadius(for: .regular)
        applySurfaceChrome(performanceModeEnabled: false)
    }

    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        applySurfaceChrome(performanceModeEnabled: !fallbackView.isHidden)
    }

    private func applySurfaceChrome(performanceModeEnabled: Bool) {
        let dark = isDarkAppearance
        glassView.blendingMode = .withinWindow
        glassView.material = .headerView

        let borderWidth: CGFloat = performanceModeEnabled ? 0.5 : 0.75
        let borderColor = surfaceBorderColor(
            performanceModeEnabled: performanceModeEnabled,
            isDarkAppearance: dark
        ).cgColor
        let fillColor = surfaceFillColor(
            performanceModeEnabled: performanceModeEnabled,
            isDarkAppearance: dark
        ).cgColor
        let glassTintColor = glassOverlayColor(isDarkAppearance: dark).cgColor

        tintView.layer?.backgroundColor = glassTintColor
        tintView.layer?.borderWidth = borderWidth
        tintView.layer?.borderColor = borderColor

        fallbackView.layer?.backgroundColor = fillColor
        fallbackView.layer?.borderWidth = borderWidth
        fallbackView.layer?.borderColor = borderColor
    }

    private func glassOverlayColor(isDarkAppearance: Bool) -> PlatformColor {
        if isDarkAppearance {
            return NSColor(calibratedRed: 0.09, green: 0.10, blue: 0.13, alpha: 0.90)
        }
        return NSColor(calibratedWhite: 0.98, alpha: 0.92)
    }

    private func surfaceBorderColor(
        performanceModeEnabled: Bool,
        isDarkAppearance: Bool
    ) -> PlatformColor {
        if isDarkAppearance {
            return PlatformColor.sonicWhite(1.0, alpha: performanceModeEnabled ? 0.10 : 0.16)
        }

        return PlatformColor
            .sonicWhite(1.0, alpha: performanceModeEnabled ? 0.42 : 0.70)
    }

    private func surfaceFillColor(
        performanceModeEnabled: Bool,
        isDarkAppearance: Bool
    ) -> PlatformColor {
        if isDarkAppearance {
            return PlatformColor
                .sonicWhite(0.1, alpha: performanceModeEnabled ? 0.78 : 0.84)
        }

        return PlatformColor
            .sonicWhite(1.0, alpha: performanceModeEnabled ? 0.88 : 0.92)
    }

    private var isDarkAppearance: Bool {
        window?.effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
    }

    private func updateCornerRadius(for style: PlaybackBarStyle) {
        let cornerRadius = style == .compact ? 16.0 : 18.0
        glassView.layer?.cornerRadius = cornerRadius
        tintView.layer?.cornerRadius = cornerRadius
        fallbackView.layer?.cornerRadius = cornerRadius
        updateShadowPath()
    }

    override func layout() {
        super.layout()
        updateShadowPath()
    }

    private func updateShadowPath() {
        guard !bounds.isEmpty else { return }
        let cornerRadius = currentStyle == .compact ? 16.0 : 18.0
        layer?.shadowPath = CGPath(
            roundedRect: bounds,
            cornerWidth: cornerRadius,
            cornerHeight: cornerRadius,
            transform: nil
        )
    }
}

private struct PlaybackBarOverlayRenderState: Equatable {
    let nowPlayingToken: PlaybackBarOverlayNowPlayingToken
    let performanceModeEnabled: Bool
    let isVisible: Bool
    let style: PlaybackBarStyle

    init(
        nowPlaying: NowPlaying?,
        performanceModeEnabled: Bool,
        isVisible: Bool,
        style: PlaybackBarStyle
    ) {
        nowPlayingToken = PlaybackBarOverlayNowPlayingToken(nowPlaying: nowPlaying)
        self.performanceModeEnabled = performanceModeEnabled
        self.isVisible = isVisible
        self.style = style
    }
}

private struct PlaybackBarOverlayNowPlayingToken: Equatable {
    let artist: String
    let album: String
    let track: String
    let duration: Int
    let position: Int
    let positionMs: Int
    let artwork: String
    let receivedAt: Date?

    init(nowPlaying: NowPlaying?) {
        artist = nowPlaying?.artist ?? ""
        album = nowPlaying?.album ?? ""
        track = nowPlaying?.track ?? ""
        duration = nowPlaying?.duration ?? 0
        position = nowPlaying?.position ?? 0
        positionMs = nowPlaying?.positionMs ?? 0
        artwork = nowPlaying?.artwork ?? ""
        receivedAt = nowPlaying?.receivedAt
    }
}

private final class PlaybackBarActivationRelay {
    var onActivate: (() -> Void)?

    func activate() {
        onActivate?()
    }
}

private struct PlaybackBarWindowOverlayRootView: View {
    @ObservedObject var model: PlaybackBarContentModel
    let style: PlaybackBarStyle
    let activationRelay: PlaybackBarActivationRelay

    var body: some View {
        ZStack {
            Color.clear
            PlaybackBarContentView(
                model: model,
                style: style,
                onActivate: activationRelay.activate
            )
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

@MainActor
final class NowPlayingWindowOverlayController {
    private weak var window: NSWindow?
    private weak var hostView: NSView?
    private var overlayView: NowPlayingWindowOverlayView?
    private var overlayConstraints: [NSLayoutConstraint] = []
    private var fullScreenObservers: [NSObjectProtocol] = []
    private var isOverlayVisible: Bool = false
    private var savedToolbarVisibility: Bool?
    private var lastRenderState: NowPlayingWindowOverlayRenderState?

    func attach(to window: NSWindow?) {
        guard self.window !== window else { return }
        detach()

        guard let window, let contentView = window.contentView else { return }
        let hostView = contentView.superview ?? contentView
        self.window = window
        self.hostView = hostView

        let overlayView = NowPlayingWindowOverlayView()
        overlayView.translatesAutoresizingMaskIntoConstraints = false
        hostView.addSubview(overlayView, positioned: .above, relativeTo: nil)

        let constraints = [
            overlayView.leadingAnchor.constraint(equalTo: hostView.leadingAnchor),
            overlayView.trailingAnchor.constraint(equalTo: hostView.trailingAnchor),
            overlayView.topAnchor.constraint(equalTo: hostView.topAnchor),
            overlayView.bottomAnchor.constraint(equalTo: hostView.bottomAnchor)
        ]
        NSLayoutConstraint.activate(constraints)
        self.overlayConstraints = constraints
        self.overlayView = overlayView

        registerFullScreenObservers(for: window)
    }

    func update(
        hasActiveNowPlaying: Bool,
        nowPlayingProvider: () -> NowPlaying?,
        appStore: AppStore,
        playbackStore: PlaybackStore,
        performanceModeEnabled: Bool,
        isVisible: Bool,
        onClose: @escaping () -> Void,
        onOpenArtist: ((String) -> Void)? = nil,
        onOpenAlbum: ((Int64) -> Void)? = nil
    ) {
        isOverlayVisible = isVisible
        let state = NowPlayingWindowOverlayRenderState(
            isVisible: isVisible,
            hasNowPlaying: hasActiveNowPlaying,
            performanceModeEnabled: performanceModeEnabled
        )

        if lastRenderState == state {
            overlayView?.updateInteraction(onClose: onClose, onOpenArtist: onOpenArtist, onOpenAlbum: onOpenAlbum)
            if isVisible {
                bringOverlayToFrontAndSyncChrome()
            } else {
                restoreWindowChromeIfNeeded()
            }
            return
        }

        lastRenderState = state
        let resolvedNowPlaying = (isVisible && hasActiveNowPlaying) ? nowPlayingProvider() : nil
        overlayView?.update(
            nowPlaying: resolvedNowPlaying,
            appStore: appStore,
            playbackStore: playbackStore,
            performanceModeEnabled: performanceModeEnabled,
            isVisible: isVisible,
            onClose: onClose,
            onOpenArtist: onOpenArtist,
            onOpenAlbum: onOpenAlbum
        )

        if isVisible {
            bringOverlayToFrontAndSyncChrome()
        } else {
            restoreWindowChromeIfNeeded()
        }
    }

    func detach() {
        restoreWindowChromeIfNeeded()
        for observer in fullScreenObservers {
            NotificationCenter.default.removeObserver(observer)
        }
        fullScreenObservers.removeAll()
        isOverlayVisible = false
        lastRenderState = nil
        NSLayoutConstraint.deactivate(overlayConstraints)
        overlayConstraints.removeAll()
        overlayView?.removeFromSuperview()
        overlayView = nil
        hostView = nil
        window = nil
    }

    private func registerFullScreenObservers(for window: NSWindow) {
        let names: [Notification.Name] = [
            NSWindow.willEnterFullScreenNotification,
            NSWindow.didEnterFullScreenNotification,
            NSWindow.willExitFullScreenNotification,
            NSWindow.didExitFullScreenNotification
        ]
        let center = NotificationCenter.default
        for name in names {
            let token = center.addObserver(forName: name, object: window, queue: .main) { [weak self] _ in
                Task { @MainActor [weak self] in
                    guard let self, self.isOverlayVisible else { return }
                    self.bringOverlayToFrontAndSyncChrome()
                    // AppKit 会在全屏切换动画结束后的下一个 RunLoop 重排 NSTitlebarContainerView，二次置顶确保稳定压住工具栏
                    DispatchQueue.main.async { [weak self] in
                        guard let self, self.isOverlayVisible else { return }
                        self.bringOverlayToFrontAndSyncChrome()
                    }
                }
            }
            fullScreenObservers.append(token)
        }
    }

    private func bringOverlayToFrontAndSyncChrome() {
        guard let window, let overlayView else { return }
        let targetHost = window.contentView?.superview ?? window.contentView ?? hostView
        guard let targetHost else { return }
        self.hostView = targetHost

        if targetHost.subviews.last !== overlayView {
            targetHost.addSubview(overlayView, positioned: .above, relativeTo: nil)
        }
        if overlayView.superview === targetHost, !overlayConstraints.allSatisfy(\.isActive) {
            NSLayoutConstraint.deactivate(overlayConstraints)
            let constraints = [
                overlayView.leadingAnchor.constraint(equalTo: targetHost.leadingAnchor),
                overlayView.trailingAnchor.constraint(equalTo: targetHost.trailingAnchor),
                overlayView.topAnchor.constraint(equalTo: targetHost.topAnchor),
                overlayView.bottomAnchor.constraint(equalTo: targetHost.bottomAnchor)
            ]
            NSLayoutConstraint.activate(constraints)
            overlayConstraints = constraints
        }

        if let toolbar = window.toolbar {
            if savedToolbarVisibility == nil {
                savedToolbarVisibility = toolbar.isVisible
            }
            if toolbar.isVisible {
                toolbar.isVisible = false
            }
        }
    }

    private func restoreWindowChromeIfNeeded() {
        if let saved = savedToolbarVisibility {
            window?.toolbar?.isVisible = saved
            savedToolbarVisibility = nil
        }
    }
}

struct NowPlayingWindowOverlayBridge: NSViewRepresentable {
    let controller: NowPlayingWindowOverlayController
    let hasActiveNowPlaying: Bool
    let nowPlayingProvider: () -> NowPlaying?
    let appStore: AppStore
    let playbackStore: PlaybackStore
    let performanceModeEnabled: Bool
    let isVisible: Bool
    let onClose: () -> Void
    var onOpenArtist: ((String) -> Void)? = nil
    var onOpenAlbum: ((Int64) -> Void)? = nil

    func makeCoordinator() -> Coordinator {
        Coordinator(controller: controller)
    }

    func makeNSView(context: Context) -> NSView {
        let view = NSView(frame: .zero)
        view.isHidden = true
        return view
    }

    func updateNSView(_ nsView: NSView, context: Context) {
        context.coordinator.controller = controller
        context.coordinator.controller?.attach(to: nsView.window)
        context.coordinator.controller?.update(
            hasActiveNowPlaying: hasActiveNowPlaying,
            nowPlayingProvider: nowPlayingProvider,
            appStore: appStore,
            playbackStore: playbackStore,
            performanceModeEnabled: performanceModeEnabled,
            isVisible: isVisible,
            onClose: onClose,
            onOpenArtist: onOpenArtist,
            onOpenAlbum: onOpenAlbum
        )
    }

    static func dismantleNSView(_ nsView: NSView, coordinator: Coordinator) {
        coordinator.controller?.detach()
    }

    final class Coordinator {
        var controller: NowPlayingWindowOverlayController?

        init(controller: NowPlayingWindowOverlayController) {
            self.controller = controller
        }
    }
}

/// 覆层内部环境状态容器，使性能模式变更仅触发 SwiftUI 局部环境更新，无需重建 NSHostingView.rootView。
@MainActor
@Observable
private final class NowPlayingOverlayEnvironment {
    var performanceModeEnabled: Bool = false
}

private final class NowPlayingWindowOverlayView: NSView {
    private let closeRelay = NowPlayingOverlayCloseRelay()
    private let overlayEnvironment = NowPlayingOverlayEnvironment()
    private let hostingView = NSHostingView(rootView: AnyView(EmptyView()))
    private var isHostingMounted = false
    private var visibilitySequence: UInt64 = 0

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        commonInit()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    func update(
        nowPlaying: NowPlaying?,
        appStore: AppStore,
        playbackStore: PlaybackStore,
        performanceModeEnabled: Bool,
        isVisible: Bool,
        onClose: @escaping () -> Void,
        onOpenArtist: ((String) -> Void)? = nil,
        onOpenAlbum: ((Int64) -> Void)? = nil
    ) {
        closeRelay.onClose = onClose
        closeRelay.onOpenArtist = onOpenArtist
        closeRelay.onOpenAlbum = onOpenAlbum
        if overlayEnvironment.performanceModeEnabled != performanceModeEnabled {
            overlayEnvironment.performanceModeEnabled = performanceModeEnabled
        }

        guard isVisible, let nowPlaying else {
            setVisible(false)
            return
        }

        if !isHostingMounted {
            hostingView.rootView = AnyView(
                NowPlayingWindowOverlayRootView(
                    nowPlaying: nowPlaying,
                    closeRelay: closeRelay,
                    overlayEnvironment: overlayEnvironment
                )
                .environmentObject(appStore)
                .environment(playbackStore)
                .environment(appStore.favoriteActionStore)
            )
            isHostingMounted = true
        }
        setVisible(true)
    }

    func updateInteraction(
        onClose: @escaping () -> Void,
        onOpenArtist: ((String) -> Void)? = nil,
        onOpenAlbum: ((Int64) -> Void)? = nil
    ) {
        closeRelay.onClose = onClose
        closeRelay.onOpenArtist = onOpenArtist
        closeRelay.onOpenAlbum = onOpenAlbum
    }

    private func commonInit() {
        wantsLayer = true
        layer?.backgroundColor = NSColor.clear.cgColor
        hostingView.translatesAutoresizingMaskIntoConstraints = false
        addSubview(hostingView)

        NSLayoutConstraint.activate([
            hostingView.leadingAnchor.constraint(equalTo: leadingAnchor),
            hostingView.trailingAnchor.constraint(equalTo: trailingAnchor),
            hostingView.topAnchor.constraint(equalTo: topAnchor),
            hostingView.bottomAnchor.constraint(equalTo: bottomAnchor)
        ])

        alphaValue = 0
        isHidden = true
    }

    private func setVisible(_ visible: Bool) {
        let alreadyVisible = !isHidden && alphaValue >= 0.999
        let alreadyHidden = isHidden && alphaValue <= 0.001

        if (visible && alreadyVisible) || (!visible && alreadyHidden) {
            return
        }

        visibilitySequence &+= 1
        let sequence = visibilitySequence

        if visible {
            isHidden = false
        }

        NSAnimationContext.runAnimationGroup { context in
            context.duration = 0.18
            context.timingFunction = CAMediaTimingFunction(name: .easeInEaseOut)
            animator().alphaValue = visible ? 1 : 0
        } completionHandler: { [weak self] in
            guard let self, self.visibilitySequence == sequence else { return }
            if !visible {
                self.isHidden = true
                self.hostingView.rootView = AnyView(EmptyView())
                self.isHostingMounted = false
            }
        }
    }
}

private struct NowPlayingWindowOverlayRenderState: Equatable {
    let isVisible: Bool
    let hasNowPlaying: Bool
    let performanceModeEnabled: Bool
}

private final class NowPlayingOverlayCloseRelay {
    var onClose: (() -> Void)?
    var onOpenArtist: ((String) -> Void)?
    var onOpenAlbum: ((Int64) -> Void)?

    func close() {
        onClose?()
    }

    func openArtist(_ artistName: String) {
        onOpenArtist?(artistName)
    }

    func openAlbum(_ albumID: Int64) {
        onOpenAlbum?(albumID)
    }
}

private struct NowPlayingWindowOverlayRootView: View {
    let nowPlaying: NowPlaying
    let closeRelay: NowPlayingOverlayCloseRelay
    let overlayEnvironment: NowPlayingOverlayEnvironment

    var body: some View {
        NowPlayingView(
            nowPlaying: nowPlaying,
            onClose: {
                closeRelay.close()
            },
            onOpenArtist: { artistName in
                closeRelay.openArtist(artistName)
            },
            onOpenAlbum: { albumID in
                closeRelay.openAlbum(albumID)
            }
        )
        .environment(\.sonicPerformanceModeEnabled, overlayEnvironment.performanceModeEnabled)
        .ignoresSafeArea()
    }
}
#endif
