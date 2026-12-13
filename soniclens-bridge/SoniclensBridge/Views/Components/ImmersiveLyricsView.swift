import SwiftUI
import CoreText
#if os(macOS)
import AppKit
#else
import UIKit
#endif

// MARK: - OS 26+ Liquid Glass 渐进增强修饰器

private struct SonicLiquidGlassCapsuleModifier: ViewModifier {
    let tint: Color?
    let isActive: Bool
    let performanceModeEnabled: Bool

    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @Environment(\.colorSchemeContrast) private var colorSchemeContrast

    func body(content: Content) -> some View {
        let useOpaqueFallback = performanceModeEnabled || reduceTransparency
        let borderOpacity = colorSchemeContrast == .increased ? 0.38 : (isActive ? 0.28 : 0.16)

        if !useOpaqueFallback, #available(macOS 26.0, iOS 26.0, *) {
            if let tint {
                content.glassEffect(
                    .regular.tint(tint.opacity(isActive ? 0.42 : 0.22)).interactive(),
                    in: .capsule
                )
            } else {
                content.glassEffect(.regular.interactive(), in: .capsule)
            }
        } else {
            content
                .background {
                    if useOpaqueFallback {
                        Capsule()
                            .fill(isActive ? (tint ?? Color.blue).opacity(0.32) : SonicTheme.opaqueCard)
                    } else if let tint, isActive {
                        Capsule()
                            .fill(tint.opacity(0.28))
                            .background(.ultraThinMaterial, in: Capsule())
                    } else {
                        Capsule()
                            .fill(.ultraThinMaterial)
                    }
                }
                .overlay(
                    Capsule()
                        .stroke(.white.opacity(borderOpacity), lineWidth: colorSchemeContrast == .increased ? 1.2 : 1)
                )
        }
    }
}

private struct SonicLiquidGlassRoundedRectModifier: ViewModifier {
    let cornerRadius: CGFloat
    let tint: Color?
    let isActive: Bool
    let performanceModeEnabled: Bool

    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @Environment(\.colorSchemeContrast) private var colorSchemeContrast

    func body(content: Content) -> some View {
        let useOpaqueFallback = performanceModeEnabled || reduceTransparency
        let borderOpacity = colorSchemeContrast == .increased ? 0.36 : (isActive ? 0.26 : 0.14)
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)

        if !useOpaqueFallback, #available(macOS 26.0, iOS 26.0, *) {
            if let tint {
                content.glassEffect(
                    .regular.tint(tint.opacity(isActive ? 0.40 : 0.20)).interactive(),
                    in: .rect(cornerRadius: cornerRadius)
                )
            } else {
                content.glassEffect(.regular.interactive(), in: .rect(cornerRadius: cornerRadius))
            }
        } else {
            content
                .background {
                    if useOpaqueFallback {
                        shape.fill(isActive ? (tint ?? Color.blue).opacity(0.28) : SonicTheme.opaqueCard)
                    } else if let tint, isActive {
                        shape
                            .fill(tint.opacity(0.28))
                            .background(.ultraThinMaterial, in: shape)
                    } else {
                        shape.fill(.ultraThinMaterial)
                    }
                }
                .overlay(
                    shape.stroke(.white.opacity(borderOpacity), lineWidth: colorSchemeContrast == .increased ? 1.2 : 1)
                )
        }
    }
}

extension View {
    /// 胶囊形 Liquid Glass 控件样式：OS 26+ 使用原生 `.glassEffect`，旧版本、性能模式或系统降低透明度时自动回退。
    func sonicLiquidGlassCapsule(
        tint: Color? = nil,
        isActive: Bool = false,
        performanceModeEnabled: Bool = false
    ) -> some View {
        modifier(
            SonicLiquidGlassCapsuleModifier(
                tint: tint,
                isActive: isActive,
                performanceModeEnabled: performanceModeEnabled
            )
        )
    }

    /// 圆角矩形 Liquid Glass 控件样式：OS 26+ 使用原生 `.glassEffect`，旧版本、性能模式或系统降低透明度时自动回退。
    func sonicLiquidGlassRoundedRect(
        cornerRadius: CGFloat = 12,
        tint: Color? = nil,
        isActive: Bool = false,
        performanceModeEnabled: Bool = false
    ) -> some View {
        modifier(
            SonicLiquidGlassRoundedRectModifier(
                cornerRadius: cornerRadius,
                tint: tint,
                isActive: isActive,
                performanceModeEnabled: performanceModeEnabled
            )
        )
    }
}

// MARK: - 歌词呈现样式预设

enum LyricsPresentationStyle {
    case immersiveMain
    case immersiveTheater
    case immersivePhone
    case sideCompanion

    var activeFontSize: CGFloat {
        switch self {
        case .immersiveMain: return 32
        case .immersiveTheater: return 36
        case .immersivePhone: return 28
        case .sideCompanion: return 20
        }
    }

    var inactiveFontSize: CGFloat {
        switch self {
        case .immersiveMain: return 25
        case .immersiveTheater: return 27
        case .immersivePhone: return 22
        case .sideCompanion: return 15
        }
    }

    var activeSecondaryFontSize: CGFloat {
        switch self {
        case .immersiveMain: return 18
        case .immersiveTheater: return 20
        case .immersivePhone: return 16
        case .sideCompanion: return 13
        }
    }

    var inactiveSecondaryFontSize: CGFloat {
        switch self {
        case .immersiveMain: return 15
        case .immersiveTheater: return 16
        case .immersivePhone: return 14
        case .sideCompanion: return 12
        }
    }

    var lineSpacing: CGFloat {
        switch self {
        case .immersiveMain: return 18
        case .immersiveTheater: return 22
        case .immersivePhone: return 14
        case .sideCompanion: return 10
        }
    }

    var inactiveScaleRatio: CGFloat {
        inactiveFontSize / activeFontSize
    }

    var secondarySpacing: CGFloat {
        switch self {
        case .immersiveMain: return 6
        case .immersiveTheater: return 7
        case .immersivePhone: return 5
        case .sideCompanion: return 3
        }
    }

