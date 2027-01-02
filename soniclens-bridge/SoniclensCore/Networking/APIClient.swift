import Foundation
import OSLog
#if os(iOS)
import UIKit
#endif

enum APIError: LocalizedError, Equatable {
    case httpError(statusCode: Int, message: String?)

    var errorDescription: String? {
        switch self {
        case let .httpError(statusCode, message):
            if let message = message?.trimmingCharacters(in: .whitespacesAndNewlines), !message.isEmpty {
                return message
            }
            return "服务端响应异常 (HTTP \(statusCode))"
        }
    }
}

enum ConditionalJSONResult<T: Decodable> {
    case modified(value: T, etag: String?)
    case notModified(etag: String?)
}

final class APIClient {
    private let baseURL: URL
    private let session: URLSession
    private let logger = Logger(subsystem: "com.vincentchyu.soniclens-bridge", category: "APIClient")

    init(baseURL: URL, session: URLSession? = nil) {
        self.baseURL = baseURL
        if let session = session {
            self.session = session
        } else {
            self.session = Self.sharedSession
        }
    }

    func get(path: String, queryItems: [URLQueryItem] = [], timeout: TimeInterval? = nil) async throws -> Data {
        guard let url = buildURL(path: path, queryItems: queryItems) else {
            throw URLError(.badURL)
        }

        logger.log("GET \(url.absoluteString, privacy: .public)")
        let request = makeRequest(url: url, method: "GET")
        let activeSession = sessionForRequest(timeout: timeout)
        defer {
            if timeout != nil {
                activeSession.finishTasksAndInvalidate()
            }
        }
        var activeRequest = request
        if let timeout {
            activeRequest.timeoutInterval = timeout
        }
        let (data, response) = try await activeSession.data(for: activeRequest)
        guard let http = response as? HTTPURLResponse else {
            logger.error("GET failed url=\(url.absoluteString, privacy: .public) response=\(String(describing: response), privacy: .public)")
            throw URLError(.badServerResponse)
        }
        guard (200...299).contains(http.statusCode) else {
            logger.error("GET failed url=\(url.absoluteString, privacy: .public) status=\(http.statusCode, privacy: .public) body=\(self.responsePreview(from: data), privacy: .public)")
            throw APIError.httpError(
                statusCode: http.statusCode,
                message: Self.extractServerErrorMessage(from: data)
            )
        }
        logger.log("GET response status=\(http.statusCode, privacy: .public) url=\(url.absoluteString, privacy: .public) body=\(self.responsePreview(from: data), privacy: .public)")
        return data
    }

    func getJSON<T: Decodable>(path: String, queryItems: [URLQueryItem] = [], timeout: TimeInterval? = nil) async throws -> T {
        let data = try await get(path: path, queryItems: queryItems, timeout: timeout)
        do {
            return try await decodeJSON(T.self, from: data)
        } catch {
            logger.error("GET decode failed type=\(String(describing: T.self), privacy: .public) error=\(error.localizedDescription, privacy: .public) body=\(self.responsePreview(from: data), privacy: .public)")
            throw error
        }
    }

    func getConditionalJSON<T: Decodable>(
        path: String,
        queryItems: [URLQueryItem] = [],
        ifNoneMatch: String? = nil,
        timeout: TimeInterval? = nil
    ) async throws -> ConditionalJSONResult<T> {
        guard let url = buildURL(path: path, queryItems: queryItems) else {
            throw URLError(.badURL)
        }

        logger.log("GET conditional \(url.absoluteString, privacy: .public) ifNoneMatch=\(ifNoneMatch ?? "", privacy: .public)")
        var request = makeRequest(url: url, method: "GET")
        request.cachePolicy = .reloadIgnoringLocalCacheData
        if let ifNoneMatch = ifNoneMatch?.trimmingCharacters(in: .whitespacesAndNewlines), !ifNoneMatch.isEmpty {
            request.setValue(ifNoneMatch, forHTTPHeaderField: "If-None-Match")
        }
        if let timeout {
            request.timeoutInterval = timeout
        }

        let activeSession = sessionForRequest(timeout: timeout)
        defer {
            if timeout != nil {
                activeSession.finishTasksAndInvalidate()
            }
        }
        let (data, response) = try await activeSession.data(for: request)
        guard let http = response as? HTTPURLResponse else {
            logger.error("GET conditional failed url=\(url.absoluteString, privacy: .public) response=\(String(describing: response), privacy: .public)")
            throw URLError(.badServerResponse)
        }

        let responseETag = http.value(forHTTPHeaderField: "ETag")
        if http.statusCode == 304 {
            logger.log("GET conditional 304 url=\(url.absoluteString, privacy: .public) etag=\(responseETag ?? ifNoneMatch ?? "", privacy: .public)")
            return .notModified(etag: responseETag ?? ifNoneMatch)
        }

        guard (200...299).contains(http.statusCode) else {
            logger.error("GET conditional failed url=\(url.absoluteString, privacy: .public) status=\(http.statusCode, privacy: .public) body=\(self.responsePreview(from: data), privacy: .public)")
            throw APIError.httpError(
                statusCode: http.statusCode,
                message: Self.extractServerErrorMessage(from: data)
            )
        }

        do {
            let decoded = try await decodeJSON(T.self, from: data)
            return .modified(value: decoded, etag: responseETag)
        } catch {
            logger.error("GET conditional decode failed type=\(String(describing: T.self), privacy: .public) error=\(error.localizedDescription, privacy: .public) body=\(self.responsePreview(from: data), privacy: .public)")
            throw error
        }
    }

