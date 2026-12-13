import SwiftUI
import Foundation

private enum InsightWorkbenchSelection: Hashable {
    case primary
    case history(Int64)
}

private struct InsightWorkbenchVersionCard: Identifiable {
    let id: Int64
    let selection: InsightWorkbenchSelection
    let title: String
    let provider: String?
    let createdAt: String?
    let score: Int?
    let feedbackStatusText: String
    let analysisSummary: String?
    let badges: [String]
}

private func compareInsightWorkbenchVersionCards(
    _ lhs: InsightWorkbenchVersionCard,
    _ rhs: InsightWorkbenchVersionCard
) -> Bool {
    let lhsScore = lhs.score ?? 0
    let rhsScore = rhs.score ?? 0
    if lhsScore != rhsScore {
        return lhsScore > rhsScore
    }

    let lhsCreatedAt = lhs.createdAt ?? ""
    let rhsCreatedAt = rhs.createdAt ?? ""
    if lhsCreatedAt != rhsCreatedAt {
        return lhsCreatedAt > rhsCreatedAt
    }

    return lhs.id > rhs.id
}

private enum InsightWorkbenchDeviceClass {
    case phone
    case pad
    case desktop

    static var current: InsightWorkbenchDeviceClass {
        #if os(iOS)
        switch UIDevice.current.userInterfaceIdiom {
        case .phone:
            return .phone
        case .pad:
            return .pad
        case .mac:
            return .desktop
        default:
            return .desktop
        }
        #else
        return .desktop
        #endif
    }
}

private struct InsightWorkbenchLayoutMetrics {
    let outerPadding: CGFloat
    let pageSectionSpacing: CGFloat
    let headerContentSpacing: CGFloat
    let headerBadgeSpacing: CGFloat
    let contentSpacing: CGFloat
    let columnSpacing: CGFloat
    let railWidth: CGFloat

    static func make(for deviceClass: InsightWorkbenchDeviceClass) -> InsightWorkbenchLayoutMetrics {
        switch deviceClass {
        case .phone:
            return InsightWorkbenchLayoutMetrics(
                outerPadding: 16,
                pageSectionSpacing: 20,
                headerContentSpacing: 14,
                headerBadgeSpacing: 10,
                contentSpacing: 14,
                columnSpacing: 14,
                railWidth: .infinity
            )
        case .pad:
            return InsightWorkbenchLayoutMetrics(
                outerPadding: 24,
                pageSectionSpacing: 24,
                headerContentSpacing: 18,
                headerBadgeSpacing: 12,
                contentSpacing: 18,
                columnSpacing: 18,
                railWidth: 320
            )
        case .desktop:
            return InsightWorkbenchLayoutMetrics(
                outerPadding: 32,
                pageSectionSpacing: 28,
                headerContentSpacing: 22,
                headerBadgeSpacing: 12,
                contentSpacing: 24,
                columnSpacing: 24,
                railWidth: 336
            )
        }
    }
}

struct InsightDetailView: View {
    @EnvironmentObject private var store: AppStore

    let insight: Insight
    let allInsights: [Insight]
    @Binding var selectedInsightIndex: Int
    @Binding var insightViewMode: InsightViewMode
    let showsContextHeader: Bool

    @StateObject private var feedbackViewModel = InsightFeedbackViewModel()
    @State private var historySummaries: [InsightSummary] = []
    @State private var recommendedInsightID: Int64?
    @State private var selectedWorkbenchVersion: InsightWorkbenchSelection = .primary
    @State private var primaryInsightOverride: Insight?
    @State private var historyPreviewInsight: Insight?
    @State private var historyPreviewCache: [Int64: Insight] = [:]
    @State private var historyLoading: Bool = false
    @State private var historyPreviewLoading: Bool = false
    @State private var historyErrorMessage: String?
    @State private var historyPreviewErrorMessage: String?
    @State private var historyLoadedForInsightID: Int64?
    @State private var historyPreviewRequestToken = UUID()
    @State private var historyPreviewTask: Task<Void, Never>?
    @State private var isVersionRailExpanded: Bool = false

    init(
        insight: Insight,
        allInsights: [Insight] = [],
        selectedInsightIndex: Binding<Int> = .constant(0),
        insightViewMode: Binding<InsightViewMode> = .constant(.current),
        showsContextHeader: Bool = true
    ) {
        self.insight = insight
        self.allInsights = allInsights
        self._selectedInsightIndex = selectedInsightIndex
        self._insightViewMode = insightViewMode
        self.showsContextHeader = showsContextHeader
    }

    private var isPhoneLayout: Bool {
        deviceClass == .phone
    }

    private var deviceClass: InsightWorkbenchDeviceClass {
        InsightWorkbenchDeviceClass.current
    }

    private var layoutMetrics: InsightWorkbenchLayoutMetrics {
        .make(for: deviceClass)
    }

    private var versionCards: [InsightWorkbenchVersionCard] {
        let primaryInsight = primaryWorkbenchInsight
        let currentScore = summaryForInsightID(primaryInsight.id)?.totalScore ?? primaryInsight.totalScore ?? 0
        let currentCard = InsightWorkbenchVersionCard(
            id: primaryInsight.id,
            selection: .primary,
            title: "当前推荐",
            provider: primaryInsight.llmProvider,
            createdAt: primaryInsight.createdAt,
            score: currentScore,
            feedbackStatusText: summaryForInsightID(primaryInsight.id)?.feedbackStatusText ?? "未评价",
            analysisSummary: primaryInsight.analysisSummary,
            badges: primaryVersionBadges
        )
        let historyCards = availableHistorySummaries.map { summary in
            InsightWorkbenchVersionCard(
                id: summary.id,
                selection: .history(summary.id),
                title: "历史版本",
                provider: summary.llmProvider,
                createdAt: summary.createdAt,
                score: summary.totalScore,
                feedbackStatusText: summary.feedbackStatusText,
                analysisSummary: summary.analysisSummary,
                badges: badges(for: summary)
            )
        }
        return ([currentCard] + historyCards).sorted(by: compareInsightWorkbenchVersionCards)
    }

    private var availableHistorySummaries: [InsightSummary] {
        historySummaries.filter { $0.id != primaryWorkbenchInsight.id }
    }

    private var primaryWorkbenchInsight: Insight {
        primaryInsightOverride ?? insight
    }

    private var selectedHistoryInsightID: Int64? {
        guard case let .history(id) = selectedWorkbenchVersion else { return nil }
        return id
    }

    private var displayedInsightID: Int64 {
        if let preview = historyPreviewInsight,
           preview.id == selectedHistoryInsightID {
            return preview.id
        }
        if let selectedHistoryInsightID {
            return selectedHistoryInsightID
        }
        return primaryWorkbenchInsight.id
    }

    private var displayedInsight: Insight {
        if let preview = historyPreviewInsight,
           preview.id == selectedHistoryInsightID {
            return preview
        }
        return primaryWorkbenchInsight
    }

    private var versionCountText: String {
        "共 \(1 + availableHistorySummaries.count) 个版本"
    }

    private var bestVersionID: Int64? {
        let currentInsight = primaryWorkbenchInsight
        let currentScore = summaryForInsightID(currentInsight.id)?.totalScore ?? currentInsight.totalScore ?? 0
        let historyBest = availableHistorySummaries.max { lhs, rhs in
            lhs.totalScore < rhs.totalScore
        }
        if let historyBest, historyBest.totalScore > currentScore {
            return historyBest.id
        }
        return currentInsight.id
    }

    private var feedbackTaskToken: String {
        guard let server = store.currentServer else { return "no-server" }
        return "\(server.id.uuidString)-\(displayedInsightID)"
    }

    private var historyLoadToken: String {
        "\(insight.id)"
    }

