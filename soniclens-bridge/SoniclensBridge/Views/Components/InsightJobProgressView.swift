import SwiftUI

enum InsightJobProgressStyle {
    case immersiveDark
    case standard
}

/// 跨端统一音眸多轮步骤进度卡片，支持正在播放沉浸态与曲目/专辑详情标准态。
struct InsightJobProgressCardView: View {
    let job: InsightAnalysisJob
    var style: InsightJobProgressStyle = .standard
    var compact: Bool = false

    private var summary: InsightJobProgressSummary {
        job.progressSummary
    }

    private var modelLabel: String? {
        let provider = (job.providerDisplayName ?? job.provider).trimmingCharacters(in: .whitespacesAndNewlines)
        let model = (job.modelDisplayName ?? job.model).trimmingCharacters(in: .whitespacesAndNewlines)
        let parts = [provider, model].filter { !$0.isEmpty }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    private var palette: InsightProgressPalette {
        InsightProgressPalette(style: style, phase: job.phase)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: compact ? 12 : 14) {
            headerRow

            VStack(alignment: .leading, spacing: 5) {
                Text(summary.currentStepLabel)
                    .font(.system(size: headlineSize, weight: .semibold, design: .rounded))
                    .foregroundStyle(palette.primaryText)
                    .fixedSize(horizontal: false, vertical: true)

                if let modelLabel {
                    Text(modelLabel)
                        .font(.system(size: compact ? 11.5 : 12.5, weight: .medium))
                        .foregroundStyle(palette.secondaryText)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
            }

            InsightProgressBarTrack(
                percent: summary.percent,
                trackColor: palette.trackBackground,
                fillStyle: palette.progressFill
            )
            .frame(height: compact ? 6 : 7)
            .accessibilityIdentifier(UIAccessibilityID.insightJobProgressBar)

            if job.phase == .failed,
               let errMsg = job.errorMessage?.trimmingCharacters(in: .whitespacesAndNewlines),
               !errMsg.isEmpty {
                HStack(alignment: .top, spacing: 8) {
                    RoundedRectangle(cornerRadius: 1.25)
                        .fill(palette.failedTint)
                        .frame(width: 2.5)

                    HStack(alignment: .top, spacing: 6) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(palette.failedTint)
                            .padding(.top, 2)

                        Text(errMsg)
                            .font(.system(size: compact ? 11.5 : 12, weight: .medium))
                            .foregroundStyle(palette.failedTint)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.vertical, 2)
                }
                .padding(.vertical, 6)
                .padding(.trailing, 8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(palette.failedBackground)
            }

            if !summary.steps.isEmpty {
                VStack(alignment: .leading, spacing: compact ? 7 : 8) {
                    ForEach(summary.steps) { step in
                        InsightJobStepRow(step: step, palette: palette, compact: compact)
                    }
                }
                .accessibilityIdentifier(UIAccessibilityID.insightJobStepList)
            }
        }
        .padding(style == .immersiveDark ? (compact ? 14 : 16) : 0)
        .padding(.vertical, style == .standard ? (compact ? 14 : 16) : 0)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background {
            if style == .immersiveDark {
                RoundedRectangle(cornerRadius: compact ? 14 : 16, style: .continuous)
                    .fill(palette.cardBackground)
            }
        }
        .overlay(alignment: .top) {
            if style == .standard {
                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(height: 1)
            }
        }
        .overlay(alignment: .bottom) {
            if style == .standard {
                Rectangle()
                    .fill(Color.primary.opacity(0.08))
                    .frame(height: 1)
            }
        }
        .accessibilityIdentifier(UIAccessibilityID.insightJobProgressCard)
    }

    private var headlineSize: CGFloat {
        switch (style, compact) {
        case (.immersiveDark, false):
            return 19
        case (.immersiveDark, true):
            return 16
        case (.standard, true):
            return 14.5
        case (.standard, false):
            return 15.5
        }
    }

    private var headerRow: some View {
        HStack(spacing: 8) {
            HStack(spacing: 6) {
                if job.phase == .queued || job.phase == .running {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(palette.accentText)
                } else {
                    Image(systemName: job.phase == .completed ? "checkmark.circle.fill" : "exclamationmark.circle.fill")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(palette.accentText)
                }

                Text(stepHeaderTitle)
                    .font(.system(size: 11.5, weight: .semibold, design: .rounded))
                    .foregroundStyle(palette.accentText)
                    .lineLimit(1)
            }

            if let remainingText = summary.remainingText {
                Text(remainingText)
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundStyle(palette.badgeText)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 3)
                    .background(palette.badgeBackground, in: Capsule())
                    .lineLimit(1)
            }

            Spacer(minLength: 6)

            Text("\(summary.percent)%")
                .font(.system(size: 12, weight: .bold, design: .rounded))
                .foregroundStyle(palette.primaryText)
                .monospacedDigit()
        }
    }

