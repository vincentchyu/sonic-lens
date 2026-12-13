import SwiftUI
#if os(macOS)
import AppKit
#endif

enum SonicTheme {
    // MARK: - Core Palette
    static let background = dynamicColor(
        light: .sonicRGBA(0.96, 0.97, 0.99, 1),
        dark: .sonicRGBA(0.05, 0.06, 0.08, 1)
    )

    static let cardPlatformColor = PlatformColor.sonicDynamic(
        light: .sonicWhite(1.0, alpha: 0.8),
        dark: .sonicWhite(0.1, alpha: 0.7)
    )

    static let glassBorderPlatformColor = PlatformColor.sonicDynamic(
        light: .sonicWhite(1.0, alpha: 0.6),
        dark: .sonicWhite(1.0, alpha: 0.12)
    )

    static let card = Color(platformColor: cardPlatformColor)

    static let glassBorder = Color(platformColor: glassBorderPlatformColor)

    static let textPrimary = dynamicColor(
        light: .sonicRGBA(0.1, 0.12, 0.18, 1),
        dark: .sonicRGBA(0.94, 0.95, 0.98, 1)
    )

    static let textSecondary = dynamicColor(
        light: .sonicRGBA(0.4, 0.45, 0.55, 1),
        dark: .sonicRGBA(0.67, 0.71, 0.79, 1)
    )

    // 渐变色定义，用于 Ambient 背景和图标
    static let accentGradient = LinearGradient(
        colors: [Color.accentColor, Color.accentColor.opacity(0.7)],
        startPoint: .topLeading,
        endPoint: .bottomTrailing
    )

    static let primary = Color.accentColor
    static let accent = Color.accentColor // 别名兼容
    static let lyricsAccent = Color.accentColor // 别名兼容
    static let secondaryAccent = Color.blue

    static let progressTrack = dynamicColor(
        light: .sonicWhite(0, alpha: 0.1),
        dark: .sonicWhite(1, alpha: 0.1)
    )

    static let progressFill = accentGradient

    // MARK: - Helpers
    static func dynamicColor(light: PlatformColor, dark: PlatformColor) -> Color {
        Color(platformColor: .sonicDynamic(light: light, dark: dark))
    }
}

enum SonicTypography {
    static let desktopContentMaxWidth: CGFloat = 960
    static let desktopReadingMaxWidth: CGFloat = 720

    static func heroTitle(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 22 : 26, weight: .bold)
        #else
        return .system(size: compact ? 22 : 26, weight: .bold)
        #endif
    }

    static func heroSubtitle(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 15 : 16, weight: .medium)
        #else
        return .system(size: compact ? 15 : 16, weight: .medium)
        #endif
    }

    static func sectionTitle(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 16 : 18, weight: .semibold)
        #else
        return .system(size: compact ? 17 : 18, weight: .semibold)
        #endif
    }

    static func cardTitle(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 14 : 15, weight: .semibold)
        #else
        return .system(size: compact ? 15 : 16, weight: .semibold)
        #endif
    }

    static func readingBody(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 14 : 14.5, weight: .regular)
        #else
        return .system(size: compact ? 15 : 15.5, weight: .regular)
        #endif
    }

    static func readingLineSpacing(compact: Bool = false) -> CGFloat {
        compact ? 5.5 : 7
    }

    static func listPrimary(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 13.5 : 14, weight: .medium)
        #else
        return .system(size: compact ? 15 : 15, weight: .medium)
        #endif
    }

    static func listSecondary(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 12.5 : 13, weight: .regular)
        #else
        return .system(size: compact ? 13 : 14, weight: .regular)
        #endif
    }

    static func metaValue(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 12 : 13, weight: .medium)
        #else
        return .system(size: compact ? 12.5 : 13, weight: .medium)
        #endif
    }

    static func metaLabel(compact: Bool = false) -> Font {
        #if os(macOS)
        return .system(size: compact ? 11.5 : 12, weight: .medium)
        #else
        return .system(size: compact ? 11.5 : 12, weight: .medium)
        #endif
    }

    static func monoMeta(compact: Bool = false) -> Font {
        .system(size: compact ? 11.5 : 12, weight: .regular, design: .monospaced)
    }
}