    var body: some View {
        Group {
            if showsContextHeader {
                ViewportScrollView { _ in
                    workbenchBody
                        .padding(layoutMetrics.outerPadding)
                }
                .navigationTitle("音眸详情")
            } else {
                workbenchBody
            }
        }
        .task(id: feedbackTaskToken) {
            await loadFeedbackIfNeeded()
        }
        .task(id: historyLoadToken) {
            await loadHistoryIfNeeded()
        }
        .onChange(of: insight.id) { _, newValue in
            if selectedInsightIndex != 0 {
                selectedInsightIndex = 0
            }
            cancelHistoryPreview()
            recommendedInsightID = nil
            selectedWorkbenchVersion = .primary
            isVersionRailExpanded = false
            primaryInsightOverride = nil
            historyPreviewInsight = nil
            historyPreviewCache = [:]
            historySummaries = []
            historyLoadedForInsightID = nil
            historyErrorMessage = nil
            historyPreviewErrorMessage = nil
            if newValue > 0 {
                feedbackViewModel.reset()
            }
        }
    }

    private var workbenchBody: some View {
        VStack(alignment: .leading, spacing: layoutMetrics.pageSectionSpacing) {
            if showsContextHeader {
                InsightDetailHeader(insight: insight)
            }

            VStack(alignment: .leading, spacing: layoutMetrics.headerContentSpacing) {
                workbenchHeader
                workbenchContent
            }
        }
        .textSelection(.enabled)
    }

    private var workbenchHeader: some View {
        InsightWorkbenchHeaderBar(
            subtitle: versionCards.count > 1
                ? "默认展示推荐版本，点击胶囊可快速切换历史版本对比。"
                : "沉浸阅读排版，专注查看当前音眸解读内容。",
            versionCountText: versionCountText,
            cards: versionCards,
            selectedSelection: selectedWorkbenchVersion,
            isCompact: isPhoneLayout,
            isRailExpanded: isVersionRailExpanded,
            onSelectCard: selectVersionCard,
            onToggleRail: {
                withAnimation(.easeInOut(duration: 0.18)) {
                    isVersionRailExpanded.toggle()
                }
            }
        )
    }

    @ViewBuilder
    private var workbenchContent: some View {
        let shouldShowRail = versionCards.count > 1 && isVersionRailExpanded
        if !shouldShowRail {
            versionPreviewCard
                .frame(maxWidth: .infinity, alignment: .topLeading)
        } else if isPhoneLayout {
            VStack(alignment: .leading, spacing: layoutMetrics.contentSpacing) {
                versionRailCard
                versionPreviewCard
            }
        } else {
            HStack(alignment: .top, spacing: layoutMetrics.columnSpacing) {
                versionRailCard
                    .frame(maxWidth: layoutMetrics.railWidth)
                versionPreviewCard
                    .frame(maxWidth: .infinity, alignment: .topLeading)
            }
        }
    }

    private func selectVersionCard(_ card: InsightWorkbenchVersionCard) {
        switch card.selection {
        case .primary:
            selectPrimaryVersion()
        case let .history(id):
            guard let summary = availableHistorySummaries.first(where: { $0.id == id }) else { return }
            selectHistorySummary(summary)
        }
    }

    private var versionRailCard: some View {
        DetailSectionCard(title: "版本列表", compact: isPhoneLayout) {
            VStack(alignment: .leading, spacing: 12) {
                Text("版本按总分降序排列，分数相同再按创建时间新旧排序。")
                    .font(SonicTypography.listSecondary(compact: isPhoneLayout))
                    .foregroundStyle(SonicTheme.textSecondary)
                if historyLoading && availableHistorySummaries.isEmpty {
                    ProgressView("正在加载历史版本...")
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.vertical, 12)
                } else {
                    VStack(spacing: 10) {
                        if let historyErrorMessage, availableHistorySummaries.isEmpty {
                            Text(historyErrorMessage)
                                .font(SonicTypography.listSecondary(compact: isPhoneLayout))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(.vertical, 8)
                        }

                        ForEach(versionCards) { card in
                            InsightWorkbenchVersionRow(
                                title: card.title,
                                provider: card.provider,
                                createdAt: card.createdAt,
                                score: card.score,
                                feedbackStatusText: card.feedbackStatusText,
                                analysisSummary: card.analysisSummary,
                                isSelected: selectedWorkbenchVersion == card.selection,
                                badges: card.badges
                            ) {
                                selectVersionCard(card)
                            }
                        }
                    }
                }
            }
        }
    }

    private var versionPreviewCard: some View {
        DetailSectionCard(title: previewCardTitle, compact: isPhoneLayout) {
            VStack(alignment: .leading, spacing: 16) {
                if historyPreviewLoading {
                    ProgressView("正在加载所选版本...")
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.vertical, 18)
                } else if let historyPreviewErrorMessage {
                    versionPreviewErrorState(message: historyPreviewErrorMessage)
                } else {
                    previewIdentityLine

                    InsightPrimaryContentView(
                        insight: displayedInsight,
                        style: isPhoneLayout ? .phoneCompact : .detail,
                        emptyTitle: "暂无音眸",
                        emptySubtitle: "当前选中版本还没有可展示的音眸内容。"
                    )

                    InsightFeedbackSection(
                        summary: feedbackViewModel.summary,
                        history: feedbackViewModel.history,
                        isLoading: feedbackViewModel.isLoading,
                        isSubmitting: feedbackViewModel.isSubmitting,
                        errorMessage: feedbackViewModel.errorMessage,
                        isCompact: isPhoneLayout,
                        onHelpful: submitHelpfulFeedback,
                        onSubmitIssue: submitIssueFeedback
                    )
                }
            }
        }
    }

    private func loadHistoryIfNeeded() async {
        guard let server = store.currentServer else {
            historyLoading = false
            historyErrorMessage = "当前未连接服务器"
            return
        }
        guard historyLoadedForInsightID != insight.id else { return }

        historyLoading = true
        historyErrorMessage = nil
        historyPreviewErrorMessage = nil
        historyPreviewInsight = nil
        do {
            let response = try await InsightAPIClient.fetchTrackInsightHistory(using: server, id: insight.id)
            historySummaries = response.insights
            recommendedInsightID = response.recommendedInsightID
            historyLoadedForInsightID = insight.id
            await loadPrimaryInsightIfNeeded(recommendedID: response.recommendedInsightID, server: server)
            if case let .history(id) = selectedWorkbenchVersion,
               !availableHistorySummaries.contains(where: { $0.id == id }) {
                selectedWorkbenchVersion = .primary
                historyPreviewInsight = nil
            }
        } catch {
            historyErrorMessage = "历史版本加载失败"
        }
        historyLoading = false
    }

    private func selectPrimaryVersion() {
        cancelHistoryPreview()
        selectedWorkbenchVersion = .primary
        historyPreviewRequestToken = UUID()
        historyPreviewInsight = nil
        historyPreviewErrorMessage = nil
        historyPreviewLoading = false
    }

    private func selectHistorySummary(_ summary: InsightSummary) {
        guard selectedWorkbenchVersion != .history(summary.id) || historyPreviewInsight?.id != summary.id else { return }
        cancelHistoryPreview()
        selectedWorkbenchVersion = .history(summary.id)
        historyPreviewErrorMessage = nil
        if let cached = historyPreviewCache[summary.id] {
            historyPreviewInsight = cached
            historyPreviewLoading = false
            return
        }
        historyPreviewInsight = nil
        historyPreviewLoading = true
        let requestToken = UUID()
        historyPreviewRequestToken = requestToken
        historyPreviewTask = Task {
            await loadHistoryPreview(id: summary.id, requestToken: requestToken)
        }
    }

    private func loadHistoryPreview(id: Int64, requestToken: UUID) async {
        guard let server = store.currentServer else {
            historyPreviewLoading = false
            historyPreviewErrorMessage = "当前未连接服务器"
            return
        }

        historyPreviewLoading = true
        historyPreviewErrorMessage = nil
        do {
            let detail = try await InsightAPIClient.fetchTrackInsightDetail(using: server, id: id)
            try Task.checkCancellation()
            guard requestToken == historyPreviewRequestToken else { return }
            historyPreviewInsight = detail
            historyPreviewCache[id] = detail
        } catch is CancellationError {
            return
        } catch {
            guard requestToken == historyPreviewRequestToken else { return }
            historyPreviewErrorMessage = "历史版本详情加载失败"
        }
        if requestToken == historyPreviewRequestToken {
            historyPreviewTask = nil
            historyPreviewLoading = false
        }
    }

    private func loadFeedbackIfNeeded() async {
        guard let server = store.currentServer else {
            feedbackViewModel.reset()
            return
        }

        await feedbackViewModel.load(using: server, insightID: displayedInsightID, targetType: .track)
    }

    private func submitHelpfulFeedback() {
        guard let server = store.currentServer else { return }
        Task {
            await feedbackViewModel.submitHelpful(using: server, insightID: displayedInsightID, targetType: .track)
        }
    }

    private func submitIssueFeedback(_ draft: InsightIssueDraft) {
        guard let server = store.currentServer else { return }
        Task {
            await feedbackViewModel.submitIssue(using: server, insightID: displayedInsightID, targetType: .track, draft: draft)
        }
    }

    private func cancelHistoryPreview() {
        historyPreviewTask?.cancel()
        historyPreviewTask = nil
    }

    private var previewCardTitle: String {
        selectedHistoryInsightID == nil ? "当前推荐版本" : "版本预览"
    }

    private var primaryVersionBadges: [String] {
        var items = ["当前推荐"]
        if latestVersionID == primaryWorkbenchInsight.id {
            items.append("最新")
        }
        if bestVersionID == primaryWorkbenchInsight.id {
            items.append("最佳")
        }
        return items
    }

    private func badges(for summary: InsightSummary) -> [String] {
        var items: [String] = []
        if summary.id == bestVersionID {
            items.append("最佳")
        }
        return items
    }

    private func summaryForInsightID(_ id: Int64) -> InsightSummary? {
        historySummaries.first(where: { $0.id == id })
    }

    private var latestVersionID: Int64? {
        historySummaries.max { lhs, rhs in
            let leftCreatedAt = lhs.createdAt ?? ""
            let rightCreatedAt = rhs.createdAt ?? ""
            if leftCreatedAt != rightCreatedAt {
                return leftCreatedAt < rightCreatedAt
            }
            return lhs.id < rhs.id
        }?.id ?? primaryWorkbenchInsight.id
    }

    private func loadPrimaryInsightIfNeeded(recommendedID: Int64?, server: ServerConfig) async {
        guard let recommendedID, recommendedID > 0 else {
            primaryInsightOverride = nil
            return
        }
        guard recommendedID != insight.id else {
            primaryInsightOverride = nil
            return
        }
        if let cached = historyPreviewCache[recommendedID] {
            primaryInsightOverride = cached
            return
        }
        do {
            let detail = try await InsightAPIClient.fetchTrackInsightDetail(using: server, id: recommendedID)
            historyPreviewCache[recommendedID] = detail
            primaryInsightOverride = detail
        } catch {
            primaryInsightOverride = nil
        }
    }

    @ViewBuilder
    private var previewIdentityLine: some View {
        HStack(alignment: .center, spacing: 8) {
            Text(selectedHistoryInsightID == nil ? "当前推荐版本" : "已选历史版本")
                .font(SonicTypography.metaLabel(compact: isPhoneLayout))
                .foregroundStyle(SonicTheme.textSecondary)
            if let providerLine = displayedInsight.providerLine {
                Text(providerLine)
                    .font(SonicTypography.metaLabel(compact: isPhoneLayout))
                    .foregroundStyle(SonicTheme.textSecondary)
            }
            Spacer()
        }
    }

    @ViewBuilder
    private func versionPreviewErrorState(message: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(message)
                .font(SonicTypography.readingBody(compact: isPhoneLayout))
                .foregroundStyle(SonicTheme.textSecondary)
            Button("返回当前推荐版本") {
                selectPrimaryVersion()
            }
            .buttonStyle(.bordered)
        }
        .padding(.vertical, 8)
    }
}

