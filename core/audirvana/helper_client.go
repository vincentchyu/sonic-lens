package audirvana

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/core/cache"
	alog "github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	helperBinaryEnvKey         = "SONIC_LENS_AUDIRVANA_HELPER"
	defaultHelperWatchdog      = 45 * time.Second
	defaultHelperScannerMaxBuf = 256 * 1024
)

var helperRestartBackoffs = []time.Duration{
	1 * time.Second,
	2 * time.Second,
	5 * time.Second,
	15 * time.Second,
}

// HelperTrackPayload 描述 Swift Helper 输出的 Audirvana 曲目载荷。
type HelperTrackPayload struct {
	Title    string  `json:"title"`
	Album    string  `json:"album"`
	Artist   string  `json:"artist"`
	Duration float64 `json:"duration"`
	Position float64 `json:"position"`
	URL      string  `json:"url"`
}

// HelperSnapshot 描述一次来自 Audirvana Swift Helper 的事件快照。
type HelperSnapshot struct {
	Event       string              `json:"event"`
	Reason      string              `json:"reason"`
	TimestampMs int64               `json:"timestamp_ms"`
	Running     bool                `json:"running"`
	AppName     string              `json:"app_name"`
	State       string              `json:"state"`
	Track       *HelperTrackPayload `json:"track,omitempty"`
	ReceivedAt  time.Time           `json:"-"`
}

// ToTrackInfo 将 Helper 快照中的曲目载荷转换为统一的 TrackInfo，并补充本地元数据句柄。
func (s *HelperSnapshot) ToTrackInfo(ctx context.Context) *TrackInfo {
	if s == nil || s.Track == nil {
		return nil
	}
	t := s.Track
	info := &TrackInfo{
		TrackBase: TrackBase{
			Title:    t.Title,
			Album:    t.Album,
			Artist:   t.Artist,
			Duration: int64(math.Round(t.Duration)),
			Position: t.Position,
			Url:      t.URL,
			AppName:  s.AppName,
		},
	}
	if strings.TrimSpace(info.Url) != "" {
		info.MataDataHandle = cache.FindMataDataHandle(ctx, info.Url)
	}
	return info
}

func (s *HelperSnapshot) clone() *HelperSnapshot {
	if s == nil {
		return nil
	}
	copied := *s
	if s.Track != nil {
		trackCopy := *s.Track
		copied.Track = &trackCopy
	}
	return &copied
}

// HelperHealth 描述 Audirvana 采集器的实时运行模式与健康快照。
type HelperHealth struct {
	Mode         string     `json:"mode"` // "helper" 或 "fallback"
	BinaryPath   string     `json:"binary_path,omitempty"`
	Connected    bool       `json:"connected"`
	Running      bool       `json:"running"`
	RestartCount uint64     `json:"restart_count"`
	EventCount   uint64     `json:"event_count"`
	LastEventAt  *time.Time `json:"last_event_at,omitempty"`
	LastError    string     `json:"last_error,omitempty"`
	LastErrorAt  *time.Time `json:"last_error_at,omitempty"`
}

type helperProcess interface {
	Stdout() io.ReadCloser
	CloseStdin() error
	Wait() error
	StderrTail() string
	Kill() error
}

type osHelperProcess struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	stderrBuf *limitedTailBuffer
	killOnce  sync.Once
}

func (p *osHelperProcess) Stdout() io.ReadCloser {
	return p.stdout
}

func (p *osHelperProcess) CloseStdin() error {
	if p.stdin == nil {
		return nil
	}
	return p.stdin.Close()
}

func (p *osHelperProcess) Wait() error {
	return p.cmd.Wait()
}

func (p *osHelperProcess) StderrTail() string {
	if p.stderrBuf == nil {
		return ""
	}
	return strings.TrimSpace(p.stderrBuf.String())
}

func (p *osHelperProcess) Kill() error {
	var killErr error
	p.killOnce.Do(func() {
		if p.stdin != nil {
			_ = p.stdin.Close()
		}
		if p.cmd.Process != nil {
			killErr = p.cmd.Process.Kill()
		}
	})
	return killErr
}

type limitedTailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func newLimitedTailBuffer(maxBytes int) *limitedTailBuffer {
	return &limitedTailBuffer{max: maxBytes}
}

func (b *limitedTailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = b.buf[len(b.buf)-b.max:]
	}
	return len(p), nil
}