struct GlassPanel<Content: View>: View {
    let cornerRadius: CGFloat
    let padding: CGFloat
    let clipsContent: Bool
    let content: Content
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @Environment(\.colorScheme) private var colorScheme

    init(
        cornerRadius: CGFloat = 16,
        padding: CGFloat = 16,
        clipsContent: Bool = false,
        @ViewBuilder content: () -> Content
    ) {
        self.cornerRadius = cornerRadius
        self.padding = padding
        self.clipsContent = clipsContent
        self.content = content()
    }

    var body: some View {
        let simplified = performanceModeEnabled
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)

        #if os(macOS)
        Group {
            if clipsContent {
                content
                    .padding(padding)
                    .clipShape(shape)
            } else {
                content
                    .padding(padding)
            }
        }
        .background {
            // macOS 上将填充、描边与解析 shadowPath 收口至单层原生 CALayer，避免滚动期间反复触发 SwiftUI 离屏阴影合成
            MacGlassPanelBackdrop(
                cornerRadius: cornerRadius,
                simplified: simplified,
                colorScheme: colorScheme
            )
        }
        #else
        Group {
            if clipsContent {
                content
                    .padding(padding)
                    .clipShape(shape)
            } else {
                content
                    .padding(padding)
            }
        }
        .background {
            // 阴影挂在纯圆角背景形状上，走硬件解析阴影，避免复杂内容离屏栅格化
            shape
                .fill(SonicTheme.card)
                .shadow(
                    color: Color.black.opacity(simplified ? 0.04 : 0.06),
                    radius: simplified ? 6 : 10,
                    x: 0,
                    y: simplified ? 3 : 5
                )
        }
        .overlay {
            shape
                .stroke(SonicTheme.glassBorder, lineWidth: 1)
        }
        #endif
    }
}

#if os(macOS)
struct MacGlassPanelBackdrop: NSViewRepresentable {
    let cornerRadius: CGFloat
    let simplified: Bool
    let colorScheme: ColorScheme

    func makeNSView(context: Context) -> MacGlassPanelBackdropView {
        let view = MacGlassPanelBackdropView(frame: .zero)
        view.configure(cornerRadius: cornerRadius, simplified: simplified, colorScheme: colorScheme)
        return view
    }

    func updateNSView(_ nsView: MacGlassPanelBackdropView, context: Context) {
        nsView.configure(cornerRadius: cornerRadius, simplified: simplified, colorScheme: colorScheme)
    }
}

final class MacGlassPanelBackdropView: NSView {
    private var cornerRadius: CGFloat = 16
    private var simplified: Bool = false
    private var colorScheme: ColorScheme = .dark
    private var lastShadowBounds: CGRect = .zero
    private var lastShadowCornerRadius: CGFloat = -1

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        layer?.masksToBounds = false
        layer?.cornerCurve = .continuous
        layer?.borderWidth = 1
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

