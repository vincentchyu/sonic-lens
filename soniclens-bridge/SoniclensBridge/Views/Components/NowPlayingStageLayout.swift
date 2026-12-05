import SwiftUI

/// macOS「正在播放」舞台展示模式。
enum MacNowPlayingStageMode: String, Equatable {
    /// 窄窗双栏切换模式（歌词 / 音眸 Tab）。
    case compactDual
    /// 宽屏或全屏黄金双栏模式（大封面锚点 + 剧场歌词）。
    case wideTheaterDual
    /// 宽屏或全屏三栏剧场模式（封面锚点 + 实时歌词 + 音眸伴读）。
    case wideTheaterTriple
    /// 宽屏或全屏音眸深度聚焦模式（大封面锚点 + 宽幅音眸，无歌词自动退让）。
    case wideInsightFocus
}

/// macOS「正在播放」自适应流体布局几何度量与状态判定。
/// 纯值类型且零 AppKit 依赖，确保三端安全编译与确定性单元测试。
struct MacNowPlayingLayoutMetrics: Equatable {
    static let wideCanvasThreshold: CGFloat = 1380

    let stageMode: MacNowPlayingStageMode
    let contentMaxWidth: CGFloat
    let availableContentWidth: CGFloat
    let horizontalPadding: CGFloat
    let topPadding: CGFloat
    let bottomPadding: CGFloat
    let columnSpacing: CGFloat
    let leftColumnWidth: CGFloat
    let rightColumnWidth: CGFloat?
    let primaryMaxReadableWidth: CGFloat
    let insightMaxReadableWidth: CGFloat
    let preferredStageMaxHeight: CGFloat?
    let artworkSize: CGFloat
    let artworkCornerRadius: CGFloat
    let lyricsStyle: LyricsPresentationStyle
    let hidesLeadingTitle: Bool
    let allowsQuietChrome: Bool

