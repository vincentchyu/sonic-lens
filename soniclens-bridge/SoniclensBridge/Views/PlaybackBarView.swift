import SwiftUI
import Nuke
import NukeUI
import Combine
#if os(macOS)
import AppKit
#else
import UIKit
#endif

struct PlaybackBarView: View {
    @EnvironmentObject private var store: AppStore
    @Environment(PlaybackStore.self) private var playbackStore
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @Binding var isExpanded: Bool
    var style: PlaybackBarStyle = .regular
    @StateObject private var contentModel = PlaybackBarContentModel()

    static let regularHeight: CGFloat = 82
    static let compactHeight: CGFloat = 72

    private var height: CGFloat {
        switch style {
        case .regular:
            return Self.regularHeight
        case .compact:
            return Self.compactHeight
        }
    }

    var body: some View {
        PlaybackBarSurface(
            style: style,
            height: height,
            performanceModeEnabled: contentModel.performanceModeEnabled
        ) {
            PlaybackBarContentView(
                model: contentModel,
                style: style,
                onActivate: activatePlaybackBar,
                onFavorite: triggerFavorite,
                onTogglePlayPause: togglePlayback
            )
        }
        .padding(.horizontal, style == .compact ? 12 : 16)
        .padding(.bottom, style == .compact ? 8 : 10)
        .background {
            // 隔离高频 WS 心跳与 PlaybackStore 读取，避免整条毛玻璃底板随每秒进度推送重求值
            PlaybackBarSyncBridge(
                performanceModeEnabled: performanceModeEnabled,
                onUpdate: { nowPlaying, perf, controlLoading, favoriteLoading in
                    contentModel.update(
                        nowPlaying: nowPlaying,
                        performanceModeEnabled: perf,
                        isPlaybackControlLoading: controlLoading,
                        isFavoriteActionLoading: favoriteLoading
                    )
                }
            )
        }
        .onDisappear {
            contentModel.stop()
        }
    }

    private func activatePlaybackBar() {
        // 注意：仅在点击回调内读取最新 PlaybackStore，不建立 body 依赖；
        // 且不能拿去重冻结后的 contentModel.nowPlaying.receivedAt 判超时。
        guard PlaybackBarActivationPolicy.canExpand(
            hasActiveStoreNowPlaying: playbackStore.hasActiveNowPlaying,
            cachedNowPlayingExists: contentModel.nowPlaying != nil,
            cachedPlaybackState: contentModel.playbackState
        ) else { return }
        isExpanded = true
    }

    private func togglePlayback() {
        Task { @MainActor in
            let outcome = await store.controlPlayback()
            if case .failed(let message) = outcome {
                ToastManager.shared.show(message, style: .info, duration: 2.5)
            }
        }
    }

    private func triggerFavorite() {
        guard playbackStore.hasActiveNowPlaying,
              let active = playbackStore.nowPlaying else {
            return
        }

        let projection = active.favoriteProjection
        if projection.allowsFavoriteAction,
           !store.favoriteActionStore.state.isLoading(matching: active) {
            ToastManager.shared.show("正在收藏「\(active.track)」…", style: .info, duration: 2.0)
        }

        Task { @MainActor in
            let outcome = await store.favoriteActiveNowPlaying()
            switch outcome {
            case .triggered:
                switch store.favoriteActionStore.state {
                case .success(_, let message):
                    ToastManager.shared.show("「\(active.track)」\(message)", style: .success, duration: 3.0)
                    store.favoriteActionStore.clear()
                case .failure(_, let message):
                    ToastManager.shared.show("「\(active.track)」\(message)", style: .error, duration: 3.5)
                    store.favoriteActionStore.clear()
                case .loading, .idle:
                    break
                }
            case .alreadyFavorited:
                ToastManager.shared.show("「\(active.track)」已双端收藏", style: .info, duration: 2.0)
            case .pendingSync:
                ToastManager.shared.show("「\(active.track)」收藏已记录，等待归因", style: .info, duration: 2.0)
            case .unfavoritePendingSync:
                ToastManager.shared.show("「\(active.track)」取消收藏处理中", style: .info, duration: 2.0)
            case .noActiveNowPlaying, .alreadyLoading:
                break
            }
        }
    }
}

enum PlaybackBarActivationPolicy {
    static func canExpand(
        hasActiveStoreNowPlaying: Bool,
        cachedNowPlayingExists: Bool,
        cachedPlaybackState: PlaybackActivityState
    ) -> Bool {
        hasActiveStoreNowPlaying || (cachedNowPlayingExists && !cachedPlaybackState.isInactive)
    }
}

private struct PlaybackBarSyncBridge: View {
    @Environment(PlaybackStore.self) private var playbackStore
    @Environment(FavoriteActionStore.self) private var favoriteActionStore
    let performanceModeEnabled: Bool
    let onUpdate: (NowPlaying?, Bool, Bool, Bool) -> Void

    private var playbackSyncToken: PlaybackProgressSyncToken {
        PlaybackProgressSyncToken(nowPlaying: playbackStore.nowPlaying)
    }

    private var currentFavoriteLoading: Bool {
        guard let nowPlaying = playbackStore.nowPlaying else { return false }
        return favoriteActionStore.state.isLoading(matching: nowPlaying)
    }

