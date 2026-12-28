import Foundation
import SwiftUI
import Nuke
import NukeUI

struct HotModuleSectionHeader: View {
    let title: String
    let subtitle: String
    var metricTag: String? = nil
    var actionTitle: String? = nil
    var onAction: (() -> Void)? = nil
    var accentKey: HomeHotAccentKey? = nil

    var body: some View {
        #if os(macOS)
        HStack(alignment: .center, spacing: 12) {
            titleBlock
            Spacer(minLength: 12)
            trailingContent
        }
        #else
        ViewThatFits(in: .horizontal) {
            HStack(alignment: .center, spacing: 12) {
                titleBlock
                Spacer(minLength: 12)
                trailingContent
            }

            VStack(alignment: .leading, spacing: 10) {
                titleBlock
                trailingContent
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        #endif
    }

    private var titleBlock: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                if let accentKey {
                    Capsule()
                        .fill(accentKey.gradient)
                        .frame(width: 16, height: 6)
                }
                Text(title)
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(SonicTheme.textPrimary)
            }
            Text(subtitle)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(SonicTheme.textSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    @ViewBuilder
    private var trailingContent: some View {
        HStack(spacing: 8) {
            if let metricTag {
                Text(metricTag)
                    .font(.system(size: 11, weight: .semibold, design: .rounded))
                    .foregroundStyle(SonicTheme.primary)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 6)
                    .lineLimit(1)
                    .frame(minHeight: 28)
                    .fixedSize(horizontal: true, vertical: false)
                    .background(
                        Capsule()
                            .fill(SonicTheme.dynamicColor(light: .sonicWhite(1, alpha: 0.58), dark: .sonicWhite(0.12, alpha: 0.72)))
                    )
                    .overlay(
                        Capsule()
                            .stroke(SonicTheme.dynamicColor(light: .sonicWhite(0, alpha: 0.05), dark: .sonicWhite(1, alpha: 0.08)), lineWidth: 1)
                    )
            }

            if let actionTitle, let onAction {
                Button(action: onAction) {
                    HStack(spacing: 6) {
                        Image(systemName: "arrow.right")
                            .font(.system(size: 11, weight: .semibold))
                        Text(actionTitle)
                            .lineLimit(1)
                    }
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(SonicTheme.primary)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 6)
                        .frame(minHeight: 28)
                        .fixedSize(horizontal: true, vertical: false)
                        .background(
                            Capsule()
                                .fill(SonicTheme.primary.opacity(0.10))
                        )
                }
                .buttonStyle(.plain)
            }
        }
        .frame(maxWidth: .infinity, alignment: .trailing)
        .fixedSize(horizontal: true, vertical: false)
    }
}

struct GenreCapsuleMap: View {
    enum Style {
        case cloud
        case rail
    }

    let items: [HomeHotGenrePresentationItem]
    let selectedGenreID: String?
    let style: Style
    let onSelect: (HomeHotGenrePresentationItem) -> Void

    var body: some View {
        GlassPanel(cornerRadius: 20, padding: 18) {
            VStack(alignment: .leading, spacing: 14) {
                HotModuleSectionHeader(
                    title: "热门流派",
                    subtitle: "把最近偏好的口味轮廓压成更直观的热度胶囊。"
                )

                content
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
    }

    @ViewBuilder
    private var content: some View {
        if items.isEmpty {
            HotModuleEmptyState(
                title: "还没有流派热度",
                message: "等更多播放记录同步进来，这里会逐渐长出口味轮廓。"
            )
        } else {
            switch style {
            case .cloud:
                cloudContent
            case .rail:
                railContent
            }
        }
    }

    private var cloudContent: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let hero = items.first {
                genreCapsule(hero, isHero: true)
            }

            StaticTwoColumnGrid(items: Array(items.dropFirst()), spacing: 10) { item in
                genreCapsule(item, isHero: false)
            }

            Spacer(minLength: 0)
        }
    }

    private var railContent: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 10) {
                ForEach(items) { item in
                    genreCapsule(item, isHero: item.rank == 1)
                        .frame(width: item.rank == 1 ? 188 : 150)
                }
            }
        }
    }

    private func genreCapsule(_ item: HomeHotGenrePresentationItem, isHero: Bool) -> some View {
        Button {
            onSelect(item)
        } label: {
            VStack(alignment: .leading, spacing: 10) {
                HStack(alignment: .center) {
                    RankBadge(rank: item.rank, accentKey: item.accentKey, style: .light)
                    Spacer(minLength: 8)
                    Text(compactCount(item.count))
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.white.opacity(0.86))
                }

                Text(item.title)
                    .font(.system(size: isHero ? 18 : 15, weight: .bold, design: .rounded))
                    .foregroundStyle(.white)
                    .lineLimit(2)

                VStack(alignment: .leading, spacing: 6) {
                    Capsule()
                        .fill(Color.white.opacity(0.20))
                        .frame(height: 6)
                        .overlay(alignment: .leading) {
                            Capsule()
                                .fill(Color.white.opacity(0.88))
                                .frame(maxWidth: CGFloat(max(24.0, 120.0 * item.relativeWeight)), maxHeight: 6)
                        }

                    Text("总热度 \(compactCount(item.secondaryCount))")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(.white.opacity(0.72))
                }
            }
            .frame(maxWidth: .infinity, minHeight: isHero ? 116 : 96, alignment: .leading)
            .padding(16)
            .background(item.accentKey.gradient.opacity(selectedGenreID == item.id ? 0.98 : 0.88))
            .overlay(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .stroke(Color.white.opacity(selectedGenreID == item.id ? 0.34 : 0.12), lineWidth: 1)
            )
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
            .scaleEffect(selectedGenreID == item.id ? 1.01 : 1)
        }
        .buttonStyle(.plain)
    }
}

struct ListeningProfileCard: View, Equatable {
    enum LayoutStyle {
        case split
        case stacked
        case sidebarSummary
    }

    let summaryText: String
    let footnoteText: String
    let genres: [HomeHotGenrePresentationItem]
    let sources: [HomeHotSourcePresentationItem]
    let accentKey: HomeHotAccentKey?
    let layoutStyle: LayoutStyle
    var useEditorialShell: Bool = false
    var onSelectGenre: ((HomeHotGenrePresentationItem) -> Void)? = nil
    var onOpenDetailMode: ((ListeningProfileDetailMode) -> Void)? = nil

    static func == (lhs: ListeningProfileCard, rhs: ListeningProfileCard) -> Bool {
        lhs.summaryText == rhs.summaryText &&
        lhs.footnoteText == rhs.footnoteText &&
        lhs.genres == rhs.genres &&
        lhs.sources == rhs.sources &&
        lhs.accentKey == rhs.accentKey &&
        lhs.layoutStyle == rhs.layoutStyle &&
        lhs.useEditorialShell == rhs.useEditorialShell
    }

    var body: some View {
        if useEditorialShell {
            VStack(alignment: .leading, spacing: 14) {
                if layoutStyle == .sidebarSummary {
                    ListeningProfileSummarySidebar(
                        summaryText: summaryText,
                        footnoteText: footnoteText,
                        genres: genres,
                        sources: sources,
                        accentKey: accentKey,
                        onSelectGenre: onSelectGenre,
                        onOpenDetailMode: onOpenDetailMode
                    )
                } else {
                    profileContent
                }
            }
            .frame(maxWidth: .infinity, alignment: .topLeading)
        } else {
            GlassPanel(cornerRadius: 20, padding: 18) {
                if layoutStyle == .sidebarSummary {
                    ListeningProfileSummarySidebar(
                        summaryText: summaryText,
                        footnoteText: footnoteText,
                        genres: genres,
                        sources: sources,
                        accentKey: accentKey,
                        onSelectGenre: onSelectGenre,
                        onOpenDetailMode: onOpenDetailMode
                    )
                } else {
                    VStack(alignment: .leading, spacing: 14) {
                        HotModuleSectionHeader(
                            title: "聆听画像",
                            subtitle: summaryText,
                            accentKey: accentKey
                        )

                        profileContent

                        Text(footnoteText)
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                }
            }
        }
    }

    @ViewBuilder
    private var profileContent: some View {
        switch layoutStyle {
        case .split:
            HStack(alignment: .top, spacing: 12) {
                ListeningProfileGenrePanel(items: Array(genres.prefix(3)), accentKey: accentKey, onSelectGenre: onSelectGenre, onOpenDetail: { onOpenDetailMode?(.genre) })
                ListeningProfileSourcePanel(items: Array(sources.prefix(3)), accentKey: accentKey, onOpenDetail: { onOpenDetailMode?(.source) })
            }
        case .stacked:
            VStack(spacing: 12) {
                ListeningProfileGenrePanel(items: Array(genres.prefix(3)), accentKey: accentKey, onSelectGenre: onSelectGenre, onOpenDetail: { onOpenDetailMode?(.genre) })
                ListeningProfileSourcePanel(items: Array(sources.prefix(3)), accentKey: accentKey, onOpenDetail: { onOpenDetailMode?(.source) })
            }
        case .sidebarSummary:
            EmptyView()
        }
    }
}

struct ListeningProfileRingPairCard: View {
    let summaryText: String
    let genres: [HomeHotGenrePresentationItem]
    let sources: [HomeHotSourcePresentationItem]
    let accentKey: HomeHotAccentKey?
    let onSelect: (ListeningProfileDetailMode) -> Void

    var body: some View {
        GlassPanel(cornerRadius: 20, padding: 16) {
            VStack(alignment: .leading, spacing: 12) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Capsule()
                        .fill(
                            LinearGradient(
                                colors: [
                                    (accentKey ?? .tide).solidColor.opacity(0.92),
                                    (accentKey ?? .tide).solidColor.opacity(0.68)
                                ],
                                startPoint: .leading,
                                endPoint: .trailing
                            )
                        )
                        .frame(width: 16, height: 6)

                    Text("聆听画像")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)

                    Spacer(minLength: 8)
                }

