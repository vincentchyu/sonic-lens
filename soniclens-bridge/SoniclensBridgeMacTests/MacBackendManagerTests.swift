import SwiftUI
import XCTest
@testable import SoniclensBridgeMac

@MainActor
final class MacBackendManagerTests: XCTestCase {
    func testMissingInstallation() async {
        let manager = MacBackendManager(
            domain: "gui/501", plist: "/test/job.plist",
            fileExists: { _ in false },
            run: { _ in MacLaunchResult(status: 113, output: "Could not find service") }
        )
        await manager.refresh()
        XCTAssertEqual(manager.state, .notInstalled)
        await manager.start()
        XCTAssertEqual(manager.state, .notInstalled)
    }

    func testStartStopAndStartAgain() async {
        var running = false
        var commands: [[String]] = []
        let manager = MacBackendManager(
            domain: "gui/501", plist: "/test/job.plist",
            fileExists: { _ in true },
            run: { arguments in
                commands.append(arguments)
                switch arguments[0] {
                case "print":
                    return running
                        ? MacLaunchResult(status: 0, output: "state = running")
                        : MacLaunchResult(status: 113, output: "Could not find service")
                case "bootstrap":
                    running = true
                case "bootout":
                    running = false
                default:
                    XCTFail("出现意外命令")
                }
                return MacLaunchResult(status: 0, output: "")
            }
        )
        await manager.refresh()
        XCTAssertEqual(manager.state, .stopped)
        await manager.start()
        XCTAssertEqual(manager.state, .running)
        await manager.stop()
        XCTAssertEqual(manager.state, .stopped)
        await manager.start()
        XCTAssertEqual(manager.state, .running)
        XCTAssertEqual(commands.filter { $0[0] == "bootstrap" }.count, 2)
        XCTAssertTrue(commands.contains(["bootout", "gui/501/com.vincent.sonic-lens.job"]))
        XCTAssertFalse(manager.isBusy)
    }

    func testCommandFailureReconcilesState() async {
        let manager = MacBackendManager(
            domain: "gui/501", plist: "/test/job.plist",
            fileExists: { _ in true },
            run: { arguments in
                arguments[0] == "print"
                    ? MacLaunchResult(status: 113, output: "Could not find service")
                    : MacLaunchResult(status: 5, output: "Input/output error")
            }
        )
        await manager.refresh()
        await manager.start()
        XCTAssertEqual(manager.state, .stopped)
        XCTAssertNotNil(manager.errorMessage)
        XCTAssertFalse(manager.isBusy)
    }

    func testRegisteredStoppedJobUsesKickstart() async {
        var running = false
        var commands: [[String]] = []
        let manager = MacBackendManager(
            domain: "gui/501", plist: "/test/job.plist",
            fileExists: { _ in true },
            run: { arguments in
                commands.append(arguments)
                if arguments[0] == "kickstart" {
                    running = true
                    return MacLaunchResult(status: 0, output: "")
                }
                return MacLaunchResult(status: 0, output: running ? "state = running" : "state = waiting")
            }
        )
        await manager.refresh()
        XCTAssertEqual(manager.state, .stopped)
        await manager.start()
        XCTAssertEqual(manager.state, .running)
        XCTAssertTrue(commands.contains(["kickstart", "gui/501/com.vincent.sonic-lens.job"]))
    }

    func testUnexpectedQueryFailure() async {
        let manager = MacBackendManager(
            domain: "gui/501", plist: "/test/job.plist",
            fileExists: { _ in true },
            run: { _ in MacLaunchResult(status: 1, output: "unexpected failure") }
        )
        await manager.refresh()
        XCTAssertEqual(manager.state, .unavailable)
        XCTAssertNotNil(manager.errorMessage)
    }

    func testStopReconcilesGracefulShutdownWithoutFalseError() async {
        var printCallsAfterBootout = 0
        var bootedOut = false
        let manager = MacBackendManager(
            domain: "gui/501", plist: "/test/job.plist",
            fileExists: { _ in true },
            run: { arguments in
                switch arguments[0] {
                case "print":
                    if !bootedOut {
                        return MacLaunchResult(status: 0, output: "state = running")
                    }
                    printCallsAfterBootout += 1
                    return printCallsAfterBootout < 3
                        ? MacLaunchResult(status: 0, output: "state = running")
                        : MacLaunchResult(status: 113, output: "Could not find service")
                case "bootout":
                    bootedOut = true
                    return MacLaunchResult(status: 0, output: "")
                default:
                    XCTFail("出现意外命令：\(arguments)")
                    return MacLaunchResult(status: 1, output: "")
                }
            },
            reconcileDelay: 0
        )
        await manager.refresh()
        XCTAssertEqual(manager.state, .running)
        await manager.stop()
        XCTAssertEqual(manager.state, .stopped)
        XCTAssertNil(manager.errorMessage)
        XCTAssertEqual(printCallsAfterBootout, 3)
    }

    func testServiceInfoParsingAndFormatting() async throws {
        let now = Date(timeIntervalSince1970: 1_800_000_000)
        let elapsedSeconds: TimeInterval = 8_108
        let started = now.addingTimeInterval(-elapsedSeconds)
        let output = """
            active count = 1
            state = running
            program = ./shell/bin/sonic-lens
            runs = 3
            pid = 48675
            last exit code = (never exited)
        """
        let manager = MacBackendManager(
            domain: "gui/501", plist: "/test/job.plist",
            fileExists: { _ in true },
            run: { (_: [String]) async throws -> MacLaunchResult in
                MacLaunchResult(status: 0, output: output)
            },
            processStartTime: { (pid: Int32) -> Date? in
                pid == 48675 ? started : nil
            }
        )
        await manager.refresh()
        XCTAssertEqual(manager.state, .running)
        let info = try XCTUnwrap(manager.serviceInfo)
        XCTAssertEqual(info.pid, 48675)
        XCTAssertEqual(info.runs, 3)
        XCTAssertEqual(info.lastExitCode, "尚未退出")
        XCTAssertEqual(info.program, "./shell/bin/sonic-lens")
        XCTAssertEqual(info.uptimeText(now: now), "2小时 15分")
        XCTAssertEqual(info.summaryLine(now: now), "PID 48675 · 已运行 2小时 15分")

        let stoppedInfo = MacBackendServiceInfo.parse(
            launchctlOutput: "state = waiting\nruns = 2\nlast exit code = 0",
            processStartTime: { _ in nil }
        )
        XCTAssertEqual(stoppedInfo.summaryLine(now: now), "上次退出码：0")
    }