    var body: some View {
        Color.clear
            .frame(width: 0, height: 0)
            .allowsHitTesting(false)
            .onAppear {
                onUpdate(
                    playbackStore.nowPlaying,
                    performanceModeEnabled,
                    playbackStore.isPlaybackControlInFlight,
                    currentFavoriteLoading
                )
            }
            .onChange(of: playbackSyncToken) { _, _ in
                onUpdate(
                    playbackStore.nowPlaying,
                    performanceModeEnabled,
                    playbackStore.isPlaybackControlInFlight,
                    currentFavoriteLoading
                )
            }
            .onChange(of: playbackStore.nowPlaying?.favoriteProjection) { _, _ in
                onUpdate(
                    playbackStore.nowPlaying,
                    performanceModeEnabled,
                    playbackStore.isPlaybackControlInFlight,
                    currentFavoriteLoading
                )
            }
            .onChange(of: performanceModeEnabled) { _, newValue in
                onUpdate(
                    playbackStore.nowPlaying,
                    newValue,
                    playbackStore.isPlaybackControlInFlight,
                    currentFavoriteLoading
                )
            }
            .onChange(of: playbackStore.isPlaybackControlInFlight) { _, newValue in
                onUpdate(
                    playbackStore.nowPlaying,
                    performanceModeEnabled,
                    newValue,
                    currentFavoriteLoading
                )
            }
            .onChange(of: favoriteActionStore.state) { _, _ in
                onUpdate(
                    playbackStore.nowPlaying,
                    performanceModeEnabled,
                    playbackStore.isPlaybackControlInFlight,
                    currentFavoriteLoading
                )
            }
    }
}

enum PlaybackBarStyle {
    case regular
    case compact
}

private struct PlaybackBarDisplaySnapshot: Equatable {
    let artist: String
    let album: String?
    let track: String
    let duration: Int?
    let artwork: String?
    let isPaused: Bool
    let favoriteProjection: TrackFavoriteProjection

    init?(nowPlaying: NowPlaying?) {
        guard let nowPlaying else { return nil }
        self.artist = nowPlaying.artist
        self.album = nowPlaying.album
        self.track = nowPlaying.track
        self.duration = nowPlaying.duration
        self.artwork = nowPlaying.artwork
        self.isPaused = nowPlaying.isPaused
        self.favoriteProjection = nowPlaying.favoriteProjection
    }
}

@MainActor
final class PlaybackBarContentModel: ObservableObject {
    @Published private(set) var nowPlaying: NowPlaying?
    @Published private(set) var performanceModeEnabled: Bool = false
    @Published private(set) var playbackState: PlaybackActivityState = .inactive
    @Published private(set) var isPlaybackControlLoading: Bool = false
    @Published private(set) var favoriteStatus: NowPlayingFavoriteStatus = .none
    @Published private(set) var isFavoriteActionLoading: Bool = false

    fileprivate let progressModel = PlaybackBarProgressModel()
    private var lastIdentity: String = ""
    private var lastDisplaySnapshot: PlaybackBarDisplaySnapshot?

    init() {
        // 仅在活动状态切换（active/paused/pausedStale/inactive）时更新低频态，绝不把每秒进度跳变转发给整条毛玻璃底板
        progressModel.onPlaybackStateChange = { [weak self] nextState in
            guard let self, self.playbackState != nextState else { return }
            self.playbackState = nextState
        }
    }

    func update(
        nowPlaying: NowPlaying?,
        performanceModeEnabled: Bool,
        isPlaybackControlLoading: Bool = false,
        isFavoriteActionLoading: Bool = false
    ) {
        if self.performanceModeEnabled != performanceModeEnabled {
            self.performanceModeEnabled = performanceModeEnabled
        }
        if self.isPlaybackControlLoading != isPlaybackControlLoading {
            self.isPlaybackControlLoading = isPlaybackControlLoading
        }
        if self.isFavoriteActionLoading != isFavoriteActionLoading {
            self.isFavoriteActionLoading = isFavoriteActionLoading
        }

        let nextSnapshot = PlaybackBarDisplaySnapshot(nowPlaying: nowPlaying)
        let nextFavoriteStatus = nowPlaying.map { NowPlayingFavoriteStatus(projection: $0.favoriteProjection) } ?? .none
        if self.favoriteStatus != nextFavoriteStatus {
            self.favoriteStatus = nextFavoriteStatus
        }
        if nextSnapshot != lastDisplaySnapshot {
            lastDisplaySnapshot = nextSnapshot
            self.nowPlaying = nowPlaying
        } else if (nowPlaying == nil) != (self.nowPlaying == nil) {
            self.nowPlaying = nowPlaying
        }

        let identity = Self.playbackIdentity(for: nowPlaying)
        defer { lastIdentity = identity }

        guard let nowPlaying else {
            progressModel.stop()
            return
        }

        if identity != lastIdentity {
            progressModel.start(
                position: nowPlaying.position,
                positionMs: nowPlaying.positionMs,
                receivedAt: nowPlaying.receivedAt,
                isPaused: nowPlaying.isPaused
            )
        } else {
            progressModel.sync(
                position: nowPlaying.position,
                positionMs: nowPlaying.positionMs,
                receivedAt: nowPlaying.receivedAt,
                isPaused: nowPlaying.isPaused
            )
        }
    }

    func stop() {
        progressModel.stop()
    }

    static func playbackIdentity(for nowPlaying: NowPlaying?) -> String {
        [
            nowPlaying?.artist ?? "",
            nowPlaying?.album ?? "",
            nowPlaying?.track ?? "",
            String(nowPlaying?.duration ?? 0)
        ].joined(separator: "•")
    }
}

