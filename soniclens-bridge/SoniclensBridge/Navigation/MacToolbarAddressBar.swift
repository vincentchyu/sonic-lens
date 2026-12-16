#if os(macOS)
import SwiftUI

/// 用于在 macOS 导航栈中解析专辑 ID 对应的可读标题
private struct MacAlbumTitleResolverKey: EnvironmentKey {
    static let defaultValue: (Int64) -> String? = { _ in nil }
}

extension EnvironmentValues {
    var macAlbumTitleResolver: (Int64) -> String? {
        get { self[MacAlbumTitleResolverKey.self] }
        set { self[MacAlbumTitleResolverKey.self] = newValue }
    }
}

/// 工具栏左侧紧凑历史导航控件（后退 / 前进）
struct MacHistoryNavigationControl: View {
    let canGoBack: Bool
    let canGoForward: Bool
    let onBack: () -> Void
    let onForward: () -> Void

    @State private var hoveredSide: Side?

    private enum Side {
        case back
        case forward
    }

    var body: some View {
        HStack(spacing: 1) {
            historyButton(
                systemImage: "chevron.left",
                enabled: canGoBack,
                side: .back,
                helpText: "后退 (⌘[)",
                accessibilityLabel: "后退",
                accessibilityID: UIAccessibilityID.toolbarBackButton,
                action: onBack
            )

            Rectangle()
                .fill(Color.primary.opacity(0.12))
                .frame(width: 1, height: 13)

            historyButton(
                systemImage: "chevron.right",
                enabled: canGoForward,
                side: .forward,
                helpText: "前进 (⌘])",
                accessibilityLabel: "前进",
                accessibilityID: UIAccessibilityID.toolbarForwardButton,
                action: onForward
            )
        }
        .padding(.horizontal, 2)
        .padding(.vertical, 2)
        .background(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .fill(Color.primary.opacity(0.04))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .stroke(Color.primary.opacity(0.08), lineWidth: 1)
        )
    }

    private func historyButton(
        systemImage: String,
        enabled: Bool,
        side: Side,
        helpText: String,
        accessibilityLabel: String,
        accessibilityID: String,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            Image(systemName: systemImage)
                .font(.system(size: 11.5, weight: .semibold))
                .foregroundStyle(enabled ? Color.primary : Color.secondary.opacity(0.45))
                .frame(width: 26, height: 22)
                .background(
                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                        .fill(enabled && hoveredSide == side ? Color.primary.opacity(0.08) : Color.clear)
                )
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .help(helpText)
        .accessibilityLabel(accessibilityLabel)
        .accessibilityIdentifier(accessibilityID)
        .onHover { hovering in
            hoveredSide = hovering ? side : (hoveredSide == side ? nil : hoveredSide)
        }
    }
}

/// 工具栏内联地址面包屑导航条
struct MacToolbarBreadcrumbBar: View {
    let segments: [NavigationBreadcrumbSegment]
    let onSelectDepth: (Int) -> Void

    @State private var hoveredDepth: Int?

    /// 折叠策略：超过 3 层时保留根节点、中间折叠菜单、上一级与当前页
    private var displaySegments: (leading: [NavigationBreadcrumbSegment], collapsed: [NavigationBreadcrumbSegment], trailing: [NavigationBreadcrumbSegment]) {
        guard segments.count > 3 else {
            return (segments, [], [])
        }
        let leading = Array(segments.prefix(1))
        let collapsed = Array(segments[1..<(segments.count - 2)])
        let trailing = Array(segments.suffix(2))
        return (leading, collapsed, trailing)
    }

    var body: some View {
        let layout = displaySegments
        HStack(spacing: 4) {
            ForEach(Array(layout.leading.enumerated()), id: \.element.id) { index, segment in
                if index > 0 {
                    chevronSeparator
                }
                segmentView(segment)
            }

            if !layout.collapsed.isEmpty {
                chevronSeparator
                collapsedMenu(layout.collapsed)
            }

            ForEach(layout.trailing) { segment in
                chevronSeparator
                segmentView(segment)
            }
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 3)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(UIAccessibilityID.toolbarAddressBar)
    }

    private var chevronSeparator: some View {
        Image(systemName: "chevron.right")
            .font(.system(size: 9, weight: .semibold))
            .foregroundStyle(.tertiary)
            .accessibilityHidden(true)
    }