struct AlbumInsightDetailView: View {
    @EnvironmentObject private var store: AppStore

    let insight: AlbumInsight
    let allInsights: [AlbumInsight]
    @Binding var selectedInsightIndex: Int
    @Binding var insightViewMode: InsightViewMode
    let showsContextHeader: Bool

    @StateObject private var feedbackViewModel = InsightFeedbackViewModel()
    @State private var historySummaries: [InsightSummary] = []
    @State private var recommendedInsightID: Int64?
    @State private var selectedWorkbenchVersion: InsightWorkbenchSelection = .primary
    @State private var primaryInsightOverride: AlbumInsight?
    @State private var historyPreviewInsight: AlbumInsight?
    @State private var historyPreviewCache: [Int64: AlbumInsight] = [:]
    @State private var historyLoading: Bool = false
    @State private var historyPreviewLoading: Bool = false
    @State private var historyErrorMessage: String?
    @State private var historyPreviewErrorMessage: String?
    @State private var historyLoadedForInsightID: Int64?
    @State private var historyPreviewRequestToken = UUID()
    @State private var historyPreviewTask: Task<Void, Never>?
    @State private var isVersionRailExpanded: Bool = false

    init(
        insight: AlbumInsight,
        allInsights: [AlbumInsight] = [],
        selectedInsightIndex: Binding<Int> = .constant(0),
        insightViewMode: Binding<InsightViewMode> = .constant(.current),
        showsContextHeader: Bool = true
    ) {
        self.insight = insight
        self.allInsights = allInsights
        self._selectedInsightIndex = selectedInsightIndex
        self._insightViewMode = insightViewMode
        self.showsContextHeader = showsContextHeader
    }

    private var isPhoneLayout: Bool {
        deviceClass == .phone
    }

    private var deviceClass: InsightWorkbenchDeviceClass {
        InsightWorkbenchDeviceClass.current
    }

    private var layoutMetrics: InsightWorkbenchLayoutMetrics {
        .make(for: deviceClass)
    }

    private var versionCards: [InsightWorkbenchVersionCard] {
        let primaryInsight = primaryWorkbenchInsight
        let currentScore = summaryForInsightID(primaryInsight.id)?.totalScore ?? 0
        let currentCard = InsightWorkbenchVersionCard(
            id: primaryInsight.id,
            selection: .primary,
            title: "当前推荐",
            provider: primaryInsight.llmProvider,
            createdAt: primaryInsight.createdAt,
            score: currentScore,
            feedbackStatusText: summaryForInsightID(primaryInsight.id)?.feedbackStatusText ?? "未评价",
            analysisSummary: primaryInsight.analysisSummary,
            badges: primaryVersionBadges
        )
        let historyCards = availableHistorySummaries.map { summary in
            InsightWorkbenchVersionCard(
                id: summary.id,
                selection: .history(summary.id),
                title: "历史版本",
                provider: summary.llmProvider,
                createdAt: summary.createdAt,
                score: summary.totalScore,
                feedbackStatusText: summary.feedbackStatusText,
                analysisSummary: summary.analysisSummary,
                badges: badges(for: summary)
            )
        }
        return ([currentCard] + historyCards).sorted(by: compareInsightWorkbenchVersionCards)
    }

    private var availableHistorySummaries: [InsightSummary] {
        historySummaries.filter { $0.id != primaryWorkbenchInsight.id }
    }

    private var primaryWorkbenchInsight: AlbumInsight {
        primaryInsightOverride ?? insight
    }

    private var selectedHistoryInsightID: Int64? {
        guard case let .history(id) = selectedWorkbenchVersion else { return nil }
        return id
    }

    private var displayedInsightID: Int64 {
        if let preview = historyPreviewInsight,
           preview.id == selectedHistoryInsightID {
            return preview.id
        }
        if let selectedHistoryInsightID {
            return selectedHistoryInsightID
        }
        return primaryWorkbenchInsight.id
    }

    private var displayedInsight: AlbumInsight {
        if let preview = historyPreviewInsight,
           preview.id == selectedHistoryInsightID {
            return preview
        }
        return primaryWorkbenchInsight
    }

    private var versionCountText: String {
        "共 \(1 + availableHistorySummaries.count) 个版本"
    }

    private var bestVersionID: Int64? {
        let currentInsight = primaryWorkbenchInsight
        let currentScore = summaryForInsightID(currentInsight.id)?.totalScore ?? 0
        let historyBest = availableHistorySummaries.max { lhs, rhs in
            lhs.totalScore < rhs.totalScore
        }
        if let historyBest, historyBest.totalScore > currentScore {
            return historyBest.id
        }
        return currentInsight.id
    }

