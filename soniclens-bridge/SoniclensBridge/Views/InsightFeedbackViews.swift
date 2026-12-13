import SwiftUI

struct InsightFeedbackSection: View {
    let summary: InsightFeedbackSummary?
    let history: [InsightFeedbackRecord]
    let isLoading: Bool
    let isSubmitting: Bool
    let errorMessage: String?
    let isCompact: Bool
    let onHelpful: () -> Void
    let onSubmitIssue: (InsightIssueDraft) -> Void

    @State private var isComposerPresented = false
    @State private var isShowingAllHistory = false
    @State private var draft = InsightIssueDraft()

    private var statusText: String {
        summary?.displayStatus ?? "未评价"
    }

    private var isApproved: Bool {
        summary?.latestFeedback?.score == 1 || (statusText == "已认可")
    }

    private var isNeedsRevision: Bool {
        summary?.latestFeedback?.score == -1 || (statusText == "待修正")
    }

    private var negativeHistory: [InsightFeedbackRecord] {
        history.filter(\.isNegative)
    }

    private var displayedHistory: [InsightFeedbackRecord] {
        let source = negativeHistory
        guard !isShowingAllHistory else { return source }
        return Array(source.prefix(3))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: isCompact ? 14 : 16) {
            editorialHeaderBar

            if let errorMessage, !errorMessage.isEmpty {
                Text(errorMessage)
                    .font(SonicTypography.metaLabel(compact: isCompact))
                    .foregroundStyle(Color.red)
            }

            if let summary,
               let latestNegativeFeedback = summary.latestNegativeFeedback,
               !(summary.topReasonCodes ?? []).isEmpty || !latestNegativeFeedback.comment.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                focusedNoteCallout(summary: summary, latestNegative: latestNegativeFeedback)
            }