    var horizontalPadding: CGFloat {
        switch self {
        case .immersiveMain: return 18
        case .immersiveTheater: return 20
        case .immersivePhone: return 14
        case .sideCompanion: return 8
        }
    }

    var focusAnchor: UnitPoint {
        switch self {
        case .immersiveMain: return UnitPoint(x: 0.5, y: 0.28)
        case .immersiveTheater: return UnitPoint(x: 0.5, y: 0.32)
        case .immersivePhone: return UnitPoint(x: 0.5, y: 0.26)
        case .sideCompanion: return UnitPoint(x: 0.5, y: 0.30)
        }
    }

    var maxBlurRadius: CGFloat {
        switch self {
        case .immersiveMain: return 1.35
        case .immersiveTheater: return 1.45
        case .immersivePhone: return 1.25
        case .sideCompanion: return 0
        }
    }

    var interludeDotSize: CGFloat {
        switch self {
        case .immersiveMain: return 10
        case .immersiveTheater: return 11
        case .immersivePhone: return 9
        case .sideCompanion: return 7
        }
    }

    var defaultViewportFallback: CGFloat {
        switch self {
        case .immersiveMain: return 520
        case .immersiveTheater: return 620
        case .immersivePhone: return 420
        case .sideCompanion: return 340
        }
    }
}

// MARK: - 统一 OS 26/27 风格正在播放歌词面板

struct NowPlayingLyricsPanel: View {
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled

    let lines: [LyricLine]
    let currentLineID: UUID?
    let highlightedIndex: Int?
    @Binding var followMode: Bool
    var style: LyricsPresentationStyle = .immersiveMain
    var timelineAnchor: LyricTimelineAnchor = .inactive
    var isLoading: Bool = false
    var scrollRequestToken: Int = 0
    var scrollEnabled: Bool = true
    var viewportHeight: CGFloat? = nil
    var bottomContentInset: CGFloat = 24
    /// 当视图保活处于隐藏态时设为 false，可立即暂停扫光与滚动唤醒，切回瞬间自动重对齐
    var isActiveVisibility: Bool = true
    /// 仅用于离屏快照测试，确定性指定当前行扫光进度 (0...1)
    var staticSweepProgress: Double? = nil
    /// 仅用于离屏快照测试，确定性展示间奏三点呼吸进度 (0...1)
    var previewInterludeProgress: Double? = nil
    var onUserScroll: (() -> Void)? = nil

    @State private var didNotifyUserScroll = false
    @State private var suppressFollowAnimation = true
    @State private var hoveredLineID: UUID?
    @State private var lastScrolledLineID: UUID?

    private var hasTimedLyrics: Bool {
        lines.contains { $0.time != nil }
    }

    private var firstTimedLyricTime: TimeInterval? {
        lines.first(where: { $0.time != nil })?.time
    }

    private var effectiveBottomPadding: CGFloat {
        let baseViewport = viewportHeight ?? style.defaultViewportFallback
        if hasTimedLyrics {
            // 底部留白需大于焦点锚点下方剩余可视区（1 - 0.28 = 0.72），避免尾部歌词撞底后二次修正滚动
            return max(baseViewport * 0.72, bottomContentInset)
        }
        return max(32, bottomContentInset)
    }

    private var effectiveTopPadding: CGFloat {
        hasTimedLyrics ? 34 : 20
    }

    private var effectiveTimelineAnchor: LyricTimelineAnchor {
        isActiveVisibility ? timelineAnchor : .inactive
    }

    private var showIntroInterlude: Bool {
        if previewInterludeProgress != nil, highlightedIndex == nil {
            return true
        }
        guard let firstTime = firstTimedLyricTime,
              firstTime >= 5.0,
              highlightedIndex == nil,
              effectiveTimelineAnchor.isPlaying else {
            return false
        }
        return effectiveTimelineAnchor.interpolatedTime() < firstTime - 0.35
    }

    var body: some View {
        if lines.isEmpty {
            emptyStateView
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
        } else {
            ScrollViewReader { proxy in
                ScrollView(.vertical, showsIndicators: false) {
                    // 使用非懒加载 VStack 一次性确定全部行高与总滚动高度，避免尾部行懒加载展开引发二次滚动跳变
                    VStack(alignment: .leading, spacing: style.lineSpacing) {
                        if showIntroInterlude {
                            LyricInterludeDotsView(
                                dotSize: style.interludeDotSize,
                                startTime: 0,
                                endTime: firstTimedLyricTime ?? 6.0,
                                timelineAnchor: effectiveTimelineAnchor,
                                staticProgress: previewInterludeProgress,
                                performanceModeEnabled: performanceModeEnabled
                            )
                            .padding(.bottom, 4)
                        }

                        ForEach(Array(lines.enumerated()), id: \.element.id) { item in
                            lyricRow(index: item.offset, line: item.element)
                                .id(item.element.id)
                        }
                    }
                    .padding(.horizontal, style.horizontalPadding)
                    .padding(.top, effectiveTopPadding)
                    .padding(.bottom, effectiveBottomPadding)
                    .textSelection(.enabled)
                }
                .scrollDisabled(!scrollEnabled)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                .mask(edgeFeatherMask)
                .onChange(of: currentLineID) { _, lineID in
                    guard isActiveVisibility, followMode, let lineID, lineID != lastScrolledLineID else { return }
                    scrollToTarget(lineID, using: proxy, animated: !suppressFollowAnimation)
                }
                .onChange(of: isActiveVisibility) { _, visible in
                    guard visible, followMode, let currentLineID else { return }
                    scrollToTarget(currentLineID, using: proxy, animated: false, force: true)
                }
                .task {
                    try? await Task.sleep(nanoseconds: 450_000_000)
                    guard !Task.isCancelled else { return }
                    suppressFollowAnimation = false
                }
                .onAppear {
                    if isActiveVisibility, let currentLineID, followMode {
                        scrollToTarget(currentLineID, using: proxy, animated: false)
                    }
                }
                .onChange(of: scrollRequestToken) { _, _ in
                    guard let currentLineID else { return }
                    scrollToTarget(currentLineID, using: proxy, animated: true, force: true)
                }
                .onChange(of: lines.first?.id) { _, _ in
                    lastScrolledLineID = nil
                }
                .simultaneousGesture(
                    DragGesture(minimumDistance: 8)
                        .onChanged { _ in
                            guard !didNotifyUserScroll else { return }
                            didNotifyUserScroll = true
                            onUserScroll?()
                        }
                        .onEnded { _ in
                            didNotifyUserScroll = false
                        }
                )
            }
        }
    }

