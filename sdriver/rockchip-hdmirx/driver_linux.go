// driver_linux.go
package rockchiphdmirx

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"scrmux/consts"
	"scrmux/sdriver"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	defaultFFmpeg = "/usr/lib/jellyfin-ffmpeg/ffmpeg"

	noSignalInterval = 500 * time.Millisecond

	firstFrameTimeout = 3 * time.Second
	frameStallTimeout = 2 * time.Second

	linuxFSetPipeSz = 1031 // F_SETPIPE_SZ on Linux
	desiredPipeSize = 1024 * 1024
)

type Driver struct {
	videoChan   chan sdriver.AVBox
	audioChan   chan sdriver.AVBox
	msgChan     chan sdriver.Event
	controlChan chan sdriver.Event

	device       string
	deviceType   string
	ffmpeg       string
	codec        string
	encoder      string
	outputFormat string
	bitRate      string
	fps          int

	gamepad *pro2Controller
	bleWake *bleWaker
	inNoSig atomic.Bool

	ctx       context.Context
	cancel    context.CancelFunc
	stopOnce  sync.Once
	startOnce sync.Once

	streamStart time.Time

	procMu    sync.Mutex
	activeCmd *exec.Cmd

	sendMu sync.RWMutex
	closed bool

	mu            sync.RWMutex
	meta          sdriver.MediaMeta
	noSignal      *staticKeyframe
	pendingVPS    []byte
	pendingSPS    []byte
	pendingPPS    []byte
	lastVPS       []byte
	lastSPS       []byte
	lastPPS       []byte
	lastIDRSlices [][]byte

	droppingUntilIDR atomic.Bool

	statFrames  atomic.Uint64
	statIDR     atomic.Uint64
	statDropped atomic.Uint64

	nativeEnc  string
	lastKeyPkt []byte // 完整关键帧（含 VPS/SPS/PPS/IDR），用于无信号/首帧兜底
}