    private var feedbackTaskToken: String {
        guard let server = store.currentServer else { return "no-server" }
        return "\(server.id.uuidString)-album-\(displayedInsightID)"
    }

    private var historyLoadToken: String {
        "\(insight.id)"
    }

    var body: some View {
        Group {
            if showsContextHeader {
                ViewportScrollView { _ in
                    workbenchBody
                        .padding(layoutMetrics.outerPadding)
                }
                .navigationTitle("专辑音眸")
            } else {
                workbenchBody
            }
        }
        .task(id: feedbackTaskToken) {
            await loadFeedbackIfNeeded()
        }
        .task(id: historyLoadToken) {
            await loadHistoryIfNeeded()
        }
        .onChange(of: insight.id) { _, newValue in
            if selectedInsightIndex != 0 {
                selectedInsightIndex = 0
            }
            cancelHistoryPreview()
            recommendedInsightID = nil
            selectedWorkbenchVersion = .primary
            isVersionRailExpanded = false
            primaryInsightOverride = nil
            historyPreviewInsight = nil
            historyPreviewCache = [:]
            historySummaries = []
            historyLoadedForInsightID = nil
            historyErrorMessage = nil
            historyPreviewErrorMessage = nil
            if newValue > 0 {
                feedbackViewModel.reset()
            }
        }
    }

    private var workbenchBody: some View {
        VStack(alignment: .leading, spacing: layoutMetrics.pageSectionSpacing) {
            if showsContextHeader {
                AlbumInsightDetailHeader(insight: insight)
            }

            VStack(alignment: .leading, spacing: layoutMetrics.headerContentSpacing) {
                workbenchHeader
                workbenchContent
            }
        }
        .textSelection(.enabled)
    }

    private var workbenchHeader: some View {
        InsightWorkbenchHeaderBar(
            subtitle: versionCards.count > 1
                ? "默认展示推荐版本，点击胶囊可快速切换历史版本对比。"
                : "沉浸阅读排版，专注查看当前专辑音眸解析。",
            versionCountText: versionCountText,
            cards: versionCards,
            selectedSelection: selectedWorkbenchVersion,
            isCompact: isPhoneLayout,
            isRailExpanded: isVersionRailExpanded,
            onSelectCard: selectVersionCard,
            onToggleRail: {
                withAnimation(.easeInOut(duration: 0.18)) {
                    isVersionRailExpanded.toggle()
                }
            }
        )
    }

    @ViewBuilder
    private var workbenchContent: some View {
        let shouldShowRail = versionCards.count > 1 && isVersionRailExpanded
        if !shouldShowRail {
            versionPreviewCard
                .frame(maxWidth: .infinity, alignment: .topLeading)
        } else if isPhoneLayout {
            VStack(alignment: .leading, spacing: layoutMetrics.contentSpacing) {
                versionRailCard
                versionPreviewCard
            }
        } else {
            HStack(alignment: .top, spacing: layoutMetrics.columnSpacing) {
                versionRailCard
                    .frame(maxWidth: layoutMetrics.railWidth)
                versionPreviewCard
                    .frame(maxWidth: .infinity, alignment: .topLeading)
            }
        }
    }

    private func selectVersionCard(_ card: InsightWorkbenchVersionCard) {
        switch card.selection {
        case .primary:
            selectPrimaryVersion()
        case let .history(id):
            guard let summary = availableHistorySummaries.first(where: { $0.id == id }) else { return }
            selectHistorySummary(summary)
        }
    }