    private var stepHeaderTitle: String {
        if let ratio = summary.stepRatioText {
            return "第 \(ratio) 步"
        }
        return job.phase.statusText
    }
}

/// 正在播放已有音眸重新生成时的行内紧凑进度条。
struct InsightJobCompactProgressStrip: View {
    let job: InsightAnalysisJob
    var style: InsightJobProgressStyle = .immersiveDark

    private var summary: InsightJobProgressSummary {
        job.progressSummary
    }

    private var palette: InsightProgressPalette {
        InsightProgressPalette(style: style, phase: job.phase)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 6) {
                if job.phase == .queued || job.phase == .running {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(palette.accentText)
                }

                Text(stripHeadline)
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundStyle(palette.primaryText.opacity(0.88))
                    .lineLimit(1)
                    .truncationMode(.middle)

                Spacer(minLength: 6)

                Text(trailingLabel)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(palette.secondaryText)
                    .lineLimit(1)
                    .monospacedDigit()
            }

            InsightProgressBarTrack(
                percent: summary.percent,
                trackColor: palette.trackBackground,
                fillStyle: palette.progressFill
            )
            .frame(height: 4)
            .accessibilityIdentifier(UIAccessibilityID.insightJobProgressBar)
        }
        .padding(.vertical, 4)
        .accessibilityIdentifier(UIAccessibilityID.insightJobProgressCard)
    }

    private var stripHeadline: String {
        if let ratio = summary.stepRatioText {
            return "第 \(ratio) 步 · \(summary.currentStepLabel)"
        }
        return summary.currentStepLabel
    }

    private var trailingLabel: String {
        if let remaining = summary.remainingText, job.phase == .running {
            return "\(summary.percent)% · \(remaining)"
        }
        return "\(summary.percent)%"
    }
}

private struct InsightJobStepRow: View {
    let step: InsightAnalysisJobStep
    let palette: InsightProgressPalette
    let compact: Bool

