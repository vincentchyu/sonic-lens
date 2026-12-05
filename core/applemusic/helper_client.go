package applemusic

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/common"
	alog "github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
)

const (
	helperBinaryEnvKey         = "SONIC_LENS_APPLEMUSIC_HELPER"
	defaultHelperWatchdog      = 45 * time.Second
	defaultHelperScannerMaxBuf = 256 * 1024
)

var helperRestartBackoffs = []time.Duration{
	1 * time.Second,
	2 * time.Second,
	5 * time.Second,
	15 * time.Second,
}

// HelperTrackPayload 描述 Swift Helper 输出的曲目原生字段载荷。
type HelperTrackPayload struct {
	Name           string  `json:"name"`
	Album          string  `json:"album"`
	Artist         string  `json:"artist"`
	AlbumArtist    string  `json:"album_artist"`
	Duration       float64 `json:"duration"`
	PlayerPosition float64 `json:"player_position"`
	DatabaseID     int     `json:"database_id"`
	Composer       string  `json:"composer"`
	DiscCount      int     `json:"disc_count"`
	DiscNumber     int     `json:"disc_number"`
	Genre          string  `json:"genre"`
	Kind           string  `json:"kind"`
	Favorited      bool    `json:"favorited"`
	ReleaseDate    string  `json:"release_date"`
	SampleRate     int     `json:"sample_rate"`
	TrackCount     int     `json:"track_count"`
	TrackNumber    int     `json:"track_number"`
	Year           int     `json:"year"`
}

// HelperSnapshot 描述一次来自 Apple Music Swift Helper 的事件快照。
type HelperSnapshot struct {
	Event       string              `json:"event"`
	Reason      string              `json:"reason"`
	TimestampMs int64               `json:"timestamp_ms"`
	Running     bool                `json:"running"`
	State       string              `json:"state"`
	Track       *HelperTrackPayload `json:"track,omitempty"`
	ReceivedAt  time.Time           `json:"-"`
}

// ToTrackInfo 将 Helper 快照中的曲目载荷转换为统一的 TrackInfo。
func (s *HelperSnapshot) ToTrackInfo() *TrackInfo {
	if s == nil || s.Track == nil {
		return nil
	}
	t := s.Track
	return &TrackInfo{
		Title:       t.Name,
		Album:       t.Album,
		Artist:      t.Artist,
		Duration:    int64(t.Duration),
		Position:    t.PlayerPosition,
		Url:         fmt.Sprintf("%d", t.DatabaseID),
		Genre:       common.ConversionSimplifiedFx(t.Genre),
		TrackNumber: t.TrackNumber,
		IsMusicApp:  true,
		Playing:     s.State == "playing",
		Composer:    t.Composer,
		AlbumArtist: t.AlbumArtist,
		DatabaseID:  t.DatabaseID,
		DiscCount:   t.DiscCount,
		DiscNumber:  t.DiscNumber,
		Kind:        t.Kind,
		Grouping:    t.Kind,
		Favorited:   t.Favorited,
		ReleaseDate: parseTime(t.ReleaseDate),
		SampleRate:  t.SampleRate,
		TrackCount:  t.TrackCount,
		Year:        t.Year,
	}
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

// HelperHealth 描述 Apple Music 采集器的实时运行模式与健康快照。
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
	Wait() error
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

func (p *osHelperProcess) Wait() error {
	err := p.cmd.Wait()
	if err != nil && p.stderrBuf != nil {
		if msg := strings.TrimSpace(p.stderrBuf.String()); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
	}
	return err
}

func (p *osHelperProcess) Kill() error {
	var killErr error
	p.killOnce.Do(
		func() {
			if p.stdin != nil {
				_ = p.stdin.Close()
			}
			if p.cmd.Process != nil {
				killErr = p.cmd.Process.Kill()
			}
		},
	)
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

// HelperClient 托管 Apple Music Swift 事件驱动 Helper 子进程并维护最新内存快照。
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

// NewHelperClient 创建 Apple Music Swift Helper 托管客户端；传入空路径时自动探测可执行文件。
func NewHelperClient(binaryPath string) *HelperClient {
	return &HelperClient{
		binaryPath:      strings.TrimSpace(binaryPath),
		watchdogTimeout: defaultHelperWatchdog,
		stopCh:          make(chan struct{}),
		eventCh:         make(chan struct{}, 1),
	}
}

func (c *HelperClient) resolvedBinaryPath() string {
	c.resolvePathOnce.Do(
		func() {
			if c.binaryPath != "" {
				if isExecutableFile(c.binaryPath) {
					return
				}
				// 显式指定了路径但不可执行时保留原值，由调用方记录降级原因
				return
			}
			c.binaryPath = discoverHelperBinaryPath()
		},
	)
	return c.binaryPath
}

func discoverHelperBinaryPath() string {
	if envPath, exists := os.LookupEnv(helperBinaryEnvKey); exists {
		return strings.TrimSpace(envPath)
	}
	var candidates []string
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(exePath), "sonic-applemusic-helper"))
	}
	candidates = append(
		candidates,
		filepath.Join(".", "shell", "bin", "sonic-applemusic-helper"),
	)
	for _, candidate := range candidates {
		if isExecutableFile(candidate) {
			if abs, err := filepath.Abs(candidate); err == nil {
				return abs
			}
			return candidate
		}
	}
	if found, err := exec.LookPath("sonic-applemusic-helper"); err == nil && isExecutableFile(found) {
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
		c.stopOnce.Do(
			func() {
				close(c.stopCh)
			},
		)
	}

	c.startOnce.Do(
		func() {
			binPath := c.resolvedBinaryPath()
			if !isExecutableFile(binPath) {
				alog.Info(
					ctx, "未检测到 Apple Music 原生 Helper 可执行文件，将自动使用 AppleScript 降级采集",
					zap.String("binary_path", binPath),
				)
				c.recordError("sonic-applemusic-helper binary unavailable")
				return
			}

			telemetry.GoOnlySafe(
				ctx, func(asyncCtx context.Context) {
					c.superviseLoop(asyncCtx, binPath)
				},
			)
		},
	)

	return c.eventCh, stopFn
}