    static func resolve(
        canvasSize: CGSize,
        isWindowFullscreen: Bool,
        hasLyrics: Bool,
        hasInsights: Bool,
        isInsightPaneExpanded: Bool
    ) -> MacNowPlayingLayoutMetrics {
        let width = max(canvasSize.width, 760)
        let height = max(canvasSize.height, 520)
        let isWide = width >= wideCanvasThreshold

        let stageMode: MacNowPlayingStageMode
        if !isWide {
            stageMode = .compactDual
        } else if isInsightPaneExpanded {
            if hasLyrics {
                stageMode = .wideTheaterTriple
            } else if hasInsights {
                stageMode = .wideInsightFocus
            } else {
                stageMode = .wideTheaterTriple
            }
        } else {
            stageMode = .wideTheaterDual
        }

        let horizontalPadding: CGFloat
        switch stageMode {
        case .compactDual:
            horizontalPadding = clamp(width * 0.032, min: 28, max: 44)
        case .wideTheaterDual, .wideInsightFocus:
            horizontalPadding = clamp(width * 0.05, min: 56, max: 110)
        case .wideTheaterTriple:
            horizontalPadding = clamp(width * 0.038, min: 44, max: 112)
        }

        let topPadding: CGFloat = isWindowFullscreen ? 34 : 42
        let bottomPadding: CGFloat = isWindowFullscreen ? 26 : 30

        let rawAvailableWidth = max(640, width - horizontalPadding * 2)
        let contentMaxWidth: CGFloat
        switch stageMode {
        case .compactDual:
            contentMaxWidth = max(700, rawAvailableWidth)
        case .wideTheaterDual:
            contentMaxWidth = min(rawAvailableWidth, 1480)
        case .wideInsightFocus:
            contentMaxWidth = min(rawAvailableWidth, 1440)
        case .wideTheaterTriple:
            contentMaxWidth = min(rawAvailableWidth, 2080)
        }

        let availableContentWidth = max(640, min(rawAvailableWidth, contentMaxWidth))

        let columnSpacing: CGFloat
        switch stageMode {
        case .compactDual:
            columnSpacing = clamp(availableContentWidth * 0.04, min: 36, max: 56)
        case .wideTheaterDual, .wideInsightFocus:
            columnSpacing = clamp(availableContentWidth * 0.068, min: 76, max: 112)
        case .wideTheaterTriple:
            columnSpacing = clamp(availableContentWidth * 0.034, min: 40, max: 72)
        }

        var leftColumnWidth: CGFloat
        var rightColumnWidth: CGFloat?
        let primaryMaxReadableWidth: CGFloat
        let insightMaxReadableWidth: CGFloat

        switch stageMode {
        case .compactDual:
            leftColumnWidth = clamp(availableContentWidth * 0.34, min: 320, max: 390)
            rightColumnWidth = nil
            primaryMaxReadableWidth = 640
            insightMaxReadableWidth = 820
        case .wideTheaterDual:
            leftColumnWidth = clamp(availableContentWidth * 0.36, min: 400, max: 480)
            rightColumnWidth = nil
            primaryMaxReadableWidth = 780
            insightMaxReadableWidth = 780
        case .wideInsightFocus:
            leftColumnWidth = clamp(availableContentWidth * 0.34, min: 390, max: 460)
            rightColumnWidth = nil
            primaryMaxReadableWidth = 780
            insightMaxReadableWidth = 860
        case .wideTheaterTriple:
            var left = clamp(availableContentWidth * 0.255, min: 310, max: 440)
            var right = clamp(availableContentWidth * 0.315, min: 380, max: 580)
            let minCenterWidth: CGFloat = 420
            let budgetForSides = max(400, availableContentWidth - columnSpacing * 2 - minCenterWidth)
            if left + right > budgetForSides {
                let scale = budgetForSides / (left + right)
                left = floor(left * scale)
                right = floor(right * scale)
            }
            leftColumnWidth = left
            rightColumnWidth = right
            primaryMaxReadableWidth = 740
            insightMaxReadableWidth = 740
        }

        let stageUsableHeight = max(360, height - topPadding - bottomPadding - 60)
        let preferredStageMaxHeight: CGFloat? = stageMode == .compactDual
            ? nil
            : clamp(stageUsableHeight * 0.88, min: 660, max: 920)
        let effectiveStageHeight = preferredStageMaxHeight ?? stageUsableHeight

        let heightRatio: CGFloat
        let minArtwork: CGFloat
        let maxArtwork: CGFloat

        switch stageMode {
        case .compactDual:
            heightRatio = 0.50
            minArtwork = 270
            maxArtwork = 350
        case .wideTheaterTriple:
            heightRatio = 0.48
            minArtwork = 300
            maxArtwork = 430
        case .wideTheaterDual, .wideInsightFocus:
            heightRatio = 0.56
            minArtwork = 360
            maxArtwork = 460
        }

        let artworkSize = clamp(
            min(leftColumnWidth, effectiveStageHeight * heightRatio),
            min: minArtwork,
            max: maxArtwork
        )
        let artworkCornerRadius: CGFloat = artworkSize >= 380 ? 22 : 18
        let lyricsStyle: LyricsPresentationStyle = stageMode == .wideTheaterDual ? .immersiveTheater : .immersiveMain

        return MacNowPlayingLayoutMetrics(
            stageMode: stageMode,
            contentMaxWidth: contentMaxWidth,
            availableContentWidth: availableContentWidth,
            horizontalPadding: horizontalPadding,
            topPadding: topPadding,
            bottomPadding: bottomPadding,
            columnSpacing: columnSpacing,
            leftColumnWidth: leftColumnWidth,
            rightColumnWidth: rightColumnWidth,
            primaryMaxReadableWidth: primaryMaxReadableWidth,
            insightMaxReadableWidth: insightMaxReadableWidth,
            preferredStageMaxHeight: preferredStageMaxHeight,
            artworkSize: artworkSize,
            artworkCornerRadius: artworkCornerRadius,
            lyricsStyle: lyricsStyle,
            hidesLeadingTitle: isWindowFullscreen || isWide,
            allowsQuietChrome: isWindowFullscreen
        )
    }

    private static func clamp(_ value: CGFloat, min minVal: CGFloat, max maxVal: CGFloat) -> CGFloat {
        Swift.min(Swift.max(value, minVal), maxVal)
    }
}