    @ViewBuilder
    private func segmentView(_ segment: NavigationBreadcrumbSegment) -> some View {
        if segment.isCurrent {
            Text(segment.title)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(.primary)
                .lineLimit(1)
                .truncationMode(.tail)
                .padding(.horizontal, 6)
                .padding(.vertical, 3)
                .clampedBreadcrumbWidth(240)
                .help(segment.title)
                .accessibilityAddTraits(.isHeader)
        } else {
            Button {
                onSelectDepth(segment.depth)
            } label: {
                Text(segment.title)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(hoveredDepth == segment.depth ? Color.primary : Color.secondary)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 3)
                    .background(
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .fill(hoveredDepth == segment.depth ? Color.primary.opacity(0.06) : Color.clear)
                    )
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .clampedBreadcrumbWidth(160)
            .help("返回「\(segment.title)」")
            .onHover { hovering in
                withAnimation(.easeInOut(duration: 0.12)) {
                    hoveredDepth = hovering ? segment.depth : (hoveredDepth == segment.depth ? nil : hoveredDepth)
                }
            }
        }
    }

    private func collapsedMenu(_ collapsed: [NavigationBreadcrumbSegment]) -> some View {
        Menu {
            ForEach(collapsed) { segment in
                Button(segment.title) {
                    onSelectDepth(segment.depth)
                }
            }
        } label: {
            Image(systemName: "ellipsis")
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(.secondary)
                .frame(width: 24, height: 22)
                .background(
                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                        .fill(Color.primary.opacity(0.05))
                )
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .fixedSize()
        .help("展开中间层级")
        .accessibilityLabel("更多路径层级")
    }
}

/// 挂载在 NavigationCoordinator 上的实时历史导航控件
struct CoordinatorHistoryNavigationControl: View {
    @EnvironmentObject private var navigationCoordinator: NavigationCoordinator

    var body: some View {
        MacHistoryNavigationControl(
            canGoBack: navigationCoordinator.canGoBack,
            canGoForward: navigationCoordinator.canGoForward,
            onBack: { navigationCoordinator.goBack() },
            onForward: { navigationCoordinator.goForward() }
        )
        .padding(.leading, 8)
    }
}

/// 挂载在 NavigationCoordinator 上的实时地址面包屑
struct CoordinatorBreadcrumbBar: View {
    @EnvironmentObject private var navigationCoordinator: NavigationCoordinator
    @Environment(\.macAlbumTitleResolver) private var albumTitleResolver

    var body: some View {
        MacToolbarBreadcrumbBar(
            segments: navigationCoordinator.breadcrumbSegments(albumTitleResolver: albumTitleResolver),
            onSelectDepth: { depth in
                navigationCoordinator.navigateToBreadcrumb(depth: depth)
            }
        )
    }
}

/// 详情页统一地址导航条 Modifier：隐藏系统返回键并挂载 `[ < | > ]` 与面包屑
struct MacDetailAddressToolbarModifier: ViewModifier {
    func body(content: Content) -> some View {
        content
            .navigationBarBackButtonHidden(true)
            .navigationTitle("")
            .toolbar {
                ToolbarItem(placement: .navigation) {
                    CoordinatorHistoryNavigationControl()
                }
                ToolbarItem(placement: .principal) {
                    CoordinatorBreadcrumbBar()
                }
            }
    }
}

extension View {
    /// 为 macOS 详情页挂载统一的历史前进/后退控件与可点击地址面包屑
    func macDetailAddressToolbar() -> some View {
        modifier(MacDetailAddressToolbarModifier())
    }

    /// 限制最大宽度但不主动拉宽短文本，避免面包屑段之间出现空白拉伸
    fileprivate func clampedBreadcrumbWidth(_ maxWidth: CGFloat) -> some View {
        BreadcrumbMaxWidthLayout(maxWidth: maxWidth) {
            self
        }
    }
}

private struct BreadcrumbMaxWidthLayout: Layout {
    let maxWidth: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let child = subviews.first else { return .zero }
        let ceiling = proposal.width.map { min($0, maxWidth) } ?? maxWidth
        let ideal = child.sizeThatFits(.unspecified)
        let constrained = child.sizeThatFits(ProposedViewSize(width: min(ideal.width, ceiling), height: proposal.height))
        return CGSize(width: min(constrained.width, ceiling), height: constrained.height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let child = subviews.first else { return }
        child.place(
            at: bounds.origin,
            anchor: .topLeading,
            proposal: ProposedViewSize(width: bounds.width, height: bounds.height)
        )
    }
}
#endif