                HStack(spacing: 12) {
                    ringButton(
                        title: "口味偏好",
                        detail: summaryText,
                        slices: genreSlices,
                        centerTitle: genres.first?.title ?? "口味",
                        centerSubtitle: genres.first.map { "\(percentLabel(share(for: $0, in: genres))) 偏好占比" } ?? "等待更多数据",
                        accentKey: genres.first?.accentKey ?? accentKey,
                        mode: .genre
                    )

                    ringButton(
                        title: "播放渠道",
                        detail: summaryText,
                        slices: sourceSlices,
                        centerTitle: sources.first?.title ?? "渠道",
                        centerSubtitle: sources.first.map { "\(percentLabel($0.share)) 当前主力" } ?? "等待更多数据",
                        accentKey: sources.first?.accentKey ?? accentKey,
                        mode: .source
                    )
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private func ringButton(
        title: String,
        detail: String,
        slices: [ProfileDonutSlice],
        centerTitle: String,
        centerSubtitle: String,
        accentKey: HomeHotAccentKey?,
        mode: ListeningProfileDetailMode
    ) -> some View {
        Button {
            onSelect(mode)
        } label: {
            ProfileDonutChart(
                slices: slices,
                centerBadge: slices.first.map { (rank: $0.rank, accentKey: $0.accentKey) },
                centerTitle: centerTitle,
                centerSubtitle: centerSubtitle,
                chartSize: 108,
                lineWidth: 11,
                showsCenterContent: true
            )
            .frame(maxWidth: .infinity)
            .frame(height: 118)
            .background(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .fill((accentKey ?? .tide).tintedSurface(opacity: 0.05))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .stroke((accentKey ?? .tide).tintedSurface(opacity: 0.10), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .accessibilityLabel(title)
        .accessibilityHint(detail)
    }

    private var genreSlices: [ProfileDonutSlice] {
        let total = max(genres.reduce(0) { $0 + $1.count }, 1)
        return genres.map { item in
            ProfileDonutSlice(
                id: item.id,
                title: item.title,
                count: item.count,
                share: Double(item.count) / Double(total),
                rank: item.rank,
                accentKey: item.accentKey,
                symbolName: "sparkles"
            )
        }
    }

    private var sourceSlices: [ProfileDonutSlice] {
        sources.map { item in
            ProfileDonutSlice(
                id: item.id,
                title: item.title,
                count: item.count,
                share: item.share,
                rank: item.rank,
                accentKey: item.accentKey,
                symbolName: item.symbolName
            )
        }
    }

    private func share(for item: HomeHotGenrePresentationItem, in items: [HomeHotGenrePresentationItem]) -> Double {
        let total = max(items.reduce(0) { $0 + $1.count }, 1)
        return Double(item.count) / Double(total)
    }
}

enum ListeningProfileDetailMode: String, Identifiable {
    case genre
    case source

    var id: String { rawValue }

    var title: String {
        switch self {
        case .genre: return "口味偏好"
        case .source: return "播放渠道"
        }
    }

    var subtitle: String {
        switch self {
        case .genre: return "查看最近积累的口味偏好完整数据。"
        case .source: return "查看最近积累的播放渠道完整数据。"
        }
    }
}

struct ListeningProfileDetailSheet: View {
    @Environment(\.dismiss) private var dismiss

    let mode: ListeningProfileDetailMode
    let summaryText: String
    let footnoteText: String
    let genres: [HomeHotGenrePresentationItem]
    let sources: [HomeHotSourcePresentationItem]
    let accentKey: HomeHotAccentKey?
    var onSelectGenre: ((HomeHotGenrePresentationItem) -> Void)? = nil

    var body: some View {
        ZStack {
            AmbientBackgroundView(
                gradient: LinearGradient(
                    colors: [SonicTheme.background, SonicTheme.background],
                    startPoint: .topLeading,
                    endPoint: .bottomTrailing
                ),
                orbs: [
                    AmbientOrb(
                        color: (genres.first?.accentKey ?? accentKey ?? .tide).solidColor.opacity(0.32),
                        size: 380,
                        blur: 90,
                        opacity: 0.65,
                        offsetFrom: CGSize(width: -120, height: -160),
                        offsetTo: CGSize(width: -40, height: -80),
                        duration: 16
                    ),
                    AmbientOrb(
                        color: (genres.first?.accentKey ?? accentKey ?? .tide).solidColor.opacity(0.18),
                        size: 300,
                        blur: 110,
                        opacity: 0.50,
                        offsetFrom: CGSize(width: 160, height: 120),
                        offsetTo: CGSize(width: 80, height: 180),
                        duration: 20
                    )
                ],
                renderingStyle: .staticHome
            )

            VStack(spacing: 0) {
                topHeaderControlBar

                ScrollView {
                    VStack(alignment: .leading, spacing: 16) {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(mode.title)
                                .font(.system(size: 24, weight: .bold, design: .rounded))
                                .foregroundStyle(SonicTheme.textPrimary)
                            Text(summaryText)
                                .font(.system(size: 13, weight: .medium))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .fixedSize(horizontal: false, vertical: true)
                            Text(footnoteText)
                                .font(.system(size: 11, weight: .medium))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }

                        switch mode {
                        case .genre:
                            ListeningProfileDetailSection(
                                title: "口味偏好完整数据",
                                summary: "点按列表项可继续查看对应流派及其精选专辑。",
                                slices: genreSlices,
                                accentKey: genres.first?.accentKey ?? accentKey,
                                trailingText: { compactCount($0.count) },
                                onItemTap: { slice in
                                    if let target = genres.first(where: { $0.id == slice.id || $0.title == slice.title }) {
                                        dismiss()
                                        onSelectGenre?(target)
                                    }
                                }
                            )
                        case .source:
                            ListeningProfileDetailSection(
                                title: "播放渠道完整数据",
                                summary: "查看所有关联播放渠道的累计量度分布。",
                                slices: sourceSlices,
                                accentKey: sources.first?.accentKey ?? accentKey,
                                trailingText: { "\(percentLabel($0.share)) · \(compactCount($0.count))" }
                            )
                        }
                    }
                    .padding(.horizontal, 18)
                    .padding(.bottom, 24)
                }
            }
        }
        .frame(
            minWidth: 480, idealWidth: 540, maxWidth: 580,
            minHeight: 460, idealHeight: 540, maxHeight: 620
        )
    }

    private var topHeaderControlBar: some View {
        HStack(alignment: .center) {
            Button {
                dismiss()
            } label: {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundStyle(SonicTheme.textSecondary.opacity(0.85))
            }
            .buttonStyle(.plain)

            Spacer()

            HStack(spacing: 6) {
                Image(systemName: mode == .genre ? "sparkles" : "waveform.path")
                    .font(.system(size: 12, weight: .semibold))
                Text(mode.title)
                    .font(.system(size: 12, weight: .semibold))
            }
            .foregroundStyle((genres.first?.accentKey ?? accentKey ?? .tide).solidColor)
            .padding(.horizontal, 12)
            .padding(.vertical, 5)
            .background(
                Capsule()
                    .fill((genres.first?.accentKey ?? accentKey ?? .tide).solidColor.opacity(0.12))
            )
        }
        .padding(.horizontal, 18)
        .padding(.top, 14)
        .padding(.bottom, 10)
    }

    private var genreSlices: [ProfileDonutSlice] {
        let total = max(genres.reduce(0) { $0 + $1.count }, 1)
        return genres.map { item in
            ProfileDonutSlice(
                id: item.id,
                title: item.title,
                count: item.count,
                share: Double(item.count) / Double(total),
                rank: item.rank,
                accentKey: item.accentKey,
                symbolName: "sparkles"
            )
        }
    }

    private var sourceSlices: [ProfileDonutSlice] {
        sources.map { item in
            ProfileDonutSlice(
                id: item.id,
                title: item.title,
                count: item.count,
                share: item.share,
                rank: item.rank,
                accentKey: item.accentKey,
                symbolName: item.symbolName
            )
        }
    }
}

private struct ListeningProfileDetailSection: View {
    let title: String
    let summary: String
    let slices: [ProfileDonutSlice]
    let accentKey: HomeHotAccentKey?
    let trailingText: (ProfileDonutSlice) -> String
    var onItemTap: ((ProfileDonutSlice) -> Void)? = nil

    var body: some View {
        GlassPanel(cornerRadius: 18, padding: 16) {
            VStack(alignment: .leading, spacing: 14) {
                HotModuleSectionHeader(
                    title: title,
                    subtitle: summary,
                    accentKey: accentKey
                )

                ProfileDonutChart(
                    slices: slices,
                    centerBadge: slices.first.map { (rank: $0.rank, accentKey: $0.accentKey) },
                    centerTitle: slices.first?.title ?? title,
                    centerSubtitle: slices.first.map { "\(percentLabel($0.share))" } ?? "等待更多数据",
                    chartSize: 160,
                    lineWidth: 14,
                    showsCenterContent: true
                )
                .frame(maxWidth: .infinity)

                VStack(spacing: 8) {
                    ForEach(slices) { slice in
                        ProfileLegendRow(
                            slice: slice,
                            trailingText: trailingText(slice),
                            accentKey: accentKey,
                            onTap: onItemTap != nil ? { onItemTap?(slice) } : nil
                        )
                    }
                }
            }
        }
    }
}

struct ListeningProfileSummarySidebar: View {
    let summaryText: String
    let footnoteText: String
    let genres: [HomeHotGenrePresentationItem]
    let sources: [HomeHotSourcePresentationItem]
    let accentKey: HomeHotAccentKey?
    var onSelectGenre: ((HomeHotGenrePresentationItem) -> Void)? = nil
    var onOpenDetailMode: ((ListeningProfileDetailMode) -> Void)? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HotModuleSectionHeader(
                title: "聆听画像",
                subtitle: summaryText,
                accentKey: accentKey
            )

            VStack(spacing: 10) {
                ListeningProfileGenrePanel(
                    items: Array(genres.prefix(4)),
                    accentKey: accentKey,
                    style: .compactSummary,
                    onSelectGenre: onSelectGenre,
                    onOpenDetail: { onOpenDetailMode?(.genre) }
                )
                ListeningProfileSourcePanel(
                    items: Array(sources.prefix(3)),
                    accentKey: accentKey,
                    style: .compactSummary,
                    onOpenDetail: { onOpenDetailMode?(.source) }
                )
            }.padding(.top, 22)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

struct GenreDigestCard: View {
    let summaryText: String
    let items: [HomeHotGenrePresentationItem]
    var accentKey: HomeHotAccentKey? = nil
    var actionTitle: String? = nil
    var onAction: (() -> Void)? = nil

    var body: some View {
        GlassPanel(cornerRadius: 20, padding: 18) {
            VStack(alignment: .leading, spacing: 14) {
                HotModuleSectionHeader(
                    title: "口味流派",
                    subtitle: summaryText,
                    actionTitle: actionTitle,
                    onAction: onAction,
                    accentKey: accentKey
                )

                ListeningProfileGenrePanel(items: items, accentKey: accentKey)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

struct SourceMixCard: View {
    let summaryText: String
    let footnoteText: String
    let items: [HomeHotSourcePresentationItem]
    var accentKey: HomeHotAccentKey? = nil

    var body: some View {
        GlassPanel(cornerRadius: 20, padding: 18) {
            VStack(alignment: .leading, spacing: 14) {
                HotModuleSectionHeader(
                    title: "播放渠道",
                    subtitle: summaryText,
                    accentKey: accentKey
                )

                ListeningProfileSourcePanel(items: items, accentKey: accentKey)

                Text(footnoteText)
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

private struct ListeningProfileGenrePanel: View {
    enum Style {
        case full
        case compactSummary
    }

    let items: [HomeHotGenrePresentationItem]
    let accentKey: HomeHotAccentKey?
    var style: Style = .full
    var onSelectGenre: ((HomeHotGenrePresentationItem) -> Void)? = nil
    var onOpenDetail: (() -> Void)? = nil

    var body: some View {
        ListeningProfilePanelShell(
            title: "口味流派",
            systemImage: "sparkles",
            accentKey: accentKey ?? items.first?.accentKey,
            onOpenDetail: onOpenDetail
        ) {
            if items.isEmpty {
                HotModuleEmptyState(
                    title: "还没有流派画像",
                    message: "等更多播放记录同步进来，这里会出现更清晰的口味轮廓。"
                )
            } else {
                switch style {
                case .full:
                    HStack(alignment: .top, spacing: 14) {
                        ProfileDonutChart(
                            slices: genreSlices,
                            centerBadge: items.first.map { (rank: $0.rank, accentKey: $0.accentKey) },
                            centerTitle: items.first?.title ?? "口味流派",
                            centerSubtitle: items.first.map { "\(percentLabel(share(for: $0, in: items))) 偏好占比" } ?? "等待更多数据"
                        )
                        .onTapGesture {
                            if let first = items.first {
                                onSelectGenre?(first)
                            }
                        }

                        VStack(alignment: .leading, spacing: 8) {
                            ForEach(genreSlices) { slice in
                                ProfileLegendRow(
                                    slice: slice,
                                    trailingText: compactCount(slice.count),
                                    accentKey: accentKey,
                                    onTap: {
                                        if let target = items.first(where: { $0.id == slice.id || $0.title == slice.title }) {
                                            onSelectGenre?(target)
                                        }
                                    }
                                )
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                case .compactSummary:
                    HStack(alignment: .center, spacing: 12) {
                        ProfileDonutChart(
                            slices: genreSlices,
                            centerBadge: items.first.map { (rank: $0.rank, accentKey: $0.accentKey) },
                            centerTitle: items.first?.title ?? "口味流派",
                            centerSubtitle: items.first.map { "\(percentLabel(share(for: $0, in: items))) 偏好占比" } ?? "等待更多数据",
                            chartSize: 96,
                            lineWidth: 10
                        )
                        .frame(width: 96, height: 96)
                        .onTapGesture {
                            if let first = items.first {
                                onSelectGenre?(first)
                            }
                        }

                        VStack(alignment: .leading, spacing: 7) {
                            ForEach(Array(genreSlices.prefix(3))) { slice in
                                CompactProfileLegendRow(
                                    slice: slice,
                                    trailingText: compactCount(slice.count),
                                    onTap: {
                                        if let target = items.first(where: { $0.id == slice.id || $0.title == slice.title }) {
                                            onSelectGenre?(target)
                                        }
                                    }
                                )
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
            }
        }
    }

    private var genreSlices: [ProfileDonutSlice] {
        let total = max(items.reduce(0) { $0 + $1.count }, 1)
        return items.map { item in
            ProfileDonutSlice(
                id: item.id,
                title: item.title,
                count: item.count,
                share: Double(item.count) / Double(total),
                rank: item.rank,
                accentKey: item.accentKey,
                symbolName: "sparkles"
            )
        }
    }

    private func share(for item: HomeHotGenrePresentationItem, in items: [HomeHotGenrePresentationItem]) -> Double {
        let total = max(items.reduce(0) { $0 + $1.count }, 1)
        return Double(item.count) / Double(total)
    }
}

private struct ListeningProfileSourcePanel: View {
    enum Style {
        case full
        case compactSummary
    }

    let items: [HomeHotSourcePresentationItem]
    let accentKey: HomeHotAccentKey?
    var style: Style = .full
    var onOpenDetail: (() -> Void)? = nil

    var body: some View {
        ListeningProfilePanelShell(
            title: "播放渠道",
            systemImage: "waveform.path",
            accentKey: accentKey ?? items.first?.accentKey,
            onOpenDetail: onOpenDetail
        ) {
            if items.isEmpty {
                HotModuleEmptyState(
                    title: "还没有来源分布",
                    message: "等更多播放记录同步进来，这里会汇总主要播放渠道。"
                )
            } else {
                switch style {
                case .full:
                    HStack(alignment: .top, spacing: 14) {
                        ProfileDonutChart(
                            slices: sourceSlices,
                            centerBadge: items.first.map { (rank: $0.rank, accentKey: $0.accentKey) },
                            centerTitle: items.first?.title ?? "播放渠道",
                            centerSubtitle: items.first.map { "\(percentLabel($0.share)) 当前主力" } ?? "等待更多数据"
                        )

                        VStack(alignment: .leading, spacing: 8) {
                            ForEach(sourceSlices) { slice in
                                ProfileLegendRow(
                                    slice: slice,
                                    trailingText: "\(percentLabel(slice.share)) · \(compactCount(slice.count))",
                                    accentKey: accentKey
                                )
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                case .compactSummary:
                    HStack(alignment: .center, spacing: 12) {
                        ProfileDonutChart(
                            slices: sourceSlices,
                            centerBadge: items.first.map { (rank: $0.rank, accentKey: $0.accentKey) },
                            centerTitle: items.first?.title ?? "播放渠道",
                            centerSubtitle: items.first.map { "\(percentLabel($0.share)) 当前主力" } ?? "等待更多数据",
                            chartSize: 96,
                            lineWidth: 10
                        )
                        .frame(width: 96, height: 96)

                        VStack(alignment: .leading, spacing: 7) {
                            ForEach(Array(sourceSlices.prefix(3))) { slice in
                                CompactProfileLegendRow(
                                    slice: slice,
                                    trailingText: "\(percentLabel(slice.share)) · \(compactCount(slice.count))"
                                )
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
            }
        }
    }

    private var sourceSlices: [ProfileDonutSlice] {
        items.map { item in
            ProfileDonutSlice(
                id: item.id,
                title: item.title,
                count: item.count,
                share: item.share,
                rank: item.rank,
                accentKey: item.accentKey,
                symbolName: item.symbolName
            )
        }
    }
}

private struct ListeningProfilePanelShell<Content: View>: View {
    let title: String
    let systemImage: String
    let accentKey: HomeHotAccentKey?
    var onOpenDetail: (() -> Void)? = nil
    let content: Content

    init(
        title: String,
        systemImage: String,
        accentKey: HomeHotAccentKey?,
        onOpenDetail: (() -> Void)? = nil,
        @ViewBuilder content: () -> Content
    ) {
        self.title = title
        self.systemImage = systemImage
        self.accentKey = accentKey
        self.onOpenDetail = onOpenDetail
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center) {
                Label {
                    Text(title)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                } icon: {
                    Image(systemName: systemImage)
                        .font(.system(size: 12, weight: .bold))
                        .foregroundStyle((accentKey ?? .tide).solidColor)
                }

                Spacer(minLength: 8)

                if let onOpenDetail {
                    Button(action: onOpenDetail) {
                        HStack(spacing: 4) {
                            Text("查看全部")
                            Image(systemName: "chevron.right")
                                .font(.system(size: 9, weight: .bold))
                        }
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(SonicTheme.primary)
                    }
                    .buttonStyle(.plain)
                }
            }

            content
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .padding(14)
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(SonicTheme.card)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(SonicTheme.glassBorder, lineWidth: 1)
        )
    }
}

struct ArtistLadderCard: View, Equatable {
    static let homeMinimumWidth: CGFloat = 300

    let items: [HomeHotArtistPresentationItem]
    let artworkBaseURL: URL?
    var collectionCount: Int64? = nil
    var accentKey: HomeHotAccentKey? = nil
    var actionTitle: String? = nil
    var onAction: (() -> Void)? = nil

    static func == (lhs: ArtistLadderCard, rhs: ArtistLadderCard) -> Bool {
        lhs.items == rhs.items &&
        lhs.artworkBaseURL == rhs.artworkBaseURL &&
        lhs.collectionCount == rhs.collectionCount &&
        lhs.accentKey == rhs.accentKey &&
        lhs.actionTitle == rhs.actionTitle
    }

    var body: some View {
        GlassPanel(cornerRadius: 20, padding: 18) {
            VStack(alignment: .leading, spacing: 14) {
                HotModuleSectionHeader(
                    title: "热门艺术家",
                    subtitle: "汇总显示最有存在感的创作者。",
                    metricTag: collectionCount.map { "总：\(compactCount($0))" },
                    actionTitle: actionTitle,
                    onAction: onAction,
                    accentKey: accentKey
                )

                content
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
    }

    @ViewBuilder
    private var content: some View {
        if items.isEmpty {
            HotModuleEmptyState(
                title: "还没有艺术家热度",
                message: "播放记录再积累一点，这里会把最有存在感的创作者推上来。"
            )
        } else {
            VStack(spacing: 10) {
                ForEach(items) { item in
                    artistRow(item)
                }

                Spacer(minLength: 0)
            }
        }
    }

    private func artistRow(_ item: HomeHotArtistPresentationItem) -> some View {
        let emphasized = item.rank == 1
        return HStack(spacing: 12) {
            ArtistAvatarView(
                title: item.title,
                artworkPath: item.artworkPath,
                artworkBaseURL: artworkBaseURL,
                accentKey: item.accentKey,
                size: emphasized ? 44 : 38,
                monogramSize: emphasized ? 15 : 13
            )
            .equatable()
            .frame(width: emphasized ? 44 : 38, height: emphasized ? 44 : 38)

            VStack(alignment: .leading, spacing: 5) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    RankBadge(rank: item.rank, accentKey: item.accentKey)
                    Text(item.title)
                        .font(.system(size: emphasized ? 17 : 14, weight: emphasized ? .bold : .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(1)
                }

                Capsule()
                    .fill(SonicTheme.dynamicColor(light: .sonicWhite(0, alpha: 0.08), dark: .sonicWhite(1, alpha: 0.08)))
                    .frame(height: 7)
                    .overlay(alignment: .leading) {
                        Capsule()
                            .fill(item.accentKey.gradient)
                            .frame(maxWidth: CGFloat(max(28.0, 164.0 * item.relativeWeight)), maxHeight: 7)
                    }
            }

            Spacer(minLength: 10)

            VStack(alignment: .trailing, spacing: 3) {
                Text(compactCount(item.count))
                    .font(.system(size: emphasized ? 17 : 14, weight: .bold, design: .rounded))
                    .foregroundStyle(SonicTheme.textPrimary)
                if let secondaryCount = item.secondaryCount, secondaryCount != item.count {
                    Text("\(compactCount(secondaryCount)) 首")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, emphasized ? 12 : 10)
        .background(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .fill(item.accentKey.tintedSurface(opacity: emphasized ? 0.12 : 0.06))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .stroke(item.accentKey.tintedSurface(opacity: emphasized ? 0.18 : 0.10), lineWidth: 1)
        )
    }
}

private struct ArtistAvatarView: View, Equatable {
    let title: String
    let artworkPath: String?
    let artworkBaseURL: URL?
    let accentKey: HomeHotAccentKey
    let size: CGFloat
    let monogramSize: CGFloat

    static func == (lhs: ArtistAvatarView, rhs: ArtistAvatarView) -> Bool {
        lhs.title == rhs.title &&
        lhs.artworkPath == rhs.artworkPath &&
        lhs.artworkBaseURL == rhs.artworkBaseURL &&
        lhs.accentKey == rhs.accentKey &&
        lhs.size == rhs.size &&
        lhs.monogramSize == rhs.monogramSize
    }

    private var resolvedArtworkRequest: ImageRequest? {
        guard let resolved = ArtworkURLResolver.resolveArtworkPath(artworkPath, artworkBaseURL: artworkBaseURL),
              let url = URL(string: resolved) else {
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
            if let resolvedArtworkRequest {
                LazyImage(request: resolvedArtworkRequest) { state in
                    if let image = state.image {
                        image
                            .resizable()
                            .scaledToFill()
                    } else {
                        fallbackAvatar
                    }
                }
                .onDisappear(.cancel)
            } else {
                fallbackAvatar
            }
        }
        .frame(width: size, height: size)
        .clipShape(Circle())
        .overlay(
            Circle()
                .stroke(accentKey.tintedSurface(opacity: 0.14), lineWidth: 1)
        )
    }

    private var fallbackAvatar: some View {
        ZStack {
            Circle()
                .fill(accentKey.gradient)
            Text(artistMonogram(for: title))
                .font(.system(size: monogramSize, weight: .bold, design: .rounded))
                .foregroundStyle(.white.opacity(0.92))
        }
    }
}

struct AlbumShelfCard: View, Equatable {
    enum Style {
        case featureGrid
        case rail
        case compactGrid
    }

    static let homeMinimumWidth: CGFloat = 360

    let items: [HomeHotAlbumPresentationItem]
    let artworkBaseURL: URL?
    let style: Style
    var collectionCount: Int64? = nil
    var accentKey: HomeHotAccentKey? = nil
    var actionTitle: String? = nil
    var onAction: (() -> Void)? = nil
    let onAlbumTap: (Int64) -> Void

    static func == (lhs: AlbumShelfCard, rhs: AlbumShelfCard) -> Bool {
        lhs.items == rhs.items &&
        lhs.artworkBaseURL == rhs.artworkBaseURL &&
        lhs.style == rhs.style &&
        lhs.collectionCount == rhs.collectionCount &&
        lhs.accentKey == rhs.accentKey &&
        lhs.actionTitle == rhs.actionTitle
    }

    var body: some View {
        GlassPanel(cornerRadius: 20, padding: 18) {
            VStack(alignment: .leading, spacing: 14) {
                HotModuleSectionHeader(
                    title: "热门专辑",
                    subtitle: "统计最近30天的专辑",
                    metricTag: collectionCount.map { "总：\(compactCount($0))" },
                    actionTitle: actionTitle,
                    onAction: onAction,
                    accentKey: accentKey
                )

                content
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
    }

    @ViewBuilder
    private var content: some View {
        if items.isEmpty {
            HotModuleEmptyState(
                title: "还没有热门专辑",
                message: "等更多专辑进入播放循环，这里会优先展示最值得点开的封面。"
            )
        } else {
            switch style {
            case .featureGrid:
                featureGrid
            case .rail:
                rail
            case .compactGrid:
                compactGrid
            }
        }
    }

    private var featureGrid: some View {
        VStack(alignment: .leading, spacing: 12) {
            if let hero = items.first {
                albumFeatureCard(hero, artworkSize: 152, isHero: true)
            }

            StaticTwoColumnGrid(items: Array(items.dropFirst().prefix(4)), spacing: 10) { item in
                albumFeatureCard(item, artworkSize: 72, isHero: false)
            }

            Spacer(minLength: 0)
        }
    }

    private var rail: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 12) {
                ForEach(items) { item in
                    Button {
                        guard item.id > 0 else { return }
                        onAlbumTap(item.id)
                    } label: {
                        VStack(alignment: .leading, spacing: 9) {
                            rankArtwork(
                                rank: item.rank,
                                accentKey: item.accentKey,
                                size: item.rank == 1 ? 132 : 112,
                                cornerRadius: 18
                            ) {
                                ArtworkSquareView(
                                    artworkURL: resolvedArtworkURL(for: item),
                                    fallbackTitle: item.title,
                                    size: item.rank == 1 ? 132 : 112,
                                    cornerRadius: 18,
                                    style: .vivid
                                )
                                .equatable()
                            }
                            VStack(alignment: .leading, spacing: 3) {
                                Text(item.title)
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundStyle(SonicTheme.textPrimary)
                                    .lineLimit(2)
                                Text(item.subtitle)
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundStyle(SonicTheme.textSecondary)
                                    .lineLimit(1)
                                Text(compactCount(item.count))
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(SonicTheme.textSecondary)
                            }
                        }
                        .frame(width: item.rank == 1 ? 144 : 122, alignment: .leading)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var compactGrid: some View {
        LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 12) {
            ForEach(items) { item in
                Button {
                    guard item.id > 0 else { return }
                    onAlbumTap(item.id)
                } label: {
                    VStack(alignment: .leading, spacing: 8) {
                        rankArtwork(
                            rank: item.rank,
                            accentKey: item.accentKey,
                            size: 148,
                            cornerRadius: 20
                        ) {
                            ArtworkSquareView(
                                artworkURL: resolvedArtworkURL(for: item),
                                fallbackTitle: item.title,
                                size: 148,
                                cornerRadius: 20,
                                style: .vivid
                            )
                            .equatable()
                        }
                        Text(item.title)
                            .font(.system(size: 14, weight: item.rank == 1 ? .bold : .semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(2)
                        Text(item.subtitle)
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                        Text(compactCount(item.count))
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(SonicTheme.textSecondary)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .buttonStyle(.plain)
            }
        }
    }

    private func albumFeatureCard(_ item: HomeHotAlbumPresentationItem, artworkSize: CGFloat, isHero: Bool) -> some View {
        Button {
            guard item.id > 0 else { return }
            onAlbumTap(item.id)
        } label: {
            HStack(alignment: .center, spacing: 12) {
                rankArtwork(
                    rank: item.rank,
                    accentKey: item.accentKey,
                    size: artworkSize,
                    cornerRadius: isHero ? 24 : 16
                ) {
                    ArtworkSquareView(
                        artworkURL: resolvedArtworkURL(for: item),
                        fallbackTitle: item.title,
                        size: artworkSize,
                        cornerRadius: isHero ? 24 : 16,
                        style: .vivid
                    )
                    .equatable()
                }

                VStack(alignment: .leading, spacing: 7) {
                    Text(item.title)
                        .font(.system(size: isHero ? 20 : 15, weight: isHero ? .bold : .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(isHero ? 2 : 1)
                    Text(item.subtitle)
                        .font(.system(size: isHero ? 13 : 12, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                    Text("\(compactCount(item.count)) 次播放")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(SonicTheme.textSecondary)
                }

                Spacer(minLength: 0)
            }
            .padding(12)
            .background(
                RoundedRectangle(cornerRadius: isHero ? 26 : 18, style: .continuous)
                    .fill(item.accentKey.tintedSurface(opacity: isHero ? 0.12 : 0.06))
            )
            .overlay(
                RoundedRectangle(cornerRadius: isHero ? 26 : 18, style: .continuous)
                    .stroke(item.accentKey.tintedSurface(opacity: isHero ? 0.18 : 0.10), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
    }

    private func resolvedArtworkURL(for item: HomeHotAlbumPresentationItem) -> String? {
        ArtworkURLResolver.resolveArtworkPath(item.artworkPath, artworkBaseURL: artworkBaseURL)
    }
}

struct TrackShelfCard: View, Equatable {
    enum Style {
        case featureGrid
        case rail
        case compactGrid
    }

    static let homeMinimumWidth: CGFloat = 360

    let items: [HomeHotTrackPresentationItem]
    let artworkBaseURL: URL?
    let style: Style
    var visibleItemCount: Int = 5
    var totalTracksCount: Int64? = nil
    var accentKey: HomeHotAccentKey? = nil
    var actionTitle: String? = nil
    var onAction: (() -> Void)? = nil
    let onTrackTap: (TopTrack) -> Void

    static func == (lhs: TrackShelfCard, rhs: TrackShelfCard) -> Bool {
        lhs.items == rhs.items &&
        lhs.artworkBaseURL == rhs.artworkBaseURL &&
        lhs.style == rhs.style &&
        lhs.visibleItemCount == rhs.visibleItemCount &&
        lhs.totalTracksCount == rhs.totalTracksCount &&
        lhs.accentKey == rhs.accentKey &&
        lhs.actionTitle == rhs.actionTitle
    }

    var body: some View {
        GlassPanel(cornerRadius: 20, padding: 18) {
            VStack(alignment: .leading, spacing: 14) {
                HotModuleSectionHeader(
                    title: "热门曲目",
                    subtitle: "统计最近30天的曲目",
                    metricTag: totalTracksCount.map { "总：\(compactCount($0))" },
                    actionTitle: actionTitle,
                    onAction: onAction,
                    accentKey: accentKey
                )

                content
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
    }

    @ViewBuilder
    private var content: some View {
        if items.isEmpty {
            HotModuleEmptyState(
                title: "还没有热门曲目",
                message: "等更多单曲进入循环回放，这里会把最常回到耳边的歌推上来。"
            )
        } else {
            switch style {
            case .featureGrid:
                featureGrid
            case .rail:
                rail
            case .compactGrid:
                compactGrid
            }
        }
    }

    @ViewBuilder
    private var featureGrid: some View {
        let displayItems = Array(items.prefix(max(visibleItemCount, 0)))

        VStack(alignment: .leading, spacing: 12) {
            if let hero = displayItems.first {
                trackFeatureCard(hero, artworkSize: 152, isHero: true)
            }

            StaticTwoColumnGrid(items: Array(displayItems.dropFirst()), spacing: 10) { item in
                trackFeatureCard(item, artworkSize: 72, isHero: false)
            }

            Spacer(minLength: 0)
        }
    }

    private var rail: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 12) {
                ForEach(items) { item in
                    Button {
                        guard item.sourceTrack.trackID > 0 else { return }
                        onTrackTap(item.sourceTrack)
                    } label: {
                        VStack(alignment: .leading, spacing: 9) {
                            rankArtwork(
                                rank: item.rank,
                                accentKey: item.accentKey,
                                size: item.rank == 1 ? 132 : 112,
                                cornerRadius: 18
                            ) {
                                ArtworkSquareView(
                                    artworkURL: resolvedArtworkURL(for: item),
                                    fallbackTitle: item.title,
                                    size: item.rank == 1 ? 132 : 112,
                                    cornerRadius: 18,
                                    style: .vivid
                                )
                                .equatable()
                            }
                            VStack(alignment: .leading, spacing: 3) {
                                Text(item.title)
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundStyle(SonicTheme.textPrimary)
                                    .lineLimit(2)
                                Text(item.subtitle)
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundStyle(SonicTheme.textSecondary)
                                    .lineLimit(1)
                                Text(compactCount(item.count))
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(SonicTheme.textSecondary)
                            }
                        }
                        .frame(width: item.rank == 1 ? 144 : 122, alignment: .leading)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var compactGrid: some View {
        LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 12) {
            ForEach(items) { item in
                Button {
                    guard item.sourceTrack.trackID > 0 else { return }
                    onTrackTap(item.sourceTrack)
                } label: {
                    VStack(alignment: .leading, spacing: 8) {
                        rankArtwork(
                            rank: item.rank,
                            accentKey: item.accentKey,
                            size: 148,
                            cornerRadius: 20
                        ) {
                            ArtworkSquareView(
                                artworkURL: resolvedArtworkURL(for: item),
                                fallbackTitle: item.title,
                                size: 148,
                                cornerRadius: 20,
                                style: .vivid
                            )
                            .equatable()
                        }
                        Text(item.title)
                            .font(.system(size: 14, weight: item.rank == 1 ? .bold : .semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(2)
                        Text(item.subtitle)
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                        Text(compactCount(item.count))
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(SonicTheme.textSecondary)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .buttonStyle(.plain)
            }
        }
    }

    private func trackFeatureCard(_ item: HomeHotTrackPresentationItem, artworkSize: CGFloat, isHero: Bool) -> some View {
        Button {
            guard item.sourceTrack.trackID > 0 else { return }
            onTrackTap(item.sourceTrack)
        } label: {
            HStack(alignment: .center, spacing: 12) {
                rankArtwork(
                    rank: item.rank,
                    accentKey: item.accentKey,
                    size: artworkSize,
                    cornerRadius: isHero ? 24 : 16
                ) {
                    ArtworkSquareView(
                        artworkURL: resolvedArtworkURL(for: item),
                        fallbackTitle: item.title,
                        size: artworkSize,
                        cornerRadius: isHero ? 24 : 16,
                        style: .vivid
                    )
                    .equatable()
                }

                VStack(alignment: .leading, spacing: 7) {
                    Text(item.title)
                        .font(.system(size: isHero ? 20 : 15, weight: isHero ? .bold : .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(isHero ? 2 : 1)
                    Text(item.subtitle)
                        .font(.system(size: isHero ? 13 : 12, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                    if isHero, let tertiaryText = item.tertiaryText, tertiaryText.isEmpty == false {
                        Text(tertiaryText)
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary.opacity(0.88))
                            .lineLimit(1)
                    }
                    Text("\(compactCount(item.count)) 次播放")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(SonicTheme.textSecondary)
                }

                Spacer(minLength: 0)
            }
            .padding(12)
            .background(
                RoundedRectangle(cornerRadius: isHero ? 26 : 18, style: .continuous)
                    .fill(item.accentKey.tintedSurface(opacity: isHero ? 0.12 : 0.06))
            )
            .overlay(
                RoundedRectangle(cornerRadius: isHero ? 26 : 18, style: .continuous)
                    .stroke(item.accentKey.tintedSurface(opacity: isHero ? 0.18 : 0.10), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
    }

    private func resolvedArtworkURL(for item: HomeHotTrackPresentationItem) -> String? {
        ArtworkURLResolver.resolveArtworkPath(item.artworkPath, artworkBaseURL: artworkBaseURL)
    }
}

private func compactCount(_ value: Int) -> String {
    switch value {
    case 1_000_000...:
        return String(format: "%.1fm", Double(value) / 1_000_000)
    case 1_000...:
        return String(format: "%.1fk", Double(value) / 1_000)
    default:
        return "\(value)"
    }
}

private func compactCount(_ value: Int64) -> String {
    compactCount(Int(value))
}

private func percentLabel(_ value: Double) -> String {
    "\(Int((value * 100).rounded()))%"
}

private func rankLabel(for rank: Int) -> String {
    String(format: "#%02d", rank)
}

private struct ProfileDonutSlice: Identifiable {
    let id: String
    let title: String
    let count: Int
    let share: Double
    let rank: Int
    let accentKey: HomeHotAccentKey
    let symbolName: String
}

private struct ProfileLegendRow: View {
    let slice: ProfileDonutSlice
    let trailingText: String
    let accentKey: HomeHotAccentKey?
    var onTap: (() -> Void)? = nil

    var body: some View {
        Button {
            onTap?()
        } label: {
            HStack(spacing: 10) {
                Image(systemName: slice.symbolName)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(slice.accentKey.solidColor)
                    .frame(width: 28, height: 28)
                    .background(slice.accentKey.tintedSurface(opacity: 0.08), in: RoundedRectangle(cornerRadius: 9, style: .continuous))

                VStack(alignment: .leading, spacing: 4) {
                    HStack(alignment: .firstTextBaseline, spacing: 6) {
                        Text(slice.title)
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(1)
                        RankBadge(rank: slice.rank, accentKey: slice.accentKey)
                    }

                    Capsule()
                        .fill(SonicTheme.progressTrack)
                        .frame(height: 5)
                        .overlay(alignment: .leading) {
                            Capsule()
                                .fill(slice.accentKey.gradient)
                                .frame(maxWidth: CGFloat(max(20.0, 104.0 * max(slice.share, 0.18))), maxHeight: 5)
                        }
                }

                Spacer(minLength: 8)

                Text(trailingText)
                    .font(.system(size: 12, weight: .bold, design: .rounded))
                    .foregroundStyle(SonicTheme.textPrimary)

                if onTap != nil {
                    Image(systemName: "chevron.right")
                        .font(.system(size: 10, weight: .bold))
                        .foregroundStyle(SonicTheme.textSecondary.opacity(0.6))
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .background(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(slice.accentKey.tintedSurface(opacity: 0.05))
            )
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(slice.accentKey.tintedSurface(opacity: 0.08), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .disabled(onTap == nil)
    }
}

private struct CompactProfileLegendRow: View {
    let slice: ProfileDonutSlice
    let trailingText: String
    var onTap: (() -> Void)? = nil

    var body: some View {
        Button {
            onTap?()
        } label: {
            HStack(spacing: 8) {
                Image(systemName: slice.symbolName)
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(slice.accentKey.solidColor)
                    .frame(width: 22, height: 22)
                    .background(
                        slice.accentKey.tintedSurface(opacity: 0.08),
                        in: RoundedRectangle(cornerRadius: 7, style: .continuous)
                    )

                Text(slice.title)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(SonicTheme.textPrimary)
                    .lineLimit(1)

                Spacer(minLength: 4)

                Text(trailingText)
                    .font(.system(size: 11, weight: .bold, design: .rounded))
                    .foregroundStyle(SonicTheme.textSecondary)

                if onTap != nil {
                    Image(systemName: "chevron.right")
                        .font(.system(size: 9, weight: .bold))
                        .foregroundStyle(SonicTheme.textSecondary.opacity(0.5))
                }
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(slice.accentKey.tintedSurface(opacity: 0.04))
            )
        }
        .buttonStyle(.plain)
        .disabled(onTap == nil)
    }
}

struct RankBadge: View {
    enum Style {
        case subtle
        case light
        case prominent
        case inline
        case artwork
    }

    let rank: Int
    let accentKey: HomeHotAccentKey
    var style: Style = .subtle

    var body: some View {
        Text("#\(String(format: "%02d", rank))")
            .font(.system(size: style == .prominent ? 11 : (style == .light || style == .inline ? 10 : 9), weight: .bold, design: .monospaced))
            .foregroundStyle(textColor)
            .padding(.horizontal, style == .prominent ? 8 : (style == .light || style == .artwork ? 6 : 5))
            .padding(.vertical, style == .prominent ? 4 : 2)
            .background(backgroundColor, in: Capsule())
    }

    private var textColor: Color {
        switch style {
        case .subtle, .inline:
            return accentKey.solidColor
        case .light, .prominent, .artwork:
            return .white
        }
    }

    private var backgroundColor: Color {
        switch style {
        case .subtle, .inline:
            return accentKey.tintedSurface(opacity: 0.12)
        case .light:
            return Color.white.opacity(0.20)
        case .prominent, .artwork:
            return accentKey.solidColor.opacity(0.88)
        }
    }
}



private struct ProfileDonutChart: View {
    let slices: [ProfileDonutSlice]
    let centerBadge: (rank: Int, accentKey: HomeHotAccentKey)?
    let centerTitle: String
    let centerSubtitle: String
    var chartSize: CGFloat = 132
    var lineWidth: CGFloat = 14
    var showsCenterContent: Bool = true

    private var innerDiameter: CGFloat {
        max(0, chartSize - (lineWidth * 2) - 2)
    }

    private var isCompact: Bool {
        innerDiameter < 92
    }

    var body: some View {
        ZStack {
            ZStack {
                Circle()
                    .stroke(SonicTheme.progressTrack, style: StrokeStyle(lineWidth: lineWidth, lineCap: .round))

                ForEach(chartSegments) { segment in
                    Circle()
                        .trim(from: segment.start, to: segment.end)
                        .stroke(
                            segment.slice.accentKey.gradient,
                            style: StrokeStyle(lineWidth: lineWidth, lineCap: .round)
                        )
                }
            }
            .padding(lineWidth / 2 + 1)
            .rotationEffect(.degrees(-90))
            .drawingGroup()

            if showsCenterContent {
                VStack(spacing: isCompact ? 2.5 : 5) {
                    if let centerBadge {
                        RankBadge(rank: centerBadge.rank, accentKey: centerBadge.accentKey, style: .inline)
                    }
                    Text(centerTitle)
                        .font(.system(size: isCompact ? 11.5 : 13, weight: .bold))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(isCompact ? 1 : 2)
                        .minimumScaleFactor(isCompact ? 0.72 : 0.85)
                        .multilineTextAlignment(.center)
                    Text(centerSubtitle)
                        .font(.system(size: isCompact ? 9 : 10, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                        .minimumScaleFactor(isCompact ? 0.72 : 0.85)
                        .multilineTextAlignment(.center)
                }
                .frame(maxWidth: innerDiameter * (isCompact ? 0.78 : 0.82))
            }
        }
        .frame(width: chartSize, height: chartSize)
    }

    private var chartSegments: [ProfileDonutChartSegment] {
        let maxDisplaySlices = 8
        let visibleSlices = slices.filter { $0.share > 0 }
        let primarySlices = Array(visibleSlices.prefix(maxDisplaySlices))
        let total = max(visibleSlices.reduce(0.0) { $0 + $1.share }, 0.0001)
        let gap = primarySlices.count > 1 ? min(0.012, 0.06 / Double(primarySlices.count)) : 0.0
        var offset = 0.0

        var segments: [ProfileDonutChartSegment] = []
        for slice in primarySlices {
            let normalizedShare = slice.share / total
            guard normalizedShare > 0.005 else { continue }
            let segmentStart = offset + gap / 2
            let segmentEnd = min(offset + max(normalizedShare - gap / 2, 0.008), 0.999)
            offset += normalizedShare
            if segmentStart < segmentEnd {
                segments.append(ProfileDonutChartSegment(slice: slice, start: segmentStart, end: segmentEnd))
            }
        }

        if visibleSlices.count > maxDisplaySlices && offset < 0.98 {
            let remainingShare = max(1.0 - offset, 0.0)
            if remainingShare > 0.02 {
                let segmentStart = offset + gap / 2
                let segmentEnd = min(offset + max(remainingShare - gap / 2, 0.008), 0.999)
                if segmentStart < segmentEnd {
                    let otherSlice = ProfileDonutSlice(
                        id: "other_genres",
                        title: "其他",
                        count: 0,
                        share: remainingShare,
                        rank: maxDisplaySlices + 1,
                        accentKey: .slate,
                        symbolName: "ellipsis"
                    )
                    segments.append(ProfileDonutChartSegment(slice: otherSlice, start: segmentStart, end: segmentEnd))
                }
            }
        }

        return segments
    }
}

private struct ProfileDonutChartSegment: Identifiable {
    let slice: ProfileDonutSlice
    let start: Double
    let end: Double

    var id: String { slice.id }
}

@ViewBuilder
private func rankArtwork<Content: View>(
    rank: Int,
    accentKey: HomeHotAccentKey,
    size: CGFloat,
    cornerRadius: CGFloat,
    @ViewBuilder content: () -> Content
    ) -> some View {
        content()
        .frame(width: size, height: size)
        .overlay(alignment: .topLeading) {
            RankBadge(rank: rank, accentKey: accentKey, style: .artwork)
                .padding(4)
        }
        .overlay {
            RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                .stroke(accentKey.tintedSurface(opacity: rank == 1 ? 0.26 : 0.12), lineWidth: 1)
        }
}

private func artistMonogram(for value: String) -> String {
    value.trimmingCharacters(in: .whitespacesAndNewlines).first.map { String($0).uppercased() } ?? "A"
}

struct HotModuleEmptyState: View {
    let title: String
    let message: String

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(SonicTheme.textPrimary)
            Text(message)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(SonicTheme.textSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(14)
        .background(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .fill(SonicTheme.dynamicColor(light: .sonicWhite(1, alpha: 0.55), dark: .sonicWhite(0.08, alpha: 0.72)))
        )
    }
}

extension HomeHotAccentKey {
    var solidColor: Color {
        switch self {
        case .tide:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.18, 0.44, 0.76, 1),
                dark: .sonicRGBA(0.34, 0.60, 0.92, 1)
            )
        case .amber:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.78, 0.54, 0.16, 1),
                dark: .sonicRGBA(0.90, 0.67, 0.26, 1)
            )
        case .mint:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.17, 0.58, 0.50, 1),
                dark: .sonicRGBA(0.33, 0.74, 0.64, 1)
            )
        case .coral:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.76, 0.36, 0.31, 1),
                dark: .sonicRGBA(0.90, 0.50, 0.43, 1)
            )
        case .indigo:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.33, 0.39, 0.73, 1),
                dark: .sonicRGBA(0.49, 0.56, 0.90, 1)
            )
        case .slate:
            return SonicTheme.dynamicColor(
                light: .sonicRGBA(0.38, 0.44, 0.52, 1),
                dark: .sonicRGBA(0.55, 0.61, 0.70, 1)
            )
        }
    }

    var gradient: LinearGradient {
        LinearGradient(
            colors: [solidColor.opacity(0.92), solidColor.opacity(0.68)],
            startPoint: .topLeading,
            endPoint: .bottomTrailing
        )
    }

    func tintedSurface(opacity: Double) -> Color {
        solidColor.opacity(opacity)
    }
}

private struct StaticTwoColumnGrid<Item: Identifiable, Content: View>: View {
    let items: [Item]
    let spacing: CGFloat
    @ViewBuilder let content: (Item) -> Content

    var body: some View {
        let pairs = stride(from: 0, to: items.count, by: 2).map { index -> (Int, Item, Item?) in
            let first = items[index]
            let second = index + 1 < items.count ? items[index + 1] : nil
            return (index, first, second)
        }

        VStack(alignment: .leading, spacing: spacing) {
            ForEach(pairs, id: \.0) { _, first, second in
                HStack(alignment: .top, spacing: spacing) {
                    content(first)
                        .frame(maxWidth: .infinity, alignment: .topLeading)

                    if let second {
                        content(second)
                            .frame(maxWidth: .infinity, alignment: .topLeading)
                    } else {
                        Color.clear
                            .frame(maxWidth: .infinity, minHeight: 1)
                    }
                }
            }
        }
    }
}

// MARK: - 个人声音志（Sonic Journal）去框化视觉组件

struct SonicJournalMasthead: View, Equatable {
    let narrative: HomeJournalNarrative
    let selectedPeriod: Int
    var compact: Bool = false
    let onSelectPeriod: (Int) -> Void

    private let periodOptions: [Int] = [7, 30, 90, 365]

    private func periodTitle(for days: Int) -> String {
        days >= 365 ? "1年" : "\(days)天"
    }

    static func == (lhs: SonicJournalMasthead, rhs: SonicJournalMasthead) -> Bool {
        lhs.narrative == rhs.narrative &&
        lhs.selectedPeriod == rhs.selectedPeriod &&
        lhs.compact == rhs.compact
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 14) {
            if compact {
                VStack(alignment: .leading, spacing: 12) {
                    editorialHeadlines
                    periodSwitcher
                }
            } else {
                HStack(alignment: .bottom, spacing: 20) {
                    editorialHeadlines
                    Spacer(minLength: 16)
                    periodSwitcher
                }
            }

            Divider()
                .opacity(0.32)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(UIAccessibilityID.homeHero)
    }

    private var editorialHeadlines: some View {
        VStack(alignment: .leading, spacing: compact ? 6 : 8) {
            HStack(spacing: 6) {
                Circle()
                    .fill(HomeHotAccentKey.amber.solidColor)
                    .frame(width: 6, height: 6)
                Text(narrative.eyebrowText)
                    .font(SonicTypography.metaLabel(compact: compact))
                    .tracking(0.9)
                    .foregroundStyle(SonicTheme.textSecondary)
            }

            Text(narrative.headline)
                .font(SonicTypography.editorialTitle(compact: compact))
                .foregroundStyle(SonicTheme.textPrimary)
                .fixedSize(horizontal: false, vertical: true)

            Text(narrative.summaryLine)
                .font(SonicTypography.listSecondary(compact: compact))
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textSecondary)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    private var periodSwitcher: some View {
        HStack(spacing: 4) {
            ForEach(periodOptions, id: \.self) { days in
                let isSelected = selectedPeriod == days
                Button {
                    onSelectPeriod(days)
                } label: {
                    Text(periodTitle(for: days))
                        .font(.system(size: compact ? 13 : 12, weight: isSelected ? .semibold : .medium))
                        .foregroundStyle(isSelected ? SonicTheme.textPrimary : SonicTheme.textSecondary)
                        .padding(.horizontal, compact ? 8 : 12)
                        .padding(.vertical, compact ? 7 : 5)
                        .frame(maxWidth: compact ? .infinity : nil, minHeight: compact ? 34 : 26)
                        .background {
                            if isSelected {
                                Capsule()
                                    .fill(
                                        compact
                                            ? SonicTheme.dynamicColor(
                                                light: .sonicRGBA(1.0, 0.99, 0.96, 0.96),
                                                dark: .sonicRGBA(0.90, 0.67, 0.26, 0.22)
                                            )
                                            : HomeHotAccentKey.amber.solidColor.opacity(0.20)
                                    )
                                    .shadow(color: compact ? Color.black.opacity(0.06) : .clear, radius: 3, x: 0, y: 1)
                            }
                        }
                        .contentShape(Capsule())
                }
                .buttonStyle(.plain)
            }
        }
        .padding(3)
        .frame(maxWidth: compact ? .infinity : nil)
        .background(
            Capsule()
                .fill(SonicTheme.dynamicColor(light: .sonicWhite(0, alpha: 0.055), dark: .sonicWhite(1, alpha: 0.06)))
        )
        .overlay(
            Capsule()
                .stroke(SonicTheme.glassBorder, lineWidth: compact ? 0.5 : 0.8)
        )
    }
}

struct SonicJournalAlbumStage: View, Equatable {
    let items: [HomeHotAlbumPresentationItem]
    let artworkBaseURL: URL?
    var apiBaseURL: URL? = nil
    var totalAlbumsCount: Int64? = nil
    var periodDays: Int = 30
    var maxCompanions: Int = 3
    var compact: Bool = false
    let onAlbumTap: (Int64) -> Void

    @Environment(\.colorSchemeContrast) private var colorSchemeContrast

    /// 根据可用宽度动态推算可完整容纳的副唱片数量，不写死固定张数
    static func recommendedMaxCompanions(forAvailableWidth availableWidth: CGFloat) -> Int {
        // 主封面 208 + 间距 20 = 228；每张副封面 88 + 间距 12 = 100
        let companionBudget = max(availableWidth - 228, 0)
        return max(1, Int((companionBudget + 12) / 100))
    }

    private var stageTitle: String {
        if compact {
            if periodDays <= 7 { return "本周常听唱片" }
            if periodDays <= 31 { return "本月常听唱片" }
            if periodDays <= 95 { return "本季常听唱片" }
            return "年度常听唱片"
        } else {
            if periodDays <= 7 { return "本周主打唱片" }
            if periodDays <= 31 { return "本月主打唱片" }
            if periodDays <= 95 { return "本季主打唱片" }
            return "年度主打唱片"
        }
    }

    static func == (lhs: SonicJournalAlbumStage, rhs: SonicJournalAlbumStage) -> Bool {
        lhs.items == rhs.items &&
        lhs.artworkBaseURL == rhs.artworkBaseURL &&
        lhs.apiBaseURL == rhs.apiBaseURL &&
        lhs.totalAlbumsCount == rhs.totalAlbumsCount &&
        lhs.periodDays == rhs.periodDays &&
        lhs.maxCompanions == rhs.maxCompanions &&
        lhs.compact == rhs.compact
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 14 : 14) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Text(stageTitle)
                    .font(.system(size: compact ? 15 : 13.5, weight: .semibold))
                    .foregroundStyle(compact ? SonicTheme.textPrimary : SonicTheme.textSecondary)

                Spacer()

                if compact, let totalAlbumsCount, totalAlbumsCount > 0 {
                    Text("共 \(compactCount(totalAlbumsCount)) 张")
                        .font(SonicTypography.metaLabel(compact: compact))
                        .monospacedDigit()
                        .foregroundStyle(SonicTheme.textSecondary)
                }
            }

            if let hero = items.first {
                if compact {
                    compactGallery(hero: hero, companions: Array(items.dropFirst().prefix(5)))
                } else {
                    regularStage(hero: hero, companions: Array(items.dropFirst().prefix(max(maxCompanions, 1))))
                }
            } else {
                Text("等更多唱片进入你的播放循环，这里会点亮本季主打黑胶。")
                    .font(SonicTypography.listSecondary(compact: compact))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .padding(.vertical, 20)
            }
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
    }

    private func regularStage(hero: HomeHotAlbumPresentationItem, companions: [HomeHotAlbumPresentationItem]) -> some View {
        let increasedContrast = colorSchemeContrast == .increased
        return HStack(alignment: .top, spacing: 20) {
            Button {
                guard hero.id > 0 else { return }
                onAlbumTap(hero.id)
            } label: {
                ArtworkSquareView(
                    artworkURL: resolvedArtworkURL(for: hero),
                    fallbackTitle: hero.title,
                    size: 208,
                    cornerRadius: 14,
                    style: .vivid
                )
                .equatable()
                .overlay(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .stroke(
                            increasedContrast ? SonicTheme.highContrastBorder : Color.white.opacity(0.20),
                            lineWidth: increasedContrast ? 1.4 : 1
                        )
                )
                .shadow(color: Color.black.opacity(0.22), radius: 16, x: 0, y: 10)
            }
            .buttonStyle(.plain)

            VStack(alignment: .leading, spacing: 10) {
                Button {
                    guard hero.id > 0 else { return }
                    onAlbumTap(hero.id)
                } label: {
                    VStack(alignment: .leading, spacing: 5) {
                        Text(hero.title)
                            .font(SonicTypography.editorialTitle(compact: false))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(2)
                            .multilineTextAlignment(.leading)

                        Text(hero.subtitle)
                            .font(SonicTypography.heroSubtitle(compact: true))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)

                        HStack(spacing: 8) {
                            Text("\(compactCount(hero.count)) 次聆听")
                                .font(SonicTypography.metaLabel())
                                .monospacedDigit()
                                .foregroundStyle(SonicTheme.amberAccent)
                                .padding(.horizontal, 9)
                                .padding(.vertical, 3)
                                .background(SonicTheme.amberAccent.opacity(0.14), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                                .overlay(
                                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                                        .stroke(SonicTheme.amberAccent.opacity(0.32), lineWidth: 0.8)
                                )
                        }
                        .padding(.top, 2)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if !companions.isEmpty {
                    Spacer(minLength: 4)

                    HStack(alignment: .top, spacing: 12) {
                        ForEach(companions) { item in
                            companionAlbumTile(item, artworkSize: 88, showSubtitle: false)
                                .frame(width: 88, alignment: .leading)
                        }
                    }
                }
            }
            .frame(maxWidth: .infinity, minHeight: 208, alignment: .topLeading)
        }
    }

    private func compactGallery(hero: HomeHotAlbumPresentationItem, companions: [HomeHotAlbumPresentationItem]) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 14) {
                companionAlbumTile(hero, artworkSize: 210, isHeroTile: true)
                    .frame(width: 210)

                ForEach(companions) { item in
                    companionAlbumTile(item, artworkSize: 192, isHeroTile: false)
                        .frame(width: 192)
                }
            }
        }
    }

    private func companionAlbumTile(
        _ item: HomeHotAlbumPresentationItem,
        artworkSize: CGFloat,
        isHeroTile: Bool = false,
        showSubtitle: Bool = true
    ) -> some View {
        let tileCornerRadius: CGFloat = compact ? 18 : (showSubtitle ? 14 : 10)
        return Button {
            guard item.id > 0 else { return }
            onAlbumTap(item.id)
        } label: {
            VStack(alignment: .leading, spacing: showSubtitle ? 8 : 6) {
                ArtworkSquareView(
                    artworkURL: resolvedArtworkURL(for: item),
                    fallbackTitle: item.title,
                    size: artworkSize,
                    cornerRadius: tileCornerRadius,
                    style: .vivid
                )
                .equatable()
                .overlay(
                    RoundedRectangle(cornerRadius: tileCornerRadius, style: .continuous)
                        .stroke(Color.white.opacity(0.18), lineWidth: 0.8)
                )
                .shadow(color: Color.black.opacity(isHeroTile ? 0.16 : 0.10), radius: isHeroTile ? 12 : 8, x: 0, y: 5)

                if showSubtitle {
                    if compact {
                        HStack(spacing: 4) {
                            Text(item.title)
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundStyle(SonicTheme.textPrimary)
                                .lineLimit(1)
                            Text("· \(item.subtitle)")
                                .font(.system(size: 12, weight: .regular))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .lineLimit(1)
                            Text("· \(compactCount(item.count))次")
                                .font(.system(size: 12, weight: .regular))
                                .monospacedDigit()
                                .foregroundStyle(SonicTheme.textSecondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                                .layoutPriority(2)
                        }
                    } else {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(item.title)
                                .font(SonicTypography.listPrimary(compact: compact))
                                .foregroundStyle(SonicTheme.textPrimary)
                                .lineLimit(1)

                            Text("\(item.subtitle) · \(compactCount(item.count))次")
                                .font(SonicTypography.metaLabel(compact: compact))
                                .monospacedDigit()
                                .foregroundStyle(SonicTheme.textSecondary)
                                .lineLimit(1)
                        }
                    }
                } else {
                    Text(item.title)
                        .font(.system(size: 11.5, weight: .regular))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help("\(item.title) — \(item.subtitle) · \(compactCount(item.count)) 次")
    }

    private func resolvedArtworkURL(for item: HomeHotAlbumPresentationItem) -> String? {
        ArtworkURLResolver.resolveArtworkPath(item.artworkPath, artworkBaseURL: artworkBaseURL, apiBaseURL: apiBaseURL)
    }
}

struct SonicJournalArtistStrip: View, Equatable {
    enum ArtistStripMode: String, CaseIterable {
        case plays = "播放最多"
        case tracks = "收歌最全"
    }

    let items: [HomeHotArtistPresentationItem]
    var itemsByTracks: [HomeHotArtistPresentationItem] = []
    let artworkBaseURL: URL?
    var totalArtistsCount: Int64? = nil
    var availableWidth: CGFloat = 960
    var compact: Bool = false

    @State private var mode: ArtistStripMode = .plays

    static func == (lhs: SonicJournalArtistStrip, rhs: SonicJournalArtistStrip) -> Bool {
        lhs.items == rhs.items &&
        lhs.itemsByTracks == rhs.itemsByTracks &&
        lhs.artworkBaseURL == rhs.artworkBaseURL &&
        lhs.totalArtistsCount == rhs.totalArtistsCount &&
        abs(lhs.availableWidth - rhs.availableWidth) < 1 &&
        lhs.compact == rhs.compact
    }

    @Environment(\.openArtistsTabAction) private var openArtistsTab

    private var activeItems: [HomeHotArtistPresentationItem] {
        switch mode {
        case .plays:
            return items
        case .tracks:
            return itemsByTracks.isEmpty ? items : itemsByTracks
        }
    }

    private var visibleItems: [HomeHotArtistPresentationItem] {
        let source = activeItems
        if compact {
            return Array(source.prefix(10))
        }
        let targetCount = max(6, min(14, Int((availableWidth + 16) / 100)))
        return Array(source.prefix(min(source.count, targetCount)))
    }

    var body: some View {
        let list = visibleItems
        if !list.isEmpty {
            VStack(alignment: .leading, spacing: 14) {
                HStack(alignment: .center, spacing: 10) {
                    HStack(spacing: 6) {
                        Image(systemName: "person.2")
                            .font(.system(size: compact ? 13 : 12.5, weight: .semibold))
                            .foregroundStyle(SonicTheme.amberAccent)
                        Text("常听创作者")
                            .font(.system(size: compact ? 15 : 13.5, weight: .semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                    }

                    if !itemsByTracks.isEmpty {
                        HStack(spacing: 2) {
                            ForEach(ArtistStripMode.allCases, id: \.self) { option in
                                let selected = mode == option
                                Button {
                                    mode = option
                                } label: {
                                    Text(option.rawValue)
                                        .font(.system(size: 11, weight: selected ? .semibold : .medium))
                                        .foregroundStyle(selected ? SonicTheme.textPrimary : SonicTheme.textSecondary)
                                        .padding(.horizontal, 8)
                                        .padding(.vertical, 3)
                                        .background(
                                            Capsule(style: .continuous)
                                                .fill(selected ? SonicTheme.amberAccent.opacity(0.18) : Color.clear)
                                        )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(2)
                        .background(
                            Capsule(style: .continuous)
                                .fill(Color.primary.opacity(0.05))
                        )
                    }

                    Spacer()

                    if let totalArtistsCount, totalArtistsCount > 0 {
                        if let openArtistsTab {
                            Button {
                                openArtistsTab()
                            } label: {
                                HStack(spacing: 3) {
                                    Text("全部 \(compactCount(totalArtistsCount)) 位")
                                        .font(SonicTypography.metaLabel(compact: compact))
                                        .monospacedDigit()
                                    Image(systemName: "arrow.right")
                                        .font(.system(size: 10, weight: .semibold))
                                }
                                .foregroundStyle(SonicTheme.primary)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            #if os(macOS)
                            .onHover { hovering in
                                if hovering { NSCursor.pointingHand.push() } else { NSCursor.pop() }
                            }
                            #endif
                        } else {
                            Text("\(compactCount(totalArtistsCount)) 位档案艺人")
                                .font(SonicTypography.metaLabel(compact: compact))
                                .monospacedDigit()
                                .foregroundStyle(SonicTheme.textSecondary)
                        }
                    }
                }

                if compact {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(alignment: .top, spacing: 16) {
                            ForEach(list) { item in
                                artistTile(item, width: 72)
                            }
                        }
                        .padding(.vertical, 2)
                    }
                } else {
                    HStack(alignment: .top, spacing: 12) {
                        ForEach(list) { item in
                            artistTile(item, width: nil)
                                .frame(maxWidth: .infinity)
                        }
                    }
                    .padding(.vertical, 2)
                }
            }
        }
    }

    private func artistTile(_ item: HomeHotArtistPresentationItem, width: CGFloat?) -> some View {
        let countSuffix = mode == .tracks ? "首" : "次"
        return ArtistNavigationTrigger(artistName: item.title) {
            VStack(spacing: 8) {
                ArtistAvatarView(
                    title: item.title,
                    artworkPath: item.artworkPath,
                    artworkBaseURL: artworkBaseURL,
                    accentKey: .amber,
                    size: compact ? 52 : 56,
                    monogramSize: compact ? 17 : 18
                )
                .equatable()

                VStack(spacing: 2) {
                    Text(item.title)
                        .font(SonicTypography.metaValue(compact: compact))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(1)
                    Text("\(compactCount(item.count))\(countSuffix)")
                        .font(SonicTypography.metaLabel(compact: compact))
                        .monospacedDigit()
                        .foregroundStyle(SonicTheme.textSecondary)
                }
                .frame(width: width)
            }
            .contentShape(Rectangle())
        }
    }
}

struct SonicJournalTrackList: View, Equatable {
    let items: [HomeHotTrackPresentationItem]
    let artworkBaseURL: URL?
    var totalTracksCount: Int64? = nil
    var compact: Bool = false
    var actionTitle: String? = nil
    var onAction: (() -> Void)? = nil
    let onTrackTap: (TopTrack) -> Void

    static func == (lhs: SonicJournalTrackList, rhs: SonicJournalTrackList) -> Bool {
        lhs.items == rhs.items &&
        lhs.artworkBaseURL == rhs.artworkBaseURL &&
        lhs.totalTracksCount == rhs.totalTracksCount &&
        lhs.compact == rhs.compact &&
        lhs.actionTitle == rhs.actionTitle
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 12) {
            HStack(alignment: .center, spacing: 8) {
                HStack(spacing: 6) {
                    Image(systemName: "play.circle")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(SonicTheme.amberAccent)
                    Text("单曲循环")
                        .font(.system(size: compact ? 15 : 13.5, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                }

                Spacer()

                if let actionTitle, let onAction {
                    Button(actionTitle, action: onAction)
                        .font(SonicTypography.metaValue(compact: compact))
                        .foregroundStyle(SonicTheme.amberAccent)
                        .buttonStyle(.plain)
                }
            }

            if items.isEmpty {
                Text("等更多单曲进入循环回放，这里会记录最常回到耳边的旋律。")
                    .font(SonicTypography.listSecondary(compact: compact))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .padding(.vertical, 12)
            } else {
                LazyVStack(spacing: 0) {
                    ForEach(items) { item in
                        trackRow(item)
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
    }

    private func trackRow(_ item: HomeHotTrackPresentationItem) -> some View {
        Button {
            guard item.sourceTrack.trackID > 0 else { return }
            onTrackTap(item.sourceTrack)
        } label: {
            HStack(alignment: .center, spacing: 10) {
                Text(String(format: "%02d", item.rank))
                    .font(SonicTypography.monoMeta(compact: compact))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .frame(width: 20, alignment: .leading)

                ArtworkSquareView(
                    artworkURL: ArtworkURLResolver.resolveArtworkPath(item.artworkPath, artworkBaseURL: artworkBaseURL),
                    fallbackTitle: item.title,
                    size: compact ? 36 : 34,
                    cornerRadius: 7,
                    style: .subtle
                )
                .equatable()

                VStack(alignment: .leading, spacing: 2) {
                    Text(item.title)
                        .font(.system(size: compact ? 14 : 13.5, weight: .medium))
                        .foregroundStyle(SonicTheme.textPrimary)
                        .lineLimit(1)

                    Text(item.subtitle)
                        .font(.system(size: compact ? 12 : 11.5, weight: .regular))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(1)
                }
                .layoutPriority(1)

                DottedGuideLine()
                    .frame(minWidth: 16, maxWidth: .infinity)
                    .frame(height: 1)
                    .padding(.horizontal, 6)

                HStack(spacing: 8) {
                    Text("\(compactCount(item.count)) 次")
                        .font(.system(size: compact ? 12.5 : 12, weight: .medium))
                        .monospacedDigit()
                        .foregroundStyle(SonicTheme.textSecondary)

                    Circle()
                        .fill(item.rank <= 3 ? SonicTheme.amberAccent : Color.clear)
                        .frame(width: 6, height: 6)
                }
            }
            .padding(.vertical, compact ? 8 : 7)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}

private struct DottedGuideLine: View {
    var body: some View {
        GeometryReader { proxy in
            Path { path in
                let y = proxy.size.height * 0.5
                path.move(to: CGPoint(x: 0, y: y))
                path.addLine(to: CGPoint(x: proxy.size.width, y: y))
            }
            .stroke(
                SonicTheme.textSecondary.opacity(0.24),
                style: StrokeStyle(lineWidth: 1, dash: [2, 4])
            )
        }
    }
}

/// 第二屏首篇：音眸卷首专栏（左主评导语含封面 + 右 4 篇目录札记，0 新增后端接口）
struct SonicJournalInsightMagazineSection: View, Equatable {
    let items: [InsightSummary]
    var artworkBaseURL: URL? = nil
    var artworkLookup: [String: String] = [:]
    var resolvedArtworkURLs: [Int64: String] = [:]
    var compact: Bool = false
    let onSelectInsight: (InsightSummary) -> Void
    var onOpenAll: (() -> Void)? = nil

    static func == (lhs: SonicJournalInsightMagazineSection, rhs: SonicJournalInsightMagazineSection) -> Bool {
        lhs.items == rhs.items &&
        lhs.artworkBaseURL == rhs.artworkBaseURL &&
        lhs.artworkLookup == rhs.artworkLookup &&
        lhs.resolvedArtworkURLs == rhs.resolvedArtworkURLs &&
        lhs.compact == rhs.compact
    }

    static func buildArtworkLookup(
        albums: [HomeHotAlbumPresentationItem],
        recentPlays: [RecentPlayRecord]
    ) -> [String: String] {
        var lookup: [String: String] = [:]
        for album in albums {
            guard let path = album.artworkPath, !path.isEmpty else { continue }
            let pairKey = lookupKey(artist: album.subtitle, album: album.title)
            if lookup[pairKey] == nil {
                lookup[pairKey] = path
            }
            let titleKey = normalizeToken(album.title)
            if lookup[titleKey] == nil {
                lookup[titleKey] = path
            }
        }
        for play in recentPlays {
            guard let path = play.coverArtPath, !path.isEmpty else { continue }
            let pairKey = lookupKey(artist: play.artist, album: play.album)
            if lookup[pairKey] == nil {
                lookup[pairKey] = path
            }
            let titleKey = normalizeToken(play.album)
            if lookup[titleKey] == nil {
                lookup[titleKey] = path
            }
        }
        return lookup
    }

    private static func lookupKey(artist: String, album: String) -> String {
        "\(normalizeToken(artist))::\(normalizeToken(album))"
    }

    private static func normalizeToken(_ raw: String) -> String {
        raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }

    private func resolvedArtworkURL(for summary: InsightSummary) -> String? {
        if let direct = resolvedArtworkURLs[summary.id], !direct.isEmpty {
            return direct
        }
        let pairKey = Self.lookupKey(artist: summary.artist, album: summary.album)
        if let raw = artworkLookup[pairKey] ?? artworkLookup[Self.normalizeToken(summary.album)] {
            return ArtworkURLResolver.resolveArtworkPath(raw, artworkBaseURL: artworkBaseURL)
        }
        return nil
    }

    var body: some View {
        if let lead = items.first {
            let directory = Array(items.dropFirst().prefix(4))
            VStack(alignment: .leading, spacing: compact ? 16 : 18) {
                HStack(alignment: .center, spacing: 8) {
                    HStack(spacing: 6) {
                        Image(systemName: "sparkles")
                            .font(.system(size: compact ? 13 : 12.5, weight: .semibold))
                            .foregroundStyle(SonicTheme.amberAccent)
                        Text("音眸卷首专栏")
                            .font(.system(size: compact ? 15 : 13.5, weight: .semibold))
                            .foregroundStyle(SonicTheme.textPrimary)
                    }

                    Spacer()

                    if let onOpenAll {
                        Button(action: onOpenAll) {
                            HStack(spacing: 4) {
                                Text("进入音眸")
                                Image(systemName: "arrow.right")
                                    .font(.system(size: 11, weight: .semibold))
                            }
                            .font(SonicTypography.metaValue(compact: compact))
                            .foregroundStyle(SonicTheme.amberAccent)
                        }
                        .buttonStyle(.plain)
                    }
                }

                if compact || directory.isEmpty {
                    VStack(alignment: .leading, spacing: 18) {
                        leadEditorialFeature(lead)
                        if !directory.isEmpty {
                            Divider()
                                .opacity(0.24)
                            directoryColumn(directory)
                        }
                    }
                } else {
                    HStack(alignment: .top, spacing: 28) {
                        leadEditorialFeature(lead)
                            .frame(maxWidth: .infinity, alignment: .topLeading)

                        Rectangle()
                            .fill(Color.primary.opacity(0.08))
                            .frame(width: 1)
                            .padding(.vertical, 4)

                        directoryColumn(directory)
                            .frame(maxWidth: .infinity, alignment: .topLeading)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .topLeading)
        }
    }

    private func leadEditorialFeature(_ lead: InsightSummary) -> some View {
        let modelTag = (lead.llmProvider?.isEmpty == false ? lead.llmProvider! : "AI 乐评")
        let kindLabel = lead.isAlbum ? "专辑深读" : "单曲深读"
        let summaryText = (lead.analysisSummary?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false)
            ? lead.analysisSummary!
            : "点击展开歌词对照、和声结构与创作背景解析。"

        return Button {
            onSelectInsight(lead)
        } label: {
            VStack(alignment: .leading, spacing: 12) {
                HStack(spacing: 6) {
                    Circle()
                        .fill(SonicTheme.amberAccent)
                        .frame(width: 5, height: 5)
                    Text("\(kindLabel) · \(modelTag)")
                        .font(SonicTypography.metaLabel(compact: compact))
                        .foregroundStyle(SonicTheme.amberAccent)
                        .lineLimit(1)
                }

                HStack(alignment: .center, spacing: 14) {
                    ArtworkSquareView(
                        artworkURL: resolvedArtworkURL(for: lead),
                        fallbackTitle: lead.displayTitle,
                        size: 52,
                        cornerRadius: 8,
                        style: .vivid
                    )
                    .equatable()
                    .overlay(
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .stroke(SonicTheme.amberAccent.opacity(0.24), lineWidth: 0.8)
                    )

                    VStack(alignment: .leading, spacing: 4) {
                        Text(lead.displayTitle)
                            .font(SonicTypography.editorialTitle(compact: true))
                            .foregroundStyle(SonicTheme.textPrimary)
                            .lineLimit(2)
                            .multilineTextAlignment(.leading)

                        Text(lead.displaySubtitle)
                            .font(SonicTypography.listSecondary(compact: compact))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }
                }

                HStack(alignment: .top, spacing: 12) {
                    RoundedRectangle(cornerRadius: 1.5, style: .continuous)
                        .fill(SonicTheme.amberAccent.opacity(0.85))
                        .frame(width: 2.5)
                        .padding(.vertical, 2)

                    Text(summaryText)
                        .font(.system(size: compact ? 13.5 : 13, weight: .regular))
                        .lineSpacing(5)
                        .foregroundStyle(SonicTheme.textPrimary.opacity(0.88))
                        .lineLimit(5)
                        .multilineTextAlignment(.leading)
                }
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, 2)

                HStack(spacing: 4) {
                    Text("阅读完整乐评")
                    Image(systemName: "chevron.right")
                        .font(.system(size: 10, weight: .semibold))
                }
                .font(SonicTypography.metaValue(compact: compact))
                .foregroundStyle(SonicTheme.amberAccent)
                .padding(.top, 2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func directoryColumn(_ items: [InsightSummary]) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                let isLast = index == items.count - 1
                Button {
                    onSelectInsight(item)
                } label: {
                    HStack(alignment: .center, spacing: 12) {
                        Text(String(format: "%02d", index + 2))
                            .font(SonicTypography.monoMeta(compact: compact))
                            .foregroundStyle(SonicTheme.amberAccent.opacity(0.88))
                            .frame(width: 20, alignment: .leading)

                        ArtworkSquareView(
                            artworkURL: resolvedArtworkURL(for: item),
                            fallbackTitle: item.displayTitle,
                            size: 32,
                            cornerRadius: 6,
                            style: .subtle
                        )
                        .equatable()

                        VStack(alignment: .leading, spacing: 2) {
                            Text(item.displayTitle)
                                .font(.system(size: compact ? 14 : 13.5, weight: .medium))
                                .foregroundStyle(SonicTheme.textPrimary)
                                .lineLimit(1)

                            Text(item.displaySubtitle)
                                .font(.system(size: compact ? 12 : 11.5, weight: .regular))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .lineLimit(1)

                            if let summary = item.analysisSummary?.trimmingCharacters(in: .whitespacesAndNewlines),
                               !summary.isEmpty {
                                Text(summary)
                                    .font(.system(size: 11.5, weight: .regular))
                                    .foregroundStyle(SonicTheme.textSecondary.opacity(0.86))
                                    .lineLimit(1)
                                    .padding(.top, 1)
                            }
                        }

                        Spacer(minLength: 6)

                        Image(systemName: "chevron.right")
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary.opacity(0.55))
                    }
                    .padding(.vertical, 9)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if !isLast {
                    Divider()
                        .opacity(0.18)
                        .padding(.leading, 64)
                }
            }
        }
    }
}

/// 第二画布中层（1:1 居中竖线）：左「全站声音档案」2×2 数字刻度 × 右「90 天聆听生物钟」昼夜分布
struct SonicJournalArchiveOverviewSection: View, Equatable {
    let totalPlaysCount: Int64?
    let totalAlbumsCount: Int64?
    let totalTracksCount: Int64?
    let totalArtistsCount: Int64?
    let clock: HomeListeningClockSummary
    var wideLayout: Bool = true
    var compact: Bool = false

    static func == (lhs: SonicJournalArchiveOverviewSection, rhs: SonicJournalArchiveOverviewSection) -> Bool {
        lhs.totalPlaysCount == rhs.totalPlaysCount &&
        lhs.totalAlbumsCount == rhs.totalAlbumsCount &&
        lhs.totalTracksCount == rhs.totalTracksCount &&
        lhs.totalArtistsCount == rhs.totalArtistsCount &&
        lhs.clock == rhs.clock &&
        lhs.wideLayout == rhs.wideLayout &&
        lhs.compact == rhs.compact
    }

    var body: some View {
        if wideLayout && !compact {
            HStack(alignment: .top, spacing: 28) {
                archiveMetricsColumn
                    .frame(maxWidth: .infinity, alignment: .topLeading)

                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(width: 1)
                    .padding(.vertical, 4)

                listeningClockColumn
                    .frame(maxWidth: .infinity, alignment: .topLeading)
            }
        } else {
            VStack(alignment: .leading, spacing: 20) {
                archiveMetricsColumn
                Divider().opacity(0.24)
                listeningClockColumn
            }
        }
    }

    private var archiveMetricsColumn: some View {
        let cells: [(label: String, value: Int64?, unit: String)] = [
            ("历史总聆听", totalPlaysCount, "次播放"),
            ("收录专辑", totalAlbumsCount, "张唱片"),
            ("曲库曲目", totalTracksCount, "首作品"),
            ("档案艺人", totalArtistsCount, "位创作者")
        ]

        return VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 6) {
                Image(systemName: "archivebox")
                    .font(.system(size: compact ? 13 : 12.5, weight: .semibold))
                    .foregroundStyle(SonicTheme.amberAccent)
                Text("全站声音档案")
                    .font(.system(size: compact ? 15 : 13.5, weight: .semibold))
                    .foregroundStyle(SonicTheme.textPrimary)
            }

            LazyVGrid(
                columns: [
                    GridItem(.flexible(minimum: 120), spacing: 24, alignment: .leading),
                    GridItem(.flexible(minimum: 120), spacing: 24, alignment: .leading)
                ],
                alignment: .leading,
                spacing: 16
            ) {
                ForEach(cells, id: \.label) { cell in
                    VStack(alignment: .leading, spacing: 3) {
                        Text(cell.label)
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary)

                        HStack(alignment: .firstTextBaseline, spacing: 5) {
                            Text(formattedMetric(cell.value))
                                .font(.system(size: 24, weight: .semibold, design: .serif))
                                .monospacedDigit()
                                .foregroundStyle(SonicTheme.textPrimary)

                            Text(cell.unit)
                                .font(.system(size: 11, weight: .regular))
                                .foregroundStyle(SonicTheme.textSecondary.opacity(0.85))
                        }
                    }
                }
            }
        }
    }

    private var listeningClockColumn: some View {
        let peakSlotID = clock.slots.max(by: { $0.count < $1.count })?.id

        return VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center, spacing: 8) {
                HStack(spacing: 6) {
                    Image(systemName: "clock")
                        .font(.system(size: compact ? 13 : 12.5, weight: .semibold))
                        .foregroundStyle(SonicTheme.amberAccent)
                    Text("90 天聆听生物钟")
                        .font(.system(size: compact ? 15 : 13.5, weight: .semibold))
                        .foregroundStyle(SonicTheme.textPrimary)
                }

                Spacer(minLength: 8)

                HStack(spacing: 6) {
                    if clock.dailyAverage > 0 {
                        badgeLabel("日均 \(clock.dailyAverage) 次")
                    }
                    if let peakDate = clock.peakDateLabel, clock.peakCount > 0 {
                        badgeLabel("峰值 \(peakDate) · \(clock.peakCount) 次")
                    }
                }
            }

            if !clock.headline.isEmpty {
                Text(clock.headline)
                    .font(.system(size: 12, weight: .regular))
                    .foregroundStyle(SonicTheme.textSecondary)
                    .lineLimit(1)
            }

            VStack(spacing: 8) {
                ForEach(clock.slots) { slot in
                    let isDominant = slot.count > 0 && slot.id == peakSlotID
                    let pct = Int((slot.share * 100).rounded())

                    HStack(spacing: 10) {
                        Text("\(slot.title) \(slot.rangeText)")
                            .font(.system(size: 11, weight: isDominant ? .semibold : .regular, design: .monospaced))
                            .foregroundStyle(isDominant ? SonicTheme.textPrimary : SonicTheme.textSecondary)
                            .frame(width: 78, alignment: .leading)

                        GeometryReader { proxy in
                            let fillWidth = max(slot.share > 0 ? 4 : 0, proxy.size.width * slot.share)
                            ZStack(alignment: .leading) {
                                Capsule(style: .continuous)
                                    .fill(Color.primary.opacity(0.06))
                                Capsule(style: .continuous)
                                    .fill(
                                        isDominant
                                            ? SonicTheme.amberAccent
                                            : SonicTheme.amberAccent.opacity(0.45)
                                    )
                                    .frame(width: fillWidth)
                            }
                        }
                        .frame(height: 6)

                        Text("\(pct)%")
                            .font(.system(size: 11, weight: isDominant ? .semibold : .regular, design: .monospaced))
                            .monospacedDigit()
                            .foregroundStyle(isDominant ? SonicTheme.amberAccent : SonicTheme.textSecondary)
                            .frame(width: 34, alignment: .trailing)
                    }
                }
            }
        }
    }

    private func badgeLabel(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 10.5, weight: .medium, design: .monospaced))
            .foregroundStyle(SonicTheme.amberAccent)
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .background(
                Capsule(style: .continuous)
                    .fill(SonicTheme.amberAccent.opacity(0.12))
            )
    }

    private func formattedMetric(_ value: Int64?) -> String {
        guard let value, value > 0 else { return "—" }
        return value.formatted()
    }
}

/// iPhone 紧凑单行暖琥珀金脉冲条（最新日期在左，点击展开详细热力图）
struct SonicJournalCompactPulseStrip: View, Equatable {
    let points: [TrendPoint]
    let hourlyData: [HourlyData]
    let periodDays: Int
    let onExpand: () -> Void

    private let slotCount = 28

    static func == (lhs: SonicJournalCompactPulseStrip, rhs: SonicJournalCompactPulseStrip) -> Bool {
        lhs.points == rhs.points &&
        lhs.hourlyData == rhs.hourlyData &&
        lhs.periodDays == rhs.periodDays
    }

    private var expandTitle: String {
        let targetDays = max(periodDays, 90)
        return targetDays >= 365 ? "展开 1年" : "展开 \(targetDays) 天"
    }

    private var stripMetrics: (totalPlays: Int, peakCount: Int, levels: [Int]) {
        let dailyValues: [(date: String, count: Int)]
        if !points.isEmpty {
            dailyValues = points.map { ($0.date, max(0, $0.count)) }
        } else {
            dailyValues = hourlyData.map { entry in
                let total = (0..<24).reduce(0) { $0 + max(0, entry.countForHour($1)) }
                return (entry.date, total)
            }
        }

        let sorted = dailyValues.sorted { $0.date > $1.date }
        let totalPlays = sorted.reduce(0) { $0 + $1.count }
        let peakCount = sorted.map(\.count).max() ?? 0

        var bucketCounts = Array(repeating: 0, count: slotCount)
        let totalDays = sorted.count
        if totalDays > 0 {
            for (index, item) in sorted.enumerated() {
                let col = totalDays >= slotCount
                    ? min(slotCount - 1, index * slotCount / totalDays)
                    : min(slotCount - 1, index)
                bucketCounts[col] += item.count
            }
        }

        let bucketPeak = bucketCounts.max() ?? 0
        let levels = bucketCounts.map { value -> Int in
            guard bucketPeak > 0, value > 0 else { return 0 }
            let ratio = Double(value) / Double(bucketPeak)
            switch ratio {
            case 0.72...: return 4
            case 0.45...: return 3
            case 0.22...: return 2
            default: return 1
            }
        }
        return (totalPlays, peakCount, levels)
    }

    var body: some View {
        let metrics = stripMetrics

        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .center) {
                Text("聆听节律")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(SonicTheme.textPrimary)

                Spacer()

                Button(action: onExpand) {
                    HStack(spacing: 4) {
                        Text(expandTitle)
                        Image(systemName: "chevron.right")
                            .font(.system(size: 11, weight: .semibold))
                    }
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundStyle(SonicTheme.amberAccent)
                }
                .buttonStyle(.plain)
            }

            HStack(spacing: 3) {
                ForEach(0..<slotCount, id: \.self) { index in
                    RoundedRectangle(cornerRadius: 2.5, style: .continuous)
                        .fill(SonicJournalPulsePanel.cellColor(level: metrics.levels[index]))
                        .frame(maxWidth: .infinity)
                        .frame(height: 10)
                }
            }
            .contentShape(Rectangle())
            .onTapGesture(perform: onExpand)

            Text("\(metrics.totalPlays.formatted()) 播放 · 峰值 \(metrics.peakCount)")
                .font(.system(size: 12, weight: .regular))
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textSecondary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityIdentifier(UIAccessibilityID.homeTrendSection)
    }
}

/// iPhone 暖琥珀金流派与播放渠道并排双环（去框化、复用唯一暖琥珀金环实现）
struct SonicJournalAmberProfileRingsSection: View, Equatable {
    let genres: [HomeHotGenrePresentationItem]
    let sources: [HomeHotSourcePresentationItem]
    let onSelect: (ListeningProfileDetailMode) -> Void

    static func == (lhs: SonicJournalAmberProfileRingsSection, rhs: SonicJournalAmberProfileRingsSection) -> Bool {
        lhs.genres == rhs.genres && lhs.sources == rhs.sources
    }

    var body: some View {
        let topGenres = Array(genres.prefix(3))
        let topSources = Array(sources.prefix(3))

        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 6) {
                Image(systemName: "waveform.path.ecg")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(SonicTheme.amberAccent)
                Text("声音风味与渠道")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(SonicTheme.textPrimary)
            }

            HStack(alignment: .center, spacing: 14) {
                ringColumn(
                    counts: topGenres.map(\.count),
                    legends: legendItems(from: topGenres.map { ($0.title, $0.count) }),
                    emptyText: "等待流派聚合",
                    mode: .genre
                )
                .frame(maxWidth: .infinity, alignment: .leading)

                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(width: 1, height: 50)

                ringColumn(
                    counts: topSources.map(\.count),
                    legends: legendItems(from: topSources.map { ($0.title, $0.count) }),
                    emptyText: "等待渠道统计",
                    mode: .source
                )
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func legendItems(from rows: [(String, Int)]) -> [(title: String, percentage: Int)] {
        let total = max(rows.reduce(0) { $0 + max($1.1, 0) }, 1)
        return rows.map { title, count in
            let pct = Int((Double(max(count, 0)) / Double(total) * 100).rounded())
            return (title, pct)
        }
    }

    private func ringColumn(
        counts: [Int],
        legends: [(title: String, percentage: Int)],
        emptyText: String,
        mode: ListeningProfileDetailMode
    ) -> some View {
        let totalCount = max(counts.reduce(0) { $0 + max($1, 0) }, 1)

        return Button {
            onSelect(mode)
        } label: {
            HStack(alignment: .center, spacing: 10) {
                AmberMonochromeDonutRing(counts: counts, totalCount: totalCount, lineWidth: 8)
                    .frame(width: 52, height: 52)

                if legends.isEmpty {
                    Text(emptyText)
                        .font(.system(size: 11.5, weight: .regular))
                        .foregroundStyle(SonicTheme.textSecondary)
                } else {
                    VStack(alignment: .leading, spacing: 4) {
                        ForEach(Array(legends.enumerated()), id: \.offset) { index, row in
                            HStack(spacing: 5) {
                                Circle()
                                    .fill(SonicJournalPulsePanel.amberRingShades[min(index, SonicJournalPulsePanel.amberRingShades.count - 1)])
                                    .frame(width: 5, height: 5)
                                Text(row.title)
                                    .font(.system(size: 11.5, weight: .regular))
                                    .foregroundStyle(SonicTheme.textSecondary)
                                    .lineLimit(1)
                                Text("\(row.percentage)%")
                                    .font(.system(size: 11.5, weight: .medium))
                                    .monospacedDigit()
                                    .foregroundStyle(SonicTheme.textPrimary.opacity(0.88))
                            }
                        }
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}