    @ViewBuilder
    private var emptyStateView: some View {
        let isCompact = style == .sideCompanion
        VStack(spacing: isCompact ? 10 : 14) {
            if isLoading {
                ProgressView()
                    .controlSize(isCompact ? .small : .regular)
                    .tint(.white.opacity(0.84))

                Text("正在加载歌词…")
                    .font(.system(size: isCompact ? 16 : 22, weight: .semibold, design: .rounded))
                    .foregroundStyle(.white.opacity(0.84))

                if !isCompact {
                    Text("正在同步时间轴与歌词内容")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(.white.opacity(0.46))
                }
            } else {
                if isCompact {
                    Image(systemName: "music.note.list")
                        .font(.system(size: 18, weight: .medium))
                        .foregroundStyle(.white.opacity(0.52))
                } else {
                    ZStack {
                        Circle()
                            .fill(Color.white.opacity(0.08))
                            .frame(width: 48, height: 48)
                        Circle()
                            .stroke(Color.white.opacity(0.14), lineWidth: 1)
                            .frame(width: 48, height: 48)
                        Image(systemName: "music.note.list")
                            .font(.system(size: 20, weight: .medium))
                            .foregroundStyle(.white.opacity(0.68))
                    }
                }

                Text("暂无歌词")
                    .font(.system(size: isCompact ? 16 : 22, weight: .semibold, design: .rounded))
                    .foregroundStyle(.white.opacity(0.78))

                if !isCompact {
                    Text("当前曲目暂未匹配到歌词")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(.white.opacity(0.46))
                }
            }
        }
        .multilineTextAlignment(.center)
        .padding(.horizontal, 24)
        .offset(y: isCompact ? 0 : -12)
        .frame(maxWidth: .infinity, minHeight: max((viewportHeight ?? 260) - 80, 180), alignment: .center)
    }

    private var edgeFeatherMask: some View {
        LinearGradient(
            stops: [
                .init(color: .clear, location: 0.0),
                .init(color: .black, location: 0.08),
                .init(color: .black, location: 0.80),
                .init(color: .clear, location: 1.0)
            ],
            startPoint: .top,
            endPoint: .bottom
        )
    }

    private func scrollToTarget(_ lineID: UUID, using proxy: ScrollViewProxy, animated: Bool, force: Bool = false) {
        guard force || lastScrolledLineID != lineID else { return }
        lastScrolledLineID = lineID
        if animated {
            withAnimation(.spring(response: 0.48, dampingFraction: 0.88)) {
                proxy.scrollTo(lineID, anchor: style.focusAnchor)
            }
        } else {
            proxy.scrollTo(lineID, anchor: style.focusAnchor)
        }
    }

    @ViewBuilder
    private func lyricRow(index: Int, line: LyricLine) -> some View {
        if line.isSectionLabel {
            Text(line.text)
                .font(.system(size: 11, weight: .bold, design: .rounded))
                .tracking(2.2)
                .textCase(.uppercase)
                .foregroundStyle(.white.opacity(0.46))
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.top, 6)
                .padding(.bottom, 2)
        } else {
            let isCurrent = highlightedIndex == index || (highlightedIndex == nil && currentLineID == line.id)
            let metrics = rowMetrics(for: index, highlightedIndex: highlightedIndex, lineID: line.id, isCurrent: isCurrent)
            let hasTrailingInterludeSlot = LyricTimingEstimator.trailingInterludeWindow(for: line) != nil || (previewInterludeProgress != nil && isCurrent)

            UnifiedLyricRowView(
                line: line,
                isCurrent: isCurrent,
                activeFontSize: style.activeFontSize,
                activeSecondaryFontSize: style.activeSecondaryFontSize,
                secondarySpacing: style.secondarySpacing,
                interludeDotSize: style.interludeDotSize,
                hasTrailingInterludeSlot: hasTrailingInterludeSlot,
                metrics: metrics,
                timelineAnchor: isCurrent ? effectiveTimelineAnchor : .inactive,
                staticSweepProgress: isCurrent ? staticSweepProgress : nil,
                previewInterludeProgress: isCurrent ? previewInterludeProgress : nil,
                performanceModeEnabled: performanceModeEnabled,
                onHoverChanged: { hovering in
                    withAnimation(.easeOut(duration: 0.18)) {
                        if hovering {
                            hoveredLineID = line.id
                        } else if hoveredLineID == line.id {
                            hoveredLineID = nil
                        }
                    }
                }
            )
            .equatable()
        }
    }

    private func rowMetrics(
        for index: Int,
        highlightedIndex: Int?,
        lineID: UUID,
        isCurrent: Bool
    ) -> LyricRowMetrics {
        if isCurrent {
            return LyricRowMetrics(
                primaryOpacity: 1.0,
                secondaryOpacity: 0.80,
                scale: 1.0,
                blurRadius: 0
            )
        }

        // 所有歌词行统一使用 activeFontSize 排版以锁死折行与行高，通过 GPU scaleEffect 保持原有的大小层次。
        let baseScale = style.inactiveScaleRatio

        // 无时间戳纯文本或处于自由浏览模式时，全部保持清晰可读。
        guard let highlightedIndex else {
            return LyricRowMetrics(
                primaryOpacity: 0.72,
                secondaryOpacity: 0.50,
                scale: baseScale * 0.98,
                blurRadius: 0
            )
        }

        let distance = abs(index - highlightedIndex)
        let clampedDistance = min(distance, 5)
        let isHovered = hoveredLineID == lineID

        if !followMode {
            let browsePrimary = max(0.54, 0.76 - Double(clampedDistance) * 0.04)
            return LyricRowMetrics(
                primaryOpacity: isHovered ? 0.92 : browsePrimary,
                secondaryOpacity: isHovered ? 0.68 : browsePrimary * 0.68,
                scale: baseScale * 0.97,
                blurRadius: 0
            )
        }

        let isPast = index < highlightedIndex
        let basePrimary: Double = isPast
            ? max(0.22, 0.42 - Double(clampedDistance - 1) * 0.05)
            : max(0.28, 0.62 - Double(clampedDistance - 1) * 0.08)

        let primaryOpacity = isHovered ? 0.90 : basePrimary
        let secondaryOpacity = primaryOpacity * 0.72
        let distanceScale = CGFloat(max(0.94, 1.0 - Double(min(distance, 4)) * 0.014))
        let scale = baseScale * distanceScale
        let shouldBlur = !performanceModeEnabled && !isHovered
        let blurRadius = shouldBlur ? min(CGFloat(distance) * 0.36, style.maxBlurRadius) : 0

        return LyricRowMetrics(
            primaryOpacity: primaryOpacity,
            secondaryOpacity: secondaryOpacity,
            scale: scale,
            blurRadius: blurRadius
        )
    }
}

