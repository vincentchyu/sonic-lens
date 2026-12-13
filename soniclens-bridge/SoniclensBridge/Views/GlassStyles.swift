import SwiftUI

private struct SonicPerformanceModeEnabledKey: EnvironmentKey {
    static let defaultValue: Bool = false
}

extension EnvironmentValues {
    var sonicPerformanceModeEnabled: Bool {
        get { self[SonicPerformanceModeEnabledKey.self] }
        set { self[SonicPerformanceModeEnabledKey.self] = newValue }
    }
}

struct GlassCardStyle: ViewModifier {
    let cornerRadius: CGFloat
    var isSimplified: Bool = false // 新增：性能模式，用于长列表
    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @Environment(\.colorSchemeContrast) private var colorSchemeContrast

    func body(content: Content) -> some View {
        let simplified = isSimplified || performanceModeEnabled || reduceTransparency
        let increasedContrast = colorSchemeContrast == .increased
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)

        #if os(macOS)
        content
            .clipShape(shape)
            .background {
                MacGlassPanelBackdrop(
                    cornerRadius: cornerRadius,
                    simplified: simplified,
                    reduceTransparency: reduceTransparency,
                    increasedContrast: increasedContrast,
                    colorScheme: colorScheme
                )
            }
        #else
        content
            .clipShape(shape)
            .background {
                Group {
                    if reduceTransparency {
                        shape.fill(SonicTheme.opaqueCard)
                    } else if simplified {
                        shape.fill(SonicTheme.card)
                    } else {
                        shape.fill(.ultraThinMaterial)
                    }
                }
                .shadow(
                    color: Color.black.opacity(simplified ? 0.04 : 0.08),
                    radius: simplified ? 8 : 16,
                    x: 0,
                    y: simplified ? 4 : 10
                )
            }
            .overlay(
                shape
                    .stroke(
                        increasedContrast ? SonicTheme.highContrastBorder : SonicTheme.glassBorder,
                        lineWidth: increasedContrast ? 1.2 : 1
                    )
            )
        #endif
    }
}

extension View {
    func glassCard(cornerRadius: CGFloat = 12, isSimplified: Bool = false) -> some View {
        modifier(GlassCardStyle(cornerRadius: cornerRadius, isSimplified: isSimplified))
    }
}