            historyTimelineSection
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .sheet(isPresented: $isComposerPresented) {
            NavigationStack {
                InsightIssueComposerView(
                    draft: $draft,
                    isSubmitting: isSubmitting,
                    onCancel: { isComposerPresented = false },
                    onSubmit: {
                        isComposerPresented = false
                        onSubmitIssue(draft)
                    }
                )
            }
            #if os(macOS)
            .frame(minWidth: 420, minHeight: 380)
            #else
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
            #endif
        }
    }

    private var editorialHeaderBar: some View {
        Group {
            if isCompact {
                VStack(alignment: .leading, spacing: 10) {
                    headerIdentityGroup
                    actionPillGroup
                }
            } else {
                HStack(alignment: .center, spacing: 12) {
                    headerIdentityGroup
                    Spacer(minLength: 8)
                    actionPillGroup
                }
            }
        }
    }

    private var headerIdentityGroup: some View {
        HStack(alignment: .center, spacing: 8) {
            Image(systemName: "quote.opening")
                .font(.system(size: isCompact ? 12.5 : 12, weight: .semibold))
                .foregroundStyle(SonicTheme.amberAccent)

            Text("读者反馈注记")
                .font(.system(size: isCompact ? 15 : 13.5, weight: .semibold))
                .foregroundStyle(SonicTheme.textPrimary)

            Text(statusText)
                .font(SonicTypography.metaLabel(compact: true))
                .foregroundStyle(statusBadgeForeground)
                .padding(.horizontal, 7)
                .padding(.vertical, 2.5)
                .background(statusBadgeBackground, in: Capsule())

            Text("赞 \(summary?.likeCount ?? 0) · 踩 \(summary?.dislikeCount ?? 0)")
                .font(SonicTypography.metaLabel(compact: isCompact))
                .monospacedDigit()
                .foregroundStyle(SonicTheme.textSecondary)

            if isLoading || isSubmitting {
                ProgressView()
                    .controlSize(.mini)
            }
        }
    }

    private var actionPillGroup: some View {
        HStack(spacing: 8) {
            Button(action: onHelpful) {
                HStack(spacing: 4) {
                    Image(systemName: isApproved ? "hand.thumbsup.fill" : "hand.thumbsup")
                        .font(.system(size: 11, weight: .semibold))
                    Text("有帮助")
                        .font(SonicTypography.metaValue(compact: isCompact))
                }
                .foregroundStyle(isApproved ? SonicTheme.amberAccent : SonicTheme.textPrimary.opacity(0.85))
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .background(
                    isApproved ? SonicTheme.amberAccent.opacity(0.14) : Color.primary.opacity(0.05),
                    in: Capsule()
                )
                .overlay(
                    Capsule()
                        .stroke(isApproved ? SonicTheme.amberAccent.opacity(0.32) : Color.clear, lineWidth: 0.8)
                )
            }
            .buttonStyle(.plain)
            .disabled(isSubmitting)

            Button {
                draft = InsightIssueDraft()
                isComposerPresented = true
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: isNeedsRevision ? "hand.thumbsdown.fill" : "hand.thumbsdown")
                        .font(.system(size: 11, weight: .semibold))
                    Text("有问题")
                        .font(SonicTypography.metaValue(compact: isCompact))
                }
                .foregroundStyle(isNeedsRevision ? Color.orange : SonicTheme.textSecondary)
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .background(
                    isNeedsRevision ? Color.orange.opacity(0.12) : Color.primary.opacity(0.05),
                    in: Capsule()
                )
                .overlay(
                    Capsule()
                        .stroke(isNeedsRevision ? Color.orange.opacity(0.30) : Color.clear, lineWidth: 0.8)
                )
            }
            .buttonStyle(.plain)
            .disabled(isSubmitting)
        }
    }

    private func focusedNoteCallout(summary: InsightFeedbackSummary, latestNegative: InsightFeedbackRecord) -> some View {
        HStack(alignment: .top, spacing: 12) {
            RoundedRectangle(cornerRadius: 1.5, style: .continuous)
                .fill(Color.orange.opacity(0.78))
                .frame(width: 2.5)
                .padding(.vertical, 2)

            VStack(alignment: .leading, spacing: 5) {
                if let topReasons = summary.topReasonCodes, !topReasons.isEmpty {
                    Text("集中待修正点：\(topReasons.joined(separator: " · "))")
                        .font(SonicTypography.metaLabel(compact: isCompact))
                        .foregroundStyle(Color.orange.opacity(0.92))
                }

                let commentText = latestNegative.comment.trimmingCharacters(in: .whitespacesAndNewlines)
                if !commentText.isEmpty {
                    Text(commentText)
                        .font(.system(size: isCompact ? 13 : 12.5, weight: .regular))
                        .lineSpacing(4)
                        .foregroundStyle(SonicTheme.textSecondary)
                        .lineLimit(3)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .fixedSize(horizontal: false, vertical: true)
    }

    @ViewBuilder
    private var historyTimelineSection: some View {
        if displayedHistory.isEmpty {
            Text((summary?.likeCount ?? 0) > 0
                 ? "目前暂无待修正注记，已累计记录 \(summary?.likeCount ?? 0) 次“有帮助”认可。"
                 : "尚未留下读者注记，如对解读有共鸣或发现偏差可随手标注。")
                .font(SonicTypography.metaLabel(compact: isCompact))
                .foregroundStyle(SonicTheme.textSecondary.opacity(0.88))
        } else {
            VStack(alignment: .leading, spacing: 0) {
                ForEach(Array(displayedHistory.enumerated()), id: \.element.id) { index, feedback in
                    InsightFeedbackHistoryRow(feedback: feedback, compact: isCompact)

                    if index < displayedHistory.count - 1 {
                        Divider()
                            .opacity(0.18)
                    }
                }
            }

            HStack(alignment: .center, spacing: 12) {
                if negativeHistory.count > 3 {
                    Button(isShowingAllHistory ? "收起较早注记" : "展开全部 \(negativeHistory.count) 条注记") {
                        withAnimation(.easeInOut(duration: 0.18)) {
                            isShowingAllHistory.toggle()
                        }
                    }
                    .buttonStyle(.plain)
                    .font(SonicTypography.metaLabel(compact: isCompact))
                    .foregroundStyle(SonicTheme.amberAccent)
                }

                if (summary?.likeCount ?? 0) > 0 {
                    Text("另有 \(summary?.likeCount ?? 0) 次认可反馈")
                        .font(SonicTypography.metaLabel(compact: isCompact))
                        .foregroundStyle(SonicTheme.textSecondary.opacity(0.82))
                }
            }
            .padding(.top, 2)
        }
    }

    private var statusBadgeForeground: Color {
        if isNeedsRevision { return Color.orange }
        if isApproved { return SonicTheme.amberAccent }
        return SonicTheme.textSecondary
    }

    private var statusBadgeBackground: Color {
        if isNeedsRevision { return Color.orange.opacity(0.12) }
        if isApproved { return SonicTheme.amberAccent.opacity(0.14) }
        return Color.primary.opacity(0.05)
    }
}

private struct InsightFeedbackHistoryRow: View {
    let feedback: InsightFeedbackRecord
    let compact: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .center, spacing: 8) {
                Circle()
                    .fill(feedback.isNegative ? Color.orange : SonicTheme.amberAccent)
                    .frame(width: 5, height: 5)

                Text(feedback.isNegative ? "待修正" : "已认可")
                    .font(SonicTypography.metaLabel(compact: true))
                    .foregroundStyle(feedback.isNegative ? Color.orange : SonicTheme.amberAccent)

                if let createdAt = compactFeedbackTime(feedback.createdAt) {
                    Text(createdAt)
                        .font(SonicTypography.metaLabel(compact: true))
                        .monospacedDigit()
                        .foregroundStyle(SonicTheme.textSecondary.opacity(0.85))
                }

                if let sectionKey = feedback.sectionKey, !sectionKey.isEmpty {
                    Text("· 分区：\(sectionKey)")
                        .font(SonicTypography.metaLabel(compact: true))
                        .foregroundStyle(SonicTheme.textSecondary.opacity(0.85))
                        .lineLimit(1)
                }

                Spacer(minLength: 4)
            }

            if let reasons = feedback.reasonCodes, !reasons.isEmpty {
                HStack(spacing: 6) {
                    ForEach(reasons.prefix(4), id: \.self) { reason in
                        Text(reason)
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(SonicTheme.textSecondary)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
                    }
                }
            }

            let trimmedComment = feedback.comment.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedComment.isEmpty {
                Text(trimmedComment)
                    .font(.system(size: compact ? 13.5 : 13, weight: .regular))
                    .lineSpacing(4)
                    .foregroundStyle(SonicTheme.textPrimary.opacity(0.9))
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .padding(.vertical, compact ? 10 : 11)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func compactFeedbackTime(_ raw: String?) -> String? {
        guard let raw else { return nil }
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let clean = trimmed.replacingOccurrences(of: "T", with: " ")
        if clean.count >= 16 {
            return String(clean.prefix(16))
        }
        return clean
    }
}

private struct InsightIssueComposerView: View {
    @Binding var draft: InsightIssueDraft
    let isSubmitting: Bool
    let onCancel: () -> Void
    let onSubmit: () -> Void

    private var canSubmit: Bool {
        !draft.selectedReasons.isEmpty || !draft.normalizedComment.isEmpty
    }

    var body: some View {
        Form {
            Section("问题标签") {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 110), spacing: 10)], alignment: .leading, spacing: 10) {
                    ForEach(InsightFeedbackReason.allCases) { reason in
                        let isSelected = draft.selectedReasons.contains(reason)
                        Button {
                            if isSelected {
                                draft.selectedReasons.remove(reason)
                            } else {
                                draft.selectedReasons.insert(reason)
                            }
                        } label: {
                            Text(reason.rawValue)
                                .font(.subheadline.weight(.medium))
                                .foregroundStyle(isSelected ? SonicTheme.amberAccent : SonicTheme.textPrimary)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 9)
                                .background(
                                    isSelected ? SonicTheme.amberAccent.opacity(0.16) : Color.primary.opacity(0.05),
                                    in: RoundedRectangle(cornerRadius: 8, style: .continuous)
                                )
                                .overlay(
                                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                                        .stroke(isSelected ? SonicTheme.amberAccent.opacity(0.45) : Color.clear, lineWidth: 1)
                                )
                        }
                        .buttonStyle(.plain)
                    }
                }
            }

            Section("补充备注") {
                TextField("例如：总评太空泛，和这首歌真正的叙事重点不够贴合。", text: $draft.comment, axis: .vertical)
                    .lineLimit(4...8)
            }

            Section("可选分区") {
                TextField("例如：summary、background_info", text: $draft.sectionKey)
            }
        }
        .formStyle(.grouped)
        .navigationTitle("记录读者注记")
        .toolbar {
            ToolbarItem(placement: .cancellationAction) {
                Button("取消", action: onCancel)
            }
            ToolbarItem(placement: .confirmationAction) {
                Button("提交", action: onSubmit)
                    .disabled(!canSubmit || isSubmitting)
            }
        }
    }
}