private struct LyricRowMetrics: Equatable {
    let primaryOpacity: Double
    let secondaryOpacity: Double
    let scale: CGFloat
    let blurRadius: CGFloat
}

/// 单一稳定身份歌词行：统一字号排版锁死行高，彻底消除切行重建跳闪与高度塌陷引起的二次滚动。
private struct UnifiedLyricRowView: View, Equatable {
    let line: LyricLine
    let isCurrent: Bool
    let activeFontSize: CGFloat
    let activeSecondaryFontSize: CGFloat
    let secondarySpacing: CGFloat
    let interludeDotSize: CGFloat
    let hasTrailingInterludeSlot: Bool
    let metrics: LyricRowMetrics
    let timelineAnchor: LyricTimelineAnchor
    let staticSweepProgress: Double?
    let previewInterludeProgress: Double?
    let performanceModeEnabled: Bool
    let onHoverChanged: (Bool) -> Void

    static func == (lhs: UnifiedLyricRowView, rhs: UnifiedLyricRowView) -> Bool {
        lhs.line.id == rhs.line.id &&
        lhs.line.text == rhs.line.text &&
        lhs.line.secondaryText == rhs.line.secondaryText &&
        lhs.line.time == rhs.line.time &&
        lhs.line.endTime == rhs.line.endTime &&
        lhs.line.isSectionLabel == rhs.line.isSectionLabel &&
        lhs.isCurrent == rhs.isCurrent &&
        lhs.activeFontSize == rhs.activeFontSize &&
        lhs.activeSecondaryFontSize == rhs.activeSecondaryFontSize &&
        lhs.secondarySpacing == rhs.secondarySpacing &&
        lhs.interludeDotSize == rhs.interludeDotSize &&
        lhs.hasTrailingInterludeSlot == rhs.hasTrailingInterludeSlot &&
        lhs.metrics == rhs.metrics &&
        lhs.timelineAnchor == rhs.timelineAnchor &&
        lhs.staticSweepProgress == rhs.staticSweepProgress &&
        lhs.previewInterludeProgress == rhs.previewInterludeProgress &&
        lhs.performanceModeEnabled == rhs.performanceModeEnabled
    }

