import XCTest
@testable import SoniclensBridgePhone

final class AlbumInsightModelTests: XCTestCase {
    func testAlbumInsightDecodesStringifiedSectionsInSchemaOrder() throws {
        let json = """
        {
          "id": 1,
          "album_id": 8,
          "artist": "The Artist",
          "album": "The Album",
          "analysis_summary": "summary",
          "analysis_by_section": "{\\"key_tracks\\":\\"tracks\\",\\"album_positioning\\":\\"position\\",\\"listening_guide\\":\\"guide\\",\\"theme_and_narrative\\":\\"theme\\",\\"appendix\\":\\"extra\\"}",
          "background_info": "",
          "era_context": null,
          "llm_provider": "Mock",
          "metadata": "{\\"album_id\\":8,\\"method\\":\\"aggregate\\"}",
          "created_at": "2026-03-26 10:00"
        }
        """

        let insight = try JSONDecoder().decode(AlbumInsight.self, from: Data(json.utf8))

        XCTAssertEqual(insight.orderedSections.map(\.id), [
            "album_positioning",
            "theme_and_narrative",
            "key_tracks",
            "listening_guide",
            "appendix"
        ])
        XCTAssertEqual(insight.metadata?.displayText?.contains("\"method\""), true)
    }

    func testAlbumInsightHandlesEmptySectionStringAndMissingMetadata() throws {
        let json = """
        {
          "id": 2,
          "album_id": 9,
          "artist": "The Artist",
          "album": "The Album",
          "analysis_summary": "summary",
          "analysis_by_section": "",
          "background_info": null,
          "era_context": null,
          "llm_provider": "Mock",
          "created_at": "2026-03-26 10:00"
        }
        """

        let insight = try JSONDecoder().decode(AlbumInsight.self, from: Data(json.utf8))

        XCTAssertTrue(insight.orderedSections.isEmpty)
        XCTAssertNil(insight.metadata)
    }

    func testNowPlayingPayloadStoreEnforcesLRUCacheLimit() async {
        let store = NowPlayingPayloadStore.shared
        await store.reset()

        let server = ServerConfig(name: "Local", host: "127.0.0.1", port: 8082)
        let emptyInsight = TrackInsightResponse(insights: [], recommendedInsightID: nil)

        for idx in 1...60 {
            let trackName = "Track-\(idx)"
            let payload = TrackLyricsUpdatePayload(
                artist: "Artist",
                album: "Album",
                track: trackName,
                status: .ready,
                lyrics: "[00:01.00] Line \(idx)",
                hasLRC: true
            )
            await store.applyLyricsUpdate(payload, for: server)

            let request = NowPlayingPayloadRequest(
                serverBaseURL: server.baseURL.absoluteString,
                artist: "Artist",
                album: "Album",
                track: trackName,
                trackNumber: idx,
                discNumber: 1
            )
            await store.updateCachedInsights(for: request, response: emptyInsight)
        }

        let count = await store.cachedSnapshotCount
        let keys = await store.cachedSnapshotOrderKeys
        XCTAssertEqual(count, 48)
        XCTAssertEqual(keys.count, 48)
        XCTAssertFalse(keys.contains { $0.contains("•Track-1•") })
        XCTAssertTrue(keys.contains { $0.contains("•Track-60•") })

        await store.reset()
    }
}