func (b *limitedTailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

var startHelperProcessFn = startOSHelperProcess

func startOSHelperProcess(ctx context.Context, binaryPath string) (helperProcess, error) {
	cmd := exec.CommandContext(ctx, binaryPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	stderrTail := newLimitedTailBuffer(2048)
	cmd.Stderr = stderrTail

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	return &osHelperProcess{
		cmd:       cmd,
		stdin:     stdin,
		stdout:    stdout,
		stderrBuf: stderrTail,
	}, nil
}

// HelperClient 托管 Audirvana Swift 常驻 Helper 子进程并维护最新内存快照。
type HelperClient struct {
	binaryPath      string
	resolvePathOnce sync.Once
	watchdogTimeout time.Duration

	startOnce sync.Once
	stopOnce  sync.Once
	stopCh    chan struct{}
	eventCh   chan struct{}

	mu           sync.RWMutex
	connected    bool
	latest       *HelperSnapshot
	restartCount uint64
	eventCount   uint64
	lastEventAt  *time.Time
	lastError    string
	lastErrorAt  *time.Time
}

// NewHelperClient 创建 Audirvana Swift Helper 托管客户端；传入空路径时自动探测可执行文件。
func NewHelperClient(binaryPath string) *HelperClient {
	return &HelperClient{
		binaryPath:      strings.TrimSpace(binaryPath),
		watchdogTimeout: defaultHelperWatchdog,
		stopCh:          make(chan struct{}),
		eventCh:         make(chan struct{}, 1),
	}
}

func (c *HelperClient) resolvedBinaryPath() string {
	c.resolvePathOnce.Do(func() {
		if c.binaryPath != "" {
			return
		}
		c.binaryPath = discoverHelperBinaryPath()
	})
	return c.binaryPath
}

func discoverHelperBinaryPath() string {
	if envPath, exists := os.LookupEnv(helperBinaryEnvKey); exists {
		return strings.TrimSpace(envPath)
	}
	var candidates []string
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(exePath), "sonic-audirvana-helper"))
	}
	candidates = append(
		candidates,
		filepath.Join(".", "shell", "bin", "sonic-audirvana-helper"),
	)
	for _, candidate := range candidates {
		if isExecutableFile(candidate) {
			if abs, err := filepath.Abs(candidate); err == nil {
				return abs
			}
			return candidate
		}
	}
	if found, err := exec.LookPath("sonic-audirvana-helper"); err == nil && isExecutableFile(found) {
		return found
	}
	return ""
}

func isExecutableFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

// Start 启动常驻 Helper 监管协程并返回事件唤醒通道与幂等停止函数。
func (c *HelperClient) Start(ctx context.Context) (<-chan struct{}, func()) {
	stopFn := func() {
		c.stopOnce.Do(func() {
			close(c.stopCh)
		})
	}

	c.startOnce.Do(func() {
		binPath := c.resolvedBinaryPath()
		if !isExecutableFile(binPath) {
			c.recordError("sonic-audirvana-helper binary unavailable, using fallback")
			alog.Info(ctx, "Audirvana Swift Helper 不可用，保持降级采集模式", zap.String("binary_path", binPath))
			return
		}

		telemetry.GoOnlySafe(ctx, func(asyncCtx context.Context) {
			c.superviseLoop(asyncCtx, binPath)
		})
	})

	return c.eventCh, stopFn
}

