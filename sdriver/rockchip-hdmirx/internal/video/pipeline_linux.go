// internal/video/pipeline_linux.go
package video

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"scrmux/sdriver"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	noSignalInterval  = 500 * time.Millisecond
	firstFrameTimeout = 3 * time.Second
	frameStallTimeout = 2 * time.Second

	linuxFSetPipeSz = 1031 // F_SETPIPE_SZ on Linux
	desiredPipeSize = 1024 * 1024
	maxPacketBytes  = 16 * 1024 * 1024
)

type Config struct {
	Device        string
	Codec         string
	BitRateBps    int
	FPS           int
	IntraRefresh  bool
	NativeEncPath string
	NoSignalFrame []byte

	StreamStart time.Time
}

type Callbacks struct {
	// OnFrame 将编码好的视频帧发往下游，返回 true 表示成功入队（用于丢帧到下一 IDR 控制）。
	OnFrame      func(box sdriver.AVBox, isIDR bool) bool
	OnMetaChange func(width, height int)
	OnSignalLost func()
}

// Pipeline 管理 HDMI-RX 信号检测、rk-hdmirx-enc 零拷贝推流和无信号占位循环。
type Pipeline struct {
	cfg Config
	cb  Callbacks

	streamStart time.Time

	procMu    sync.Mutex
	activeCmd *exec.Cmd

	keyMu      sync.RWMutex
	lastKeyPkt []byte

	droppingUntilIDR atomic.Bool
}

func NewPipeline(cfg Config, cb Callbacks) *Pipeline {
	p := &Pipeline{
		cfg: cfg,
		cb:  cb,
	}
	if len(cfg.NoSignalFrame) > 0 {
		p.lastKeyPkt = append([]byte(nil), cfg.NoSignalFrame...)
	}
	return p
}

// Run 阻塞运行采集主循环，直到 ctx 取消。
func (p *Pipeline) Run(ctx context.Context) {
	if !p.cfg.StreamStart.IsZero() {
		p.streamStart = p.cfg.StreamStart
	} else {
		p.streamStart = time.Now()
	}
	mon := OpenMonitor(p.cfg.Device)
	defer mon.Close()

	consecutiveFastFails := 0

	for {
		if ctx.Err() != nil {
			return
		}

		sig := mon.Probe()
		if sig.State == SignalLocked {
			if p.cb.OnMetaChange != nil {
				p.cb.OnMetaChange(sig.Width, sig.Height)
			}

			startedAt := time.Now()
			gotData := p.runStreamSession(ctx, mon, sig.Width, sig.Height)
			if ctx.Err() != nil {
				return
			}

			if gotData && time.Since(startedAt) > time.Second {
				consecutiveFastFails = 0
			} else {
				consecutiveFastFails++
			}

			if consecutiveFastFails < 2 {
				if !sleepCtx(ctx, 200*time.Millisecond) {
					return
				}
				if nextSig := mon.Probe(); nextSig.State == SignalLocked {
					log.Printf("[rockchip-hdmirx] HDMI signal locked (%dx%d), reconnecting directly",
						nextSig.Width, nextSig.Height)
					continue
				}
			}
		}

		if !p.runNoSignalLoop(ctx, mon) {
			return
		}
		consecutiveFastFails = 0
	}
}

// RequestIDR 优先向 rk-hdmirx-enc 发送 SIGUSR1 让硬件 VPU 立即产出真 IDR，
// 若当前处于无信号状态则下发缓存的最近关键帧（含无信号占位帧）。
func (p *Pipeline) RequestIDR() {
	if p.signalActiveCmd(syscall.SIGUSR1) {
		return
	}

	p.keyMu.RLock()
	var bundled []byte
	if len(p.lastKeyPkt) > 0 {
		bundled = append([]byte(nil), p.lastKeyPkt...)
	}
	p.keyMu.RUnlock()

	if len(bundled) > 0 && p.cb.OnFrame != nil {
		p.cb.OnFrame(sdriver.AVBox{Data: bundled, NoDuration: true}, true)
	}
}

