import Foundation
import XCTest
@testable import SoniclensBridgePhone

@MainActor
final class AppStoreFavoriteActionTests: XCTestCase {
    func testSetFavoritePublishesLoadingWhileRequestIsInFlight() async {
        let requestStarted = expectation(description: "request started")
        var resumeContinuation: CheckedContinuation<Void, Never>?
        let store = makeStore { _, _ in
            requestStarted.fulfill()
            await withCheckedContinuation { continuation in
                resumeContinuation = continuation
            }
            return self.makeSuccessResponse()
        }
        store.currentServer = makeServer()

        let task = Task {
            await store.setFavorite(
                artist: "Yes",
                album: "90125 (Deluxe Edition)",
                track: "Owner of a Lonely Heart",
                favorite: true,
                source: "Apple Music"
            )
        }

        await fulfillment(of: [requestStarted], timeout: 1.0)

        guard case let .loading(context) = store.favoriteActionStore.state else {
            XCTFail("应该在请求进行中进入 loading 状态")
            resumeContinuation?.resume()
            _ = await task.value
            return
        }
        XCTAssertEqual(context.artist, "Yes")
        XCTAssertEqual(context.album, "90125 (Deluxe Edition)")
        XCTAssertEqual(context.track, "Owner of a Lonely Heart")
        XCTAssertTrue(context.favorite)

        resumeContinuation?.resume()
        await task.value
    }

    func testSetFavoriteSuccessUpdatesProjectionAndPublishesSuccess() async {
        var capturedRequest: FavoriteRequest?
        let store = makeStore { _, request in
            capturedRequest = request
            return self.makeSuccessResponse()
        }
        store.currentServer = makeServer()

        await store.setFavorite(
            artist: "Yes",
            album: "90125 (Deluxe Edition)",
            track: "Owner of a Lonely Heart",
            trackNumber: 1,
            discNumber: 1,
            favorite: true,
            source: "Apple Music"
        )

        XCTAssertEqual(capturedRequest?.artist, "Yes")
        XCTAssertEqual(capturedRequest?.album, "90125 (Deluxe Edition)")
        XCTAssertEqual(capturedRequest?.track, "Owner of a Lonely Heart")
        XCTAssertEqual(capturedRequest?.trackNumber, 1)
        XCTAssertEqual(capturedRequest?.discNumber, 1)
        XCTAssertEqual(capturedRequest?.source, "Apple Music")
        XCTAssertEqual(capturedRequest?.favorite, true)

        guard case let .success(context, message) = store.favoriteActionStore.state else {
            XCTFail("应该在请求成功后进入 success 状态")
            return
        }
        XCTAssertEqual(context.artist, "Yes")
        XCTAssertEqual(context.album, "90125 (Deluxe Edition)")
        XCTAssertEqual(context.track, "Owner of a Lonely Heart")
        XCTAssertEqual(message, "已同步收藏到 Apple Music 和 Last.fm")
        XCTAssertTrue(store.isFavorite(
            artist: "Yes",
            album: "90125 (Deluxe Edition)",
            track: "Owner of a Lonely Heart",
            trackNumber: 1,
            discNumber: 1
        ))
    }

    func testSetFavoriteFailurePublishesFailureAndKeepsProjectionStable() async {
        let store = makeStore { _, _ in
            throw URLError(.notConnectedToInternet)
        }
        store.currentServer = makeServer()

        await store.setFavorite(
            artist: "Yes",
            album: "90125 (Deluxe Edition)",
            track: "Owner of a Lonely Heart",
            trackNumber: 1,
            discNumber: 1,
            favorite: true,
            source: "Apple Music"
        )

        guard case let .failure(context, message) = store.favoriteActionStore.state else {
            XCTFail("应该在请求失败后进入 failure 状态")
            return
        }
        XCTAssertEqual(context.artist, "Yes")
        XCTAssertEqual(context.album, "90125 (Deluxe Edition)")
        XCTAssertEqual(context.track, "Owner of a Lonely Heart")
        XCTAssertTrue(message.hasPrefix("收藏失败"))
        XCTAssertFalse(store.isFavorite(
            artist: "Yes",
            album: "90125 (Deluxe Edition)",
            track: "Owner of a Lonely Heart",
            trackNumber: 1,
            discNumber: 1
        ))
    }

