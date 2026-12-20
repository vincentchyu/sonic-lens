//go:build !darwin

package exec

// findRunningAppProcessPlatform 在非 macOS 平台上安全返回未运行状态。
func findRunningAppProcessPlatform(_ []string) (string, bool) {
	return "", false
}