struct PlaybackBarContentView: View {
    @ObservedObject var model: PlaybackBarContentModel
    let style: PlaybackBarStyle
    let onActivate: () -> Void
    var onFavorite: (() -> Void)? = nil
    var onTogglePlayPause: (() -> Void)? = nil

    var body: some View {
        VStack(spacing: style == .compact ? 5 : 6) {
            playbackContent(
                nowPlaying: model.nowPlaying,
                playbackState: model.playbackState
            )
        }
        .padding(.horizontal, style == .compact ? 14 : 18)
        .padding(.vertical, style == .compact ? 8 : 9)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .contentShape(
            RoundedRectangle(
                cornerRadius: style == .compact ? 16 : 18,
                style: .continuous
            )
        )
        .accessibilityElement(children: .contain)
    }

    @ViewBuilder
    private func playbackContent(
        nowPlaying: NowPlaying?,
        playbackState: PlaybackActivityState
    ) -> some View {
        if nowPlaying == nil || playbackState.isInactive {
            inactivePlaybackContent
                .onTapGesture(perform: onActivate)
        } else {
            activePlaybackContent(nowPlaying: nowPlaying, playbackState: playbackState)
        }
    }

    @ViewBuilder
    private func activePlaybackContent(
        nowPlaying: NowPlaying?,
        playbackState: PlaybackActivityState
    ) -> some View {
        HStack(spacing: style == .compact ? 10 : 12) {
            HStack(spacing: style == .compact ? 10 : 12) {
                PlaybackArtworkView(
                    artworkURL: nowPlaying?.artwork,
                    fallbackTitle: nowPlaying?.album ?? nowPlaying?.track,
                    style: style
                )

                VStack(alignment: .leading, spacing: 2) {
                    Text(nowPlaying?.track ?? "未播放")
                        .font(SonicTypography.listPrimary(compact: style == .compact))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(1)

                    Text([nowPlaying?.artist, nowPlaying?.album].compactMap { $0 }.joined(separator: " · "))
                        .font(SonicTypography.metaLabel(compact: style == .compact))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                }
                .frame(maxWidth: .infinity, alignment: .leading)

                if let bannerText = playbackState.bannerText {
                    PlaybackStatusBanner(text: bannerText)
                        .fixedSize(horizontal: true, vertical: false)
                }
            }
            .contentShape(Rectangle())
            .onTapGesture(perform: onActivate)

            if onFavorite != nil || onTogglePlayPause != nil {
                HStack(spacing: style == .compact ? 6 : 8) {
                    if let onFavorite {
                        PlaybackBarFavoriteButton(
                            status: model.favoriteStatus,
                            isLoading: model.isFavoriteActionLoading,
                            style: style,
                            action: onFavorite
                        )
                    }

                    if let onTogglePlayPause {
                        PlaybackBarPlayPauseButton(
                            isPaused: playbackState.isPaused,
                            isLoading: model.isPlaybackControlLoading,
                            style: style,
                            action: onTogglePlayPause
                        )
                    }
                }
            }
        }

        PlaybackBarProgressSection(
            progressModel: model.progressModel,
            duration: nowPlaying?.duration ?? 0
        )
        .contentShape(Rectangle())
        .onTapGesture(perform: onActivate)
    }