    var body: some View {
        VStack(alignment: .leading, spacing: secondarySpacing) {
            Group {
                if isCurrent {
                    ActiveLyricSweepText(
                        text: line.text,
                        fontSize: activeFontSize,
                        startTime: line.time,
                        endTime: line.endTime,
                        timelineAnchor: timelineAnchor,
                        staticSweepProgress: staticSweepProgress,
                        performanceModeEnabled: performanceModeEnabled
                    )
                } else {
                    Text(line.text)
                        .font(.system(size: activeFontSize, weight: .bold, design: .rounded))
                        .lineSpacing(3)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                        .foregroundStyle(.white.opacity(metrics.primaryOpacity))
                }
            }
            .transition(.identity)

            if let secondaryText = line.secondaryText, !secondaryText.isEmpty {
                Text(secondaryText)
                    .font(.system(size: activeSecondaryFontSize, weight: .medium, design: .rounded))
                    .lineSpacing(2)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
                    .foregroundStyle(.white.opacity(metrics.secondaryOpacity))
            }

            if hasTrailingInterludeSlot {
                let reservedHeight = interludeDotSize + 16
                ZStack(alignment: .topLeading) {
                    if isCurrent {
                        TrailingInterludeContainer(
                            line: line,
                            dotSize: interludeDotSize,
                            timelineAnchor: timelineAnchor,
                            previewInterludeProgress: previewInterludeProgress,
                            performanceModeEnabled: performanceModeEnabled
                        )
                    }
                }
                // 长间奏行无论是否处于高亮态均保持恒定占位，确保切行前后行高变化量为 0pt
                .frame(maxWidth: .infinity, minHeight: reservedHeight, maxHeight: reservedHeight, alignment: .topLeading)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .scaleEffect(metrics.scale, anchor: .leading)
        .blur(radius: metrics.blurRadius)
        .contentShape(Rectangle())
        .onHover(perform: onHoverChanged)
        .animation(.easeOut(duration: 0.24), value: metrics)
    }
}

// MARK: - 演唱时长与间奏判定辅助

enum LyricTimingEstimator {
    /// 根据文本字符构成估算本句合理演唱时长，避免长间奏前的一句词扫光拖沓过慢。
    static func estimatedVocalDuration(for text: String, endTime: TimeInterval?, startTime: TimeInterval?) -> TimeInterval {
        var cjkCount = 0
        var otherCount = 0
        for scalar in text.unicodeScalars {
            if CharacterSet.whitespacesAndNewlines.contains(scalar) || CharacterSet.punctuationCharacters.contains(scalar) {
                continue
            }
            if (0x4E00...0x9FFF).contains(scalar.value)
                || (0x3400...0x4DBF).contains(scalar.value)
                || (0x3040...0x30FF).contains(scalar.value)
                || (0xAC00...0xD7AF).contains(scalar.value) {
                cjkCount += 1
            } else {
                otherCount += 1
            }
        }

        let baseEstimate = max(1.8, Double(cjkCount) * 0.42 + Double(otherCount) * 0.085)
        if let startTime, let endTime {
            let gap = max(0.85, endTime - startTime)
            return min(gap * 0.92, min(baseEstimate, 6.2))
        }
        return min(baseEstimate, 4.5)
    }

    /// 只有当整句演唱结束后仍存在 >= 3.2 秒空白，且总间隔 >= 7.5 秒时才允许浮现间奏三点。
    static func trailingInterludeWindow(for line: LyricLine) -> (triggerAt: TimeInterval, endTime: TimeInterval)? {
        guard let start = line.time, let end = line.endTime else { return nil }
        let gap = end - start
        guard gap >= 7.5 else { return nil }
        let vocal = estimatedVocalDuration(for: line.text, endTime: end, startTime: start)
        let remaining = gap - vocal
        guard remaining >= 3.2 else { return nil }
        let triggerAt = start + vocal + 0.35
        guard triggerAt < end - 0.5 else { return nil }
        return (triggerAt: triggerAt, endTime: end)
    }
}

// MARK: - 定时休眠辅助

/// 将秒数安全钳位并转换为 `Task.sleep` 所需的纳秒数，避免异常时间戳导致整数溢出。
private func clampedSleepNanoseconds(for seconds: TimeInterval) -> UInt64 {
    guard seconds.isFinite, seconds > 0 else { return 0 }
    let bounded = min(seconds, 3600)
    return UInt64(bounded * 1_000_000_000)
}

// MARK: - 当前行流光扫过文本

struct LyricSweepLineBand: Equatable {
    let y: CGFloat
    let height: CGFloat
    let width: CGFloat
}

/// 缓存 CoreText 多行折行排版结果，确保多行阅读顺序扫光只在切句/改宽度时排版一次。
@MainActor
enum LyricSweepLineLayoutCache {
    private final class Entry: NSObject {
        let bands: [LyricSweepLineBand]
        init(bands: [LyricSweepLineBand]) {
            self.bands = bands
        }
    }

    private static let cache: NSCache<NSString, Entry> = {
        let store = NSCache<NSString, Entry>()
        store.countLimit = 128
        return store
    }()

    static func bands(
        for text: String,
        fontSize: CGFloat,
        lineSpacing: CGFloat,
        containerWidth: CGFloat,
        containerHeight: CGFloat
    ) -> [LyricSweepLineBand] {
        let roundedWidth = max(1, containerWidth.rounded())
        let roundedHeight = max(1, containerHeight.rounded())
        guard !text.isEmpty, roundedWidth > 1 else {
            return [LyricSweepLineBand(y: 0, height: roundedHeight, width: roundedWidth)]
        }

        let key = "\(text)|\(Int((fontSize * 10).rounded()))|\(Int((lineSpacing * 10).rounded()))|\(Int(roundedWidth))|\(Int(roundedHeight))" as NSString
        if let cached = cache.object(forKey: key) {
            return cached.bands
        }

        let computed = computeBands(
            for: text,
            fontSize: fontSize,
            lineSpacing: lineSpacing,
            containerWidth: roundedWidth,
            containerHeight: roundedHeight
        )
        cache.setObject(Entry(bands: computed), forKey: key)
        return computed
    }

    private static func computeBands(
        for text: String,
        fontSize: CGFloat,
        lineSpacing: CGFloat,
        containerWidth: CGFloat,
        containerHeight: CGFloat
    ) -> [LyricSweepLineBand] {
        let paragraphStyle = NSMutableParagraphStyle()
        paragraphStyle.lineSpacing = lineSpacing
        paragraphStyle.lineBreakMode = .byWordWrapping
        paragraphStyle.alignment = .left

        #if os(macOS)
        let baseFont = NSFont.systemFont(ofSize: fontSize, weight: .bold)
        let roundedFont = baseFont.fontDescriptor.withDesign(.rounded)
            .flatMap { NSFont(descriptor: $0, size: fontSize) } ?? baseFont
        #else
        let baseFont = UIFont.systemFont(ofSize: fontSize, weight: .bold)
        let roundedFont = baseFont.fontDescriptor.withDesign(.rounded)
            .map { UIFont(descriptor: $0, size: fontSize) } ?? baseFont
        #endif

        let attrString = NSAttributedString(
            string: text,
            attributes: [
                .font: roundedFont,
                .paragraphStyle: paragraphStyle
            ]
        )

        let framesetter = CTFramesetterCreateWithAttributedString(attrString)
        let boundingHeight: CGFloat = 4000
        let framePath = CGPath(
            rect: CGRect(x: 0, y: 0, width: containerWidth, height: boundingHeight),
            transform: nil
        )
        let frame = CTFramesetterCreateFrame(framesetter, CFRange(location: 0, length: attrString.length), framePath, nil)
        guard let lines = CTFrameGetLines(frame) as? [CTLine], !lines.isEmpty else {
            return [LyricSweepLineBand(y: 0, height: containerHeight, width: containerWidth)]
        }

        var origins = Array(repeating: CGPoint.zero, count: lines.count)
        CTFrameGetLineOrigins(frame, CFRange(location: 0, length: lines.count), &origins)

        struct RawLineSpan {
            let top: CGFloat
            let bottom: CGFloat
            let width: CGFloat
        }

        var rawSpans: [RawLineSpan] = []
        rawSpans.reserveCapacity(lines.count)
        for (idx, line) in lines.enumerated() {
            var ascent: CGFloat = 0
            var descent: CGFloat = 0
            var leading: CGFloat = 0
            let typographicWidth = CGFloat(CTLineGetTypographicBounds(line, &ascent, &descent, &leading))
            let top = boundingHeight - (origins[idx].y + ascent)
            let bottom = boundingHeight - (origins[idx].y - descent)
            rawSpans.append(
                RawLineSpan(
                    top: top,
                    bottom: bottom,
                    width: min(max(typographicWidth, 1), containerWidth)
                )
            )
        }

        guard let firstTop = rawSpans.first?.top,
              let lastBottom = rawSpans.last?.bottom,
              lastBottom > firstTop else {
            return [LyricSweepLineBand(y: 0, height: containerHeight, width: containerWidth)]
        }

        let ctSpanHeight = lastBottom - firstTop
        let scaleY = containerHeight / ctSpanHeight

        var result: [LyricSweepLineBand] = []
        result.reserveCapacity(rawSpans.count)
        for idx in rawSpans.indices {
            let bandTop: CGFloat
            if idx == 0 {
                bandTop = 0
            } else {
                let midCT = (rawSpans[idx - 1].bottom + rawSpans[idx].top) * 0.5
                bandTop = max(0, min(containerHeight, (midCT - firstTop) * scaleY))
            }

            let bandBottom: CGFloat
            if idx == rawSpans.count - 1 {
                bandBottom = containerHeight
            } else {
                let midCT = (rawSpans[idx].bottom + rawSpans[idx + 1].top) * 0.5
                bandBottom = max(bandTop, min(containerHeight, (midCT - firstTop) * scaleY))
            }

            result.append(
                LyricSweepLineBand(
                    y: bandTop,
                    height: max(1, bandBottom - bandTop),
                    width: rawSpans[idx].width
                )
            )
        }
        return result
    }
}

private struct LyricMultiLineSweepMask: View {
    let text: String
    let fontSize: CGFloat
    let lineSpacing: CGFloat
    let progress: Double
    let glowPadding: CGFloat

    var body: some View {
        Canvas(opaque: false, rendersAsynchronously: false) { context, size in
            if progress >= 0.999 {
                context.fill(Path(CGRect(origin: .zero, size: size)), with: .color(.white))
                return
            }

            let textWidth = max(1, size.width - glowPadding * 2)
            let textHeight = max(1, size.height - glowPadding * 2)
            let bands = LyricSweepLineLayoutCache.bands(
                for: text,
                fontSize: fontSize,
                lineSpacing: lineSpacing,
                containerWidth: textWidth,
                containerHeight: textHeight
            )
            let totalWidth = bands.reduce(CGFloat(0)) { $0 + $1.width }
            guard totalWidth > 0 else {
                context.fill(Path(CGRect(origin: .zero, size: size)), with: .color(.white))
                return
            }

            let featherRatio = min(0.20, 4.0 / Double(max(text.count, 1)))
            let featherWidth = totalWidth * CGFloat(featherRatio)
            let headX = CGFloat(progress) * (totalWidth + featherWidth)
            let solidX = headX - featherWidth

            var accumulatedX: CGFloat = 0
            for (idx, band) in bands.enumerated() {
                let rowStart = accumulatedX
                let rowEnd = accumulatedX + band.width
                accumulatedX = rowEnd

                let bandTop: CGFloat = (idx == 0) ? 0 : glowPadding + band.y
                let bandBottom: CGFloat = (idx == bands.count - 1) ? size.height : glowPadding + band.y + band.height
                let bandHeight = max(1, bandBottom - bandTop)

                if solidX >= rowEnd {
                    let rect = CGRect(x: 0, y: bandTop, width: size.width, height: bandHeight)
                    context.fill(Path(rect), with: .color(.white))
                    continue
                }

                if headX <= rowStart {
                    break
                }

                let localSolid = max(0, min(band.width, solidX - rowStart))
                let localHead = max(localSolid, min(band.width, headX - rowStart))

                if localSolid > 0 {
                    let solidRect = CGRect(
                        x: 0,
                        y: bandTop,
                        width: glowPadding + localSolid,
                        height: bandHeight
                    )
                    context.fill(Path(solidRect), with: .color(.white))
                }

                if localHead > localSolid {
                    let featherStartX = glowPadding + localSolid
                    let featherEndX = glowPadding + localHead + (localHead >= band.width - 0.5 ? glowPadding : 0)
                    let featherRect = CGRect(
                        x: featherStartX,
                        y: bandTop,
                        width: max(1, featherEndX - featherStartX),
                        height: bandHeight
                    )
                    context.fill(
                        Path(featherRect),
                        with: .linearGradient(
                            Gradient(colors: [.white, .white.opacity(0)]),
                            startPoint: CGPoint(x: featherStartX, y: bandTop),
                            endPoint: CGPoint(x: featherEndX, y: bandTop)
                        )
                    )
                }
            }
        }
    }
}

private struct ActiveLyricSweepText: View {
    let text: String
    let fontSize: CGFloat
    let startTime: TimeInterval?
    let endTime: TimeInterval?
    let timelineAnchor: LyricTimelineAnchor
    let staticSweepProgress: Double?
    let performanceModeEnabled: Bool

    @State private var isSweepCompleted = false

    init(
        text: String,
        fontSize: CGFloat,
        startTime: TimeInterval?,
        endTime: TimeInterval?,
        timelineAnchor: LyricTimelineAnchor,
        staticSweepProgress: Double?,
        performanceModeEnabled: Bool
    ) {
        self.text = text
        self.fontSize = fontSize
        self.startTime = startTime
        self.endTime = endTime
        self.timelineAnchor = timelineAnchor
        self.staticSweepProgress = staticSweepProgress
        self.performanceModeEnabled = performanceModeEnabled
    }

    private struct SweepTaskKey: Equatable {
        let text: String
        let startTime: TimeInterval?
        let endTime: TimeInterval?
        let timelineAnchor: LyricTimelineAnchor
        let hasStaticSweep: Bool
        let performanceModeEnabled: Bool
    }

    private var sweepTaskKey: SweepTaskKey {
        SweepTaskKey(
            text: text,
            startTime: startTime,
            endTime: endTime,
            timelineAnchor: timelineAnchor,
            hasStaticSweep: staticSweepProgress != nil,
            performanceModeEnabled: performanceModeEnabled
        )
    }

    var body: some View {
        Group {
            if let staticSweepProgress {
                sweepLayer(progress: clampedProgress(staticSweepProgress))
            } else if !performanceModeEnabled, timelineAnchor.isPlaying, let startTime, !isSweepCompleted {
                let duration = LyricTimingEstimator.estimatedVocalDuration(for: text, endTime: endTime, startTime: startTime)
                let remaining = (startTime + duration) - timelineAnchor.interpolatedTime()
                if remaining <= 0 {
                    steadyHighlightedText
                } else {
                    // 使用 .periodic 走 RunLoop 定时器而非 CVDisplayLink，避免 ProMotion 120Hz 硬件唤醒。
                    TimelineView(.periodic(from: .now, by: 1.0 / 15.0)) { context in
                        let now = timelineAnchor.interpolatedTime(at: context.date)
                        let rawProgress = (now - startTime) / duration
                        sweepLayer(progress: clampedProgress(rawProgress))
                    }
                }
            } else {
                steadyHighlightedText
            }
        }
        .task(id: sweepTaskKey) {
            await scheduleSweepCompletion()
        }
    }

    /// 精确等待当前句扫光结束并卸载 TimelineView，防止整句后半程与长间奏期间持续唤醒。
    @MainActor
    private func scheduleSweepCompletion() async {
        guard staticSweepProgress == nil,
              !performanceModeEnabled,
              timelineAnchor.isPlaying,
              let startTime else {
            isSweepCompleted = false
            return
        }

        let duration = LyricTimingEstimator.estimatedVocalDuration(for: text, endTime: endTime, startTime: startTime)
        let remaining = (startTime + duration) - timelineAnchor.interpolatedTime()
        if remaining <= 0 {
            isSweepCompleted = true
            return
        }

        isSweepCompleted = false
        let waitNanoseconds = clampedSleepNanoseconds(for: remaining + 0.08)
        if waitNanoseconds > 0 {
            try? await Task.sleep(nanoseconds: waitNanoseconds)
        }
        guard !Task.isCancelled else { return }
        isSweepCompleted = true
    }

    private var baseText: some View {
        Text(text)
            .font(.system(size: fontSize, weight: .bold, design: .rounded))
            .lineSpacing(3)
            .multilineTextAlignment(.leading)
            .fixedSize(horizontal: false, vertical: true)
    }

    private var steadyHighlightedText: some View {
        baseText
            .foregroundStyle(.white)
            .shadow(
                color: !performanceModeEnabled ? .white.opacity(0.24) : .clear,
                radius: !performanceModeEnabled ? 8 : 0,
                x: 0,
                y: 0
            )
    }

    /// 双层静态文本 + 缓存多行阅读顺序 Canvas 遮罩，彻底消除每帧重建 AttributedString 的 CoreText 重排。
    private func sweepLayer(progress: Double) -> some View {
        let glowPadding: CGFloat = 14
        return baseText
            .foregroundStyle(.white.opacity(0.55))
            .overlay(alignment: .topLeading) {
                steadyHighlightedText
                    .mask {
                        LyricMultiLineSweepMask(
                            text: text,
                            fontSize: fontSize,
                            lineSpacing: 3,
                            progress: progress,
                            glowPadding: glowPadding
                        )
                        .padding(-glowPadding)
                    }
                    .allowsHitTesting(false)
            }
    }

    private func clampedProgress(_ value: Double) -> Double {
        min(max(value, 0.06), 1.0)
    }
}

// MARK: - 间奏三点呼吸指示器

private struct TrailingInterludeContainer: View {
    let line: LyricLine
    let dotSize: CGFloat
    let timelineAnchor: LyricTimelineAnchor
    let previewInterludeProgress: Double?
    let performanceModeEnabled: Bool

    @State private var isInterludeWindowActive = false

    init(
        line: LyricLine,
        dotSize: CGFloat,
        timelineAnchor: LyricTimelineAnchor,
        previewInterludeProgress: Double?,
        performanceModeEnabled: Bool
    ) {
        self.line = line
        self.dotSize = dotSize
        self.timelineAnchor = timelineAnchor
        self.previewInterludeProgress = previewInterludeProgress
        self.performanceModeEnabled = performanceModeEnabled
    }

    private struct InterludeTaskKey: Equatable {
        let lineID: UUID
        let time: TimeInterval?
        let endTime: TimeInterval?
        let timelineAnchor: LyricTimelineAnchor
        let hasPreview: Bool
    }

    private var interludeTaskKey: InterludeTaskKey {
        InterludeTaskKey(
            lineID: line.id,
            time: line.time,
            endTime: line.endTime,
            timelineAnchor: timelineAnchor,
            hasPreview: previewInterludeProgress != nil
        )
    }

    var body: some View {
        if let previewInterludeProgress {
            LyricInterludeDotsView(
                dotSize: dotSize,
                startTime: 0,
                endTime: 6.0,
                timelineAnchor: timelineAnchor,
                staticProgress: previewInterludeProgress,
                performanceModeEnabled: performanceModeEnabled
            )
            .padding(.top, 8)
        } else if timelineAnchor.isPlaying,
                  let window = LyricTimingEstimator.trailingInterludeWindow(for: line) {
            let reservedHeight = dotSize + 16
            ZStack(alignment: .leading) {
                // 使用零尺寸锚点承载 .task，确保未进入间奏窗口前也能精准调度停表而不挂载 TimelineView。
                Color.clear
                    .frame(width: 0, height: 0)
                    .allowsHitTesting(false)
                    .task(id: interludeTaskKey) {
                        await scheduleInterludeWindow(window)
                    }

                if isInterludeWindowActive {
                    TimelineView(.periodic(from: .now, by: 1.0 / 12.0)) { context in
                        let now = timelineAnchor.interpolatedTime(at: context.date)
                        if now >= window.triggerAt, now < window.endTime - 0.35 {
                            let duration = max(1.0, window.endTime - window.triggerAt)
                            let progress = min(max((now - window.triggerAt) / duration, 0), 1)
                            let phase = context.date.timeIntervalSinceReferenceDate * 2.6
                            LyricInterludeDotsRow(
                                dotSize: dotSize,
                                progress: progress,
                                pulsePhase: phase,
                                performanceModeEnabled: performanceModeEnabled
                            )
                            .padding(.top, 8)
                            .transition(.opacity)
                        }
                    }
                }
            }
            // 提前预留间奏占位高度，避免整句后半程进入间奏时行高突变把尾部歌词往下挤动引起二次滚动
            .frame(maxWidth: .infinity, minHeight: reservedHeight, maxHeight: reservedHeight, alignment: .topLeading)
        }
    }

    /// 精准控制间奏窗口开关：仅在 triggerAt 与 endTime - 0.35 之间挂载 TimelineView。
    @MainActor
    private func scheduleInterludeWindow(_ window: (triggerAt: TimeInterval, endTime: TimeInterval)) async {
        guard previewInterludeProgress == nil, timelineAnchor.isPlaying else {
            isInterludeWindowActive = false
            return
        }

        let activeEnd = window.endTime - 0.35
        let now = timelineAnchor.interpolatedTime()
        if now >= activeEnd {
            isInterludeWindowActive = false
            return
        }

        if now < window.triggerAt {
            isInterludeWindowActive = false
            let waitToStart = clampedSleepNanoseconds(for: window.triggerAt - now)
            if waitToStart > 0 {
                try? await Task.sleep(nanoseconds: waitToStart)
            }
            guard !Task.isCancelled else { return }
        }

        let refreshedNow = timelineAnchor.interpolatedTime()
        let remainingActive = activeEnd - refreshedNow
        guard remainingActive > 0 else {
            isInterludeWindowActive = false
            return
        }

        isInterludeWindowActive = true
        let waitToEnd = clampedSleepNanoseconds(for: remainingActive)
        if waitToEnd > 0 {
            try? await Task.sleep(nanoseconds: waitToEnd)
        }
        guard !Task.isCancelled else { return }
        isInterludeWindowActive = false
    }
}

private struct LyricInterludeDotsView: View {
    let dotSize: CGFloat
    let startTime: TimeInterval
    let endTime: TimeInterval
    let timelineAnchor: LyricTimelineAnchor
    let staticProgress: Double?
    let performanceModeEnabled: Bool

    @State private var isTimelineExpired = false

    init(
        dotSize: CGFloat,
        startTime: TimeInterval,
        endTime: TimeInterval,
        timelineAnchor: LyricTimelineAnchor,
        staticProgress: Double?,
        performanceModeEnabled: Bool
    ) {
        self.dotSize = dotSize
        self.startTime = startTime
        self.endTime = endTime
        self.timelineAnchor = timelineAnchor
        self.staticProgress = staticProgress
        self.performanceModeEnabled = performanceModeEnabled
    }

    private struct DotsTaskKey: Equatable {
        let startTime: TimeInterval
        let endTime: TimeInterval
        let timelineAnchor: LyricTimelineAnchor
        let hasStaticProgress: Bool
        let performanceModeEnabled: Bool
    }

    private var dotsTaskKey: DotsTaskKey {
        DotsTaskKey(
            startTime: startTime,
            endTime: endTime,
            timelineAnchor: timelineAnchor,
            hasStaticProgress: staticProgress != nil,
            performanceModeEnabled: performanceModeEnabled
        )
    }

    var body: some View {
        Group {
            if let staticProgress {
                LyricInterludeDotsRow(
                    dotSize: dotSize,
                    progress: min(max(staticProgress, 0), 1),
                    pulsePhase: staticProgress * .pi * 2,
                    performanceModeEnabled: performanceModeEnabled
                )
            } else if !performanceModeEnabled,
                      timelineAnchor.isPlaying,
                      !isTimelineExpired,
                      timelineAnchor.interpolatedTime() < endTime {
                TimelineView(.periodic(from: .now, by: 1.0 / 12.0)) { context in
                    let now = timelineAnchor.interpolatedTime(at: context.date)
                    let duration = max(1.0, endTime - startTime)
                    let progress = min(max((now - startTime) / duration, 0), 1)
                    let phase = context.date.timeIntervalSinceReferenceDate * 2.6
                    LyricInterludeDotsRow(
                        dotSize: dotSize,
                        progress: progress,
                        pulsePhase: phase,
                        performanceModeEnabled: performanceModeEnabled
                    )
                }
            } else if isTimelineExpired || (timelineAnchor.isPlaying && timelineAnchor.interpolatedTime() >= endTime) {
                LyricInterludeDotsRow(
                    dotSize: dotSize,
                    progress: 1.0,
                    pulsePhase: 0,
                    performanceModeEnabled: performanceModeEnabled
                )
            } else {
                LyricInterludeDotsRow(
                    dotSize: dotSize,
                    progress: 0.35,
                    pulsePhase: 0,
                    performanceModeEnabled: performanceModeEnabled
                )
            }
        }
        .task(id: dotsTaskKey) {
            await scheduleTimelineExpiration()
        }
    }

    /// 超过间奏结束时间后卸载 TimelineView，改由稳态终值承接渲染。
    @MainActor
    private func scheduleTimelineExpiration() async {
        guard staticProgress == nil, !performanceModeEnabled, timelineAnchor.isPlaying else {
            isTimelineExpired = false
            return
        }

        let remaining = endTime - timelineAnchor.interpolatedTime()
        if remaining <= 0 {
            isTimelineExpired = true
            return
        }

        isTimelineExpired = false
        let waitNanoseconds = clampedSleepNanoseconds(for: remaining + 0.05)
        if waitNanoseconds > 0 {
            try? await Task.sleep(nanoseconds: waitNanoseconds)
        }
        guard !Task.isCancelled else { return }
        isTimelineExpired = true
    }
}

private struct LyricInterludeDotsRow: View {
    let dotSize: CGFloat
    let progress: Double
    let pulsePhase: Double
    let performanceModeEnabled: Bool

    var body: some View {
        HStack(spacing: max(6, dotSize * 0.75)) {
            ForEach(0..<3, id: \.self) { idx in
                let segmentStart = Double(idx) / 3.0
                let segmentFill = min(max((progress - segmentStart) * 3.0, 0.0), 1.0)
                let wave = performanceModeEnabled ? 0.0 : sin(pulsePhase - Double(idx) * 0.7) * 0.08
                let opacity = min(max(0.28 + segmentFill * 0.67 + wave, 0.24), 0.98)
                let scale = CGFloat(0.92 + segmentFill * 0.14 + wave * 0.4)

                Circle()
                    .fill(.white.opacity(opacity))
                    .frame(width: dotSize, height: dotSize)
                    .scaleEffect(scale)
            }
        }
        .padding(.vertical, 4)
        .accessibilityLabel("间奏中")
    }
}