    private var versionRailCard: some View {
        DetailSectionCard(title: "版本列表", compact: isPhoneLayout) {
            VStack(alignment: .leading, spacing: 12) {
                Text("版本按总分降序排列，分数相同再按创建时间新旧排序。")
                    .font(SonicTypography.listSecondary(compact: isPhoneLayout))
                    .foregroundStyle(SonicTheme.textSecondary)
                if historyLoading && availableHistorySummaries.isEmpty {
                    ProgressView("正在加载历史版本...")
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.vertical, 12)
                } else {
                    VStack(spacing: 10) {
                        if let historyErrorMessage, availableHistorySummaries.isEmpty {
                            Text(historyErrorMessage)
                                .font(SonicTypography.listSecondary(compact: isPhoneLayout))
                                .foregroundStyle(SonicTheme.textSecondary)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(.vertical, 8)
                        }

                        ForEach(versionCards) { card in
                            InsightWorkbenchVersionRow(
                                title: card.title,
                                provider: card.provider,
                                createdAt: card.createdAt,
                                score: card.score,
                                feedbackStatusText: card.feedbackStatusText,
                                analysisSummary: card.analysisSummary,
                                isSelected: selectedWorkbenchVersion == card.selection,
                                badges: card.badges
                            ) {
                                selectVersionCard(card)
                            }
                        }
                    }
                }
            }
        }
    }

    private var versionPreviewCard: some View {
        DetailSectionCard(title: previewCardTitle, compact: isPhoneLayout) {
            VStack(alignment: .leading, spacing: 16) {
                if historyPreviewLoading {
                    ProgressView("正在加载所选版本...")
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.vertical, 18)
                } else if let historyPreviewErrorMessage {
                    versionPreviewErrorState(message: historyPreviewErrorMessage)
                } else {
                    previewIdentityLine

                    AlbumInsightPrimaryContentView(
                        insight: displayedInsight,
                        compact: isPhoneLayout,
                        emptyTitle: "暂无专辑音眸",
                        emptySubtitle: "当前选中版本还没有可展示的音眸内容。"
                    )

                    InsightFeedbackSection(
                        summary: feedbackViewModel.summary,
                        history: feedbackViewModel.history,
                        isLoading: feedbackViewModel.isLoading,
                        isSubmitting: feedbackViewModel.isSubmitting,
                        errorMessage: feedbackViewModel.errorMessage,
                        isCompact: isPhoneLayout,
                        onHelpful: submitHelpfulFeedback,
                        onSubmitIssue: submitIssueFeedback
                    )
                }
            }
        }
    }

    private func loadHistoryIfNeeded() async {
        guard let server = store.currentServer else {
            historyLoading = false
            historyErrorMessage = "当前未连接服务器"
            return
        }
        guard historyLoadedForInsightID != insight.id else { return }

        historyLoading = true
        historyErrorMessage = nil
        historyPreviewErrorMessage = nil
        historyPreviewInsight = nil
        do {
            let response = try await InsightAPIClient.fetchAlbumInsightHistory(using: server, id: insight.id)
            historySummaries = response.insights
            recommendedInsightID = response.recommendedInsightID
            historyLoadedForInsightID = insight.id
            await loadPrimaryInsightIfNeeded(recommendedID: response.recommendedInsightID, server: server)
            if case let .history(id) = selectedWorkbenchVersion,
               !availableHistorySummaries.contains(where: { $0.id == id }) {
                selectedWorkbenchVersion = .primary
                historyPreviewInsight = nil
            }
        } catch {
            historyErrorMessage = "历史版本加载失败"
        }
        historyLoading = false
    }

    private func selectPrimaryVersion() {
        cancelHistoryPreview()
        selectedWorkbenchVersion = .primary
        historyPreviewRequestToken = UUID()
        historyPreviewInsight = nil
        historyPreviewErrorMessage = nil
        historyPreviewLoading = false
    }

    private func selectHistorySummary(_ summary: InsightSummary) {
        guard selectedWorkbenchVersion != .history(summary.id) || historyPreviewInsight?.id != summary.id else { return }
        cancelHistoryPreview()
        selectedWorkbenchVersion = .history(summary.id)
        historyPreviewErrorMessage = nil
        if let cached = historyPreviewCache[summary.id] {
            historyPreviewInsight = cached
            historyPreviewLoading = false
            return
        }
        historyPreviewInsight = nil
        historyPreviewLoading = true
        let requestToken = UUID()
        historyPreviewRequestToken = requestToken
        historyPreviewTask = Task {
            await loadHistoryPreview(id: summary.id, requestToken: requestToken)
        }
    }

    private func loadHistoryPreview(id: Int64, requestToken: UUID) async {
        guard let server = store.currentServer else {
            historyPreviewLoading = false
            historyPreviewErrorMessage = "当前未连接服务器"
            return
        }

        historyPreviewLoading = true
        historyPreviewErrorMessage = nil
        do {
            let detail = try await InsightAPIClient.fetchAlbumInsightDetail(using: server, id: id)
            try Task.checkCancellation()
            guard requestToken == historyPreviewRequestToken else { return }
            historyPreviewInsight = detail
            historyPreviewCache[id] = detail
        } catch is CancellationError {
            return
        } catch {
            guard requestToken == historyPreviewRequestToken else { return }
            historyPreviewErrorMessage = "历史版本详情加载失败"
        }
        if requestToken == historyPreviewRequestToken {
            historyPreviewTask = nil
            historyPreviewLoading = false
        }
    }

    private func loadFeedbackIfNeeded() async {
        guard let server = store.currentServer else {
            feedbackViewModel.reset()
            return
        }

        await feedbackViewModel.load(using: server, insightID: displayedInsightID, targetType: .album)
    }

    private func submitHelpfulFeedback() {
        guard let server = store.currentServer else { return }
        Task {
            await feedbackViewModel.submitHelpful(using: server, insightID: displayedInsightID, targetType: .album)
        }
    }

    private func submitIssueFeedback(_ draft: InsightIssueDraft) {
        guard let server = store.currentServer else { return }
        Task {
            await feedbackViewModel.submitIssue(using: server, insightID: displayedInsightID, targetType: .album, draft: draft)
        }
    }

    private func cancelHistoryPreview() {
        historyPreviewTask?.cancel()
        historyPreviewTask = nil
    }

    private var previewCardTitle: String {
        selectedHistoryInsightID == nil ? "当前推荐版本" : "版本预览"
    }

    private var primaryVersionBadges: [String] {
        var items = ["当前推荐"]
        if latestVersionID == primaryWorkbenchInsight.id {
            items.append("最新")
        }
        if bestVersionID == primaryWorkbenchInsight.id {
            items.append("最佳")
        }
        return items
    }

    private func badges(for summary: InsightSummary) -> [String] {
        var items: [String] = []
        if summary.id == bestVersionID {
            items.append("最佳")
        }
        return items
    }

    private func summaryForInsightID(_ id: Int64) -> InsightSummary? {
        historySummaries.first(where: { $0.id == id })
    }

    private var latestVersionID: Int64? {
        historySummaries.max { lhs, rhs in
            let leftCreatedAt = lhs.createdAt ?? ""
            let rightCreatedAt = rhs.createdAt ?? ""
            if leftCreatedAt != rightCreatedAt {
                return leftCreatedAt < rightCreatedAt
            }
            return lhs.id < rhs.id
        }?.id ?? primaryWorkbenchInsight.id
    }

    private func loadPrimaryInsightIfNeeded(recommendedID: Int64?, server: ServerConfig) async {
        guard let recommendedID, recommendedID > 0 else {
            primaryInsightOverride = nil
            return
        }
        guard recommendedID != insight.id else {
            primaryInsightOverride = nil
            return
        }
        if let cached = historyPreviewCache[recommendedID] {
            primaryInsightOverride = cached
            return
        }
        do {
            let detail = try await InsightAPIClient.fetchAlbumInsightDetail(using: server, id: recommendedID)
            historyPreviewCache[recommendedID] = detail
            primaryInsightOverride = detail
        } catch {
            primaryInsightOverride = nil
        }
    }

    @ViewBuilder
    private var previewIdentityLine: some View {
        HStack(alignment: .center, spacing: 8) {
            Text(selectedHistoryInsightID == nil ? "当前推荐版本" : "已选历史版本")
                .font(SonicTypography.metaLabel(compact: isPhoneLayout))
                .foregroundStyle(SonicTheme.textSecondary)
            if let providerLine = displayedInsight.providerLine {
                Text(providerLine)
                    .font(SonicTypography.metaLabel(compact: isPhoneLayout))
                    .foregroundStyle(SonicTheme.textSecondary)
            }
            Spacer()
        }
    }

    @ViewBuilder
    private func versionPreviewErrorState(message: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(message)
                .font(SonicTypography.readingBody(compact: isPhoneLayout))
                .foregroundStyle(SonicTheme.textSecondary)
            Button("返回当前推荐版本") {
                selectPrimaryVersion()
            }
            .buttonStyle(.bordered)
        }
        .padding(.vertical, 8)
    }
}

private struct InsightWorkbenchHeaderBar: View {
    let subtitle: String
    let versionCountText: String
    let cards: [InsightWorkbenchVersionCard]
    let selectedSelection: InsightWorkbenchSelection
    let isCompact: Bool
    let isRailExpanded: Bool
    let onSelectCard: (InsightWorkbenchVersionCard) -> Void
    let onToggleRail: () -> Void

    private var hasMultipleVersions: Bool {
        cards.count > 1
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if isCompact {
                VStack(alignment: .leading, spacing: 8) {
                    headerTexts
                    actionControls
                }
            } else {
                HStack(alignment: .center, spacing: 12) {
                    headerTexts
                    Spacer(minLength: 12)
                    actionControls
                }
            }

            if hasMultipleVersions {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(cards) { card in
                            let isSelected = selectedSelection == card.selection
                            Button {
                                onSelectCard(card)
                            } label: {
                                HStack(spacing: 6) {
                                    Text(card.provider?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false ? (card.provider ?? card.title) : card.title)
                                        .font(SonicTypography.metaValue(compact: isCompact))
                                        .lineLimit(1)
                                    if let score = card.score, score != 0 {
                                        Text(score > 0 ? "+\(score)" : "\(score)")
                                            .font(SonicTypography.metaLabel(compact: isCompact))
                                            .monospacedDigit()
                                            .foregroundStyle(score > 0 ? Color.green : Color.red)
                                    }
                                    if card.badges.contains("当前推荐") {
                                        Text("推荐")
                                            .font(SonicTypography.metaLabel(compact: true))
                                            .foregroundStyle(SonicTheme.primary)
                                    }
                                }
                                .padding(.horizontal, 12)
                                .padding(.vertical, 6)
                                .background(
                                    isSelected ? SonicTheme.primary.opacity(0.16) : Color.primary.opacity(0.05),
                                    in: Capsule()
                                )
                                .overlay(
                                    Capsule()
                                        .stroke(isSelected ? SonicTheme.primary.opacity(0.45) : Color.clear, lineWidth: 1)
                                )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }
        }
    }

    private var headerTexts: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("版本工作台")
                .font(SonicTypography.cardTitle(compact: isCompact))
                .foregroundStyle(SonicTheme.textPrimary)
            Text(subtitle)
                .font(SonicTypography.listSecondary(compact: isCompact))
                .foregroundStyle(SonicTheme.textSecondary)
        }
    }

    private var actionControls: some View {
        HStack(spacing: 8) {
            if hasMultipleVersions {
                Button(action: onToggleRail) {
                    Label(isRailExpanded ? "收起版本列表" : "展开版本列表", systemImage: isRailExpanded ? "sidebar.left" : "list.bullet.rectangle")
                        .font(SonicTypography.metaLabel(compact: isCompact))
                        .foregroundStyle(SonicTheme.primary)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 6)
                        .background(SonicTheme.primary.opacity(0.10), in: Capsule())
                }
                .buttonStyle(.plain)
            }

            Text(versionCountText)
                .font(SonicTypography.metaLabel(compact: isCompact))
                .foregroundStyle(SonicTheme.textSecondary)
                .padding(.horizontal, 10)
                .padding(.vertical, 6)
                .background(Color.primary.opacity(0.06), in: Capsule())
        }
    }
}

struct InsightDetailHeader: View {
    let insight: Insight

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(insight.track)
                .font(SonicTypography.heroTitle())
                .foregroundStyle(SonicTheme.textPrimary)
            Text("\(insight.artist) · \(insight.album)")
                .font(SonicTypography.heroSubtitle())
                .foregroundStyle(SonicTheme.textSecondary)
        }
        .padding(20)
        .frame(maxWidth: .infinity, alignment: .leading)
        .glassCard(cornerRadius: 16)
    }
}

