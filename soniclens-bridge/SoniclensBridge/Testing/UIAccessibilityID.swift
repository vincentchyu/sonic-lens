import Foundation

/// 统一的三端与 XCUITest 稳定无障碍标识（Release / Debug 共用）
enum UIAccessibilityID {
    static func sidebarTab(_ rawValue: String) -> String {
        "sidebar.tab.\(rawValue)"
    }

    static func editorialTab(_ scope: String, _ rawValue: String) -> String {
        "editorialTab.\(scope).\(rawValue)"
    }

    static let toolbarTitleMenu = "toolbar.titleMenu"
    static let toolbarBackButton = "toolbar.backButton"
    static let toolbarForwardButton = "toolbar.forwardButton"
    static let toolbarAddressBar = "toolbar.addressBar"
    static let toolbarPerformanceMode = "toolbar.performanceMode"
    static let toolbarDisconnect = "toolbar.disconnect"
    static let toolbarSearchField = "toolbar.searchField"
    static let backendMenuStatus = "backendMenu.status"
    static let backendMenuStart = "backendMenu.start"
    static let backendMenuStop = "backendMenu.stop"

    static let homeScrollView = "home.scrollView"
    static let homeHero = "home.hero"
    static let homeTrendSection = "home.trend.section"
    static let homeTrendHeatmap = "home.trend.heatmap"
    static let homeTrendCanvas = "home.trend.canvas"
    static let homeTrendTooltip = "home.trend.tooltip"
    static let homeTrendScrollHint = "home.trend.scrollHint"
    static let homeProfileCard = "home.profile.card"

    static let albumsScrollView = "albums.scrollView"
    static let albumsGrid = "albums.grid"

    static let tracksScrollView = "tracks.scrollView"
    static let tracksList = "tracks.list"

    static let nowPlayingStage = "nowPlaying.stage"
    static let nowPlayingArtworkColumn = "nowPlaying.artworkColumn"
    static let nowPlayingLyricsColumn = "nowPlaying.lyricsColumn"
    static let nowPlayingInsightColumn = "nowPlaying.insightColumn"
    static let nowPlayingInsightToggle = "nowPlaying.insightToggle"
    static let nowPlayingInsightGenerateButton = "nowPlaying.insight.generateButton"
    static let nowPlayingInsightRegenerateButton = "nowPlaying.insight.regenerateButton"
    static let nowPlayingFollowButton = "nowPlaying.followButton"
    static let nowPlayingPlayPauseButton = "nowPlaying.playPauseButton"
    static let nowPlayingCloseButton = "nowPlaying.closeButton"
    static let playbackBarFavoriteButton = "playbackBar.favoriteButton"
    static let playbackBarPlayPauseButton = "playbackBar.playPauseButton"
    static let insightJobProgressCard = "insightJob.progressCard"
    static let insightJobProgressBar = "insightJob.progressBar"
    static let insightJobStepList = "insightJob.stepList"
    static let albumNeoDBIntroCard = "album.neodb.introCard"
    static let albumNeoDBCommentsCard = "album.neodb.commentsCard"
    static let albumNeoDBManageSheet = "album.neodb.manageSheet"
    static let albumNeoDBLoadingChip = "album.neodb.loadingChip"
    static let albumNeoDBUnmatchedChip = "album.neodb.unmatchedChip"
    static let albumNeoDBListenedChip = "album.neodb.listenedChip"
    static let albumNeoDBCandidatePreviewLink = "album.neodb.candidate.previewLink"

    static let artistDetailScrollView = "artist.detail.scrollView"
    static let artistDetailHero = "artist.detail.hero"
    static let artistDetailLink = "artist.detail.link"

    static let artistsScrollView = "artists.scrollView"
    static let artistsGrid = "artists.grid"
}