    func post<Body: Encodable>(path: String, body: Body, timeout: TimeInterval? = nil) async throws -> Data {
        let encoded = try JSONEncoder().encode(body)
        return try await sendEmptyOrBody(method: "POST", path: path, bodyData: encoded, timeout: timeout)
    }

    func post(path: String, timeout: TimeInterval? = nil) async throws -> Data {
        try await sendEmptyOrBody(method: "POST", path: path, bodyData: nil, timeout: timeout)
    }

    func postJSON<T: Decodable, Body: Encodable>(path: String, body: Body, timeout: TimeInterval? = nil) async throws -> T {
        let data = try await post(path: path, body: body, timeout: timeout)
        return try await decodeResponseJSON(T.self, from: data, method: "POST")
    }

    func postJSON<T: Decodable>(path: String, timeout: TimeInterval? = nil) async throws -> T {
        let data = try await post(path: path, timeout: timeout)
        return try await decodeResponseJSON(T.self, from: data, method: "POST")
    }

    func delete(path: String, timeout: TimeInterval? = nil) async throws -> Data {
        try await sendEmptyOrBody(method: "DELETE", path: path, bodyData: nil, timeout: timeout)
    }

    func deleteJSON<T: Decodable>(path: String, timeout: TimeInterval? = nil) async throws -> T {
        let data = try await delete(path: path, timeout: timeout)
        return try await decodeResponseJSON(T.self, from: data, method: "DELETE")
    }

    private func sendEmptyOrBody(method: String, path: String, bodyData: Data?, timeout: TimeInterval?) async throws -> Data {
        let normalizedPath = path.hasPrefix("/") ? String(path.dropFirst()) : path
        guard let url = URL(string: normalizedPath, relativeTo: baseURL)?.absoluteURL else {
            throw URLError(.badURL)
        }
        var request = makeRequest(url: url, method: method)
        if let bodyData {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = bodyData
        }
        if let timeout {
            request.timeoutInterval = timeout
        }

        logger.log("\(method, privacy: .public) \(url.absoluteString, privacy: .public) body=\(self.responsePreview(from: bodyData ?? Data()), privacy: .public)")
        let activeSession = sessionForRequest(timeout: timeout)
        defer {
            if timeout != nil {
                activeSession.finishTasksAndInvalidate()
            }
        }
        let (data, response) = try await activeSession.data(for: request)
        guard let http = response as? HTTPURLResponse else {
            logger.error("\(method, privacy: .public) failed url=\(url.absoluteString, privacy: .public) response=\(String(describing: response), privacy: .public)")
            throw URLError(.badServerResponse)
        }
        guard (200...299).contains(http.statusCode) else {
            logger.error("\(method, privacy: .public) failed url=\(url.absoluteString, privacy: .public) status=\(http.statusCode, privacy: .public) body=\(self.responsePreview(from: data), privacy: .public)")
            throw APIError.httpError(
                statusCode: http.statusCode,
                message: Self.extractServerErrorMessage(from: data)
            )
        }
        logger.log("\(method, privacy: .public) response status=\(http.statusCode, privacy: .public) url=\(url.absoluteString, privacy: .public) body=\(self.responsePreview(from: data), privacy: .public)")
        return data
    }

    private func decodeResponseJSON<T: Decodable>(_ type: T.Type, from data: Data, method: String) async throws -> T {
        do {
            return try await decodeJSON(T.self, from: data)
        } catch {
            logger.error("\(method, privacy: .public) decode failed type=\(String(describing: T.self), privacy: .public) error=\(error.localizedDescription, privacy: .public) body=\(self.responsePreview(from: data), privacy: .public)")
            throw error
        }
    }