    func configure(cornerRadius: CGFloat, simplified: Bool, colorScheme: ColorScheme) {
        let needsAppearanceSync = self.simplified != simplified || self.colorScheme != colorScheme || self.appearance == nil
        let needsGeometrySync = self.cornerRadius != cornerRadius

        self.cornerRadius = cornerRadius
        self.simplified = simplified
        self.colorScheme = colorScheme

        let targetAppearanceName: NSAppearance.Name = colorScheme == .dark ? .darkAqua : .aqua
        if appearance?.name != targetAppearanceName {
            appearance = NSAppearance(named: targetAppearanceName)
        }

        if needsGeometrySync {
            layer?.cornerRadius = cornerRadius
            updateShadowPathIfNeeded(force: true)
        }
        if needsAppearanceSync || needsGeometrySync {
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
        guard let layer else { return }
        effectiveAppearance.performAsCurrentDrawingAppearance {
            layer.backgroundColor = SonicTheme.cardPlatformColor.cgColor
            layer.borderColor = SonicTheme.glassBorderPlatformColor.cgColor
            layer.shadowColor = NSColor.black.withAlphaComponent(simplified ? 0.04 : 0.06).cgColor
        }
        layer.cornerRadius = cornerRadius
        layer.shadowOpacity = 1
        layer.shadowRadius = simplified ? 6 : 10
        // AppKit 默认非翻转坐标系中，负 Y 偏移表示向下投射阴影
        layer.shadowOffset = CGSize(width: 0, height: simplified ? -3 : -5)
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

struct AmbientBackgroundView: View {
    let gradient: LinearGradient
    let orbs: [AmbientOrb]
    var renderingStyle: AmbientBackgroundRenderingStyle = .standard
    var ignoresSafeArea: Bool = true

    @State private var animate = false
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    var body: some View {
        let simplified = performanceModeEnabled || renderingStyle != .standard
        let animated = !performanceModeEnabled && renderingStyle == .standard
        let visibleOrbs = renderingStyle == .standard ? Array(orbs.prefix(2)) : Array(orbs.prefix(1))

        Group {
            if simplified {
                // 静态背景统一烘焙为不透明纹理，避免长滚动期间每帧重复着色径向渐变
                backgroundContent(simplified: true, animated: false, visibleOrbs: visibleOrbs)
                    .drawingGroup(opaque: true)
            } else {
                backgroundContent(simplified: false, animated: animated, visibleOrbs: visibleOrbs)
            }
        }
        .modifier(ConditionalIgnoresSafeAreaModifier(enabled: ignoresSafeArea))
        .onAppear { animate = animated }
    }

    @ViewBuilder
    private func backgroundContent(
        simplified: Bool,
        animated: Bool,
        visibleOrbs: [AmbientOrb]
    ) -> some View {
        ZStack {
            gradient
                .overlay {
                    if !visibleOrbs.isEmpty {
                        // 使用稳定序号作为身份，避免每次重求值因 UUID 变化销毁重建光斑
                        ForEach(Array(visibleOrbs.enumerated()), id: \.offset) { _, orb in
                            if simplified {
                                let diameter = orb.size * 0.96
                                Circle()
                                    .fill(
                                        RadialGradient(
                                            colors: [
                                                orb.color.opacity(orb.opacity * 0.62),
                                                orb.color.opacity(orb.opacity * 0.22),
                                                .clear
                                            ],
                                            center: .center,
                                            startRadius: 0,
                                            endRadius: diameter * 0.5
                                        )
                                    )
                                    .frame(width: diameter, height: diameter)
                                    .offset(orb.offsetFrom)
                            } else {
                                Circle()
                                    .fill(orb.color)
                                    .frame(width: orb.size * 0.92, height: orb.size * 0.92)
                                    .blur(radius: orb.blur * 0.72)
                                    .opacity(orb.opacity * 0.82)
                                    .offset(animated && animate ? orb.offsetTo : orb.offsetFrom)
                                    .animation(
                                        animated
                                        ? .easeInOut(duration: orb.duration).repeatForever(autoreverses: true)
                                        : nil,
                                        value: animate
                                    )
                            }
                        }
                    }
                }
        }
        .frame(minWidth: 0, maxWidth: .infinity, minHeight: 0, maxHeight: .infinity)
        .clipped()
    }
}

enum AmbientBackgroundRenderingStyle {
    case standard
    case compact
    case staticHome
}

private struct ConditionalIgnoresSafeAreaModifier: ViewModifier {
    let enabled: Bool

    func body(content: Content) -> some View {
        if enabled {
            content.ignoresSafeArea()
        } else {
            content
        }
    }
}

struct AmbientOrb: Identifiable {
    let id = UUID()
    let color: Color
    let size: CGFloat
    let blur: CGFloat
    let opacity: Double
    let offsetFrom: CGSize
    let offsetTo: CGSize
    let duration: Double
}

@MainActor
private final class WidthDebounceController {
    var task: Task<Void, Never>?
    var lastCommittedWidth: CGFloat = 0

    func cancel() {
        task?.cancel()
        task = nil
    }
}

private struct DebouncedWidthModifier: ViewModifier {
    let delayMs: UInt64
    let threshold: CGFloat
    let onChange: @MainActor (CGFloat, Bool) -> Void

    @State private var controller = WidthDebounceController()

    func body(content: Content) -> some View {
        content
            .background {
                GeometryReader { proxy in
                    Color.clear
                        .onAppear {
                            let width = proxy.size.width
                            guard width > 0 else { return }
                            if controller.lastCommittedWidth == 0 || abs(width - controller.lastCommittedWidth) >= threshold {
                                controller.lastCommittedWidth = width
                                onChange(width, true)
                            }
                        }
                        .onChange(of: proxy.size.width) { _, newWidth in
                            guard newWidth > 0 else { return }
                            if controller.lastCommittedWidth == 0 {
                                controller.cancel()
                                controller.lastCommittedWidth = newWidth
                                onChange(newWidth, true)
                                return
                            }
                            guard abs(newWidth - controller.lastCommittedWidth) >= threshold else { return }
                            controller.cancel()
                            if newWidth < controller.lastCommittedWidth {
                                // 窗口或分栏变窄时立即提交新宽度，防止旧宽屏列宽在缩窗瞬间撑爆或裁切视口
                                controller.lastCommittedWidth = newWidth
                                onChange(newWidth, false)
                                return
                            }
                            controller.task = Task { @MainActor in
                                do {
                                    try await Task.sleep(nanoseconds: delayMs * 1_000_000)
                                } catch {
                                    return
                                }
                                guard !Task.isCancelled else { return }
                                guard abs(newWidth - controller.lastCommittedWidth) >= threshold else { return }
                                controller.lastCommittedWidth = newWidth
                                onChange(newWidth, false)
                            }
                        }
                        .onDisappear {
                            controller.cancel()
                        }
                }
            }
    }
}

extension View {
    /// 防抖监听容器宽度变化，避免侧边栏或窗口缩放动画期间每帧触发外层重排
    func measureDebouncedWidth(
        delayMs: UInt64 = 120,
        threshold: CGFloat = 4,
        onChange: @escaping @MainActor (CGFloat, Bool) -> Void
    ) -> some View {
        modifier(DebouncedWidthModifier(delayMs: delayMs, threshold: threshold, onChange: onChange))
    }

    /// 强制垂直 ScrollView 内容总宽度严格锁定在当前视口宽度内，避免横向撑爆
    /// （保留空实现以兼容旧调用位；实际视口锁定请使用 `ViewportScrollView`）
    func fitScrollViewportWidth(alignment: Alignment = .topLeading) -> some View {
        self.frame(maxWidth: .infinity, alignment: alignment)
    }
}

/// 视口宽度严格锁定的垂直滚动容器：
/// - 外层 `GeometryReader` 彻底阻断内部网格、表格或分栏的最小宽度向上穿透撑破 `NavigationSplitView` 与窗口；
/// - 将每帧实时 `viewportWidth` 注入内容层并锁定宽度，确保拉宽全屏利用空间、缩窄瞬间收敛不右偏。
struct ViewportScrollView<Content: View>: View {
    private let alignment: Alignment
    private let content: (CGFloat) -> Content

    init(
        alignment: Alignment = .topLeading,
        @ViewBuilder content: @escaping (CGFloat) -> Content
    ) {
        self.alignment = alignment
        self.content = content
    }

    var body: some View {
        GeometryReader { proxy in
            let viewportWidth = max(proxy.size.width, 0)
            ScrollView {
                content(viewportWidth)
                    .frame(width: viewportWidth, alignment: alignment)
            }
            .frame(width: viewportWidth, height: max(proxy.size.height, 0))
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}
