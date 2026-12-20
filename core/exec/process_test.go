package exec

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMatchProcessCandidate(t *testing.T) {
	tests := []struct {
		name      string
		comm      string
		execPath  string
		candidate string
		want      bool
	}{
		{
			name:      "短名称通过完整路径精确匹配 Music",
			comm:      "Music",
			execPath:  "/System/Applications/Music.app/Contents/MacOS/Music",
			candidate: "Music",
			want:      true,
		},
		{
			name:      "SIP 权限受限无法读取 execPath 时回退短名称精确匹配",
			comm:      "Music",
			execPath:  "",
			candidate: "Music",
			want:      true,
		},
		{
			name:      "16 字节应用名 Audirvana Studio 经完整路径精确匹配",
			comm:      "Audirvana Studio",
			execPath:  "/Applications/Audirvana Studio.app/Contents/MacOS/Audirvana Studio",
			candidate: "Audirvana Studio",
			want:      true,
		},
		{
			name:      "16 字节应用名 Audirvana Origin 经完整路径区分于 Studio",
			comm:      "Audirvana Origin",
			execPath:  "/Applications/Audirvana Origin.app/Contents/MacOS/Audirvana Origin",
			candidate: "Audirvana Studio",
			want:      false,
		},
		{
			name:      "超过 16 字节应用名在 execPath 为空时按 16 字节前缀兜底匹配",
			comm:      "Audirvana Studio",
			execPath:  "",
			candidate: "Audirvana Studio Plus",
			want:      true,
		},
		{
			name:      "同前缀但完整可执行文件名不同时拒绝误匹配",
			comm:      "Audirvana Studio",
			execPath:  "/Applications/Audirvana Studio Helper.app/Contents/MacOS/Audirvana Studio Helper",
			candidate: "Audirvana Studio",
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, matchProcessCandidate(tt.comm, tt.execPath, tt.candidate))
		})
	}
}

func TestParseProcArgs2ExecPath(t *testing.T) {
	raw := append([]byte{1, 0, 0, 0}, []byte("/Applications/Audirvana Studio.app/Contents/MacOS/Audirvana Studio\x00\x00--flag\x00")...)
	assert.Equal(t, "/Applications/Audirvana Studio.app/Contents/MacOS/Audirvana Studio", parseProcArgs2ExecPath(raw))
	assert.Equal(t, "", parseProcArgs2ExecPath([]byte{1, 0, 0}))
}

func TestFindRunningAppProcessAndIsAppProcessRunning(t *testing.T) {
	origFn := findRunningAppProcessFn
	t.Cleanup(func() {
		findRunningAppProcessFn = origFn
	})

	var received []string
	findRunningAppProcessFn = func(candidates []string) (string, bool) {
		received = candidates
		return "Audirvana Studio", true
	}

	app, ok := FindRunningAppProcess([]string{" ", "Audirvana Studio", "Audirvana Origin"})
	assert.True(t, ok)
	assert.Equal(t, "Audirvana Studio", app)
	assert.Equal(t, []string{"Audirvana Studio", "Audirvana Origin"}, received)

	assert.True(t, IsAppProcessRunning("Audirvana Studio"))
	assert.False(t, IsAppProcessRunning("   "))
}