// New creates an HDMI RX capture pipeline. FFmpeg lifecycle is managed in Start()
// so the driver can cold-start without an active HDMI signal and recover automatically.
func New(config map[string]string) (*Driver, error) {
	device, err := findDevice(config["device"])
	if err != nil {
		return nil, err
	}
	configWidth, configHeight, err := parseResolution(config["resolution"])
	if err != nil {
		return nil, err
	}
	fps, err := parsePositiveInt(config["frame_rate"], 60, "frame_rate")
	if err != nil || fps > 120 {
		return nil, fmt.Errorf("frame_rate must be between 1 and 120")
	}
	codec := strings.ToLower(config["video_codec"])
	if codec == "" {
		codec = consts.CODEC_TYPE_H264
	}
	if codec != consts.CODEC_TYPE_H264 && codec != consts.CODEC_TYPE_H265 {
		return nil, fmt.Errorf("video_codec must be h264 or h265")
	}
	bitRate, err := normalizeBitRate(config["video_bit_rate"])
	if err != nil {
		return nil, err
	}
	ffmpeg := config["ffmpeg"]
	if ffmpeg == "" {
		ffmpeg = defaultFFmpeg
	}
	if _, err := os.Stat(ffmpeg); err != nil {
		return nil, fmt.Errorf("ffmpeg executable %q is unavailable: %w", ffmpeg, err)
	}

	deviceType := config["device_type"]
	if deviceType == "" {
		deviceType = "Other"
	}

	encoder := "h264_rkmpp"
	outputFormat := consts.CODEC_TYPE_H264
	if codec == consts.CODEC_TYPE_H265 {
		encoder = "hevc_rkmpp"
		outputFormat = "hevc"
	}

	ctx, cancel := context.WithCancel(context.Background())

	nativeEnc := releaseNativeEncoder()
	if nativeEnc != "" {
		log.Printf("[rockchip-hdmirx] using zero-copy DMABUF encoder: %s", nativeEnc)
	}

	d := &Driver{
		nativeEnc:    nativeEnc,
		videoChan:    make(chan sdriver.AVBox, 6),
		audioChan:    make(chan sdriver.AVBox),
		msgChan:      make(chan sdriver.Event, 10),
		controlChan:  make(chan sdriver.Event, 1),
		device:       device,
		ffmpeg:       ffmpeg,
		deviceType:   deviceType,
		codec:        codec,
		encoder:      encoder,
		outputFormat: outputFormat,
		bitRate:      bitRate,
		fps:          fps,
		ctx:          ctx,
		cancel:       cancel,
		meta: sdriver.MediaMeta{
			VideoCodec: codec,
			Width:      uint32(configWidth),
			Height:     uint32(configHeight),
			FPS:        uint32(fps),
		},
	}

	// Best-effort initial resolution check (does not fail if HDMI is unplugged at startup).
	if sig := probeSignalDevice(device); sig.state == signalLocked {
		d.meta.Width = uint32(sig.width)
		d.meta.Height = uint32(sig.height)
		if sig.width != configWidth || sig.height != configHeight {
			log.Printf("[rockchip-hdmirx] detected initial HDMI resolution %dx%d (configured %dx%d)",
				sig.width, sig.height, configWidth, configHeight)
		}
	}

	// Pre-build static NO-SIGNAL Annex-B keyframe once, matching MediaMeta resolution.
	noSig, err := generateNoSignalFrame(ffmpeg, codec, encoder, outputFormat, int(d.meta.Width), int(d.meta.Height), fps)
	if err != nil {
		log.Printf("[rockchip-hdmirx] warning: unable to generate NO-SIGNAL placeholder frame: %v", err)
	} else {
		d.noSignal = noSig
		d.setCachedKeyframe(noSig)
		log.Printf("[rockchip-hdmirx] generated static NO-SIGNAL %s keyframe (%dx%d, encoder=%s, %d bytes, nals=%s)",
			codec, d.meta.Width, d.meta.Height, noSig.encoder, len(noSig.bundled), noSig.nalSummary)
	}

	d.bleWake = newBLEWaker("hci0")

	if strings.ToLower(config["gamepad_enable"]) != "false" {
		localMAC, err := readLocalBTAddr("hci0")
		if err != nil {
			log.Printf("[pro2-usb] warning: unable to read hci0 MAC (%v), using fallback", err)
			localMAC = [6]byte{0x94, 0x53, 0xFF, 0xED, 0xED, 0xE1}
		}
		swapABXY := strings.ToLower(config["gamepad_layout"]) != "xbox"
		bondPath := filepath.Join(os.TempDir(), "scrmux_switch2_bond.json")
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			bondPath = filepath.Join(home, ".config", "scrmux", "switch2_bond.json")
		}
		pad, err := startPro2Controller(ctx, localMAC, bondPath, swapABXY, false, func(mac [6]byte) {
			d.bleWake.SetConsoleMAC(mac)
		})
		if err != nil {
			log.Printf("[pro2-usb] warning: Pro 2 USB gadget unavailable: %v", err)
		} else {
			d.gamepad = pad
		}
	}

	return d, nil
}

func (d *Driver) GetReceivers() (<-chan sdriver.AVBox, <-chan sdriver.AVBox, chan sdriver.Event, chan sdriver.Event) {
	return d.videoChan, d.audioChan, d.msgChan, d.controlChan
}

func (d *Driver) Start() error {
	d.startOnce.Do(func() {
		d.streamStart = time.Now()
		go d.supervisorLoop()
	})
	return nil
}

func (d *Driver) Pause() {}

func (d *Driver) signalActiveCmd(sig syscall.Signal) bool {
	d.procMu.Lock()
	cmd := d.activeCmd
	d.procMu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return false
	}
	return cmd.Process.Signal(sig) == nil
}