    @ViewBuilder
    private var inactivePlaybackContent: some View {
        HStack(spacing: style == .compact ? 10 : 12) {
            PlaybackArtworkView(
                artworkURL: nil,
                fallbackTitle: nil,
                style: style
            )

            VStack(alignment: .leading, spacing: 4) {
                Text("无活动播放")
                    .font(SonicTypography.listPrimary(compact: style == .compact))
                    .foregroundStyle(SonicTheme.textPrimary)
                    .lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .contentShape(Rectangle())
    }
}

private struct PlaybackBarFavoriteButton: View {
    @Environment(\.colorScheme) private var colorScheme
    let status: NowPlayingFavoriteStatus
    let isLoading: Bool
    let style: PlaybackBarStyle
    let action: () -> Void
    @State private var isHovered = false

    private var buttonSize: CGFloat {
        style == .compact ? 28 : 32
    }

    private var isInteractive: Bool {
        status.allowsFavoriteAction && !isLoading
    }

    private var iconName: String {
        switch status {
        case .full:
            return "star.fill"
        case .partial:
            return "star.leadinghalf.filled"
        case .pending, .unfavoritePending:
            return "clock.fill"
        case .none:
            return "star"
        }
    }

    private var iconColor: Color {
        let isDark = colorScheme == .dark
        if isLoading {
            return isDark ? Color.orange : Color(red: 0.82, green: 0.44, blue: 0.04)
        }
        switch status {
        case .none:
            return isHovered ? .primary : .secondary
        case .full:
            return isDark
                ? Color(red: 1.0, green: 0.82, blue: 0.24)
                : Color(red: 0.78, green: 0.52, blue: 0.02)
        case .partial, .pending:
            return isDark ? Color.orange : Color(red: 0.82, green: 0.44, blue: 0.04)
        case .unfavoritePending:
            return .secondary
        }
    }

    private var fillColor: Color {
        let isDark = colorScheme == .dark
        if isLoading {
            return isDark ? Color.orange.opacity(0.16) : Color.orange.opacity(0.14)
        }
        switch status {
        case .full:
            return isDark ? Color.yellow.opacity(0.16) : Color.orange.opacity(0.14)
        case .partial, .pending:
            return isDark ? Color.orange.opacity(0.16) : Color.orange.opacity(0.12)
        case .none, .unfavoritePending:
            return SonicTheme.card.opacity(isHovered && isInteractive ? 0.98 : 0.88)
        }
    }

    private var borderColor: Color {
        let isDark = colorScheme == .dark
        if isLoading {
            return isDark ? Color.orange.opacity(0.42) : Color.orange.opacity(0.36)
        }
        switch status {
        case .full:
            return isDark ? Color.yellow.opacity(0.45) : Color.orange.opacity(0.38)
        case .partial, .pending:
            return isDark ? Color.orange.opacity(0.42) : Color.orange.opacity(0.34)
        case .none, .unfavoritePending:
            return SonicTheme.glassBorder.opacity(isHovered && isInteractive ? 0.95 : 0.72)
        }
    }

    private var accessibilityLabelText: String {
        switch status {
        case .none:
            return "收藏当前曲目"
        case .partial:
            return "补全双平台收藏"
        case .full:
            return "已双端收藏"
        case .pending:
            return "收藏已记录，等待归因"
        case .unfavoritePending:
            return "取消收藏处理中"
        }
    }

    private var helpText: String {
        switch status {
        case .none:
            return "收藏当前曲目（.）"
        case .partial:
            return "已在单平台收藏，点击补全（.）"
        case .full:
            return "已双端收藏"
        case .pending:
            return "收藏已记录，等待归因"
        case .unfavoritePending:
            return "取消收藏处理中"
        }
    }

    var body: some View {
        Button(action: action) {
            Group {
                if isLoading {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(iconColor)
                } else {
                    Image(systemName: iconName)
                        .font(.system(size: style == .compact ? 11 : 12, weight: .semibold))
                        .foregroundStyle(iconColor)
                }
            }
            .frame(width: buttonSize, height: buttonSize)
            .background(
                Circle()
                    .fill(fillColor)
            )
            .overlay(
                Circle()
                    .stroke(borderColor, lineWidth: 1)
            )
            .contentShape(Circle())
        }
        .buttonStyle(PlaybackBarActionButtonStyle())
        .disabled(!isInteractive)
        .onHover { hovering in
            guard isInteractive else {
                if isHovered {
                    isHovered = false
                }
                return
            }
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .accessibilityIdentifier(UIAccessibilityID.playbackBarFavoriteButton)
        .accessibilityLabel(accessibilityLabelText)
        .accessibilityValue(status.badgeTitle ?? "未收藏")
        .help(helpText)
    }
}

private struct PlaybackBarActionButtonStyle: ButtonStyle {
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(isEnabled && configuration.isPressed ? 0.94 : 1.0)
            .opacity(isEnabled && configuration.isPressed ? 0.85 : 1.0)
            .animation(.easeOut(duration: 0.10), value: configuration.isPressed)
    }
}

private struct PlaybackBarPlayPauseButton: View {
    let isPaused: Bool
    let isLoading: Bool
    let style: PlaybackBarStyle
    let action: () -> Void
    @State private var isHovered = false

    private var buttonSize: CGFloat {
        style == .compact ? 28 : 32
    }

    var body: some View {
        Button(action: action) {
            Group {
                if isLoading {
                    ProgressView()
                        .controlSize(.mini)
                } else {
                    Image(systemName: isPaused ? "play.fill" : "pause.fill")
                        .font(.system(size: style == .compact ? 11 : 12, weight: .semibold))
                        .foregroundStyle(.primary)
                        .offset(x: isPaused ? 1 : 0)
                }
            }
            .frame(width: buttonSize, height: buttonSize)
            .background(
                Circle()
                    .fill(SonicTheme.card.opacity(isHovered ? 0.98 : 0.88))
            )
            .overlay(
                Circle()
                    .stroke(SonicTheme.glassBorder.opacity(isHovered ? 0.95 : 0.72), lineWidth: 1)
            )
            .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .disabled(isLoading)
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .accessibilityIdentifier(UIAccessibilityID.playbackBarPlayPauseButton)
        .accessibilityLabel(isPaused ? "继续播放" : "暂停播放")
        .help(isPaused ? "继续播放（空格）" : "暂停播放（空格）")
    }
}

struct PlaybackBarSurface<Content: View>: View {
    let style: PlaybackBarStyle
    let height: CGFloat
    let performanceModeEnabled: Bool
    @ViewBuilder let content: () -> Content
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        let cornerRadius = style == .compact ? 16.0 : 18.0
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        let borderColor: Color = {
            if colorScheme == .dark {
                return Color.white.opacity(performanceModeEnabled ? 0.10 : 0.14)
            }

            return SonicTheme.glassBorder.opacity(performanceModeEnabled ? 0.50 : 0.75)
        }()

        content()
            .frame(height: height)
            .frame(maxWidth: .infinity)
            .modifier(
                MacOSOrFallbackSurfaceModifier(
                    shape: shape,
                    cornerRadius: cornerRadius,
                    borderColor: borderColor,
                    performanceModeEnabled: performanceModeEnabled,
                    colorScheme: colorScheme
                )
            )
    }
}

private struct MacOSOrFallbackSurfaceModifier: ViewModifier {
    let shape: RoundedRectangle
    let cornerRadius: CGFloat
    let borderColor: Color
    let performanceModeEnabled: Bool
    let colorScheme: ColorScheme

    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @Environment(\.colorSchemeContrast) private var colorSchemeContrast

    @ViewBuilder
    func body(content: Content) -> some View {
        let useOpaqueFallback = performanceModeEnabled || reduceTransparency
        let effectiveBorderColor = colorSchemeContrast == .increased ? SonicTheme.highContrastBorder : borderColor
        let borderWidth: CGFloat = colorSchemeContrast == .increased ? 1.2 : 1

        if useOpaqueFallback {
            content
                .clipShape(shape)
                .background {
                    shape
                        .fill(reduceTransparency ? SonicTheme.opaqueCard : SonicTheme.card.opacity(0.92))
                        .shadow(color: Color.black.opacity(0.03), radius: 6, x: 0, y: 2)
                }
                .overlay(shape.stroke(effectiveBorderColor, lineWidth: borderWidth))
        } else {
            #if os(macOS)
            if #available(macOS 26.0, *) {
                content
                    .background(
                        MacHardwareShadowBackdrop(
                            cornerRadius: cornerRadius,
                            radius: 14,
                            yOffset: 5,
                            opacity: 0.16
                        )
                    )
                    .glassEffect(
                        .regular
                            .tint(colorScheme == .dark ? Color.black.opacity(0.24) : Color.white.opacity(0.18))
                            .interactive(),
                        in: .rect(cornerRadius: cornerRadius)
                    )
            } else {
                content
                    .background(
                        MacPlaybackBarBackdropView(
                            cornerRadius: cornerRadius,
                            colorScheme: colorScheme
                        )
                    )
            }
            #else
            content
                .background {
                    PlaybackBackdropBlur()
                        .clipShape(shape)
                        .overlay {
                            shape
                                .fill(colorScheme == .dark ? Color.black.opacity(0.24) : Color.white.opacity(0.08))
                        }
                }
                .overlay(shape.stroke(effectiveBorderColor, lineWidth: borderWidth))
                .clipShape(shape)
                .shadow(color: Color.black.opacity(0.10), radius: 10, x: 0, y: 4)
            #endif
        }
    }
}

#if os(macOS)
private struct MacHardwareShadowBackdrop: NSViewRepresentable {
    let cornerRadius: CGFloat
    let radius: CGFloat
    let yOffset: CGFloat
    let opacity: CGFloat