func (c *HelperClient) superviseLoop(ctx context.Context, binPath string) {
	backoffIdx := 0
	for {
		if c.isStopped(ctx) {
			return
		}

		receivedEvent := c.runSession(ctx, binPath)
		if c.isStopped(ctx) {
			return
		}

		if receivedEvent {
			backoffIdx = 0
		} else if backoffIdx < len(helperRestartBackoffs)-1 {
			backoffIdx++
		}

		c.incrementRestartCount()
		wait := helperRestartBackoffs[backoffIdx]
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-c.stopCh:
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (c *HelperClient) isStopped(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	case <-c.stopCh:
		return true
	default:
		return false
	}
}

func (c *HelperClient) runSession(ctx context.Context, binPath string) bool {
	sessionCtx, cancelSession := context.WithCancel(ctx)
	defer cancelSession()

	proc, err := startHelperProcessFn(sessionCtx, binPath)
	if err != nil {
		c.markDisconnected(err.Error())
		alog.Warn(ctx, "启动 Audirvana Helper 失败，回退降级模式", zap.String("binary_path", binPath), zap.Error(err))
		return false
	}

	alog.Info(ctx, "Audirvana Swift Helper 已启动", zap.String("binary_path", binPath))

	lineCh := make(chan string, 16)
	readErrCh := make(chan error, 1)
	telemetry.GoOnlySafe(sessionCtx, func(_ context.Context) {
		scanner := bufio.NewScanner(proc.Stdout())
		scanner.Buffer(make([]byte, 4096), defaultHelperScannerMaxBuf)
		for scanner.Scan() {
			text := strings.TrimSpace(scanner.Text())
			if text == "" {
				continue
			}
			select {
			case lineCh <- text:
			case <-sessionCtx.Done():
				return
			}
		}
		if scanErr := scanner.Err(); scanErr != nil {
			readErrCh <- scanErr
		} else {
			readErrCh <- io.EOF
		}
	})

	watchdog := c.watchdogTimeout
	if watchdog <= 0 {
		watchdog = defaultHelperWatchdog
	}
	timer := time.NewTimer(watchdog)
	defer timer.Stop()

	receivedValid := false
	for {
		select {
		case <-ctx.Done():
			_ = proc.Kill()
			_ = proc.Wait()
			return receivedValid
		case <-c.stopCh:
			_ = proc.Kill()
			_ = proc.Wait()
			return receivedValid
		case <-timer.C:
			c.markDisconnected("helper heartbeat timeout")
			alog.Warn(ctx, "Audirvana Helper 心跳超时，准备重启")
			_ = proc.Kill()
			_ = proc.Wait()
			return receivedValid
		case readErr := <-readErrCh:
			waitErr := proc.Wait()
			errMsg := ""
			switch {
			case proc.StderrTail() != "":
				errMsg = proc.StderrTail()
			case readErr != nil && readErr != io.EOF:
				errMsg = readErr.Error()
			case waitErr != nil:
				errMsg = waitErr.Error()
			default:
				errMsg = "helper exited"
			}
			c.markDisconnected(errMsg)
			alog.Warn(ctx, "Audirvana Helper 意外退出，将退避重启", zap.String("reason", errMsg))
			return receivedValid
		case line := <-lineCh:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(watchdog)

			var snap HelperSnapshot
			if err := json.Unmarshal([]byte(line), &snap); err != nil {
				c.recordError(fmt.Sprintf("decode helper snapshot: %v", err))
				continue
			}
			snap.ReceivedAt = time.Now()
			receivedValid = true
			if c.applySnapshot(&snap) {
				c.signalWake()
			}
		}
	}
}

func (c *HelperClient) applySnapshot(snap *HelperSnapshot) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	prev := c.latest
	c.connected = true
	c.latest = snap.clone()
	c.eventCount++
	now := snap.ReceivedAt
	c.lastEventAt = &now
	c.lastError = ""
	c.lastErrorAt = nil

	return snapshotRequiresWake(prev, snap)
}

func snapshotRequiresWake(prev, curr *HelperSnapshot) bool {
	if curr == nil {
		return false
	}
	if prev == nil {
		return true
	}
	switch curr.Reason {
	case "startup", "launched", "terminated":
		return true
	}
	if prev.Running != curr.Running || prev.AppName != curr.AppName || prev.State != curr.State {
		return true
	}
	return trackIdentityKey(prev.Track) != trackIdentityKey(curr.Track)
}

func trackIdentityKey(t *HelperTrackPayload) string {
	if t == nil {
		return ""
	}
	return fmt.Sprintf("%s|%s|%s|%s", t.Title, t.Artist, t.Album, t.URL)
}

func (c *HelperClient) signalWake() {
	select {
	case c.eventCh <- struct{}{}:
	default:
	}
}

func (c *HelperClient) markDisconnected(errMsg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connected = false
	if errMsg != "" {
		c.lastError = errMsg
		now := time.Now()
		c.lastErrorAt = &now
	}
}

func (c *HelperClient) recordError(errMsg string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastError = errMsg
	now := time.Now()
	c.lastErrorAt = &now
}

func (c *HelperClient) incrementRestartCount() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.restartCount++
}

// LatestSnapshot 返回在有效保鲜期内的最新 Helper 快照；未就绪或已过期返回 false 供上层自动降级。
func (c *HelperClient) LatestSnapshot(maxAge time.Duration) (*HelperSnapshot, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.connected || c.latest == nil {
		return nil, false
	}
	if maxAge > 0 && time.Since(c.latest.ReceivedAt) > maxAge {
		return nil, false
	}
	return c.latest.clone(), true
}

// Health 返回 Audirvana Helper 当前的运行模式与诊断指标。
func (c *HelperClient) Health() HelperHealth {
	if c == nil {
		return HelperHealth{Mode: "fallback"}
	}
	binPath := c.resolvedBinaryPath()
	c.mu.RLock()
	defer c.mu.RUnlock()

	mode := "fallback"
	if c.connected && isExecutableFile(binPath) {
		mode = "helper"
	}
	running := false
	if c.latest != nil {
		running = c.latest.Running
	}
	var lastEventCopy *time.Time
	if c.lastEventAt != nil {
		t := *c.lastEventAt
		lastEventCopy = &t
	}
	var lastErrCopy *time.Time
	if c.lastErrorAt != nil {
		t := *c.lastErrorAt
		lastErrCopy = &t
	}
	return HelperHealth{
		Mode:         mode,
		BinaryPath:   binPath,
		Connected:    c.connected,
		Running:      running,
		RestartCount: c.restartCount,
		EventCount:   c.eventCount,
		LastEventAt:  lastEventCopy,
		LastError:    c.lastError,
		LastErrorAt:  lastErrCopy,
	}
}