func (c *HelperClient) superviseLoop(ctx context.Context, binPath string) {
	backoffIdx := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.stopCh:
			return
		default:
		}

		runCtx, cancelRun := context.WithCancel(ctx)
		proc, err := startHelperProcessFn(runCtx, binPath)
		if err != nil {
			cancelRun()
			c.markDisconnected(err.Error())
			alog.Warn(ctx, "启动 Apple Music Helper 失败，将等待重试并保持 AppleScript 降级", zap.Error(err))
		} else {
			receivedValid := c.consumeProcess(ctx, cancelRun, proc)
			cancelRun()
			if receivedValid {
				backoffIdx = 0
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-c.stopCh:
			return
		default:
		}

		c.incrementRestartCount()
		delay := helperRestartBackoffs[min(backoffIdx, len(helperRestartBackoffs)-1)]
		if backoffIdx < len(helperRestartBackoffs)-1 {
			backoffIdx++
		}
		timer := time.NewTimer(delay)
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

func (c *HelperClient) consumeProcess(ctx context.Context, cancelRun context.CancelFunc, proc helperProcess) bool {
	stopDone := make(chan struct{})
	defer close(stopDone)

	telemetry.GoOnlySafe(
		ctx, func(context.Context) {
			select {
			case <-c.stopCh:
				_ = proc.Kill()
				cancelRun()
			case <-ctx.Done():
				_ = proc.Kill()
				cancelRun()
			case <-stopDone:
			}
		},
	)

	watchdogTimeout := c.watchdogTimeout
	if watchdogTimeout <= 0 {
		watchdogTimeout = defaultHelperWatchdog
	}
	watchdog := time.NewTimer(watchdogTimeout)
	defer watchdog.Stop()

	telemetry.GoOnlySafe(
		ctx, func(context.Context) {
			select {
			case <-watchdog.C:
				c.recordError("sonic-applemusic-helper stdout watchdog timeout")
				alog.Warn(ctx, "Apple Music Helper 超过心跳阈值无响应，准备重启")
				_ = proc.Kill()
				cancelRun()
			case <-stopDone:
			}
		},
	)

	scanner := bufio.NewScanner(proc.Stdout())
	scanner.Buffer(make([]byte, 0, 16*1024), defaultHelperScannerMaxBuf)

	receivedValid := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var snap HelperSnapshot
		if err := json.Unmarshal([]byte(line), &snap); err != nil {
			alog.Warn(ctx, "解析 Apple Music Helper 输出失败，已跳过当前行", zap.Error(err))
			continue
		}
		snap.ReceivedAt = time.Now()
		receivedValid = true
		if !watchdog.Stop() {
			select {
			case <-watchdog.C:
			default:
			}
		}
		watchdog.Reset(watchdogTimeout)

		if shouldWake := c.applySnapshot(&snap); shouldWake {
			c.signalWake()
		}
	}

	scanErr := scanner.Err()
	waitErr := proc.Wait()

	select {
	case <-c.stopCh:
	case <-ctx.Done():
	default:
		errMsg := "helper stream closed unexpectedly"
		switch {
		case scanErr != nil:
			errMsg = scanErr.Error()
		case waitErr != nil:
			errMsg = waitErr.Error()
		}
		c.markDisconnected(errMsg)
		alog.Warn(ctx, "Apple Music Helper 意外退出，将退避重启", zap.String("reason", errMsg))
	}

	return receivedValid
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
	case "startup", "notification", "terminated":
		return true
	}
	if prev.Running != curr.Running || prev.State != curr.State {
		return true
	}
	return trackIdentityKey(prev.Track) != trackIdentityKey(curr.Track)
}

func trackIdentityKey(t *HelperTrackPayload) string {
	if t == nil {
		return ""
	}
	return fmt.Sprintf("%d|%s|%s|%s", t.DatabaseID, t.Name, t.Artist, t.Album)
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

// Health 返回当前 Apple Music 采集器运行模式及连接统计快照。
func (c *HelperClient) Health() HelperHealth {
	if c == nil {
		return HelperHealth{Mode: "fallback"}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()

	mode := "fallback"
	running := false
	if c.connected && c.latest != nil && time.Since(c.latest.ReceivedAt) <= defaultHelperWatchdog {
		mode = "helper"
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
		BinaryPath:   c.binaryPath,
		Connected:    c.connected,
		Running:      running,
		RestartCount: c.restartCount,
		EventCount:   c.eventCount,
		LastEventAt:  lastEventCopy,
		LastError:    c.lastError,
		LastErrorAt:  lastErrCopy,
	}
}