    func makeNSView(context: Context) -> MacHardwareShadowView {
        let view = MacHardwareShadowView(frame: .zero)
        view.configure(cornerRadius: cornerRadius, radius: radius, yOffset: yOffset, opacity: opacity)
        return view
    }

    func updateNSView(_ nsView: MacHardwareShadowView, context: Context) {
        nsView.configure(cornerRadius: cornerRadius, radius: radius, yOffset: yOffset, opacity: opacity)
    }
}

private final class MacHardwareShadowView: NSView {
    private var cornerRadius: CGFloat = 18
    private var lastShadowBounds: CGRect = .zero
    private var lastShadowCornerRadius: CGFloat = -1

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        layer?.masksToBounds = false
        layer?.backgroundColor = NSColor.clear.cgColor
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override var intrinsicContentSize: NSSize {
        NSSize(width: NSView.noIntrinsicMetric, height: NSView.noIntrinsicMetric)
    }

    override func hitTest(_ point: NSPoint) -> NSView? {
        nil
    }

    func configure(cornerRadius: CGFloat, radius: CGFloat, yOffset: CGFloat, opacity: CGFloat) {
        let needsShadowPath = self.cornerRadius != cornerRadius
        self.cornerRadius = cornerRadius
        layer?.shadowColor = NSColor.black.withAlphaComponent(opacity).cgColor
        layer?.shadowOpacity = 1
        layer?.shadowRadius = radius
        layer?.shadowOffset = CGSize(width: 0, height: -yOffset)
        if needsShadowPath {
            updateShadowPathIfNeeded(force: true)
        }
    }

    override func layout() {
        super.layout()
        updateShadowPathIfNeeded(force: false)
    }

    private func updateShadowPathIfNeeded(force: Bool) {
        guard let layer else { return }
        if bounds.isEmpty {
            if lastShadowBounds != .zero {
                lastShadowBounds = .zero
                layer.shadowPath = nil
            }
            return
        }
        guard force || bounds != lastShadowBounds || cornerRadius != lastShadowCornerRadius else {
            return
        }
        lastShadowBounds = bounds
        lastShadowCornerRadius = cornerRadius
        layer.shadowPath = CGPath(
            roundedRect: bounds,
            cornerWidth: cornerRadius,
            cornerHeight: cornerRadius,
            transform: nil
        )
    }
}

private struct MacPlaybackBarBackdropView: NSViewRepresentable {
    let cornerRadius: CGFloat
    let colorScheme: ColorScheme

    func makeNSView(context: Context) -> MacPlaybackBarBackdropHostView {
        let view = MacPlaybackBarBackdropHostView(frame: .zero)
        view.configure(cornerRadius: cornerRadius, colorScheme: colorScheme)
        return view
    }

    func updateNSView(_ nsView: MacPlaybackBarBackdropHostView, context: Context) {
        nsView.configure(cornerRadius: cornerRadius, colorScheme: colorScheme)
    }
}

private final class MacPlaybackBarBackdropHostView: NSView {
    private let effectView = NSVisualEffectView()
    private let tintOverlayView = NSView()
    private var cornerRadius: CGFloat = 18
    private var colorScheme: ColorScheme = .dark
    private var lastShadowBounds: CGRect = .zero
    private var lastShadowCornerRadius: CGFloat = -1

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        commonInit()
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override var intrinsicContentSize: NSSize {
        NSSize(width: NSView.noIntrinsicMetric, height: NSView.noIntrinsicMetric)
    }