struct AlbumInsightDetailHeader: View {
    let insight: AlbumInsight

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(insight.album)
                .font(SonicTypography.heroTitle())
                .foregroundStyle(SonicTheme.textPrimary)
            Text(insight.artist)
                .font(SonicTypography.heroSubtitle())
                .foregroundStyle(SonicTheme.textSecondary)
        }
        .padding(20)
        .frame(maxWidth: .infinity, alignment: .leading)
        .glassCard(cornerRadius: 16)
    }
}

struct InsightWorkbenchVersionRow: View {
    let title: String
    let provider: String?
    let createdAt: String?
    let score: Int?
    let feedbackStatusText: String
    let analysisSummary: String?
    let isSelected: Bool
    let badges: [String]
    let action: () -> Void

    private var scoreText: String {
        let score = score ?? 0
        if score == 0 {
            return "0"
        }
        return score > 0 ? "+\(score)" : "\(score)"
    }

    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(title)
                        .font(SonicTypography.cardTitle())
                        .lineLimit(1)

                    ForEach(badges, id: \.self) { badge in
                        Text(badge)
                            .font(SonicTypography.metaLabel(compact: true))
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2)
                            .background(badgeBackground(for: badge), in: Capsule())
                            .foregroundStyle(badgeForeground(for: badge))
                    }

                    Spacer(minLength: 8)

                    Text(feedbackStatusText)
                        .font(SonicTypography.metaLabel(compact: true))
                        .foregroundStyle(feedbackStatusText == "待修正" ? Color.orange : SonicTheme.textSecondary)
                }

                HStack(spacing: 8) {
                    Text(provider ?? "未知模型")
                        .font(SonicTypography.metaLabel())
                        .foregroundStyle(SonicTheme.textSecondary)
                    if let createdAt {
                        Text(createdAt)
                            .font(SonicTypography.metaLabel())
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(1)
                    }
                }

                HStack(spacing: 8) {
                    Text("评分 \(scoreText)")
                        .font(SonicTypography.metaLabel())
                        .monospacedDigit()
                        .foregroundStyle(scoreColor)
                    if let trimmed = analysisSummary?.trimmingCharacters(in: .whitespacesAndNewlines),
                       !trimmed.isEmpty {
                        Text("·")
                            .font(SonicTypography.metaLabel())
                            .foregroundStyle(SonicTheme.textSecondary)
                        Text(trimmed)
                            .font(SonicTypography.listSecondary())
                            .foregroundStyle(SonicTheme.textSecondary)
                            .lineLimit(2)
                    }
                }
            }
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .glassCard(cornerRadius: 12, isSimplified: true)
            .overlay(
                RoundedRectangle(cornerRadius: 12)
                    .stroke(isSelected ? Color.blue.opacity(0.45) : Color.white.opacity(0.08), lineWidth: isSelected ? 2 : 1)
            )
        }
        .buttonStyle(.plain)
    }

    private var scoreColor: Color {
        let value = score ?? 0
        if value < 0 {
            return .red
        }
        if value > 0 {
            return .green
        }
        return .secondary
    }

    private func badgeBackground(for badge: String) -> Color {
        switch badge {
        case "当前推荐":
            return SonicTheme.primary.opacity(0.18)
        case "最新":
            return Color.orange.opacity(0.2)
        case "最佳":
            return Color.green.opacity(0.18)
        default:
            return Color.primary.opacity(0.08)
        }
    }

    private func badgeForeground(for badge: String) -> Color {
        switch badge {
        case "当前推荐":
            return SonicTheme.primary
        case "最新":
            return .orange
        case "最佳":
            return .green
        default:
            return .secondary
        }
    }
}

struct InsightVersionPicker: View {
    enum LayoutAxis {
        case horizontal
        case vertical
    }

    @Binding var viewMode: InsightViewMode
    let historyCount: Int?
    var axis: LayoutAxis = .horizontal

    var body: some View {
        Group {
            if axis == .vertical {
                VStack(alignment: .trailing, spacing: 10) {
                    pickerButton(
                        title: InsightViewMode.current.rawValue,
                        mode: .current
                    )
                    pickerButton(
                        title: historyTitle,
                        mode: .history
                    )
                }
                .frame(width: 132, alignment: .trailing)
            } else {
                HStack {
                    Picker("", selection: $viewMode) {
                        Text(InsightViewMode.current.rawValue).tag(InsightViewMode.current)
                        Text(historyTitle).tag(InsightViewMode.history)
                    }
                    .pickerStyle(.segmented)
                    .frame(maxWidth: 320)
                }
                .frame(maxWidth: .infinity, alignment: .center)
                .padding(.vertical, 8)
            }
        }
    }

    private var historyTitle: String {
        if let historyCount {
            return "\(InsightViewMode.history.rawValue) (\(historyCount))"
        }
        return InsightViewMode.history.rawValue
    }

    @ViewBuilder
    private func pickerButton(title: String, mode: InsightViewMode) -> some View {
        let isSelected = viewMode == mode

        Button {
            withAnimation(.easeInOut(duration: 0.16)) {
                viewMode = mode
            }
        } label: {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(isSelected ? Color.white.opacity(0.96) : Color.white.opacity(0.66))
                .frame(maxWidth: .infinity)
                .padding(.horizontal, 12)
                .padding(.vertical, 10)
                .background(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .fill(isSelected ? Color.white.opacity(0.16) : Color.white.opacity(0.06))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .stroke(isSelected ? Color.white.opacity(0.24) : Color.white.opacity(0.1), lineWidth: 1)
                )
        }
        .buttonStyle(.plain)
    }
}

struct InsightVersionHistoryRow: View {
    let summary: InsightSummary
    let index: Int
    let isSelected: Bool
    let action: () -> Void

    private var scoreText: String {
        let score = summary.totalScore
        if score == 0 {
            return "0"
        }
        return score > 0 ? "+\(score)" : "\(score)"
    }

    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(summary.llmProvider ?? "未知模型")
                        .font(.headline)
                        .lineLimit(1)
                    if index == 0 {
                        Text("最新版本")
                            .font(.caption2.weight(.bold))
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.orange.opacity(0.2), in: Capsule())
                            .foregroundStyle(.orange)
                    }
                    Spacer()
                    Text(summary.feedbackStatusText)
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(summary.feedbackStatusText == "待修正" ? Color.orange : .secondary)
                }

                HStack(spacing: 8) {
                    Text(summary.createdAt ?? "未知时间")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text("评分 \(scoreText)")
                        .font(.caption)
                        .foregroundStyle(summary.totalScore < 0 ? Color.red : (summary.totalScore > 0 ? Color.green : .secondary))
                }

                if let analysisSummary = summary.analysisSummary?.trimmingCharacters(in: .whitespacesAndNewlines), !analysisSummary.isEmpty {
                    Text(analysisSummary)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                }
            }
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .glassCard(cornerRadius: 12, isSimplified: true)
            .overlay(
                RoundedRectangle(cornerRadius: 12)
                    .stroke(isSelected ? Color.blue.opacity(0.5) : Color.white.opacity(0.08), lineWidth: isSelected ? 2 : 1)
            )
        }
        .buttonStyle(.plain)
    }
}

struct InsightHistoryList<T: Identifiable>: View {
    let insights: [T]
    @Binding var selectedIndex: Int
    var isAlbum: Bool = false

    var body: some View {
        VStack(spacing: 12) {
            ForEach(Array(insights.enumerated()), id: \.offset) { index, item in
                InsightHistoryItemView(
                    index: index,
                    isSelected: selectedIndex == index,
                    llmProvider: (item as? Insight)?.llmProvider ?? (item as? AlbumInsight)?.llmProvider,
                    createdAt: (item as? Insight)?.createdAt ?? (item as? AlbumInsight)?.createdAt,
                    totalScore: (item as? Insight)?.totalScore ?? 0,
                    isAlbum: isAlbum
                ) {
                    selectedIndex = index
                }
            }
        }
    }
}