func (d *Driver) Capabilities() sdriver.DriverCaps {
	switch d.deviceType {
	case "PC", "Switch 1/2":
		return sdriver.DriverCaps{
			Abilities: sdriver.ABILITY_CAN_VIDEO | sdriver.ABILITY_CAN_INPUT,
			Platform:  sdriver.PLATFORM_OTHER,
			Protocol:  sdriver.PROTOCOL_OTHER,
		}
	default:
		return sdriver.DriverCaps{
			Abilities: sdriver.ABILITY_CAN_VIDEO,
			Platform:  sdriver.PLATFORM_OTHER,
			Protocol:  sdriver.PROTOCOL_OTHER,
		}
	}
}

func (d *Driver) MediaMeta() sdriver.MediaMeta {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.meta
}

func (d *Driver) Stop() {
	d.stopOnce.Do(func() {
		d.cancel()
		d.killActiveCmd()
		if d.gamepad != nil {
			d.gamepad.Close()
			d.gamepad = nil
		}
	})
}

func (d *Driver) killActiveCmd() {
	d.procMu.Lock()
	cmd := d.activeCmd
	d.procMu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (d *Driver) closeChannels() {
	d.sendMu.Lock()
	if !d.closed {
		d.closed = true
		close(d.videoChan)
		close(d.audioChan)
		close(d.controlChan)
	}
	d.sendMu.Unlock()
}

func (d *Driver) setMetaResolution(width, height int) {
	d.mu.Lock()
	d.meta.Width = uint32(width)
	d.meta.Height = uint32(height)
	d.mu.Unlock()
}

func (d *Driver) setCachedKeyframe(kf *staticKeyframe) {
	if kf == nil {
		return
	}
	d.mu.Lock()
	d.pendingVPS = nil
	d.pendingSPS = nil
	d.pendingPPS = nil
	d.lastVPS = kf.vps
	d.lastSPS = kf.sps
	d.lastPPS = kf.pps
	d.lastIDRSlices = kf.slices
	d.mu.Unlock()
}
func (d *Driver) clearPendingParams() {
	d.mu.Lock()
	d.pendingVPS = nil
	d.pendingSPS = nil
	d.pendingPPS = nil
	d.mu.Unlock()
}

func (d *Driver) supervisorLoop() {
	defer d.closeChannels()

	mon := openV4L2Monitor(d.device)
	defer mon.Close()

	consecutiveFastFails := 0

	for {
		if d.ctx.Err() != nil {
			return
		}

		sig := mon.Probe()
		if sig.state == signalLocked {
			d.setMetaResolution(sig.width, sig.height)
			startedAt := time.Now()
			gotData := d.runStreamSession(mon, sig.width, sig.height)
			if d.ctx.Err() != nil {
				return
			}

			if gotData && time.Since(startedAt) > time.Second {
				consecutiveFastFails = 0
			} else {
				consecutiveFastFails++
			}

			if consecutiveFastFails < 2 {
				if !sleepCtx(d.ctx, 200*time.Millisecond) {
					return
				}
				if nextSig := mon.Probe(); nextSig.state == signalLocked {
					log.Printf("[rockchip-hdmirx] HDMI signal locked (%dx%d), reconnecting directly",
						nextSig.width, nextSig.height)
					continue
				}
			}
		}

		if !d.runNoSignalLoop(mon) {
			return
		}
		consecutiveFastFails = 0
	}
}

// runNoSignalLoop emits the cached static NO-SIGNAL Annex-B keyframe periodically
// while polling V4L2 until a valid HDMI signal returns. Returns false if Stop() was called.
func (d *Driver) runNoSignalLoop(mon *v4l2Monitor) bool {
	defer mon.Close()
	d.inNoSig.Store(true)
	if d.gamepad != nil {
		d.gamepad.ResetInput()
	}
	defer d.inNoSig.Store(false)
	log.Printf("[rockchip-hdmirx] HDMI signal lost, switching to NO-SIGNAL placeholder")
	d.droppingUntilIDR.Store(false)
	d.setCachedKeyframe(d.noSignal)
	d.emitNoSignalFrame()

	lastFrameAt := time.Now()

	for {
		if d.ctx.Err() != nil {
			return false
		}

		wait := noSignalInterval - time.Since(lastFrameAt)
		if wait < 20*time.Millisecond {
			wait = 20 * time.Millisecond
		}

		changed := mon.WaitEvent(d.ctx, wait)
		if d.ctx.Err() != nil {
			return false
		}

		if sig := mon.Probe(); sig.state == signalLocked {
			if !sleepCtx(d.ctx, 500*time.Millisecond) {
				return false
			}
			if confirm := mon.Probe(); confirm.state == signalLocked {
				log.Printf("[rockchip-hdmirx] HDMI signal recovered (event=%v): %dx%d",
					changed, confirm.width, confirm.height)
				return true
			}
		}

		if time.Since(lastFrameAt) >= noSignalInterval {
			d.emitNoSignalFrame()
			lastFrameAt = time.Now()
		}
	}
}

func (d *Driver) emitNoSignalFrame() {
	if d.noSignal == nil || len(d.noSignal.bundled) == 0 {
		return
	}
	data := make([]byte, len(d.noSignal.bundled))
	copy(data, d.noSignal.bundled)
	box := sdriver.AVBox{
		Data: data,
		PTS:  uint64(time.Since(d.streamStart).Milliseconds()),
	}
	d.trySendVideoBox(box)
}

func (d *Driver) runStreamSession(mon *v4l2Monitor, streamWidth, streamHeight int) bool {
	d.clearPendingParams()

	sessionCtx, sessionCancel := context.WithCancel(d.ctx)
	defer sessionCancel()

	useNative := d.nativeEnc != ""
	var (
		cmd     *exec.Cmd
		backend string
		cmdLine string
	)

	if useNative {
		backend = "rk-hdmirx-enc"
		args := []string{
			"-d", d.device,
			"-c", d.codec,
			"-b", strconv.Itoa(parseBitRateBps(d.bitRate)),
			"-f", strconv.Itoa(d.fps),
			"-g", strconv.Itoa(d.fps),
		}
		cmd = exec.CommandContext(sessionCtx, d.nativeEnc, args...)
		// Send SIGTERM first so the C helper runs STREAMOFF and releases CMA cleanly.
		cmd.Cancel = func() error {
			return cmd.Process.Signal(syscall.SIGTERM)
		}
		cmd.WaitDelay = time.Second
		cmdLine = d.nativeEnc + " " + strings.Join(args, " ")
	} else {
		backend = "ffmpeg"
		profile := "high"
		if d.codec == consts.CODEC_TYPE_H265 {
			profile = "main"
		}
		maxRate := scaleBitRate(d.bitRate, 1.5)

		args := []string{
			"-hide_banner", "-loglevel", "warning", "-nostdin",
			"-fflags", "nobuffer", "-flags", "low_delay",
			"-thread_queue_size", "1",
			"-analyzeduration", "0", "-probesize", "32",
			"-f", "v4l2", "-input_format", "nv12",
			"-i", d.device, "-an",
			"-fps_mode", "passthrough",
			"-c:v", d.encoder,
		}
		// Disable async encoding only at <=1080p; 4K needs async pipelining to hold 60fps.
		if streamWidth*streamHeight <= 1920*1080 {
			args = append(args, "-flags", "+low_delay")
		}
		args = append(args,
			"-profile:v", profile,
			"-rc_mode", "0",
			"-b:v", d.bitRate, "-maxrate", maxRate, "-bufsize", d.bitRate,
			"-qp_init", "24", "-qp_min", "16", "-qp_max", "36", "-qp_max_i", "32",
			"-pix_fmt", "nv12",
			"-color_primaries", "bt709",
			"-color_trc", "bt709",
			"-colorspace", "bt709",
			"-color_range", "tv",
			"-g", strconv.Itoa(d.fps), "-bf", "0",
			"-flush_packets", "1",
			"-f", d.outputFormat, "pipe:1",
		)
		cmd = exec.CommandContext(sessionCtx, d.ffmpeg, args...)
		cmdLine = d.ffmpeg + " " + strings.Join(args, " ")
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("[rockchip-hdmirx] create %s stdout pipe failed: %v", backend, err)
		return false
	}
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		log.Printf("[rockchip-hdmirx] start %s failed: %v", backend, err)
		return false
	}

	d.procMu.Lock()
	d.activeCmd = cmd
	d.procMu.Unlock()

	defer func() {
		sessionCancel()
		_ = cmd.Wait()
		d.procMu.Lock()
		if d.activeCmd == cmd {
			d.activeCmd = nil
		}
		d.procMu.Unlock()
		log.Printf("[rockchip-hdmirx] %s session ended", backend)
	}()

	log.Printf("[rockchip-hdmirx] started %s (%dx%d): %s", backend, streamWidth, streamHeight, cmdLine)

	d.droppingUntilIDR.Store(false)
	d.statFrames.Store(0)
	d.statIDR.Store(0)
	d.statDropped.Store(0)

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

			if changed || !mon.hasEvents {
				sig := mon.Probe()
				switch sig.state {
				case signalLost:
					log.Printf("[rockchip-hdmirx] HDMI signal lost during streaming (event=%v)", changed)
					sessionCancel()
					return
				case signalLocked:
					if sig.width != streamWidth || sig.height != streamHeight {
						log.Printf("[rockchip-hdmirx] HDMI resolution changed %dx%d -> %dx%d (event=%v), restarting %s",
							streamWidth, streamHeight, sig.width, sig.height, changed, backend)
						sessionCancel()
						return
					}
				}
			}

			last := lastDataNano.Load()
			if last == 0 {
				if time.Since(sessionStart) > firstFrameTimeout {
					log.Printf("[rockchip-hdmirx] no frames received within %v, restarting %s", firstFrameTimeout, backend)
					sessionCancel()
					return
				}
			} else if time.Since(time.Unix(0, last)) > frameStallTimeout {
				log.Printf("[rockchip-hdmirx] stream stalled for >%v, restarting %s", frameStallTimeout, backend)
				sessionCancel()
				return
			}
		}
	}()

	receivedData := false

	if useNative {
		var hdr [8]byte
		for {
			if _, err := io.ReadFull(stdout, hdr[:]); err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) && sessionCtx.Err() == nil {
					log.Printf("[rockchip-hdmirx] %s header read failed: %v", backend, err)
				}
				break
			}
			pktLen := binary.LittleEndian.Uint32(hdr[0:4])
			flags := binary.LittleEndian.Uint32(hdr[4:8])
			if pktLen == 0 || pktLen > 16*1024*1024 {
				log.Printf("[rockchip-hdmirx] invalid %s packet length: %d", backend, pktLen)
				break
			}
			payload := make([]byte, pktLen)
			if _, err := io.ReadFull(stdout, payload); err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) && sessionCtx.Err() == nil {
					log.Printf("[rockchip-hdmirx] %s payload read failed: %v", backend, err)
				}
				break
			}
			receivedData = true
			lastDataNano.Store(time.Now().UnixNano())
			d.emitEncodedFrame(payload, (flags&1) != 0)
			if sessionCtx.Err() != nil {
				break
			}
		}
	} else {
		scanner := newNALScanner(d.codec)
		chunk := make([]byte, 256*1024)
		for {
			n, err := stdout.Read(chunk)
			if n > 0 {
				receivedData = true
				lastDataNano.Store(time.Now().UnixNano())
				scanner.Feed(chunk[:n], d.emitNAL)
			}
			if err != nil {
				if !errors.Is(err, io.EOF) && sessionCtx.Err() == nil {
					log.Printf("[rockchip-hdmirx] %s stdout read failed: %v", backend, err)
				}
				if sessionCtx.Err() == nil {
					scanner.FlushAll(d.emitNAL)
				}
				break
			}
			if sessionCtx.Err() != nil {
				break
			}
		}
	}

	sessionCancel()
	wg.Wait()
	return receivedData
}