    override func hitTest(_ point: NSPoint) -> NSView? {
        nil
    }

    private func commonInit() {
        wantsLayer = true
        layer?.masksToBounds = false
        layer?.shadowColor = NSColor.black.withAlphaComponent(0.14).cgColor
        layer?.shadowOpacity = 1
        layer?.shadowRadius = 12
        // 向下投影需使用负值 Y 偏移
        layer?.shadowOffset = CGSize(width: 0, height: -4)

        effectView.translatesAutoresizingMaskIntoConstraints = false
        effectView.blendingMode = .withinWindow
        effectView.material = .popover
        effectView.state = .active

        tintOverlayView.translatesAutoresizingMaskIntoConstraints = false
        tintOverlayView.wantsLayer = true
        tintOverlayView.layer?.cornerCurve = .continuous
        tintOverlayView.layer?.masksToBounds = true
        tintOverlayView.layer?.borderWidth = 1

        addSubview(effectView)
        addSubview(tintOverlayView)

        NSLayoutConstraint.activate([
            effectView.leadingAnchor.constraint(equalTo: leadingAnchor),
            effectView.trailingAnchor.constraint(equalTo: trailingAnchor),
            effectView.topAnchor.constraint(equalTo: topAnchor),
            effectView.bottomAnchor.constraint(equalTo: bottomAnchor),

            tintOverlayView.leadingAnchor.constraint(equalTo: leadingAnchor),
            tintOverlayView.trailingAnchor.constraint(equalTo: trailingAnchor),
            tintOverlayView.topAnchor.constraint(equalTo: topAnchor),
            tintOverlayView.bottomAnchor.constraint(equalTo: bottomAnchor)
        ])
    }

    func configure(cornerRadius: CGFloat, colorScheme: ColorScheme) {
        let needsCornerUpdate = self.cornerRadius != cornerRadius
        let needsAppearanceUpdate = self.colorScheme != colorScheme || appearance == nil

        self.cornerRadius = cornerRadius
        self.colorScheme = colorScheme

        let targetAppearanceName: NSAppearance.Name = colorScheme == .dark ? .darkAqua : .aqua
        if appearance?.name != targetAppearanceName {
            appearance = NSAppearance(named: targetAppearanceName)
        }

        if needsCornerUpdate {
            effectView.maskImage = Self.roundedMaskImage(cornerRadius: cornerRadius)
            tintOverlayView.layer?.cornerRadius = cornerRadius
            updateShadowPathIfNeeded(force: true)
        }
        if needsAppearanceUpdate || needsCornerUpdate {
            applyChrome()
        }
    }

    override func viewDidChangeEffectiveAppearance() {
        super.viewDidChangeEffectiveAppearance()
        applyChrome()
    }

    override func layout() {
        super.layout()
        updateShadowPathIfNeeded(force: false)
    }

    private func applyChrome() {
        let isDark = colorScheme == .dark
        if effectView.maskImage == nil {
            effectView.maskImage = Self.roundedMaskImage(cornerRadius: cornerRadius)
        }
        tintOverlayView.layer?.cornerRadius = cornerRadius
        effectiveAppearance.performAsCurrentDrawingAppearance {
            if isDark {
                tintOverlayView.layer?.backgroundColor = NSColor.black.withAlphaComponent(0.18).cgColor
                tintOverlayView.layer?.borderColor = NSColor.white.withAlphaComponent(0.14).cgColor
            } else {
                tintOverlayView.layer?.backgroundColor = NSColor.white.withAlphaComponent(0.32).cgColor
                tintOverlayView.layer?.borderColor = SonicTheme.glassBorderPlatformColor.withAlphaComponent(0.75).cgColor
            }
        }
    }

    private static func roundedMaskImage(cornerRadius: CGFloat) -> NSImage {
        let edge = cornerRadius * 2 + 2
        let size = NSSize(width: edge, height: edge)
        let image = NSImage(size: size, flipped: false) { rect in
            NSColor.black.setFill()
            NSBezierPath(roundedRect: rect, xRadius: cornerRadius, yRadius: cornerRadius).fill()
            return true
        }
        image.capInsets = NSEdgeInsets(top: cornerRadius, left: cornerRadius, bottom: cornerRadius, right: cornerRadius)
        image.resizingMode = .stretch
        return image
    }

    private func updateShadowPathIfNeeded(force: Bool) {
        guard let layer else { return }
        if bounds.isEmpty {
            if lastShadowBounds != .zero {
                lastShadowBounds = .zero
                layer.shadowPath = nil
            }
            return
        }
        guard force || bounds != lastShadowBounds || cornerRadius != lastShadowCornerRadius else {
            return
        }
        lastShadowBounds = bounds
        lastShadowCornerRadius = cornerRadius
        layer.shadowPath = CGPath(
            roundedRect: bounds,
            cornerWidth: cornerRadius,
            cornerHeight: cornerRadius,
            transform: nil
        )
    }
}
#endif

private struct PlaybackBackdropBlur: View {
    var body: some View {
        #if os(macOS)
        Color.clear
        #else
        PlatformPlaybackBlurView()
            .overlay {
                LinearGradient(
                    colors: [
                        Color.white.opacity(0.10),
                        Color.white.opacity(0.03)
                    ],
                    startPoint: .top,
                    endPoint: .bottom
                )
            }
        #endif
    }
}

#if !os(macOS)
private struct PlatformPlaybackBlurView: UIViewRepresentable {
    func makeUIView(context: Context) -> UIVisualEffectView {
        UIVisualEffectView(effect: UIBlurEffect(style: .systemThinMaterial))
    }

