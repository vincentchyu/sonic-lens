import Foundation
import OSLog

/// 音眸异步生成状态枚举，供曲目详情、专辑详情与正在播放页共用。
enum InsightGenerationState: Equatable {
    case idle
    case loadingModels
    case selectingModel
    case generating
    case success
    case error
}

/// 共享 AI 平台/模型读取与偏好记忆服务，供曲目详情与正在播放页统一复用。
@MainActor
final class InsightModelSelectionStore {
    static let shared = InsightModelSelectionStore()

    private let userDefaults: UserDefaults
    private let logger = Logger(subsystem: "com.vincentchyu.soniclens-bridge", category: "InsightModelSelectionStore")

    private var aiPlatformCache: [String: [AIPlatformOption]] = [:]
    private var aiModelCache: [String: [String: [AIModelOption]]] = [:]

    private let preferredPlatformStoragePrefix = "soniclens.bridge.preferred_ai_platform."
    private let preferredModelStoragePrefix = "soniclens.bridge.preferred_ai_model."
    private let legacyPreferredModelStoragePrefix = "soniclens.bridge.preferred_ai_model_legacy."
    private let modelCatalogRequestTimeout: TimeInterval = 20

    init(userDefaults: UserDefaults = .standard) {
        self.userDefaults = userDefaults
    }

    func fetchPlatforms(using server: ServerConfig) async throws -> [AIPlatformOption] {
        let cacheKey = serverCacheKey(server)
        if let cached = aiPlatformCache[cacheKey], !cached.isEmpty {
            return cached
        }

        let client = APIClient(baseURL: server.baseURL)
        let response: AIPlatformListResponse = try await client.getJSON(
            path: APIPath.aiModels,
            timeout: modelCatalogRequestTimeout
        )
        let platforms = response.platforms
        aiPlatformCache[cacheKey] = platforms
        return platforms
    }

    func fetchModels(using server: ServerConfig, platformID: String) async throws -> [AIModelOption] {
        let cacheKey = serverCacheKey(server)
        if let cached = aiModelCache[cacheKey]?[platformID], !cached.isEmpty {
            return cached
        }

        let client = APIClient(baseURL: server.baseURL)
        let response: AIModelListResponse = try await client.getJSON(
            path: APIPath.aiPlatformModels(platformID: platformID),
            timeout: modelCatalogRequestTimeout
        )
        let models = response.models
        var scopedCache = aiModelCache[cacheKey] ?? [:]
        scopedCache[platformID] = models
        aiModelCache[cacheKey] = scopedCache
        return models
    }

    func savePreferredSelections(platformID: String, modelID: String, for server: ServerConfig) {
        let normalizedPlatform = platformID.trimmingCharacters(in: .whitespacesAndNewlines)
        let normalizedModel = modelID.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !normalizedPlatform.isEmpty, !normalizedModel.isEmpty else { return }
        userDefaults.set(normalizedPlatform, forKey: preferredPlatformStorageKey(for: server))
        userDefaults.set(normalizedModel, forKey: preferredModelStorageKey(for: server))
        logger.debug("保存音眸默认模型偏好 服务器=\(server.baseURL.absoluteString, privacy: .public) 平台=\(normalizedPlatform, privacy: .public) 模型=\(normalizedModel, privacy: .public)")
    }

    func resolvePreferredPlatform(using server: ServerConfig, platforms: [AIPlatformOption]) -> String {
        let stored = userDefaults.string(forKey: preferredPlatformStorageKey(for: server))?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if platforms.contains(where: { $0.id == stored }) {
            return stored
        }

        // 兼容早期把 platformID 误存于 model 键的历史记录
        let legacy = userDefaults.string(forKey: preferredModelStorageKey(for: server))?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if platforms.contains(where: { $0.id == legacy }) {
            userDefaults.set(legacy, forKey: preferredPlatformStorageKey(for: server))
            userDefaults.set("", forKey: preferredModelStorageKey(for: server))
            userDefaults.set(legacy, forKey: legacyPreferredModelStorageKey(for: server))
            return legacy
        }

        return platforms.first?.id ?? ""
    }

    func resolvePreferredModel(
        using server: ServerConfig,
        platformID: String,
        platforms: [AIPlatformOption],
        models: [AIModelOption]
    ) -> String {
        let stored = userDefaults.string(forKey: preferredModelStorageKey(for: server))?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if models.contains(where: { $0.id == stored }) {
            return stored
        }

        if let platform = platforms.first(where: { $0.id == platformID }),
           let defaultModel = platform.defaultModel,
           models.contains(where: { $0.id == defaultModel }) {
            return defaultModel
        }
        if let defaultOption = models.first(where: \.isDefault) {
            return defaultOption.id
        }
        return models.first?.id ?? ""
    }

    private func serverCacheKey(_ server: ServerConfig) -> String {
        server.baseURL.absoluteString
    }

    private func preferredPlatformStorageKey(for server: ServerConfig) -> String {
        preferredPlatformStoragePrefix + serverCacheKey(server)
    }

    private func preferredModelStorageKey(for server: ServerConfig) -> String {
        preferredModelStoragePrefix + serverCacheKey(server)
    }

    private func legacyPreferredModelStorageKey(for server: ServerConfig) -> String {
        legacyPreferredModelStoragePrefix + serverCacheKey(server)
    }
}
