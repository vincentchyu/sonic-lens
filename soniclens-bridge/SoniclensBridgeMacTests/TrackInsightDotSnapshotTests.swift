import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class TrackInsightDotSnapshotTests: XCTestCase {
    func testAlbumTrackListSectionRegularDarkWithInsightDots() throws {
        let tracks = Self.makeSampleTracks()
        let presentation = AlbumTrackPresentation.build(from: tracks)
        let canvas = NavigationStack {
            ZStack {
                Color(nsColor: .windowBackgroundColor)
                AlbumTrackListSection(
                    presentation: presentation,
                    isCompact: false,
                    favoriteTrackIDs: [1, 4]
                )
                .padding(24)
            }
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_tracks_insight_dots_regular_dark.png",
            size: CGSize(width: 780, height: 520),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testAlbumTrackListSectionCompactLightWithInsightDots() throws {
        let tracks = Self.makeSampleTracks()
        let presentation = AlbumTrackPresentation.build(from: tracks)
        let canvas = NavigationStack {
            ZStack {
                Color(nsColor: .windowBackgroundColor)
                AlbumTrackListSection(
                    presentation: presentation,
                    isCompact: true,
                    favoriteTrackIDs: [1, 4]
                )
                .padding(16)
            }
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "album_tracks_insight_dots_compact_light.png",
            size: CGSize(width: 390, height: 520),
            appearance: .light
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    func testCompactTrackRowWithAndWithoutInsightDot() throws {
        let tracks = Self.makeSampleTracks()
        let canvas = ZStack {
            Color(nsColor: .windowBackgroundColor)
            VStack(spacing: 10) {
                CompactTrackRowView(
                    track: tracks[0],
                    isNowPlaying: false,
                    isFavorite: true,
                    onFavorite: {}
                )
                CompactTrackRowView(
                    track: tracks[2],
                    isNowPlaying: false,
                    isFavorite: false,
                    onFavorite: {}
                )
                CompactTrackRowView(
                    track: tracks[3],
                    isNowPlaying: true,
                    isFavorite: true,
                    onFavorite: {}
                )
            }
            .padding(16)
        }

        let url = try SnapshotRenderer.render(
            canvas,
            named: "library_track_row_insight_dots_dark.png",
            size: CGSize(width: 420, height: 340),
            appearance: .dark
        )
        XCTAssertTrue(FileManager.default.fileExists(atPath: url.path))
    }

    private static func makeSampleTracks() -> [Track] {
        [
            Track(
                id: 1,
                artist: "Pink Floyd",
                album: "Wish You Were Here",
                track: "Shine On You Crazy Diamond (Parts I–V) — Extended Studio Master",
                playCount: 28,
                trackNumber: 1,
                discNumber: 1,
                duration: 812,
                hasInsight: true
            ),
            Track(
                id: 2,
                artist: "Pink Floyd",
                album: "Wish You Were Here",
                track: "Welcome to the Machine",
                playCount: 19,
                trackNumber: 2,
                discNumber: 1,
                duration: 450,
                hasInsight: true
            ),
            Track(
                id: 3,
                artist: "Pink Floyd",
                album: "Wish You Were Here",
                track: "Have a Cigar",
                playCount: 14,
                trackNumber: 3,
                discNumber: 1,
                duration: 307,
                hasInsight: false
            ),
            Track(
                id: 4,
                artist: "Pink Floyd",
                album: "Wish You Were Here",
                track: "Wish You Were Here",
                playCount: 42,
                trackNumber: 4,
                discNumber: 1,
                duration: 338,
                hasInsight: true
            ),
            Track(
                id: 5,
                artist: "Pink Floyd",
                album: "Wish You Were Here",
                track: "Shine On You Crazy Diamond, Pts. 6-9",
                playCount: 9,
                trackNumber: 5,
                discNumber: 1,
                duration: 749,
                hasInsight: false
            )
        ]
    }
}
