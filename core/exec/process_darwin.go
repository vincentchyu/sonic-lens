//go:build darwin

package exec

import (
	"golang.org/x/sys/unix"
)

// findRunningAppProcessPlatform 通过 macOS 原生 sysctl 枚举系统进程，零子进程探测目标应用是否存活。
func findRunningAppProcessPlatform(candidates []string) (string, bool) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return "", false
	}

	matched := make(map[string]struct{}, len(candidates))
	for i := range procs {
		comm := unix.ByteSliceToString(procs[i].Proc.P_comm[:])
		if comm == "" {
			continue
		}

		// 先用短进程名粗筛，空闲时完全跳过 kern.procargs2 系统调用。
		var hitCandidates []string
		for _, candidate := range candidates {
			if _, exists := matched[candidate]; exists {
				continue
			}
			if commMatchesCandidate(comm, candidate) {
				hitCandidates = append(hitCandidates, candidate)
			}
		}
		if len(hitCandidates) == 0 {
			continue
		}

		var execPath string
		if raw, err := unix.SysctlRaw("kern.procargs2", int(procs[i].Proc.P_pid)); err == nil {
			execPath = parseProcArgs2ExecPath(raw)
		}

		for _, candidate := range hitCandidates {
			if matchProcessCandidate(comm, execPath, candidate) {
				matched[candidate] = struct{}{}
			}
		}

		// 若最高优先级候选已命中则可提前结束扫描。
		if _, ok := matched[candidates[0]]; ok {
			return candidates[0], true
		}
	}

	for _, candidate := range candidates {
		if _, ok := matched[candidate]; ok {
			return candidate, true
		}
	}
	return "", false
}
