import SwiftUI

/// 跨端统一的编辑部风格下划线 Tab 栏，用于专辑详情、曲目详情及音眸列表等内容切换
struct EditorialTabBar<Tab: Hashable>: View {
    let tabs: [Tab]
    @Binding var selectedTab: Tab
    let title: (Tab) -> String
    var compact: Bool = false
    var accessibilityID: ((Tab) -> String)? = nil

    @Namespace private var tabNamespace

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: compact ? 24 : 28) {
                ForEach(tabs, id: \.self) { tab in
                    let isSelected = selectedTab == tab
                    let button = Button {
                        withAnimation(.easeInOut(duration: 0.2)) {
                            selectedTab = tab
                        }
                    } label: {
                        VStack(spacing: compact ? 8 : 7) {
                            Text(title(tab))
                                .font(.system(size: compact ? 15 : 14.5, weight: isSelected ? .semibold : .medium))
                                .foregroundStyle(isSelected ? SonicTheme.textPrimary : SonicTheme.textSecondary)

                            ZStack {
                                Color.clear
                                    .frame(height: 2.5)

                                if isSelected {
                                    Capsule()
                                        .fill(SonicTheme.primary)
                                        .frame(height: 2.5)
                                        .matchedGeometryEffect(id: "editorialTabIndicator", in: tabNamespace)
                                }
                            }
                        }
                        .fixedSize(horizontal: true, vertical: false)
                        .padding(.top, compact ? 6 : 4)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)

                    if let identifier = accessibilityID?(tab) {
                        button.accessibilityIdentifier(identifier)
                    } else {
                        button
                    }
                }

                Spacer(minLength: 0)
            }

            Divider()
                .opacity(0.28)
        }
    }
}

/// 公共带吸顶 Tab 的滚动容器：滚动超过头部区域后自动将 EditorialTabBar 置顶并覆盖全宽底色防穿透
struct EditorialTabbedScrollView<Tab: Hashable, Header: View, Content: View>: View {
    let tabs: [Tab]
    @Binding var selectedTab: Tab
    let title: (Tab) -> String
    var compact: Bool = false
    var horizontalPadding: CGFloat = 24
    var topPadding: CGFloat = 24
    var bottomPadding: CGFloat = 108
    var headerSpacing: CGFloat = 20
    var contentSpacing: CGFloat = 20
    var contentMaxWidth: CGFloat? = nil
    var accessibilityID: ((Tab) -> String)? = nil
    @ViewBuilder let header: () -> Header
    @ViewBuilder let content: () -> Content

    init(
        tabs: [Tab],
        selectedTab: Binding<Tab>,
        title: @escaping (Tab) -> String,
        compact: Bool = false,
        horizontalPadding: CGFloat = 24,
        topPadding: CGFloat = 24,
        bottomPadding: CGFloat = 108,
        headerSpacing: CGFloat = 20,
        contentSpacing: CGFloat = 20,
        contentMaxWidth: CGFloat? = nil,
        accessibilityID: ((Tab) -> String)? = nil,
        @ViewBuilder header: @escaping () -> Header,
        @ViewBuilder content: @escaping () -> Content
    ) {
        self.tabs = tabs
        self._selectedTab = selectedTab
        self.title = title
        self.compact = compact
        self.horizontalPadding = horizontalPadding
        self.topPadding = topPadding
        self.bottomPadding = bottomPadding
        self.headerSpacing = headerSpacing
        self.contentSpacing = contentSpacing
        self.contentMaxWidth = contentMaxWidth
        self.accessibilityID = accessibilityID
        self.header = header
        self.content = content
    }

    init(
        tabs: [Tab],
        selectedTab: Binding<Tab>,
        title: @escaping (Tab) -> String,
        compact: Bool = false,
        horizontalPadding: CGFloat = 24,
        topPadding: CGFloat = 24,
        bottomPadding: CGFloat = 108,
        contentSpacing: CGFloat = 20,
        contentMaxWidth: CGFloat? = nil,
        accessibilityID: ((Tab) -> String)? = nil,
        @ViewBuilder content: @escaping () -> Content
    ) where Header == EmptyView {
        self.init(
            tabs: tabs,
            selectedTab: selectedTab,
            title: title,
            compact: compact,
            horizontalPadding: horizontalPadding,
            topPadding: topPadding,
            bottomPadding: bottomPadding,
            headerSpacing: 0,
            contentSpacing: contentSpacing,
            contentMaxWidth: contentMaxWidth,
            accessibilityID: accessibilityID,
            header: { EmptyView() },
            content: content
        )
    }

    var body: some View {
        ViewportScrollView(topFadeHeight: 0) { _ in
            LazyVStack(alignment: .leading, spacing: 0, pinnedViews: [.sectionHeaders]) {
                if Header.self != EmptyView.self {
                    header()
                        .frame(maxWidth: contentMaxWidth, alignment: .leading)
                        .frame(maxWidth: .infinity, alignment: .center)
                        .padding(.top, topPadding)
                        .padding(.horizontal, horizontalPadding)
                        .padding(.bottom, headerSpacing)
                }

                Section {
                    content()
                        .frame(maxWidth: contentMaxWidth, alignment: .leading)
                        .frame(maxWidth: .infinity, alignment: .center)
                        .padding(.top, contentSpacing)
                        .padding(.horizontal, horizontalPadding)
                        .padding(.bottom, bottomPadding)
                } header: {
                    EditorialTabBar(
                        tabs: tabs,
                        selectedTab: $selectedTab,
                        title: title,
                        compact: compact,
                        accessibilityID: accessibilityID
                    )
                    .frame(maxWidth: contentMaxWidth, alignment: .leading)
                    .frame(maxWidth: .infinity, alignment: .center)
                    .padding(.horizontal, horizontalPadding)
                    .padding(.top, Header.self == EmptyView.self ? topPadding : (compact ? 4 : 6))
                    .background(SonicTheme.background)
                }
            }
        }
        .background(SonicTheme.background)
    }
}

