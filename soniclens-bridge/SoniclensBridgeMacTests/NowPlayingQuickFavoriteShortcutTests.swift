import AppKit
import XCTest
@testable import SoniclensBridgeMac

final class NowPlayingQuickFavoriteShortcutTests: XCTestCase {
    func testShouldTriggerOnlyForPlainPeriodWithActivePlaybackAndNoInputFocus() {
        XCTAssertTrue(
            MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )
        )

        XCTAssertTrue(
            MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [.numericPad],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )
        )

        XCTAssertTrue(
            MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                keyCode: MacNowPlayingQuickFavoriteShortcut.periodKeyCode,
                charactersIgnoringModifiers: "。",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )
        )

        XCTAssertTrue(
            MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                keyCode: MacNowPlayingQuickFavoriteShortcut.keypadDecimalKeyCode,
                charactersIgnoringModifiers: nil,
                modifierFlags: [.numericPad],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )
        )
    }

    func testShouldIgnoreWhenInactiveOrTypingOrModifiedOrModal() {
        let baseCases: [(String, Bool)] = [
            ("无正在播放时不应拦截", MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: false
            )),
            ("输入框聚焦时不应截获句号", MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: true,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )),
            ("输入法组字中不应截获", MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: true,
                hasActiveNowPlaying: true
            )),
            ("Cmd+. 不应误触发", MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [.command],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )),
            ("Shift+. 不应误触发", MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [.shift],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )),
            ("长按连发应忽略", MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [],
                isRepeat: true,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )),
            ("存在 Sheet 时不应穿透触发", MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ".",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: true,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            )),
            ("非句号按键不应触发", MacNowPlayingQuickFavoriteShortcut.shouldTrigger(
                charactersIgnoringModifiers: ",",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                hasActiveNowPlaying: true
            ))
        ]

        for (label, value) in baseCases {
            XCTAssertFalse(value, label)
        }
    }

    @MainActor
    func testAppStoreFavoriteActiveNowPlayingStateTransitions() async {
        var capturedRequests: [FavoriteRequest] = []
        let store = AppStore(favoriteRequestHandler: { _, request in
            capturedRequests.append(request)
            return FavoriteResponse(
                appleMusic: true,
                lastfm: true,
                appleMusicState: .favorited,
                lastfmState: .favorited,
                favoriteState: .favorited
            )
        })
        store.currentServer = ServerConfig(name: "Local", host: "127.0.0.1", port: 8080)

        let emptyOutcome = await store.favoriteActiveNowPlaying()
        XCTAssertEqual(emptyOutcome, .noActiveNowPlaying)
        XCTAssertTrue(capturedRequests.isEmpty)

        store.playbackStore.update(
            nowPlaying: NowPlaying(
                artist: "Yes",
                album: "90125",
                albumSubtitle: nil,
                track: "Owner of a Lonely Heart",
                duration: 269,
                position: 30,
                positionMs: 30_000,
                sampleRate: 44100,
                artwork: nil,
                isAppleMusicFav: true,
                isLastFmFav: false,
                appleMusicState: .favorited,
                lastfmState: .notFavorited,
                favoriteState: .favorited,
                trackNumber: 1,
                discNumber: 1,
                genre: "Rock",
                receivedAt: Date()
            ),
            source: "Apple Music"
        )

        let triggeredOutcome = await store.favoriteActiveNowPlaying()
        XCTAssertEqual(triggeredOutcome, .triggered)
        XCTAssertEqual(capturedRequests.count, 1)
        XCTAssertEqual(capturedRequests.first?.favorite, true)

        let alreadyOutcome = await store.favoriteActiveNowPlaying()
        XCTAssertEqual(alreadyOutcome, .alreadyFavorited)
        XCTAssertEqual(capturedRequests.count, 1)
    }

    func testSidebarVisibilityTogglePolicy() {
        XCTAssertEqual(
            SidebarVisibilityTogglePolicy.nextVisibility(from: .automatic, isNowPlayingVisible: false),
            .detailOnly
        )
        XCTAssertEqual(
            SidebarVisibilityTogglePolicy.nextVisibility(from: .all, isNowPlayingVisible: false),
            .detailOnly
        )
        XCTAssertEqual(
            SidebarVisibilityTogglePolicy.nextVisibility(from: .detailOnly, isNowPlayingVisible: false),
            .all
        )
        XCTAssertNil(
            SidebarVisibilityTogglePolicy.nextVisibility(from: .all, isNowPlayingVisible: true)
        )
    }

    @MainActor
    func testSetFavoriteHTTPErrorExtractsServerMessageInsteadOfNSURLError1011() async {
        let errorJSON = #"{"error":"设置收藏状态失败: LastfmError[33]: Pro Required"}"#
        let extracted = APIClient.extractServerErrorMessage(from: Data(errorJSON.utf8))
        XCTAssertEqual(extracted, "设置收藏状态失败: LastfmError[33]: Pro Required")

        let store = AppStore(favoriteRequestHandler: { _, _ in
            throw APIError.httpError(statusCode: 500, message: extracted)
        })
        store.currentServer = ServerConfig(name: "Local", host: "127.0.0.1", port: 8080)

        await store.setFavorite(
            artist: "OneRepublic",
            album: "Native",
            track: "Counting Stars",
            trackNumber: 1,
            discNumber: 1,
            favorite: true,
            source: "Apple Music"
        )

        guard case let .failure(_, message) = store.favoriteActionStore.state else {
            XCTFail("应该进入 failure 状态")
            return
        }
        XCTAssertEqual(message, "收藏失败：设置收藏状态失败: LastfmError[33]: Pro Required")
    }

    func testSpaceShortcutShouldTriggerOnlyWithoutFocusOrModifiers() {
        XCTAssertTrue(
            MacNowPlayingSpaceShortcut.shouldTrigger(
                keyCode: MacNowPlayingSpaceShortcut.spaceKeyCode,
                charactersIgnoringModifiers: " ",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                isInteractiveControlFocused: false,
                canControlPlayback: true
            )
        )

        let ignoredCases: [(String, Bool)] = [
            ("无控制上下文时不拦截空格", MacNowPlayingSpaceShortcut.shouldTrigger(
                keyCode: MacNowPlayingSpaceShortcut.spaceKeyCode,
                charactersIgnoringModifiers: " ",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                isInteractiveControlFocused: false,
                canControlPlayback: false
            )),
            ("输入框聚焦时不拦截空格", MacNowPlayingSpaceShortcut.shouldTrigger(
                keyCode: MacNowPlayingSpaceShortcut.spaceKeyCode,
                charactersIgnoringModifiers: " ",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: true,
                hasMarkedText: false,
                isInteractiveControlFocused: false,
                canControlPlayback: true
            )),
            ("输入法组字时不拦截空格", MacNowPlayingSpaceShortcut.shouldTrigger(
                keyCode: MacNowPlayingSpaceShortcut.spaceKeyCode,
                charactersIgnoringModifiers: " ",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: true,
                isInteractiveControlFocused: false,
                canControlPlayback: true
            )),
            ("交互控件聚焦时不劫持空格激活", MacNowPlayingSpaceShortcut.shouldTrigger(
                keyCode: MacNowPlayingSpaceShortcut.spaceKeyCode,
                charactersIgnoringModifiers: " ",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                isInteractiveControlFocused: true,
                canControlPlayback: true
            )),
            ("存在 Sheet 时不应穿透触发", MacNowPlayingSpaceShortcut.shouldTrigger(
                keyCode: MacNowPlayingSpaceShortcut.spaceKeyCode,
                charactersIgnoringModifiers: " ",
                modifierFlags: [],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: true,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                isInteractiveControlFocused: false,
                canControlPlayback: true
            )),
            ("修饰键组合不应误触发", MacNowPlayingSpaceShortcut.shouldTrigger(
                keyCode: MacNowPlayingSpaceShortcut.spaceKeyCode,
                charactersIgnoringModifiers: " ",
                modifierFlags: [.command],
                isRepeat: false,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                isInteractiveControlFocused: false,
                canControlPlayback: true
            )),
            ("长按连发应忽略", MacNowPlayingSpaceShortcut.shouldTrigger(
                keyCode: MacNowPlayingSpaceShortcut.spaceKeyCode,
                charactersIgnoringModifiers: " ",
                modifierFlags: [],
                isRepeat: true,
                isAppActive: true,
                isSameWindow: true,
                isKeyWindow: true,
                hasAttachedSheet: false,
                hasModalWindow: false,
                isTextInputFocused: false,
                hasMarkedText: false,
                isInteractiveControlFocused: false,
                canControlPlayback: true
            ))
        ]

        for (label, value) in ignoredCases {
            XCTAssertFalse(value, label)
        }
    }

    func testExplicitPausedNowPlayingNeverDecaysToInactive() {
        let baseDate = Date(timeIntervalSince1970: 1_700_000_000)
        let paused = NowPlaying(
            artist: "Radiohead",
            album: "In Rainbows",
            track: "Nude",
            duration: 255,
            position: 42,
            positionMs: 42_000,
            sampleRate: 44100,
            artwork: nil,
            isAppleMusicFav: false,
            isLastFmFav: false,
            appleMusicState: .notFavorited,
            lastfmState: .notFavorited,
            favoriteState: .notFavorited,
            trackNumber: 3,
            discNumber: 1,
            receivedAt: baseDate,
            isPaused: true
        )

        let state = paused.playbackActivityState(at: baseDate.addingTimeInterval(600))
        XCTAssertEqual(state, .paused)
        XCTAssertEqual(state.bannerText, "已暂停")
        XCTAssertTrue(state.isPaused)
        XCTAssertFalse(state.isInactive)
    }

    @MainActor
    func testAppStoreControlPlaybackStateTransitionsAndErrorHandling() async {
        var requests: [PlaybackControlRequest] = []
        var nextResult: Result<PlaybackControlResponse, Error> = .success(
            PlaybackControlResponse(
                controlled: true,
                source: "Apple Music",
                action: "pause",
                state: "Paused",
                reason: nil,
                activeBundleID: nil,
                message: "已暂停 Apple Music",
                error: nil
            )
        )

        let store = AppStore(
            playbackControlRequestHandler: { _, req in
                requests.append(req)
                return try nextResult.get()
            }
        )
        store.currentServer = ServerConfig(name: "Local", host: "127.0.0.1", port: 8080)
        store.playbackStore.update(
            nowPlaying: NowPlaying(
                artist: "Pink Floyd",
                album: "Animals",
                track: "Dogs",
                duration: 1020,
                position: 100,
                positionMs: 100_000,
                sampleRate: 96000,
                artwork: nil,
                isAppleMusicFav: false,
                isLastFmFav: false,
                appleMusicState: .notFavorited,
                lastfmState: .notFavorited,
                favoriteState: .notFavorited,
                trackNumber: 2,
                discNumber: 1
            ),
            source: "Apple Music"
        )

        let pausedOutcome = await store.controlPlayback()
        XCTAssertEqual(pausedOutcome, .succeeded(source: "Apple Music", state: "Paused", message: "已暂停 Apple Music"))
        XCTAssertEqual(requests.count, 1)
        XCTAssertEqual(requests.first?.source, "Apple Music")
        XCTAssertEqual(store.playbackStore.nowPlaying?.isPaused, true)

        nextResult = .success(
            PlaybackControlResponse(
                controlled: true,
                source: "Apple Music",
                action: "play",
                state: "Playing",
                reason: nil,
                activeBundleID: nil,
                message: "已恢复播放 Apple Music",
                error: nil
            )
        )
        let resumedOutcome = await store.controlPlayback()
        XCTAssertEqual(resumedOutcome, .succeeded(source: "Apple Music", state: "Playing", message: "已恢复播放 Apple Music"))
        XCTAssertEqual(store.playbackStore.nowPlaying?.isPaused, false)

        nextResult = .failure(APIError.httpError(statusCode: 409, message: "当前系统媒体焦点已切换，无法远程控制 Roon"))
        let failedOutcome = await store.controlPlayback()
        XCTAssertEqual(failedOutcome, .failed(message: "当前系统媒体焦点已切换，无法远程控制 Roon"))
    }
}