    func testFavoriteActiveNowPlayingSkipsWhenInactiveOrAlreadyFavorited() async {
        var requestCount = 0
        let store = makeStore { _, _ in
            requestCount += 1
            return self.makeSuccessResponse()
        }
        store.currentServer = makeServer()

        let emptyOutcome = await store.favoriteActiveNowPlaying()
        XCTAssertEqual(emptyOutcome, .noActiveNowPlaying)
        XCTAssertEqual(requestCount, 0)

        store.playbackStore.update(
            nowPlaying: makeNowPlaying(
                appleMusic: false,
                lastfm: false,
                receivedAt: Date().addingTimeInterval(-NowPlaying.inactiveTimeout - 1)
            ),
            source: "Apple Music"
        )
        let staleOutcome = await store.favoriteActiveNowPlaying()
        XCTAssertEqual(staleOutcome, .noActiveNowPlaying)
        XCTAssertEqual(requestCount, 0)

        store.playbackStore.update(
            nowPlaying: makeNowPlaying(appleMusic: true, lastfm: true),
            source: "Apple Music"
        )
        let fullOutcome = await store.favoriteActiveNowPlaying()
        XCTAssertEqual(fullOutcome, .alreadyFavorited)
        XCTAssertEqual(requestCount, 0)

        store.playbackStore.update(
            nowPlaying: makeNowPlaying(appleMusic: false, lastfm: false, favoriteState: .favoritePending),
            source: "Apple Music"
        )
        let pendingOutcome = await store.favoriteActiveNowPlaying()
        XCTAssertEqual(pendingOutcome, .pendingSync)
        XCTAssertEqual(requestCount, 0)
    }

    func testFavoriteActiveNowPlayingTriggersForActiveUnfavoritedOrPartialTrack() async {
        var capturedRequests: [FavoriteRequest] = []
        let store = makeStore { _, request in
            capturedRequests.append(request)
            return self.makeSuccessResponse()
        }
        store.currentServer = makeServer()
        store.playbackStore.update(
            nowPlaying: makeNowPlaying(appleMusic: true, lastfm: false),
            source: "Last.fm"
        )

        let outcome = await store.favoriteActiveNowPlaying()
        XCTAssertEqual(outcome, .triggered)
        XCTAssertEqual(capturedRequests.count, 1)
        XCTAssertEqual(capturedRequests.first?.track, "Owner of a Lonely Heart")
        XCTAssertEqual(capturedRequests.first?.source, "Last.fm")
        XCTAssertEqual(capturedRequests.first?.favorite, true)
        XCTAssertTrue(store.playbackStore.nowPlaying?.isLastFmFav ?? false)
    }

    func testSetFavoriteHTTPErrorExtractsServerMessageInsteadOfNSURLError1011() async {
        let errorJSON = #"{"error":"设置收藏状态失败: LastfmError[33]: Pro Required"}"#
        let extracted = APIClient.extractServerErrorMessage(from: Data(errorJSON.utf8))
        XCTAssertEqual(extracted, "设置收藏状态失败: LastfmError[33]: Pro Required")

        let store = makeStore { _, _ in
            throw APIError.httpError(statusCode: 500, message: extracted)
        }
        store.currentServer = makeServer()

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

    private func makeNowPlaying(
        appleMusic: Bool,
        lastfm: Bool,
        favoriteState: TrackFavoriteState? = nil,
        receivedAt: Date = Date()
    ) -> NowPlaying {
        NowPlaying(
            artist: "Yes",
            album: "90125 (Deluxe Edition)",
            albumSubtitle: "Deluxe Edition",
            track: "Owner of a Lonely Heart",
            duration: 269,
            position: 30,
            positionMs: 30_000,
            sampleRate: 44100,
            artwork: nil,
            isAppleMusicFav: appleMusic,
            isLastFmFav: lastfm,
            appleMusicState: appleMusic ? .favorited : .notFavorited,
            lastfmState: lastfm ? .favorited : .notFavorited,
            favoriteState: favoriteState,
            trackNumber: 1,
            discNumber: 1,
            genre: "Rock",
            receivedAt: receivedAt
        )
    }

    private func makeStore(
        favoriteRequestHandler: @escaping (URL, FavoriteRequest) async throws -> FavoriteResponse
    ) -> AppStore {
        AppStore(favoriteRequestHandler: favoriteRequestHandler)
    }

    private func makeServer() -> ServerConfig {
        ServerConfig(
            name: "Local",
            host: "127.0.0.1",
            port: 8080
        )
    }

    private func makeSuccessResponse() -> FavoriteResponse {
        FavoriteResponse(
            appleMusic: true,
            lastfm: true,
            appleMusicState: .favorited,
            lastfmState: .favorited,
            favoriteState: .favorited
        )
    }
}
