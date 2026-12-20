import SwiftUI

struct InsightModelPickerContent: View {
    let subjectLabel: String
    @Binding var selectedAIPlatform: String
    @Binding var selectedAIModel: String
    let availableAIPlatforms: [AIPlatformOption]
    let availableAIModels: [AIModelOption]
    let isConfirmDisabled: Bool
    let onCancel: () -> Void
    let onConfirm: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 6) {
                    Circle()
                        .fill(SonicTheme.amberAccent)
                        .frame(width: 6, height: 6)
                    Text("SONIC INSIGHT · 模型配置")
                        .font(.system(size: 10.5, weight: .semibold))
                        .tracking(0.8)
                        .foregroundStyle(SonicTheme.textSecondary)
                }

                Text("请选择本次\(subjectLabel)音眸分析的平台和模型")
                    .font(SonicTypography.sectionTitle())
                    .foregroundStyle(SonicTheme.textPrimary)
            }

            if availableAIPlatforms.isEmpty {
                Text("当前服务器暂无可选平台")
                    .font(.subheadline)
                    .foregroundStyle(SonicTheme.textSecondary)
            } else {
                VStack(alignment: .leading, spacing: 8) {
                    Text("平台")
                        .font(SonicTypography.metaLabel())
                        .foregroundStyle(SonicTheme.textSecondary)

                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            ForEach(availableAIPlatforms) { platform in
                                InsightPlatformChip(
                                    title: platform.displayName,
                                    isSelected: selectedAIPlatform == platform.id,
                                    action: {
                                        selectedAIPlatform = platform.id
                                    }
                                )
                            }
                        }
                        .padding(.horizontal, 1)
                        .padding(.vertical, 2)
                    }
                }

                VStack(alignment: .leading, spacing: 6) {
                    Text("模型")
                        .font(SonicTypography.metaLabel())
                        .foregroundStyle(SonicTheme.textSecondary)

#if os(iOS)
                    if availableAIModels.isEmpty {
                        InsightModelFieldRow(
                            value: "当前平台暂无可选模型",
                            trailingSymbol: nil,
                            isDisabled: true
                        )
                    } else {
                        NavigationLink {
                            InsightModelSelectionListView(
                                title: "选择音眸模型",
                                models: availableAIModels,
                                selection: $selectedAIModel
                            )
                        } label: {
                            InsightModelFieldRow(
                                value: selectedModelDisplayName,
                                trailingSymbol: "chevron.right",
                                isDisabled: false
                            )
                        }
                        .buttonStyle(.plain)
                    }
#else
                    if availableAIModels.isEmpty {
                        InsightModelFieldRow(
                            value: "当前平台暂无可选模型",
                            trailingSymbol: nil,
                            isDisabled: true
                        )
                    } else {
                        InsightModelFieldRow(
                            value: selectedModelDisplayName,
                            trailingSymbol: "chevron.up.chevron.down",
                            isDisabled: false
                        )
                        .overlay {
                            Menu {
                                ForEach(availableAIModels) { model in
                                    Button {
                                        selectedAIModel = model.id
                                    } label: {
                                        if selectedAIModel == model.id {
                                            Label(model.displayName, systemImage: "checkmark")
                                        } else {
                                            Text(model.displayName)
                                        }
                                    }
                                }
                            } label: {
                                Color.white.opacity(0.001)
                                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                                    .contentShape(Rectangle())
                            }
                            .menuStyle(.borderlessButton)
                            .menuIndicator(.hidden)
                        }
                    }
#endif
                }

                Text("该选择会按当前服务器记忆，下次默认预选。")
                    .font(.caption)
                    .foregroundStyle(SonicTheme.textSecondary)
            }

            HStack(spacing: 10) {
                Button(action: onCancel) {
                    Text("取消")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(SonicTheme.textSecondary)
                        .padding(.horizontal, 14)
                        .frame(minHeight: 34)
                        .background(Color.primary.opacity(0.06), in: Capsule())
                        .contentShape(Capsule())
                }
                .buttonStyle(.plain)

                Spacer()

                InsightActionButton(
                    title: "开始生成",
                    systemImage: "sparkles",
                    role: .primary,
                    surface: .editorial,
                    isDisabled: isConfirmDisabled,
                    action: onConfirm
                )
            }
            .padding(.top, 4)
        }
    }

    private var selectedModelDisplayName: String {
        if let selected = availableAIModels.first(where: { $0.id == selectedAIModel }) {
            return selected.displayName
        }
        let trimmed = selectedAIModel.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? "请选择模型" : trimmed
    }
}

