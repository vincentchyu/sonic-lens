import Foundation
import OSLog

final class WebSocketClient {
    private let url: URL
    private let session: URLSession
    private let stateQueue = DispatchQueue(label: "com.vincentchyu.soniclens-bridge.websocket", qos: .utility)
    private var task: URLSessionWebSocketTask?
    private var reconnectDelay: TimeInterval = 1
    private var reconnectWorkItem: DispatchWorkItem?
    private var heartbeatTimer: DispatchSourceTimer?
    private var isManuallyDisconnected: Bool = false
    private let logger = Logger(subsystem: "com.vincentchyu.soniclens-bridge", category: "WebSocket")

    var onMessage: ((URLSessionWebSocketTask.Message) -> Void)?
    var onStateChange: ((Bool) -> Void)?

    init(url: URL, session: URLSession = .shared) {
        self.url = url
        self.session = session
    }

    deinit {
        heartbeatTimer?.cancel()
        reconnectWorkItem?.cancel()
        task?.cancel(with: .goingAway, reason: nil)
    }

    func connect() {
        stateQueue.async { [weak self] in
            self?.performConnect()
        }
    }

    func disconnect() {
        stateQueue.async { [weak self] in
            guard let self else { return }
            self.isManuallyDisconnected = true
            self.reconnectWorkItem?.cancel()
            self.reconnectWorkItem = nil
            self.heartbeatTimer?.cancel()
            self.heartbeatTimer = nil
            let previousTask = self.task
            self.task = nil
            previousTask?.cancel(with: .goingAway, reason: nil)
            self.logger.debug("主动断开 websocket url=\(self.url.absoluteString, privacy: .public)")
            self.onStateChange?(false)
        }
    }

    private func performConnect() {
        isManuallyDisconnected = false
        reconnectWorkItem?.cancel()
        reconnectWorkItem = nil
        heartbeatTimer?.cancel()
        heartbeatTimer = nil

        let previousTask = task
        let newTask = session.webSocketTask(with: url)
        task = newTask
        // 先切换当前 task 引用再取消旧连接，防止旧连接异步回调误判为当前连接断线
        previousTask?.cancel(with: .goingAway, reason: nil)

        newTask.resume()
        logger.debug("连接 websocket url=\(self.url.absoluteString, privacy: .public)")
        onStateChange?(true)
        reconnectDelay = 1
        startHeartbeat(for: newTask)
        receive(for: newTask)
    }

    private func receive(for activeTask: URLSessionWebSocketTask) {
        activeTask.receive { [weak self] result in
            guard let self else { return }
            self.stateQueue.async {
                guard !self.isManuallyDisconnected, self.task === activeTask else {
                    return
                }
                switch result {
                case .success(let message):
                    self.logger.debug("收到 websocket 消息=\(self.messagePreview(message), privacy: .public)")
                    self.onMessage?(message)
                    self.receive(for: activeTask)
                case .failure(let error):
                    self.logger.error("websocket 接收失败 error=\(error.localizedDescription, privacy: .public)")
                    self.onStateChange?(false)
                    self.scheduleReconnect()
                }
            }
        }
    }

    private func scheduleReconnect() {
        guard !isManuallyDisconnected else { return }

        let baseDelay = min(reconnectDelay, 10)
        reconnectDelay = min(reconnectDelay * 2, 10)
        let jitteredDelay = baseDelay * Double.random(in: 0.85...1.15)
        logger.debug("预约 websocket 重连 delay=\(jitteredDelay, privacy: .public)")

        let workItem = DispatchWorkItem { [weak self] in
            guard let self, !self.isManuallyDisconnected else { return }
            self.performConnect()
        }
        reconnectWorkItem?.cancel()
        reconnectWorkItem = workItem
        stateQueue.asyncAfter(deadline: .now() + jitteredDelay, execute: workItem)
    }

    private func startHeartbeat(for activeTask: URLSessionWebSocketTask) {
        let timer = DispatchSource.makeTimerSource(queue: stateQueue)
        timer.schedule(deadline: .now() + 10, repeating: 10)
        timer.setEventHandler { [weak self] in
            guard let self, !self.isManuallyDisconnected, self.task === activeTask else { return }
            activeTask.sendPing { [weak self] error in
                guard let self, let error else { return }
                self.stateQueue.async {
                    guard !self.isManuallyDisconnected, self.task === activeTask else { return }
                    self.logger.error("websocket 心跳 ping 失败 error=\(error.localizedDescription, privacy: .public)")
                    self.onStateChange?(false)
                    self.scheduleReconnect()
                }
            }
        }
        heartbeatTimer = timer
        timer.resume()
    }

    private func messagePreview(_ message: URLSessionWebSocketTask.Message) -> String {
        switch message {
        case .string(let text):
            return text.count > 400 ? String(text.prefix(400)) + "..." : text
        case .data(let data):
            let text = String(decoding: data.prefix(400), as: UTF8.self)
            return data.count > 400 ? text + "..." : text
        @unknown default:
            return "<unknown>"
        }
    }
}
