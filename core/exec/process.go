package exec

import (
	"bytes"
	"path/filepath"
	"strings"
)

// maxDarwinCommLen 是 macOS 内核 kinfo_proc.kp_proc.p_comm 保留的最大有效字符长度（MAXCOMLEN = 16）。
const maxDarwinCommLen = 16

// findRunningAppProcessFn 允许单元测试替换底层原生进程探测实现。
var findRunningAppProcessFn = findRunningAppProcessPlatform

// FindRunningAppProcess 按候选优先级顺序探测当前运行中的桌面应用进程，返回首个命中的应用名。
func FindRunningAppProcess(candidates []string) (string, bool) {
	clean := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	if len(clean) == 0 {
		return "", false
	}
	return findRunningAppProcessFn(clean)
}

// IsAppProcessRunning 探测指定应用名称对应的进程当前是否在运行。
func IsAppProcessRunning(appName string) bool {
	trimmed := strings.TrimSpace(appName)
	if trimmed == "" {
		return false
	}
	_, ok := FindRunningAppProcess([]string{trimmed})
	return ok
}

// commMatchesCandidate 使用内核短进程名（最长 15 字节）做快速粗筛。
func commMatchesCandidate(comm, candidate string) bool {
	if comm == "" || candidate == "" {
		return false
	}
	if len(candidate) <= maxDarwinCommLen {
		return comm == candidate
	}
	return comm == candidate[:maxDarwinCommLen]
}

// matchProcessCandidate 结合完整可执行路径与短进程名判断是否命中目标应用。
// 当具备完整 execPath 时以可执行文件基名做精确比对；当受 SIP/权限限制无法获取 execPath 时安全回退至 comm 匹配。
func matchProcessCandidate(comm, execPath, candidate string) bool {
	if candidate == "" {
		return false
	}
	if trimmedPath := strings.TrimSpace(execPath); trimmedPath != "" {
		return filepath.Base(trimmedPath) == candidate
	}
	return commMatchesCandidate(comm, candidate)
}

// parseProcArgs2ExecPath 从 macOS kern.procargs2 原始字节中解析可执行文件完整路径。
// 数据布局为：4 字节 int32(argc) + NUL 结尾的 exec_path + 对齐填充 + argv/envp。
func parseProcArgs2ExecPath(raw []byte) string {
	if len(raw) <= 4 {
		return ""
	}
	execPathBytes, _, _ := bytes.Cut(raw[4:], []byte{0})
	return strings.TrimSpace(string(execPathBytes))
}