private struct InsightPlatformChip: View {
    let title: String
    let isSelected: Bool
    let action: () -> Void

    @State private var isHovered = false

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 12.5, weight: isSelected ? .semibold : .medium))
                .foregroundStyle(isSelected ? SonicTheme.amberAccent : SonicTheme.textSecondary)
                .lineLimit(1)
                .padding(.horizontal, 12)
                .frame(height: 30)
                .background(
                    Capsule()
                        .fill(
                            isSelected
                                ? SonicTheme.amberAccent.opacity(isHovered ? 0.18 : 0.14)
                                : Color.primary.opacity(isHovered ? 0.08 : 0.05)
                        )
                )
                .overlay(
                    Capsule()
                        .stroke(
                            isSelected ? SonicTheme.amberAccent.opacity(0.36) : Color.clear,
                            lineWidth: 0.8
                        )
                )
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .onHover { hovering in
            withAnimation(.easeOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
    }
}

private struct InsightModelFieldRow: View {
    let value: String
    let trailingSymbol: String?
    let isDisabled: Bool

    @State private var isHovered = false

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Text(value)
                    .font(.system(size: 13.5, weight: .medium))
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .foregroundStyle(
                        isDisabled
                            ? SonicTheme.textSecondary.opacity(0.65)
                            : SonicTheme.textPrimary
                    )

                Spacer(minLength: 12)

                if let trailingSymbol {
                    Image(systemName: trailingSymbol)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(isDisabled ? SonicTheme.textSecondary.opacity(0.45) : SonicTheme.amberAccent)
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 9)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(isHovered && !isDisabled ? Color.primary.opacity(0.04) : Color.clear)
            )
            .contentShape(Rectangle())

            Rectangle()
                .fill(Color.primary.opacity(0.10))
                .frame(height: 1)
        }
        .onHover { hovering in
            withAnimation(.easeOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
    }
}

struct InsightModelSelectionListView: View {
    let title: String
    let models: [AIModelOption]
    @Binding var selection: String
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 0) {
                    if models.isEmpty {
                        Text("当前平台暂无可选模型")
                            .font(.subheadline)
                            .foregroundStyle(SonicTheme.textSecondary)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.vertical, 12)
                    } else {
                        ForEach(Array(models.enumerated()), id: \.element.id) { index, model in
                            let isSelected = selection == model.id
                            Button {
                                selection = model.id
                                dismiss()
                            } label: {
                                MenuSelectionRow(title: model.displayName, isSelected: isSelected)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 12)
                                    .background(
                                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                                            .fill(isSelected ? SonicTheme.amberAccent.opacity(0.10) : Color.clear)
                                    )
                            }
                            .buttonStyle(.plain)
                            .id(model.id)

                            if index < models.count - 1 {
                                Divider()
                                    .opacity(0.35)
                                    .padding(.horizontal, 14)
                            }
                        }
                    }
                }
                .padding(16)
            }
            .navigationTitle(title)
#if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
#endif
            .onAppear {
                scrollToSelected(proxy)
            }
            .onChange(of: selection) { _, _ in
                scrollToSelected(proxy)
            }
        }
    }

    private func scrollToSelected(_ proxy: ScrollViewProxy) {
        guard let targetID = models.contains(where: { $0.id == selection }) ? selection : models.first?.id else {
            return
        }
        proxy.scrollTo(targetID, anchor: .center)
    }
}