    var body: some View {
        HStack(alignment: .top, spacing: 9) {
            stepBadge
                .padding(.top, 1)

            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    Text(step.label)
                        .font(.system(size: compact ? 12 : 12.5, weight: step.status == .running ? .semibold : .medium))
                        .foregroundStyle(step.status == .pending ? palette.mutedText : palette.primaryText)
                        .lineLimit(1)

                    Spacer(minLength: 6)

                    if let duration = step.formattedDuration {
                        Text(duration)
                            .font(.system(size: 10.5, weight: .medium))
                            .foregroundStyle(palette.mutedText)
                            .monospacedDigit()
                    }

                    Text(step.status.displayLabel)
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(statusColor)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(statusColor.opacity(0.14), in: Capsule())
                }

                if let detailText = stepSubline, !detailText.isEmpty {
                    Text(detailText)
                        .font(.system(size: 11, weight: .regular))
                        .foregroundStyle(step.status == .failed ? palette.failedTint : palette.secondaryText)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .padding(.vertical, 2)
    }

    private var stepSubline: String? {
        let trimmedNote = step.note?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        var parts: [String] = []
        if let attempt = step.attempt,
           attempt > 0,
           step.status == .running,
           !trimmedNote.contains("重试") {
            parts.append("第 \(attempt) 次重试")
        }
        if !trimmedNote.isEmpty {
            parts.append(trimmedNote)
        }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    private var statusColor: Color {
        switch step.status {
        case .completed:
            return palette.completedTint
        case .running:
            return palette.runningTint
        case .skipped:
            return palette.skippedTint
        case .degraded:
            return palette.degradedTint
        case .failed:
            return palette.failedTint
        case .pending:
            return palette.mutedText
        }
    }

    @ViewBuilder
    private var stepBadge: some View {
        ZStack {
            Circle()
                .fill(statusColor.opacity(step.status == .pending ? 0.14 : 0.18))
                .frame(width: 20, height: 20)

            switch step.status {
            case .completed:
                Image(systemName: "checkmark")
                    .font(.system(size: 9.5, weight: .bold))
                    .foregroundStyle(statusColor)
            case .running:
                Circle()
                    .fill(statusColor)
                    .frame(width: 7, height: 7)
            case .skipped:
                Image(systemName: "arrow.uturn.right")
                    .font(.system(size: 8.5, weight: .bold))
                    .foregroundStyle(statusColor)
            case .degraded:
                Image(systemName: "exclamationmark")
                    .font(.system(size: 9.5, weight: .bold))
                    .foregroundStyle(statusColor)
            case .failed:
                Image(systemName: "xmark")
                    .font(.system(size: 9, weight: .bold))
                    .foregroundStyle(statusColor)
            case .pending:
                Text("\(step.index)")
                    .font(.system(size: 10, weight: .semibold, design: .rounded))
                    .foregroundStyle(statusColor)
            }
        }
    }
}

private struct InsightProgressBarTrack: View {
    let percent: Int
    let trackColor: Color
    let fillStyle: LinearGradient

    private var fraction: Double {
        min(max(Double(percent) / 100.0, percent > 0 ? 0.04 : 0.0), 1.0)
    }

    var body: some View {
        GeometryReader { geo in
            ZStack(alignment: .leading) {
                Capsule()
                    .fill(trackColor)

                if fraction > 0 {
                    Capsule()
                        .fill(fillStyle)
                        .frame(width: max(6, geo.size.width * fraction))
                }
            }
        }
    }
}

private struct InsightProgressPalette {
    let style: InsightJobProgressStyle
    let phase: InsightJobPhase

    var primaryText: Color {
        style == .immersiveDark ? .white.opacity(0.95) : SonicTheme.textPrimary
    }

    var secondaryText: Color {
        style == .immersiveDark ? .white.opacity(0.68) : SonicTheme.textSecondary
    }

    var mutedText: Color {
        style == .immersiveDark ? .white.opacity(0.45) : SonicTheme.textSecondary.opacity(0.65)
    }

    var cardBackground: Color {
        style == .immersiveDark ? Color.white.opacity(0.055) : Color.clear
    }

    var trackBackground: Color {
        style == .immersiveDark ? Color.white.opacity(0.14) : SonicTheme.progressTrack
    }

    var completedTint: Color {
        style == .immersiveDark
            ? Color(red: 0.36, green: 0.80, blue: 0.58)
            : Color(red: 0.18, green: 0.56, blue: 0.36)
    }

    var runningTint: Color {
        SonicTheme.amberAccent
    }

    var skippedTint: Color {
        style == .immersiveDark ? Color.white.opacity(0.62) : SonicTheme.textSecondary
    }

    var degradedTint: Color {
        Color(red: 0.86, green: 0.54, blue: 0.16)
    }

    var failedTint: Color {
        style == .immersiveDark
            ? Color(red: 0.96, green: 0.46, blue: 0.42)
            : Color(red: 0.78, green: 0.24, blue: 0.22)
    }

    var failedBackground: Color {
        failedTint.opacity(style == .immersiveDark ? 0.14 : 0.09)
    }

    var accentText: Color {
        switch phase {
        case .completed:
            return completedTint
        case .failed, .canceled:
            return failedTint
        default:
            return runningTint
        }
    }

    var badgeText: Color {
        style == .immersiveDark ? .white.opacity(0.86) : SonicTheme.textPrimary
    }

    var badgeBackground: Color {
        style == .immersiveDark ? Color.white.opacity(0.10) : Color.primary.opacity(0.06)
    }

    var progressFill: LinearGradient {
        switch phase {
        case .completed:
            return LinearGradient(
                colors: [completedTint, completedTint.opacity(0.80)],
                startPoint: .leading,
                endPoint: .trailing
            )
        case .failed, .canceled:
            return LinearGradient(
                colors: [failedTint, failedTint.opacity(0.72)],
                startPoint: .leading,
                endPoint: .trailing
            )
        default:
            if style == .immersiveDark {
                return LinearGradient(
                    colors: [SonicTheme.amberAccent, Color(red: 0.94, green: 0.74, blue: 0.36)],
                    startPoint: .leading,
                    endPoint: .trailing
                )
            }
            return SonicTheme.progressFill
        }
    }
}