func (d *Driver) emitNAL(nal []byte) {
	if len(nal) == 0 {
		return
	}
	nalType, ok := parseNALType(nal, d.codec)
	if !ok {
		return
	}

	isIDR := isIDRNAL(d.codec, nalType)
	data, ok := d.prepareNALPayload(nalType, isIDR, nal)
	if !ok {
		return
	}

	box := sdriver.AVBox{
		Data: data,
		PTS:  uint64(time.Since(d.streamStart).Milliseconds()),
	}

	if isIDR {
		d.droppingUntilIDR.Store(false)
		if d.sendVideoBoxFresh(box) {
			d.statFrames.Add(1)
			d.statIDR.Add(1)
		} else {
			d.statDropped.Add(1)
		}
		return
	}
	if d.trySendVideoBox(box) {
		d.statFrames.Add(1)
	} else {
		d.droppingUntilIDR.Store(true)
		d.statDropped.Add(1)
	}
}

func (d *Driver) prepareNALPayload(nalType byte, isIDR bool, nal []byte) ([]byte, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	switch {
	case d.codec == consts.CODEC_TYPE_H265 && nalType == 32:
		d.pendingVPS = append([]byte(nil), nal...)
		return nil, false
	case d.codec == consts.CODEC_TYPE_H265 && nalType == 33:
		d.pendingSPS = append([]byte(nil), nal...)
		return nil, false
	case d.codec == consts.CODEC_TYPE_H265 && nalType == 34:
		d.pendingPPS = append([]byte(nil), nal...)
		return nil, false
	case d.codec == consts.CODEC_TYPE_H264 && nalType == 7:
		d.pendingSPS = append([]byte(nil), nal...)
		return nil, false
	case d.codec == consts.CODEC_TYPE_H264 && nalType == 8:
		d.pendingPPS = append([]byte(nil), nal...)
		return nil, false
	}

	if !isIDR && d.droppingUntilIDR.Load() {
		d.statDropped.Add(1)
		return nil, false
	}

	var data []byte
	if isIDR {
		if len(d.pendingVPS) > 0 {
			d.lastVPS = d.pendingVPS
		}
		if len(d.pendingSPS) > 0 {
			d.lastSPS = d.pendingSPS
		}
		if len(d.pendingPPS) > 0 {
			d.lastPPS = d.pendingPPS
		}
		d.lastIDRSlices = [][]byte{append([]byte(nil), nal...)}

		for _, cfg := range [][]byte{d.lastVPS, d.lastSPS, d.lastPPS} {
			if len(cfg) > 0 {
				data = append(data, annexBStartCode...)
				data = append(data, cfg...)
			}
		}
	}

	data = append(data, annexBStartCode...)
	data = append(data, nal...)
	return data, true
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func findStartCode(data []byte) (int, int) {
	idx := bytes.Index(data, startCode3)
	if idx < 0 {
		return -1, 0
	}
	if idx > 0 && data[idx-1] == 0x00 {
		return idx - 1, 4
	}
	return idx, 3
}

func isVCLNAL(codec string, nalType byte) bool {
	if codec == consts.CODEC_TYPE_H265 {
		return nalType <= 31
	}
	return nalType >= 1 && nalType <= 5
}

// nalScanner parses Annex-B byte streams without O(N^2) rescanning or front-slice reallocations,
// and supports flushing the trailing VCL frame immediately after a short pipe-idle timeout.
type nalScanner struct {
	codec    string
	buf      []byte
	firstLen int
	scanPos  int
}

func newNALScanner(codec string) *nalScanner {
	return &nalScanner{
		codec: codec,
		buf:   make([]byte, 0, 512*1024),
	}
}

func (s *nalScanner) Reset() {
	s.buf = s.buf[:0]
	s.firstLen = 0
	s.scanPos = 0
}

func (s *nalScanner) Feed(chunk []byte, emit func(nal []byte)) {
	s.buf = append(s.buf, chunk...)

	if s.firstLen == 0 {
		first, firstLen := findStartCode(s.buf)
		if first < 0 {
			if len(s.buf) > 3 {
				copy(s.buf, s.buf[len(s.buf)-3:])
				s.buf = s.buf[:3]
			}
			return
		}
		if first > 0 {
			copy(s.buf, s.buf[first:])
			s.buf = s.buf[:len(s.buf)-first]
		}
		s.firstLen = firstLen
		s.scanPos = firstLen
	}

	start := 0
	startLen := s.firstLen
	search := s.scanPos

	for {
		rel, nextLen := findStartCode(s.buf[search:])
		if rel < 0 {
			break
		}
		nextPos := search + rel
		if nextPos > start+startLen {
			emit(s.buf[start+startLen : nextPos])
		}
		start = nextPos
		startLen = nextLen
		search = start + startLen
	}

	if start > 0 {
		rem := len(s.buf) - start
		copy(s.buf, s.buf[start:])
		s.buf = s.buf[:rem]
	}

	s.firstLen = startLen
	// Back up 3 bytes so a start code split across two Read() calls is never missed.
	if len(s.buf)-3 > s.firstLen {
		s.scanPos = len(s.buf) - 3
	} else {
		s.scanPos = s.firstLen
	}
}

func (s *nalScanner) HasPendingVCL() bool {
	if s.firstLen == 0 || len(s.buf) <= s.firstLen {
		return false
	}
	nalType, ok := parseNALType(s.buf[s.firstLen:], s.codec)
	return ok && isVCLNAL(s.codec, nalType)
}

func (s *nalScanner) FlushPendingVCL(emit func(nal []byte)) bool {
	if !s.HasPendingVCL() {
		return false
	}
	emit(s.buf[s.firstLen:])
	s.Reset()
	return true
}

func (s *nalScanner) FlushAll(emit func(nal []byte)) {
	if s.firstLen > 0 && len(s.buf) > s.firstLen {
		emit(s.buf[s.firstLen:])
	}
	s.Reset()
}

func (d *Driver) trySendVideoBox(box sdriver.AVBox) bool {
	d.sendMu.RLock()
	defer d.sendMu.RUnlock()
	if d.closed {
		return false
	}
	select {
	case d.videoChan <- box:
		return true
	default:
		return false
	}
}

func (d *Driver) sendVideoBoxFresh(box sdriver.AVBox) bool {
	d.sendMu.RLock()
	defer d.sendMu.RUnlock()
	if d.closed {
		return false
	}
	select {
	case d.videoChan <- box:
		return true
	default:
	}
	// Evict one stale queued frame so the fresh keyframe is never dropped.
	select {
	case <-d.videoChan:
	default:
	}
	select {
	case d.videoChan <- box:
		return true
	default:
		return false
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

func (d *Driver) emitEncodedFrame(payload []byte, isIDR bool) {
	if len(payload) == 0 {
		return
	}
	if !isIDR && d.droppingUntilIDR.Load() {
		return
	}
	if isIDR {
		d.mu.Lock()
		d.lastKeyPkt = payload
		d.mu.Unlock()
	}

	box := sdriver.AVBox{
		Data: payload,
		PTS:  uint64(time.Since(d.streamStart).Milliseconds()),
	}
	if isIDR {
		d.droppingUntilIDR.Store(false)
		d.sendVideoBoxFresh(box)
		return
	}
	if !d.trySendVideoBox(box) {
		d.droppingUntilIDR.Store(true)
	}
}
