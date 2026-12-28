import SwiftUI
import Foundation

enum AppRoute: Hashable {
    case albumDetail(albumID: Int64)
    case artistDetail(artistName: String)
    case trackDetail(track: Track)
    case insightDetail(insight: Insight)
    case insightSummary(summary: InsightSummary)
}

struct NavigationSnapshot: Equatable {
    var tab: SidebarDestination
    var path: [AppRoute]
}

/// 顶部地址导航条单级面包屑节点
struct NavigationBreadcrumbSegment: Identifiable, Equatable {
    let depth: Int
    let title: String
    let isCurrent: Bool

    var id: Int { depth }
}

@MainActor
final class NavigationCoordinator: ObservableObject {
    @Published var selectedTab: SidebarDestination = .home
    @Published private(set) var routeTitles: [AppRoute: String] = [:]
    @Published var path: [AppRoute] = [] {
        didSet {
            guard !isNavigatingHistory else { return }
            if path.count < previousPathCount {
                let poppedPath = Array(previousPath.suffix(previousPathCount - path.count))
                if let lastPopped = poppedPath.last {
                    var restoredPath = path
                    restoredPath.append(lastPopped)
                    forwardHistory.append(NavigationSnapshot(tab: selectedTab, path: restoredPath))
                }
            } else if path.count > previousPathCount {
                let lastSnapshot = NavigationSnapshot(tab: selectedTab, path: previousPath)
                if backHistory.last != lastSnapshot {
                    backHistory.append(lastSnapshot)
                }
                forwardHistory.removeAll()
            }
            previousPath = path
            previousPathCount = path.count
            updateCapabilities()
        }
    }

    @Published private(set) var canGoBack: Bool = false
    @Published private(set) var canGoForward: Bool = false

    private var backHistory: [NavigationSnapshot] = []
    private var forwardHistory: [NavigationSnapshot] = []
    private var isNavigatingHistory = false
    private var previousPath: [AppRoute] = []
    private var previousPathCount: Int = 0

    init() {
        updateCapabilities()
    }

    var currentSnapshot: NavigationSnapshot {
        NavigationSnapshot(tab: selectedTab, path: path)
    }

    private func updateCapabilities() {
        canGoBack = !backHistory.isEmpty || !path.isEmpty
        canGoForward = !forwardHistory.isEmpty
    }

    func selectTab(_ newTab: SidebarDestination) {
        guard newTab != selectedTab || !path.isEmpty else { return }
        if !isNavigatingHistory {
            let snap = currentSnapshot
            if backHistory.last != snap {
                backHistory.append(snap)
            }
            forwardHistory.removeAll()
        }
        selectedTab = newTab
        isNavigatingHistory = true
        path.removeAll()
        previousPath.removeAll()
        previousPathCount = 0
        isNavigatingHistory = false
        updateCapabilities()
    }

    func push(_ route: AppRoute) {
        if !isNavigatingHistory {
            let snap = currentSnapshot
            if backHistory.last != snap {
                backHistory.append(snap)
            }
            forwardHistory.removeAll()
        }
        path.append(route)
        previousPath = path
        previousPathCount = path.count
        updateCapabilities()
    }

    func goBack() {
        guard canGoBack else { return }
        isNavigatingHistory = true
        let current = currentSnapshot

        if !path.isEmpty {
            let popped = path.removeLast()
            var forwardTarget = path
            forwardTarget.append(popped)
            forwardHistory.append(NavigationSnapshot(tab: selectedTab, path: forwardTarget))
        } else if let previous = backHistory.popLast() {
            forwardHistory.append(current)
            selectedTab = previous.tab
            path = previous.path
        }
        previousPath = path
        previousPathCount = path.count
        isNavigatingHistory = false
        updateCapabilities()
    }

    func goForward() {
        guard canGoForward else { return }
        guard let next = forwardHistory.popLast() else { return }
        isNavigatingHistory = true
        let current = currentSnapshot
        if backHistory.last != current {
            backHistory.append(current)
        }
        selectedTab = next.tab
        path = next.path
        previousPath = path
        previousPathCount = path.count
        isNavigatingHistory = false
        updateCapabilities()
    }

    func popToRoot() {
        guard !path.isEmpty else { return }
        isNavigatingHistory = true
        path.removeAll()
        previousPath.removeAll()
        previousPathCount = 0
        isNavigatingHistory = false
        updateCapabilities()
    }

    /// 为指定路由注册实际加载后的可读标题（仅当值变化时刷新，避免无意义重绘）
    func registerTitle(_ title: String, for route: AppRoute) {
        let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, routeTitles[route] != trimmed else { return }
        routeTitles[route] = trimmed
    }

    /// 解析当前导航栈的面包屑序列（索引 0 为根模块，1...N 为详情层级）
    func breadcrumbSegments(albumTitleResolver: (Int64) -> String? = { _ in nil }) -> [NavigationBreadcrumbSegment] {
        var segments: [NavigationBreadcrumbSegment] = [
            NavigationBreadcrumbSegment(
                depth: 0,
                title: selectedTab.title,
                isCurrent: path.isEmpty
            )
        ]

        for (index, route) in path.enumerated() {
            let depth = index + 1
            let title = resolvedTitle(for: route, albumTitleResolver: albumTitleResolver)
            segments.append(
                NavigationBreadcrumbSegment(
                    depth: depth,
                    title: title,
                    isCurrent: depth == path.count
                )
            )
        }
        return segments
    }

    /// 点击面包屑回跳到指定层级（支持通过前进按钮恢复）
    func navigateToBreadcrumb(depth: Int) {
        guard depth >= 0, depth < path.count else { return }
        isNavigatingHistory = true
        let current = currentSnapshot
        if forwardHistory.last != current {
            forwardHistory.append(current)
        }
        if depth == 0 {
            path.removeAll()
        } else {
            path = Array(path.prefix(depth))
        }
        previousPath = path
        previousPathCount = path.count
        isNavigatingHistory = false
        updateCapabilities()
    }

    private func resolvedTitle(for route: AppRoute, albumTitleResolver: (Int64) -> String?) -> String {
        if let registered = routeTitles[route], !registered.isEmpty {
            return registered
        }
        switch route {
        case .albumDetail(let albumID):
            if let resolved = albumTitleResolver(albumID)?.trimmingCharacters(in: .whitespacesAndNewlines),
               !resolved.isEmpty {
                return resolved
            }
            return "专辑详情"
        case .artistDetail(let artistName):
            let trimmed = artistName.trimmingCharacters(in: .whitespacesAndNewlines)
            return trimmed.isEmpty ? "艺术家详情" : trimmed
        case .trackDetail(let track):
            let trimmed = track.track.trimmingCharacters(in: .whitespacesAndNewlines)
            return trimmed.isEmpty ? "曲目详情" : trimmed
        case .insightDetail(let insight):
            let trimmed = insight.track.trimmingCharacters(in: .whitespacesAndNewlines)
            return trimmed.isEmpty ? "音眸详情" : trimmed
        case .insightSummary(let summary):
            let primary = summary.isAlbum ? summary.album : summary.track
            let trimmed = primary.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty {
                return trimmed
            }
            return summary.isAlbum ? "专辑音眸" : "音眸详情"
        }
    }
}