struct InsightHistoryItemView: View {
    let index: Int
    let isSelected: Bool
    let llmProvider: String?
    let createdAt: String?
    let totalScore: Int
    let isAlbum: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 16) {
                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 8) {
                        Text(llmProvider ?? "未知模型")
                            .font(.headline)
                        if index == 0 {
                            Text("最佳版本")
                                .font(.caption2)
                                .fontWeight(.bold)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 2)
                                .background(Color.orange.opacity(0.2), in: Capsule())
                                .foregroundStyle(.orange)
                        }
                    }
                    Text(createdAt ?? "未知时间")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                Spacer()
                if totalScore != 0 {
                    HStack(spacing: 4) {
                        Image(systemName: totalScore > 0 ? "hand.thumbsup.fill" : "hand.thumbsdown.fill")
                        Text("\(abs(totalScore))")
                    }
                    .font(.caption)
                    .foregroundStyle(totalScore > 0 ? .green : .red)
                }
                Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                    .foregroundStyle(isSelected ? Color.blue : Color.secondary)
            }
            .padding(16)
            .glassCard(cornerRadius: 12, isSimplified: true)
            .overlay(
                RoundedRectangle(cornerRadius: 12)
                    .stroke(isSelected ? Color.blue.opacity(0.5) : Color.clear, lineWidth: 2)
            )
        }
        .buttonStyle(.plain)
    }
}

struct InsightRenderStyle {
    let sectionSpacing: CGFloat
    let blockSpacing: CGFloat
    let blockPadding: CGFloat
    let innerSpacing: CGFloat
    let rowSpacing: CGFloat
    let stacksTaggedRows: Bool
    let wrapBlocksInCards: Bool
    let showProviderLine: Bool
    let simplifiedCards: Bool
    let translationUsesItalic: Bool
    let providerFont: Font
    let blockTitleFont: Font
    let sectionTitleFont: Font
    let bodyFont: Font
    let originalFont: Font
    let translationFont: Font
    let explainFont: Font
    let textColor: Color
    let secondaryTextColor: Color
    let originalColor: Color
    let translationColor: Color
    let explainColor: Color
    let explainBackground: Color
    let plainBlockBackground: Color
    let plainBlockBorder: Color

    static let detail = InsightRenderStyle(
        sectionSpacing: 20,
        blockSpacing: 22,
        blockPadding: 14,
        innerSpacing: 14,
        rowSpacing: 12,
        stacksTaggedRows: false,
        wrapBlocksInCards: false,
        showProviderLine: true,
        simplifiedCards: true,
        translationUsesItalic: false,
        providerFont: SonicTypography.metaLabel(),
        blockTitleFont: SonicTypography.sectionTitle(),
        sectionTitleFont: SonicTypography.cardTitle(),
        bodyFont: SonicTypography.readingBody(),
        originalFont: SonicTypography.listPrimary(),
        translationFont: SonicTypography.readingBody(),
        explainFont: SonicTypography.readingBody(),
        textColor: SonicTheme.textPrimary,
        secondaryTextColor: SonicTheme.textSecondary,
        originalColor: SonicTheme.textPrimary,
        translationColor: SonicTheme.textSecondary,
        explainColor: SonicTheme.textPrimary.opacity(0.92),
        explainBackground: SonicTheme.primary.opacity(0.06),
        plainBlockBackground: Color.primary.opacity(0.03),
        plainBlockBorder: .clear
    )

    static let immersive = InsightRenderStyle(
        sectionSpacing: 18,
        blockSpacing: 18,
        blockPadding: 18,
        innerSpacing: 14,
        rowSpacing: 12,
        stacksTaggedRows: false,
        wrapBlocksInCards: false,
        showProviderLine: true,
        simplifiedCards: true,
        translationUsesItalic: false,
        providerFont: .system(size: 13, weight: .medium),
        blockTitleFont: .system(size: 20, weight: .bold, design: .rounded),
        sectionTitleFont: .system(size: 16, weight: .semibold),
        bodyFont: .system(size: 19, weight: .medium),
        originalFont: .system(size: 17, weight: .medium),
        translationFont: .system(size: 17, weight: .medium),
        explainFont: .system(size: 21, weight: .bold),
        textColor: .white.opacity(0.95),
        secondaryTextColor: .white.opacity(0.8),
        originalColor: .white.opacity(0.8),
        translationColor: .white.opacity(0.62),
        explainColor: .white.opacity(0.95),
        explainBackground: Color.white.opacity(0.045),
        plainBlockBackground: .clear,
        plainBlockBorder: .clear
    )

    static let compactImmersive = InsightRenderStyle(
        sectionSpacing: 16,
        blockSpacing: 16,
        blockPadding: 14,
        innerSpacing: 12,
        rowSpacing: 10,
        stacksTaggedRows: true,
        wrapBlocksInCards: false,
        showProviderLine: true,
        simplifiedCards: true,
        translationUsesItalic: false,
        providerFont: .system(size: 12.5, weight: .medium),
        blockTitleFont: .system(size: 18, weight: .bold, design: .rounded),
        sectionTitleFont: .system(size: 14.5, weight: .semibold),
        bodyFont: .system(size: 15.5, weight: .regular),
        originalFont: .system(size: 15, weight: .medium),
        translationFont: .system(size: 14.5, weight: .regular),
        explainFont: .system(size: 15.5, weight: .medium),
        textColor: .white.opacity(0.94),
        secondaryTextColor: .white.opacity(0.76),
        originalColor: .white.opacity(0.86),
        translationColor: .white.opacity(0.66),
        explainColor: .white.opacity(0.95),
        explainBackground: Color.white.opacity(0.055),
        plainBlockBackground: .clear,
        plainBlockBorder: .clear
    )

    static let theaterCompanion = InsightRenderStyle(
        sectionSpacing: 14,
        blockSpacing: 16,
        blockPadding: 14,
        innerSpacing: 10,
        rowSpacing: 8,
        stacksTaggedRows: true,
        wrapBlocksInCards: false,
        showProviderLine: true,
        simplifiedCards: true,
        translationUsesItalic: false,
        providerFont: .system(size: 12, weight: .medium),
        blockTitleFont: .system(size: 16, weight: .bold, design: .rounded),
        sectionTitleFont: .system(size: 13.5, weight: .semibold),
        bodyFont: .system(size: 15, weight: .regular),
        originalFont: .system(size: 14.5, weight: .medium),
        translationFont: .system(size: 13.5, weight: .regular),
        explainFont: .system(size: 15.5, weight: .semibold),
        textColor: .white.opacity(0.94),
        secondaryTextColor: .white.opacity(0.72),
        originalColor: .white.opacity(0.86),
        translationColor: .white.opacity(0.60),
        explainColor: .white.opacity(0.95),
        explainBackground: Color.white.opacity(0.05),
        plainBlockBackground: .clear,
        plainBlockBorder: .clear
    )

    static let phoneCompact = InsightRenderStyle(
        sectionSpacing: 14,
        blockSpacing: 12,
        blockPadding: 14,
        innerSpacing: 10,
        rowSpacing: 8,
        stacksTaggedRows: true,
        wrapBlocksInCards: false,
        showProviderLine: true,
        simplifiedCards: true,
        translationUsesItalic: true,
        providerFont: .caption,
        blockTitleFont: .system(size: 18, weight: .bold, design: .rounded),
        sectionTitleFont: .system(size: 13, weight: .semibold),
        bodyFont: .system(size: 16, weight: .medium),
        originalFont: .system(size: 15, weight: .medium),
        translationFont: .system(size: 14, weight: .medium),
        explainFont: .system(size: 17, weight: .semibold),
        textColor: SonicTheme.textPrimary,
        secondaryTextColor: SonicTheme.textSecondary,
        originalColor: SonicTheme.textPrimary,
        translationColor: SonicTheme.textSecondary,
        explainColor: SonicTheme.textPrimary,
        explainBackground: Color.black.opacity(0.04),
        plainBlockBackground: Color.black.opacity(0.03),
        plainBlockBorder: Color.black.opacity(0.07)
    )

