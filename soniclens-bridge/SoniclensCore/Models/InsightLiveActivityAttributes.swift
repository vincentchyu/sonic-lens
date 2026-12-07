#if os(iOS)
import ActivityKit
import Foundation

@available(iOS 16.2, *)
struct InsightLiveActivityAttributes: ActivityAttributes {
    struct ContentState: Codable, Hashable {
        let title: String
        let artist: String
        let album: String
        let artworkLocalIdentifier: String?
        let providerDisplayName: String
        let modelDisplayName: String
        let phase: InsightJobPhase
        let currentStepLabel: String?
        let currentStepIndex: Int
        let totalSteps: Int
        let progress: Int

        init(
            title: String,
            artist: String,
            album: String,
            artworkLocalIdentifier: String?,
            providerDisplayName: String,
            modelDisplayName: String,
            phase: InsightJobPhase,
            currentStepLabel: String? = nil,
            currentStepIndex: Int = 0,
            totalSteps: Int = 0,
            progress: Int = 0
        ) {
            self.title = title
            self.artist = artist
            self.album = album
            self.artworkLocalIdentifier = artworkLocalIdentifier
            self.providerDisplayName = providerDisplayName
            self.modelDisplayName = modelDisplayName
            self.phase = phase
            self.currentStepLabel = currentStepLabel
            self.currentStepIndex = currentStepIndex
            self.totalSteps = totalSteps
            self.progress = progress
        }
    }

    let jobID: String
    let targetType: String
}
#endif