    func testBusyRefreshPreventsDuplicateActions() async {
        var pending: CheckedContinuation<MacLaunchResult, Never>?
        var commands: [[String]] = []
        let manager = MacBackendManager(
            domain: "gui/501", plist: "/test/job.plist",
            fileExists: { _ in true },
            run: { arguments in
                commands.append(arguments)
                return await withCheckedContinuation { pending = $0 }
            }
        )
        let refresh = Task { await manager.refresh() }
        while pending == nil { await Task.yield() }
        XCTAssertTrue(manager.isBusy)
        XCTAssertEqual(manager.busyAction, .refreshing)
        XCTAssertEqual(manager.statusSummary, MacBackendState.checking.title)
        await manager.start()
        await manager.stop()
        await manager.refresh()
        XCTAssertEqual(commands.count, 1)
        pending?.resume(returning: MacLaunchResult(status: 113, output: "Could not find service"))
        await refresh.value
        XCTAssertFalse(manager.isBusy)
        XCTAssertEqual(manager.statusSummary, MacBackendState.stopped.title)
    }

    func testStatusIconTemplatesAndAccessibilityDescriptions() {
        XCTAssertTrue(MacBackendStatusIcon.image(for: .running, isDarkAppearance: false).isTemplate)
        XCTAssertTrue(MacBackendStatusIcon.image(for: .stopped, isDarkAppearance: false).isTemplate)
        XCTAssertTrue(MacBackendStatusIcon.image(for: .notInstalled, isDarkAppearance: false).isTemplate)
        XCTAssertTrue(MacBackendStatusIcon.image(for: .checking, isDarkAppearance: false).isTemplate)
        XCTAssertFalse(MacBackendStatusIcon.image(for: .unavailable, isDarkAppearance: false).isTemplate)
        XCTAssertFalse(MacBackendStatusIcon.image(for: .unavailable, isDarkAppearance: true).isTemplate)

        XCTAssertEqual(MacBackendState.running.accessibilityDescription, "SonicLens，本机后端运行中")
        XCTAssertEqual(MacBackendState.stopped.accessibilityDescription, "SonicLens，本机后端已停止")
        XCTAssertEqual(MacBackendState.notInstalled.accessibilityDescription, "SonicLens，本机后端未安装")
        XCTAssertEqual(MacBackendState.checking.accessibilityDescription, "SonicLens，本机后端状态检查中")
        XCTAssertEqual(MacBackendState.unavailable.accessibilityDescription, "SonicLens，本机后端状态异常")
    }

    func testStatusIconGallerySnapshot() throws {
        let states: [(String, MacBackendState)] = [
            ("运行中", .running),
            ("已停止", .stopped),
            ("未安装", .notInstalled),
            ("检查中", .checking),
            ("异常", .unavailable)
        ]

        let gallery = VStack(spacing: 16) {
            ForEach([false, true], id: \.self) { isDark in
                HStack(spacing: 22) {
                    ForEach(states, id: \.0) { label, state in
                        VStack(spacing: 6) {
                            Image(nsImage: MacBackendStatusIcon.image(for: state, isDarkAppearance: isDark))
                                .renderingMode(state == .unavailable ? .original : .template)
                                .foregroundStyle(isDark ? Color.white : Color.black)
                                .frame(width: 24, height: 24)
                            Text(label)
                                .font(.caption2)
                                .foregroundStyle(isDark ? Color.white : Color.black)
                        }
                    }
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 12)
                .background(isDark ? Color(white: 0.14) : Color(white: 0.94))
                .clipShape(RoundedRectangle(cornerRadius: 8))
            }
        }
        .padding(16)
        .background(Color(nsColor: .windowBackgroundColor))

        try SnapshotRenderer.render(
            gallery,
            named: "backend_status_icons.png",
            size: CGSize(width: 340, height: 184),
            appearance: .light
        )
    }

    func testMenuSnapshots() async throws {
        let cases: [(String, Bool, MacLaunchResult)] = [
            ("running", true, MacLaunchResult(status: 0, output: "state = running")),
            ("stopped", true, MacLaunchResult(status: 113, output: "Could not find service")),
            ("not_installed", false, MacLaunchResult(status: 113, output: "Could not find service")),
            ("unavailable", true, MacLaunchResult(status: 1, output: "unexpected failure"))
        ]
        for (name, installed, result) in cases {
            let manager = MacBackendManager(
                domain: "gui/501", plist: "/test/job.plist",
                fileExists: { _ in installed },
                run: { _ in result }
            )
            await manager.refresh()
            try SnapshotRenderer.render(
                VStack(alignment: .leading, spacing: 8) {
                    MacBackendMenu(manager: manager)
                }
                .padding(16)
                .frame(width: 300, height: 180, alignment: .topLeading)
                .background(Color(nsColor: .windowBackgroundColor)),
                named: "backend_menu_\(name).png",
                size: CGSize(width: 300, height: 180),
                appearance: .light
            )
        }
    }
}