    static let phoneImmersive = InsightRenderStyle(
        sectionSpacing: 16,
        blockSpacing: 16,
        blockPadding: 14,
        innerSpacing: 12,
        rowSpacing: 10,
        stacksTaggedRows: true,
        wrapBlocksInCards: false,
        showProviderLine: true,
        simplifiedCards: true,
        translationUsesItalic: false,
        providerFont: .system(size: 13, weight: .medium),
        blockTitleFont: .system(size: 19, weight: .bold, design: .rounded),
        sectionTitleFont: .system(size: 14, weight: .semibold),
        bodyFont: .system(size: 17, weight: .medium),
        originalFont: .system(size: 16, weight: .medium),
        translationFont: .system(size: 15, weight: .medium),
        explainFont: .system(size: 18, weight: .semibold),
        textColor: .white.opacity(0.95),
        secondaryTextColor: .white.opacity(0.72),
        originalColor: .white.opacity(0.86),
        translationColor: .white.opacity(0.62),
        explainColor: .white.opacity(0.95),
        explainBackground: Color.white.opacity(0.06),
        plainBlockBackground: .clear,
        plainBlockBorder: .clear
    )

    func hidingProviderLine() -> InsightRenderStyle {
        InsightRenderStyle(
            sectionSpacing: sectionSpacing,
            blockSpacing: blockSpacing,
            blockPadding: blockPadding,
            innerSpacing: innerSpacing,
            rowSpacing: rowSpacing,
            stacksTaggedRows: stacksTaggedRows,
            wrapBlocksInCards: wrapBlocksInCards,
            showProviderLine: false,
            simplifiedCards: simplifiedCards,
            translationUsesItalic: translationUsesItalic,
            providerFont: providerFont,
            blockTitleFont: blockTitleFont,
            sectionTitleFont: sectionTitleFont,
            bodyFont: bodyFont,
            originalFont: originalFont,
            translationFont: translationFont,
            explainFont: explainFont,
            textColor: textColor,
            secondaryTextColor: secondaryTextColor,
            originalColor: originalColor,
            translationColor: translationColor,
            explainColor: explainColor,
            explainBackground: explainBackground,
            plainBlockBackground: plainBlockBackground,
            plainBlockBorder: plainBlockBorder
        )
    }
}

struct InsightPrimaryContentView: View {
    let insight: Insight?
    var style: InsightRenderStyle = .detail
    var emptyTitle: String = "暂无音眸"
    var emptySubtitle: String = "当前曲目还没有生成洞察内容。"

    var body: some View {
        Group {
            if let insight, insight.hasDisplayContent {
                InsightRichContentView(insight: insight, style: style)
            } else {
                InsightEmptyStateCard(title: emptyTitle, subtitle: emptySubtitle, style: style)
            }
        }
    }
}

struct InsightRichContentView: View {
    let insight: Insight
    let style: InsightRenderStyle

    var body: some View {
        LazyVStack(alignment: .leading, spacing: style.blockSpacing) {
            if style.showProviderLine, let providerLine = insight.providerLine {
                Text(providerLine)
                    .font(style.providerFont)
                    .foregroundStyle(style.secondaryTextColor)
            }

            ForEach(insight.displayBlocks) { block in
                InsightDisplayBlockView(block: block, style: style)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

private struct InsightDisplayBlockView: View {
    let block: InsightDisplayBlock
    let style: InsightRenderStyle

    var body: some View {
        let content = VStack(alignment: .leading, spacing: style.innerSpacing) {
            Text(blockTitle)
                .font(style.blockTitleFont)
                .foregroundStyle(style.textColor)

            switch block {
            case let .text(_, _, text):
                InsightTaggedContentView(text: text, style: style)
            case let .sections(_, _, sections):
                VStack(alignment: .leading, spacing: style.sectionSpacing) {
                    ForEach(sections) { section in
                        VStack(alignment: .leading, spacing: 10) {
                            Text("【\(section.title)】")
                                .font(style.sectionTitleFont)
                                .foregroundStyle(style.secondaryTextColor)
                            InsightTaggedContentView(text: section.content, style: style)
                        }
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)

        if style.wrapBlocksInCards {
            content
                .padding(style.blockPadding)
                .glassCard(cornerRadius: 14, isSimplified: style.simplifiedCards)
        } else {
            content
                .padding(style.blockPadding)
                .background(style.plainBlockBackground, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 16, style: .continuous)
                        .stroke(style.plainBlockBorder, lineWidth: 1)
                )
        }
    }

    private var blockTitle: String {
        switch block {
        case let .text(_, title, _):
            return title
        case let .sections(_, title, _):
            return title
        }
    }
}

private struct InsightTaggedContentView: View {
    let text: String
    let style: InsightRenderStyle

    var body: some View {
        if let segments = InsightTaggedContentParser.parse(text) {
            VStack(alignment: .leading, spacing: style.innerSpacing) {
                ForEach(Array(segments.enumerated()), id: \.offset) { item in
                    switch item.element {
                    case let .text(text):
                        InsightBodyText(text: text, color: style.textColor, font: style.bodyFont)
                    case let .rows(rows):
                        InsightTaggedRowsView(rows: rows, style: style)
                    case let .explain(text):
                        InsightExplainText(text: text, style: style)
                    }
                }
            }
        } else {
            InsightBodyText(text: text, color: style.textColor, font: style.bodyFont)
        }
    }
}

private struct InsightTaggedRowsView: View {
    let rows: [InsightTaggedRow]
    let style: InsightRenderStyle

    var body: some View {
        LazyVStack(alignment: .leading, spacing: style.rowSpacing) {
            ForEach(Array(rows.enumerated()), id: \.offset) { item in
                let row = item.element
                if style.stacksTaggedRows {
                    VStack(alignment: .leading, spacing: 6) {
                        if !row.original.isEmpty {
                            Text(row.original)
                                .font(style.originalFont)
                                .foregroundStyle(style.originalColor)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                        if !row.translation.isEmpty {
                            InsightTranslationText(text: row.translation, style: style)
                        }
                    }
                    .padding(.vertical, 2)
                } else {
                    HStack(alignment: .top, spacing: 16) {
                        Text(row.original.isEmpty ? " " : row.original)
                            .font(style.originalFont)
                            .foregroundStyle(style.originalColor)
                            .frame(maxWidth: .infinity, alignment: .leading)

                        if !row.translation.isEmpty {
                            InsightTranslationText(text: row.translation, style: style)
                        }
                    }
                    .padding(.vertical, 2)
                }
            }
        }
    }
}

private struct InsightTranslationText: View {
    let text: String
    let style: InsightRenderStyle

    var body: some View {
        let translation = Text(text).font(style.translationFont)
        Group {
            if style.translationUsesItalic {
                translation.italic()
            } else {
                translation
            }
        }
        .foregroundStyle(style.translationColor)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

private struct InsightBodyText: View {
    let text: String
    let color: Color
    let font: Font

    var body: some View {
        Text(text.replacingOccurrences(of: "\\n", with: "\n"))
            .font(font)
            .foregroundStyle(color)
            .lineSpacing(SonicTypography.readingLineSpacing())
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}

private struct InsightExplainText: View {
    let text: String
    let style: InsightRenderStyle

    var body: some View {
        InsightBodyText(text: text, color: style.explainColor, font: style.explainFont)
            .padding(.leading, 14)
            .padding(.trailing, 12)
            .padding(.vertical, 10)
            .background(style.explainBackground, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay(alignment: .leading) {
                RoundedRectangle(cornerRadius: 2, style: .continuous)
                    .fill(SonicTheme.primary.opacity(0.85))
                    .frame(width: 3)
                    .padding(.vertical, 6)
            }
    }
}

private struct InsightEmptyStateCard: View {
    let title: String
    let subtitle: String
    let style: InsightRenderStyle

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(SonicTypography.cardTitle())
                .foregroundStyle(style.textColor)
            Text(subtitle)
                .font(SonicTypography.listSecondary())
                .foregroundStyle(style.secondaryTextColor)
        }
        .padding(style.blockPadding)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(style.plainBlockBackground, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(style.plainBlockBorder, lineWidth: 1)
        )
    }
}