// KillActive 强制结束当前运行中的编码子进程。
func (p *Pipeline) KillActive() {
	p.procMu.Lock()
	cmd := p.activeCmd
	p.procMu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (p *Pipeline) signalActiveCmd(sig syscall.Signal) bool {
	p.procMu.Lock()
	cmd := p.activeCmd
	p.procMu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return false
	}
	return cmd.Process.Signal(sig) == nil
}

func (p *Pipeline) runNoSignalLoop(ctx context.Context, mon *Monitor) bool {
	if p.cb.OnSignalLost != nil {
		p.cb.OnSignalLost()
	}

	log.Printf("[rockchip-hdmirx] HDMI signal lost, switching to NO-SIGNAL placeholder")
	p.droppingUntilIDR.Store(false)

	if len(p.cfg.NoSignalFrame) > 0 {
		p.keyMu.Lock()
		p.lastKeyPkt = append([]byte(nil), p.cfg.NoSignalFrame...)
		p.keyMu.Unlock()
	}

	p.emitNoSignalFrame()
	lastFrameAt := time.Now()

	for {
		if ctx.Err() != nil {
			return false
		}

		wait := noSignalInterval - time.Since(lastFrameAt)
		if wait < 20*time.Millisecond {
			wait = 20 * time.Millisecond
		}

		changed := mon.WaitEvent(ctx, wait)
		if ctx.Err() != nil {
			return false
		}

		if sig := mon.Probe(); sig.State == SignalLocked {
			if !sleepCtx(ctx, 500*time.Millisecond) {
				return false
			}
			if confirm := mon.Probe(); confirm.State == SignalLocked {
				log.Printf("[rockchip-hdmirx] HDMI signal recovered (event=%v): %dx%d",
					changed, confirm.Width, confirm.Height)
				return true
			}
		}

		if time.Since(lastFrameAt) >= noSignalInterval {
			p.emitNoSignalFrame()
			lastFrameAt = time.Now()
		}
	}
}

func (p *Pipeline) emitNoSignalFrame() {
	if len(p.cfg.NoSignalFrame) == 0 || p.cb.OnFrame == nil {
		return
	}
	data := make([]byte, len(p.cfg.NoSignalFrame))
	copy(data, p.cfg.NoSignalFrame)
	box := sdriver.AVBox{
		Data: data,
		PTS:  uint64(time.Since(p.streamStart).Microseconds()),
	}
	p.cb.OnFrame(box, true)
}