    func updateUIView(_ uiView: UIVisualEffectView, context: Context) {
        uiView.effect = UIBlurEffect(style: .systemThinMaterial)
    }
}
#endif

struct PlaybackArtworkView: View {
    let artworkURL: String?
    var fallbackTitle: String? = nil
    var style: PlaybackBarStyle = .regular

    private var size: CGFloat {
        switch style {
        case .regular:
            return 48
        case .compact:
            return 42
        }
    }

    var body: some View {
        ArtworkSquareView(
            artworkURL: artworkURL,
            fallbackTitle: fallbackTitle,
            size: size,
            cornerRadius: style == .compact ? 9 : 10,
            style: .subtle
        )
    }
}

struct ArtworkSquareView: View, Equatable {
    enum SurfaceStyle: Equatable {
        case subtle
        case vivid
    }

    let artworkURL: String?
    let fallbackTitle: String?
    let size: CGFloat
    let cornerRadius: CGFloat
    var style: SurfaceStyle = .vivid

    static func == (lhs: ArtworkSquareView, rhs: ArtworkSquareView) -> Bool {
        lhs.artworkURL == rhs.artworkURL &&
        lhs.fallbackTitle == rhs.fallbackTitle &&
        lhs.size == rhs.size &&
        lhs.cornerRadius == rhs.cornerRadius &&
        lhs.style == rhs.style
    }

    private var resolvedRequest: ImageRequest? {
        guard let artworkURL, let url = URL(string: artworkURL) else {
            return nil
        }
        return ImageRequest(
            url: url,
            processors: [
                ImageProcessors.Resize(
                    size: CGSize(width: size, height: size),
                    unit: .points,
                    contentMode: .aspectFill,
                    crop: true
                )
            ]
        )
    }

    var body: some View {
        Group {
            if let resolvedRequest {
                LazyImage(request: resolvedRequest) { state in
                    if let image = state.image {
                        image
                            .resizable()
                            .scaledToFill()
                    } else {
                        placeholder
                    }
                }
                .onDisappear(.cancel)
            } else {
                placeholder
            }
        }
        .frame(width: size, height: size)
        .clipShape(RoundedRectangle(cornerRadius: cornerRadius))
    }

    private var placeholder: some View {
        RoundedRectangle(cornerRadius: cornerRadius)
            .fill(placeholderGradient)
            .overlay {
                if let initial = fallbackTitle?.sonicArtworkInitial {
                    Text(initial)
                        .font(.system(size: max(size * 0.32, 14), weight: .bold, design: .rounded))
                        .foregroundStyle(.white.opacity(0.82))
                } else {
                    Image(systemName: "music.note")
                        .font(.system(size: max(size * 0.34, 14), weight: .semibold))
                        .foregroundStyle(.white.opacity(0.68))
                }
            }
    }

    private var placeholderGradient: LinearGradient {
        switch style {
        case .subtle:
            return LinearGradient(
                colors: [Color.primary.opacity(0.15), Color.primary.opacity(0.06)],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
        case .vivid:
            return LinearGradient(
                colors: [
                    SonicTheme.amberAccent.opacity(0.42),
                    SonicTheme.dynamicColor(
                        light: .sonicRGBA(0.86, 0.80, 0.70, 0.65),
                        dark: .sonicRGBA(0.16, 0.14, 0.12, 0.92)
                    )
                ],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
        }
    }
}

private extension String {
    var sonicArtworkInitial: String? {
        trimmingCharacters(in: .whitespacesAndNewlines).first.map { String($0).uppercased() }
    }

}

struct PlayerControlsView: View {
    let isPlaying: Bool

    var body: some View {
        EmptyView()
    }
}

struct ControlButton: View {
    let symbol: String
    var size: CGFloat = 14
    var isPrimary: Bool = false
    @State private var isHovered = false

    var body: some View {
        Button(action: {}) {
            Image(systemName: symbol)
                .font(.system(size: size, weight: .semibold))
                .frame(width: 32, height: 32)
                .background(backgroundShape)
        }
        .buttonStyle(.plain)
        .buttonStyle(PressableButtonStyle())
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
    }

    private var backgroundShape: some View {
        RoundedRectangle(cornerRadius: 10)
            .fill(
                isPrimary
                ? AnyShapeStyle(
                    LinearGradient(
                        colors: [
                            Color.accentColor.opacity(isHovered ? 0.45 : 0.35),
                            Color.accentColor.opacity(isHovered ? 0.25 : 0.18)
                        ],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    )
                )
                : AnyShapeStyle(Color.primary.opacity(isHovered ? 0.08 : 0.04))
            )
    }
}

private struct PlaybackBarProgressSection: View {
    @ObservedObject var progressModel: PlaybackBarProgressModel
    let duration: Int

    private var progressValue: Double {
        guard duration > 0 else { return 0 }
        return min(max(progressModel.currentTime / Double(duration), 0), 1)
    }

    var body: some View {
        HStack(spacing: 10) {
            Text(formatTime(progressModel.currentTime))
                .font(.caption2.monospacedDigit())
                .foregroundStyle(.secondary)
                .frame(width: 36, alignment: .leading)

            ProgressBarView(progress: progressValue)
                .frame(maxWidth: .infinity)

            Text(formatTime(Double(duration)))
                .font(.caption2.monospacedDigit())
                .foregroundStyle(.secondary)
                .frame(width: 36, alignment: .trailing)
        }
    }

    private func formatTime(_ seconds: Double) -> String {
        let totalSeconds = max(Int(seconds.rounded(.down)), 0)
        let minutes = totalSeconds / 60
        let remainingSeconds = totalSeconds % 60
        return String(format: "%d:%02d", minutes, remainingSeconds)
    }
}

struct ProgressBarView: View {
    let progress: Double

    var body: some View {
        Capsule()
            .fill(SonicTheme.progressTrack)
            .overlay {
                Capsule()
                    .fill(SonicTheme.progressFill)
                    .scaleEffect(x: max(0.02, min(progress, 1.0)), y: 1, anchor: .leading)
            }
            .clipShape(Capsule())
            .frame(height: 6)
    }
}

@MainActor
fileprivate final class PlaybackBarProgressModel: ObservableObject {
    @Published var currentTime: TimeInterval = 0
    @Published var playbackState: PlaybackActivityState = .inactive
    var onPlaybackStateChange: ((PlaybackActivityState) -> Void)?

    nonisolated(unsafe) private var timer: Timer?
    private var anchorDate: Date?
    private var anchorTime: TimeInterval = 0
    private var lastSyncDate: Date?

    deinit {
        timer?.invalidate()
    }

    func start(position: Int?, positionMs: Int?, receivedAt: Date = Date(), isPaused: Bool = false) {
        stop()
        let startTime = resolvedTime(position: position, positionMs: positionMs)
        anchorTime = startTime
        anchorDate = Date()
        lastSyncDate = receivedAt
        let nextState = isPaused ? .paused : activityState(for: receivedAt)
        updatePlaybackState(nextState)
        currentTime = startTime

        guard nextState != .paused else { return }
        timer = Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self] _ in
            Task { @MainActor in
                self?.tick()
            }
        }
        timer?.tolerance = 0.15
    }

