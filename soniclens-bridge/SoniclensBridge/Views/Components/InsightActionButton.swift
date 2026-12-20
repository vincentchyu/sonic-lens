import SwiftUI

/// 全站统一的音眸生成与重新生成操作按钮，收口编辑部画布与沉浸式深色舞台的暖琥珀金胶囊视觉规范。
struct InsightActionButton: View {
    enum Role {
        case primary
        case secondary
        case compactToolbar
    }

    enum Surface {
        case editorial
        case immersiveDark
    }

    let title: String
    var systemImage: String = "sparkles"
    var role: Role = .primary
    var surface: Surface = .editorial
    var isLoading: Bool = false
    var isDisabled: Bool = false
    var compact: Bool = false
    let action: () -> Void

    @Environment(\.sonicPerformanceModeEnabled) private var performanceModeEnabled
    @State private var isHovered = false

    private var effectiveDisabled: Bool {
        isDisabled || isLoading
    }

    var body: some View {
        Button {
            guard !effectiveDisabled else { return }
            action()
        } label: {
            buttonLabel
                .padding(.horizontal, horizontalPadding)
                .padding(.vertical, verticalPadding)
                .frame(minHeight: minHeight)
                .background {
                    buttonBackground
                }
                .overlay {
                    buttonBorder
                }
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .disabled(isDisabled && !isLoading)
        .allowsHitTesting(!effectiveDisabled)
        .opacity(surface == .immersiveDark && isDisabled && !isLoading && role != .compactToolbar ? 0.48 : 1.0)
        .onHover { hovering in
            guard !effectiveDisabled else {
                if isHovered {
                    isHovered = false
                }
                return
            }
            withAnimation(.easeOut(duration: 0.14)) {
                isHovered = hovering
            }
        }
    }

    @ViewBuilder
    private var buttonLabel: some View {
        HStack(spacing: iconSpacing) {
            if isLoading {
                ProgressView()
                    .controlSize(.mini)
                    .tint(foregroundColor)
            } else {
                Image(systemName: systemImage)
                    .font(.system(size: iconSize, weight: .semibold))
            }

            Text(title)
                .font(titleFont)
                .lineLimit(1)
        }
        .foregroundStyle(foregroundColor)
    }

    private var iconSpacing: CGFloat {
        switch role {
        case .primary:
            return compact ? 6 : 7
        case .secondary:
            return 6
        case .compactToolbar:
            return 4
        }
    }

    private var iconSize: CGFloat {
        switch role {
        case .primary:
            return compact ? 11.5 : 12.5
        case .secondary:
            return compact ? 11 : 12
        case .compactToolbar:
            return 10.5
        }
    }

    private var titleFont: Font {
        switch role {
        case .primary:
            return .system(size: compact ? 12.5 : 13.5, weight: .semibold)
        case .secondary:
            return .system(size: compact ? 12 : 13, weight: .semibold)
        case .compactToolbar:
            return SonicTypography.metaValue(compact: compact)
        }
    }

    private var horizontalPadding: CGFloat {
        switch role {
        case .primary:
            switch surface {
            case .editorial:
                return compact ? 14 : 18
            case .immersiveDark:
                return compact ? 16 : 20
            }
        case .secondary:
            return compact ? 12 : 14
        case .compactToolbar:
            return 9
        }
    }

    private var verticalPadding: CGFloat {
        switch role {
        case .compactToolbar:
            return 4
        case .primary, .secondary:
            return 0
        }
    }

    private var minHeight: CGFloat? {
        switch role {
        case .primary:
            switch surface {
            case .editorial:
                return compact ? 32 : 36
            case .immersiveDark:
                return compact ? 34 : 38
            }
        case .secondary:
            return compact ? 30 : 34
        case .compactToolbar:
            return nil
        }
    }

    private var foregroundColor: Color {
        switch role {
        case .primary:
            if surface == .editorial && isDisabled && !isLoading {
                return SonicTheme.textSecondary.opacity(0.72)
            }
            return .white.opacity(0.97)
        case .secondary:
            if isDisabled && !isLoading {
                return surface == .immersiveDark
                    ? Color.white.opacity(0.38)
                    : SonicTheme.textSecondary.opacity(0.65)
            }
            return SonicTheme.amberAccent
        case .compactToolbar:
            if isLoading {
                return SonicTheme.amberAccent.opacity(0.85)
            }
            if isDisabled {
                return surface == .immersiveDark
                    ? Color.white.opacity(0.42)
                    : SonicTheme.textSecondary.opacity(0.60)
            }
            return SonicTheme.amberAccent
        }
    }

    @ViewBuilder
    private var buttonBackground: some View {
        switch role {
        case .primary:
            switch surface {
            case .editorial:
                if isDisabled && !isLoading {
                    Capsule()
                        .fill(Color.primary.opacity(0.08))
                } else {
                    Capsule()
                        .fill(SonicTheme.amberAccent.opacity(isLoading ? 0.86 : (isHovered ? 0.90 : 1.0)))
                }
            case .immersiveDark:
                Color.clear
                    .sonicLiquidGlassCapsule(
                        tint: SonicTheme.amberAccent,
                        isActive: true,
                        performanceModeEnabled: performanceModeEnabled
                    )
            }
        case .secondary:
            switch surface {
            case .editorial:
                if isDisabled && !isLoading {
                    Capsule()
                        .fill(Color.primary.opacity(0.05))
                } else {
                    Capsule()
                        .fill(SonicTheme.amberAccent.opacity(isHovered ? 0.16 : 0.10))
                }
            case .immersiveDark:
                Capsule()
                    .fill(Color.white.opacity(isHovered ? 0.14 : 0.08))
            }
        case .compactToolbar:
            switch surface {
            case .editorial:
                Capsule()
                    .fill(Color.primary.opacity(isHovered ? 0.08 : 0.045))
            case .immersiveDark:
                Capsule()
                    .fill(Color.white.opacity(isHovered ? 0.13 : 0.08))
            }
        }
    }

    @ViewBuilder
    private var buttonBorder: some View {
        switch role {
        case .primary:
            switch surface {
            case .editorial:
                if isDisabled && !isLoading {
                    Capsule()
                        .stroke(Color.primary.opacity(0.10), lineWidth: 0.75)
                } else {
                    Capsule()
                        .stroke(Color.white.opacity(0.18), lineWidth: 0.75)
                }
            case .immersiveDark:
                EmptyView()
            }
        case .secondary:
            switch surface {
            case .editorial:
                if isDisabled && !isLoading {
                    Capsule()
                        .stroke(Color.primary.opacity(0.10), lineWidth: 0.75)
                } else {
                    Capsule()
                        .stroke(SonicTheme.amberAccent.opacity(0.28), lineWidth: 0.8)
                }
            case .immersiveDark:
                Capsule()
                    .stroke(Color.white.opacity(0.16), lineWidth: 0.75)
            }
        case .compactToolbar:
            EmptyView()
        }
    }
}