func (p *Pipeline) runStreamSession(parent context.Context, mon *Monitor, streamWidth, streamHeight int) bool {
	sessionCtx, sessionCancel := context.WithCancel(parent)
	defer sessionCancel()

	args := []string{
		"-d", p.cfg.Device,
		"-c", p.cfg.Codec,
		"-b", strconv.Itoa(p.cfg.BitRateBps),
		"-f", strconv.Itoa(p.cfg.FPS),
		"-g", strconv.Itoa(p.cfg.FPS * 5),
	}
	if p.cfg.IntraRefresh {
		args = append(args, "--intra-refresh")
	}
	cmd := exec.CommandContext(sessionCtx, p.cfg.NativeEncPath, args...)
	// 先发 SIGTERM，让 C 编码器执行 STREAMOFF 并干净释放 CMA 内存。
	cmd.Cancel = func() error {
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = time.Second

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("[rockchip-hdmirx] create rk-hdmirx-enc stdout pipe failed: %v", err)
		return false
	}
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		log.Printf("[rockchip-hdmirx] start rk-hdmirx-enc failed: %v", err)
		return false
	}

	p.procMu.Lock()
	p.activeCmd = cmd
	p.procMu.Unlock()

	defer func() {
		sessionCancel()
		_ = cmd.Wait()
		p.procMu.Lock()
		if p.activeCmd == cmd {
			p.activeCmd = nil
		}
		p.procMu.Unlock()
		log.Printf("[rockchip-hdmirx] rk-hdmirx-enc session ended")
	}()

	log.Printf("[rockchip-hdmirx] started rk-hdmirx-enc (%dx%d): %s %s",
		streamWidth, streamHeight, p.cfg.NativeEncPath, strings.Join(args, " "))

	p.droppingUntilIDR.Store(false)

	if pipeFile, ok := stdout.(*os.File); ok {
		tunePipeSize(pipeFile, desiredPipeSize)
	}

	var lastDataNano atomic.Int64
	sessionStart := time.Now()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			if sessionCtx.Err() != nil {
				return
			}
			changed := mon.WaitEvent(sessionCtx, 500*time.Millisecond)
			if sessionCtx.Err() != nil {
				return
			}

			if changed || !mon.HasEvents() {
				sig := mon.Probe()
				switch sig.State {
				case SignalLost:
					log.Printf("[rockchip-hdmirx] HDMI signal lost during streaming (event=%v)", changed)
					sessionCancel()
					return
				case SignalLocked:
					if sig.Width != streamWidth || sig.Height != streamHeight {
						log.Printf("[rockchip-hdmirx] HDMI resolution changed %dx%d -> %dx%d (event=%v), restarting",
							streamWidth, streamHeight, sig.Width, sig.Height, changed)
						sessionCancel()
						return
					}
				}
			}

			last := lastDataNano.Load()
			if last == 0 {
				if time.Since(sessionStart) > firstFrameTimeout {
					log.Printf("[rockchip-hdmirx] no frames received within %v, restarting", firstFrameTimeout)
					sessionCancel()
					return
				}
			} else if time.Since(time.Unix(0, last)) > frameStallTimeout {
				log.Printf("[rockchip-hdmirx] stream stalled for >%v, restarting", frameStallTimeout)
				sessionCancel()
				return
			}
		}
	}()

	receivedData := false
	var hdr [8]byte

	for {
		if _, err := io.ReadFull(stdout, hdr[:]); err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) && sessionCtx.Err() == nil {
				log.Printf("[rockchip-hdmirx] header read failed: %v", err)
			}
			break
		}

		pktLen := binary.LittleEndian.Uint32(hdr[0:4])
		flags := binary.LittleEndian.Uint32(hdr[4:8])
		if pktLen == 0 || pktLen > maxPacketBytes {
			log.Printf("[rockchip-hdmirx] invalid packet length: %d", pktLen)
			break
		}

		payload := make([]byte, pktLen)
		if _, err := io.ReadFull(stdout, payload); err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) && sessionCtx.Err() == nil {
				log.Printf("[rockchip-hdmirx] payload read failed: %v", err)
			}
			break
		}

		receivedData = true
		lastDataNano.Store(time.Now().UnixNano())
		p.emitEncodedFrame(payload, (flags&1) != 0)
		if sessionCtx.Err() != nil {
			break
		}
	}

	sessionCancel()
	wg.Wait()
	return receivedData
}

func (p *Pipeline) emitEncodedFrame(payload []byte, isIDR bool) {
	if len(payload) == 0 || p.cb.OnFrame == nil {
		return
	}
	if !isIDR && p.droppingUntilIDR.Load() {
		return
	}
	if isIDR {
		p.keyMu.Lock()
		p.lastKeyPkt = payload
		p.keyMu.Unlock()
		p.droppingUntilIDR.Store(false)
	}

	box := sdriver.AVBox{
		Data: payload,
		PTS:  uint64(time.Since(p.streamStart).Microseconds()),
	}
	if !p.cb.OnFrame(box, isIDR) && !isIDR {
		p.droppingUntilIDR.Store(true)
	}
}

func tunePipeSize(f *os.File, size int) {
	raw, err := f.SyscallConn()
	if err != nil {
		return
	}
	var actual int
	var setErr error
	_ = raw.Control(func(fd uintptr) {
		for _, target := range []int{size, 512 * 1024, 256 * 1024} {
			r, _, errno := syscall.Syscall(syscall.SYS_FCNTL, fd, linuxFSetPipeSz, uintptr(target))
			if errno == 0 {
				actual = int(r)
				setErr = nil
				return
			}
			setErr = errno
		}
	})
	if setErr != nil {
		log.Printf("[rockchip-hdmirx] tune pipe size skipped: %v", setErr)
	} else {
		log.Printf("[rockchip-hdmirx] stdout pipe buffer set to %d bytes", actual)
	}
}