    func stop() {
        invalidateTimer()
        anchorDate = nil
        lastSyncDate = nil
        updatePlaybackState(.inactive)
        if currentTime != 0 {
            currentTime = 0
        }
    }

    func sync(position: Int?, positionMs: Int?, receivedAt: Date = Date(), isPaused: Bool = false) {
        lastSyncDate = receivedAt
        if playbackState == .paused && isPaused {
            let incoming = resolvedTime(position: position, positionMs: positionMs)
            anchorTime = incoming
            anchorDate = Date()
            if currentTime != incoming {
                currentTime = incoming
            }
            return
        }
        if timer == nil || playbackState.isInactive {
            start(position: position, positionMs: positionMs, receivedAt: receivedAt, isPaused: isPaused)
            return
        }

        let prevState = playbackState
        let nextState = isPaused ? .paused : activityState(for: receivedAt)
        updatePlaybackState(nextState)
        let incoming = resolvedTime(position: position, positionMs: positionMs)
        let now = Date()
        if nextState == .paused {
            invalidateTimer()
            anchorTime = incoming
            anchorDate = now
            currentTime = incoming
            return
        }
        let expectedTime: TimeInterval
        if let anchorDate, prevState == .active {
            expectedTime = anchorTime + now.timeIntervalSince(anchorDate)
        } else {
            expectedTime = currentTime
        }
        if prevState != nextState || abs(incoming - expectedTime) > 0.6 {
            anchorTime = incoming
            anchorDate = now
            currentTime = incoming
        }
    }

    private func tick() {
        if playbackState == .paused {
            return
        }
        guard let anchorDate, let lastSyncDate else { return }
        let now = Date()
        let silence = now.timeIntervalSince(lastSyncDate)
        if silence >= NowPlaying.inactiveTimeout {
            stop()
            return
        }
        if silence >= NowPlaying.pauseStaleTimeout {
            if playbackState != .pausedStale {
                let frozen = anchorTime + now.timeIntervalSince(anchorDate)
                self.anchorTime = frozen
                self.anchorDate = now
                currentTime = frozen
                updatePlaybackState(.pausedStale)
            }
            return
        }
        let prevState = playbackState
        updatePlaybackState(.active)
        if prevState != .active {
            self.anchorTime = currentTime
            self.anchorDate = now
            return
        }
        let nextTime = anchorTime + now.timeIntervalSince(anchorDate)
        // 仅在整秒切换时更新，将进度区刷新降至 1Hz
        if Int(nextTime.rounded(.down)) != Int(currentTime.rounded(.down)) {
            currentTime = nextTime
        }
    }

    private func updatePlaybackState(_ nextState: PlaybackActivityState) {
        guard playbackState != nextState else { return }
        playbackState = nextState
        onPlaybackStateChange?(nextState)
    }

    private func invalidateTimer() {
        timer?.invalidate()
        timer = nil
    }

    private func resolvedTime(position: Int?, positionMs: Int?) -> TimeInterval {
        if let positionMs {
            return TimeInterval(positionMs) / 1000
        }
        return TimeInterval(position ?? 0)
    }

    private func activityState(for receivedAt: Date) -> PlaybackActivityState {
        let silence = Date().timeIntervalSince(receivedAt)
        if silence >= NowPlaying.inactiveTimeout {
            return .inactive
        }
        if silence >= NowPlaying.pauseStaleTimeout {
            return .pausedStale
        }
        return .active
    }
}