    private func sessionForRequest(timeout: TimeInterval?) -> URLSession {
        guard let timeout else { return session }
        let config = URLSessionConfiguration.default
        config.timeoutIntervalForRequest = timeout
        config.timeoutIntervalForResource = timeout
        config.urlCache = Self.sharedSession.configuration.urlCache
        config.requestCachePolicy = .useProtocolCachePolicy
        return URLSession(configuration: config)
    }

    private func buildURL(path: String, queryItems: [URLQueryItem]) -> URL? {
        let normalizedPath = path.hasPrefix("/") ? String(path.dropFirst()) : path
        guard let fullURL = URL(string: normalizedPath, relativeTo: baseURL)?.absoluteURL else {
            return nil
        }
        var components = URLComponents(url: fullURL, resolvingAgainstBaseURL: false)
        let encodedQuery = queryItems.compactMap { item -> String? in
            let encodedName = Self.encodeQueryComponent(item.name)
            guard let value = item.value else { return nil }
            return "\(encodedName)=\(Self.encodeQueryComponent(value))"
        }.joined(separator: "&")

        if !encodedQuery.isEmpty {
            components?.percentEncodedQuery = encodedQuery
        }

        return components?.url
    }

    private func makeRequest(url: URL, method: String) -> URLRequest {
        var request = URLRequest(url: url, cachePolicy: .reloadRevalidatingCacheData, timeoutInterval: 10.0)
        request.httpMethod = method
        request.setValue(Self.terminalIdentifier, forHTTPHeaderField: Self.terminalHeaderField)
        return request
    }

    private func decodeJSON<T: Decodable>(_ type: T.Type, from data: Data) async throws -> T {
        try await Task.detached(priority: .userInitiated) {
            try JSONDecoders.defaultDecoder().decode(T.self, from: data)
        }.value
    }

    private func responsePreview(from data: Data) -> String {
        guard !data.isEmpty else { return "<empty>" }
        let text = String(decoding: data.prefix(800), as: UTF8.self)
        return data.count > 800 ? text + "..." : text
    }

    static func extractServerErrorMessage(from data: Data) -> String? {
        guard !data.isEmpty,
              let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        for key in ["error", "message"] {
            if let value = json[key] as? String {
                let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
                if !trimmed.isEmpty {
                    return trimmed
                }
            }
        }
        return nil
    }

    private static let terminalHeaderField = "X-SonicLens-Terminal"
    private static let sharedSession: URLSession = {
        let config = URLSessionConfiguration.default
        config.timeoutIntervalForRequest = 5
        config.timeoutIntervalForResource = 8
        config.requestCachePolicy = .useProtocolCachePolicy
        config.urlCache = URLCache.shared
        return URLSession(configuration: config)
    }()

    private static func encodeQueryComponent(_ value: String) -> String {
        var allowed = CharacterSet.urlQueryAllowed
        allowed.remove(charactersIn: "+&=")
        return value.addingPercentEncoding(withAllowedCharacters: allowed) ?? value
    }

    private static var terminalIdentifier: String {
        #if os(macOS)
        return "mac"
        #elseif os(iOS)
        switch UIDevice.current.userInterfaceIdiom {
        case .pad:
            return "ipad"
        case .phone:
            return "iphone"
        default:
            return "ios"
        }
        #else
        return "web"
        #endif
    }
}

enum ArtworkURLResolver {
    static func resolve(_ raw: String?, baseURL: URL?) -> String? {
        guard let raw else { return nil }
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let parsed = URL(string: trimmed) else { return nil }

        let resolvedURL: URL
        if parsed.scheme != nil {
            resolvedURL = parsed
        } else {
            guard let baseURL else { return nil }
            resolvedURL = baseURL.appending(path: trimmed.hasPrefix("/") ? String(trimmed.dropFirst()) : trimmed)
        }

        guard let scheme = resolvedURL.scheme?.lowercased(),
              ["http", "https"].contains(scheme),
              let host = resolvedURL.host,
              !host.isEmpty,
              resolvedURL.user == nil,
              resolvedURL.password == nil else {
            return nil
        }
        return resolvedURL.absoluteString
    }

    static func resolveArtworkPath(_ raw: String?, artworkBaseURL: URL?, apiBaseURL: URL? = nil) -> String? {
        guard let raw else { return nil }
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        if trimmed.hasPrefix("/static/"), let apiBaseURL {
            return resolve(trimmed, baseURL: apiBaseURL)
        }
        return resolve(trimmed, baseURL: artworkBaseURL)
    }
}
