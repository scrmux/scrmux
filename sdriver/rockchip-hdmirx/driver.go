package rockchiphdmirx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"scrmux/consts"
	"scrmux/sdriver"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultFFmpeg = "/usr/lib/jellyfin-ffmpeg/ffmpeg"

	// noSignalWidth    = 1280
	// noSignalHeight   = 720
	noSignalInterval = 500 * time.Millisecond

	probeInterval       = 500 * time.Millisecond
	streamProbeInterval = 1 * time.Second
	firstFrameTimeout   = 3 * time.Second
	frameStallTimeout   = 2 * time.Second
)

type signalInfo struct {
	state  signalState
	width  int
	height int
}

type Driver struct {
	videoChan   chan sdriver.AVBox
	audioChan   chan sdriver.AVBox
	msgChan     chan sdriver.Event
	controlChan chan sdriver.Event

	device       string
	ffmpeg       string
	codec        string
	encoder      string
	outputFormat string
	bitRate      string
	fps          int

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

	encoder := "h264_rkmpp"
	outputFormat := consts.CODEC_TYPE_H264
	if codec == consts.CODEC_TYPE_H265 {
		encoder = "hevc_rkmpp"
		outputFormat = "hevc"
	}

	ctx, cancel := context.WithCancel(context.Background())

	d := &Driver{
		videoChan:    make(chan sdriver.AVBox, 6),
		audioChan:    make(chan sdriver.AVBox),
		msgChan:      make(chan sdriver.Event, 10),
		controlChan:  make(chan sdriver.Event, 1),
		device:       device,
		ffmpeg:       ffmpeg,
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
	if sig := d.probeSignal(ctx); sig.state == signalLocked {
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

func (d *Driver) SendEvent(event sdriver.Event) error {
	return errors.New("rockchip-hdmirx does not support control events")
}

func (d *Driver) RequestIDR(firstFrame bool) {
	d.mu.RLock()
	var bundled []byte
	for _, nal := range [][]byte{d.lastVPS, d.lastSPS, d.lastPPS} {
		if len(nal) > 0 {
			bundled = append(bundled, annexBStartCode...)
			bundled = append(bundled, nal...)
		}
	}
	for _, slice := range d.lastIDRSlices {
		if len(slice) > 0 {
			bundled = append(bundled, annexBStartCode...)
			bundled = append(bundled, slice...)
		}
	}
	d.mu.RUnlock()
	if len(bundled) > 0 {
		d.sendVideoBox(sdriver.AVBox{Data: bundled, NoDuration: true}, false)
	}
}

func (d *Driver) Capabilities() sdriver.DriverCaps {
	return sdriver.DriverCaps{
		Abilities: sdriver.ABILITY_CAN_VIDEO,
		Platform:  sdriver.PLATFORM_UNKNOWN,
		Protocol:  sdriver.PROTOCOL_UNKNOWN,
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

func (d *Driver) sendVideoBox(box sdriver.AVBox, blocking bool) {
	d.sendMu.RLock()
	defer d.sendMu.RUnlock()
	if d.closed {
		return
	}
	if blocking {
		select {
		case d.videoChan <- box:
		case <-d.ctx.Done():
		}
		return
	}
	select {
	case d.videoChan <- box:
	default:
	}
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

	consecutiveFastFails := 0
	skipSetDVTimings := false

	for {
		if d.ctx.Err() != nil {
			return
		}

		sig := d.probeSignal(d.ctx)
		if sig.state == signalLocked {
			if !skipSetDVTimings {
				if err := d.applyDVTimings(d.ctx); err != nil {
					lower := strings.ToLower(err.Error())
					if strings.Contains(lower, "invalid argument") ||
						strings.Contains(lower, "inappropriate ioctl") ||
						strings.Contains(lower, "not supported") {
						skipSetDVTimings = true
						log.Printf("[rockchip-hdmirx] driver auto-manages DV timings (%v), skipping manual set", err)
					} else {
						log.Printf("[rockchip-hdmirx] apply DV timings warning (%dx%d): %v", sig.width, sig.height, err)
					}
				}
			}

			d.setMetaResolution(sig.width, sig.height)
			startedAt := time.Now()
			gotData := d.runStreamSession(sig.width, sig.height)
			if d.ctx.Err() != nil {
				return
			}

			if gotData && time.Since(startedAt) > time.Second {
				consecutiveFastFails = 0
			} else {
				consecutiveFastFails++
			}

			// If HDMI is still locked (e.g., clean resolution switch) and not crash-looping,
			// reconnect directly without flashing NO-SIGNAL.
			if consecutiveFastFails < 2 {
				if !sleepCtx(d.ctx, 200*time.Millisecond) {
					return
				}
				if nextSig := d.probeSignal(d.ctx); nextSig.state == signalLocked {
					log.Printf("[rockchip-hdmirx] HDMI signal locked (%dx%d), reconnecting directly",
						nextSig.width, nextSig.height)
					continue
				}
			}
		}

		// Enter NO-SIGNAL loop until HDMI signal locks again.
		if !d.runNoSignalLoop() {
			return
		}
		consecutiveFastFails = 0
	}
}

// runNoSignalLoop emits the cached static NO-SIGNAL Annex-B keyframe periodically
// while polling V4L2 until a valid HDMI signal returns. Returns false if Stop() was called.
func (d *Driver) runNoSignalLoop() bool {
	log.Printf("[rockchip-hdmirx] HDMI signal lost, switching to NO-SIGNAL placeholder")
	d.setCachedKeyframe(d.noSignal)
	d.emitNoSignalFrame()

	frameTicker := time.NewTicker(noSignalInterval)
	defer frameTicker.Stop()
	probeTicker := time.NewTicker(probeInterval)
	defer probeTicker.Stop()

	for {
		select {
		case <-d.ctx.Done():
			return false
		case <-frameTicker.C:
			d.emitNoSignalFrame()
		case <-probeTicker.C:
			sig := d.probeSignal(d.ctx)
			if sig.state == signalLocked {
				// Short settle delay so hotplug/HPD timings stabilize on RK3588.
				if !sleepCtx(d.ctx, 500*time.Millisecond) {
					return false
				}
				if confirm := d.probeSignal(d.ctx); confirm.state == signalLocked {
					log.Printf("[rockchip-hdmirx] HDMI signal recovered: %dx%d", confirm.width, confirm.height)
					return true
				}
			}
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
	d.sendVideoBox(box, false)
}

func (d *Driver) runStreamSession(streamWidth, streamHeight int) bool {
	d.clearPendingParams()

	// profile := "high"
	// if d.codec == consts.CODEC_TYPE_H265 {
	// 	profile = "main"
	// }
	// maxRate := scaleBitRate(d.bitRate, 1.5)

	command := []string{
		"-hide_banner", "-loglevel", "warning", "-nostdin",
		"-fflags", "nobuffer", "-flags", "low_delay",
		"-f", "v4l2", "-input_format", "nv12",
		"-i", d.device, "-an",
		"-fps_mode", "passthrough", "-c:v", d.encoder,
		"-b:v", d.bitRate, "-maxrate", d.bitRate, "-bufsize", d.bitRate, "-rc_mode", "1",
		"-pix_fmt", "nv12",
		"-g", strconv.Itoa(d.fps * 2), "-bf", "0", "-f", d.outputFormat, "pipe:1",
	}

	// rc_mode: 0=VBR, 1=CBR, 2=CQP/FIXQP, 3=AVBR
	// command := []string{
	// 	"-hide_banner", "-loglevel", "warning", "-nostdin",
	// 	// 输入端低延迟与快速探测
	// 	"-fflags", "nobuffer", "-flags", "low_delay",
	// 	"-analyzeduration", "0", "-probesize", "32",
	// 	"-f", "v4l2", "-input_format", "nv12",
	// 	"-i", d.device, "-an",
	// 	// 编码器与低延迟输出
	// 	"-fps_mode", "passthrough",
	// 	"-c:v", d.encoder,
	// 	"-flags", "+low_delay",
	// 	"-profile:v", profile,
	// 	"-rc_mode", "0",
	// 	"-b:v", d.bitRate, "-maxrate", maxRate, "-bufsize", d.bitRate,
	// 	"-qp_init", "24", "-qp_min", "16", "-qp_max", "36", "-qp_max_i", "32",
	// 	"-pix_fmt", "nv12",
	// 	// 匹配 v4l2-ctl: Rec. 709 + Limited Range (tv)
	// 	"-color_primaries", "bt709",
	// 	"-color_trc", "bt709",
	// 	"-colorspace", "bt709",
	// 	"-color_range", "tv",
	// 	// 1秒 GOP、无 B 帧、实时刷出数据包
	// 	"-g", strconv.Itoa(d.fps), "-bf", "0",
	// 	"-flush_packets", "1",
	// 	"-f", d.outputFormat, "pipe:1",
	// }

	sessionCtx, sessionCancel := context.WithCancel(d.ctx)
	defer sessionCancel()

	cmd := exec.CommandContext(sessionCtx, d.ffmpeg, command...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("[rockchip-hdmirx] create ffmpeg stdout pipe failed: %v", err)
		return false
	}
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		log.Printf("[rockchip-hdmirx] start ffmpeg failed: %v", err)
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
		log.Printf("[rockchip-hdmirx] ffmpeg session ended")
	}()

	log.Printf("[rockchip-hdmirx] started ffmpeg (%dx%d): %s %s",
		streamWidth, streamHeight, d.ffmpeg, strings.Join(command, " "))

	var lastDataNano atomic.Int64
	sessionStart := time.Now()

	// Watchdog: detects RK3588 V4L2 DQBUF hang, signal drop, or resolution change.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		stallTicker := time.NewTicker(500 * time.Millisecond)
		defer stallTicker.Stop()
		probeTicker := time.NewTicker(streamProbeInterval)
		defer probeTicker.Stop()

		for {
			select {
			case <-sessionCtx.Done():
				return
			case <-stallTicker.C:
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
			case <-probeTicker.C:
				sig := d.probeSignal(sessionCtx)
				switch sig.state {
				case signalLost:
					log.Printf("[rockchip-hdmirx] V4L2 reported HDMI signal lost during streaming")
					sessionCancel()
					return
				case signalLocked:
					if sig.width != streamWidth || sig.height != streamHeight {
						log.Printf("[rockchip-hdmirx] HDMI resolution changed %dx%d -> %dx%d, restarting ffmpeg",
							streamWidth, streamHeight, sig.width, sig.height)
						sessionCancel()
						return
					}
				}
			}
		}
	}()

	buffer := make([]byte, 0, 64*1024)
	chunk := make([]byte, 64*1024)
	receivedData := false

	for {
		n, err := stdout.Read(chunk)
		if n > 0 {
			receivedData = true
			lastDataNano.Store(time.Now().UnixNano())
			buffer = append(buffer, chunk[:n]...)
			buffer = d.emitNALs(buffer)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && sessionCtx.Err() == nil {
				log.Printf("[rockchip-hdmirx] ffmpeg stdout read failed: %v", err)
			}
			if len(buffer) > 0 && sessionCtx.Err() == nil {
				d.emitFinalNAL(buffer)
			}
			break
		}
		if sessionCtx.Err() != nil {
			break
		}
	}

	sessionCancel()
	wg.Wait()
	return receivedData
}

func (d *Driver) emitFinalNAL(buffer []byte) {
	startIndex, startLen := findStartCode(buffer)
	if startLen == 0 {
		return
	}
	d.emitNAL(buffer[startIndex+startLen:])
}

func (d *Driver) emitNALs(buffer []byte) []byte {
	for {
		first, firstLen := findStartCode(buffer)
		if first < 0 {
			if len(buffer) > 3 {
				return append([]byte(nil), buffer[len(buffer)-3:]...)
			}
			return buffer
		}
		if first > 0 {
			buffer = buffer[first:]
		}
		next, _ := findStartCode(buffer[firstLen:])
		if next < 0 {
			return buffer
		}
		nal := append([]byte(nil), buffer[firstLen:firstLen+next]...)
		buffer = buffer[firstLen+next:]
		d.emitNAL(nal)
	}
}

func (d *Driver) emitNAL(nal []byte) {
	if len(nal) == 0 {
		return
	}
	nalType, ok := parseNALType(nal, d.codec)
	if !ok {
		return
	}

	d.mu.Lock()
	isIDR := isIDRNAL(d.codec, nalType)
	switch {
	case d.codec == consts.CODEC_TYPE_H265 && nalType == 32:
		d.pendingVPS = append([]byte(nil), nal...)
		d.mu.Unlock()
		return
	case d.codec == consts.CODEC_TYPE_H265 && nalType == 33:
		d.pendingSPS = append([]byte(nil), nal...)
		d.mu.Unlock()
		return
	case d.codec == consts.CODEC_TYPE_H265 && nalType == 34:
		d.pendingPPS = append([]byte(nil), nal...)
		d.mu.Unlock()
		return
	case d.codec == consts.CODEC_TYPE_H264 && nalType == 7:
		d.pendingSPS = append([]byte(nil), nal...)
		d.mu.Unlock()
		return
	case d.codec == consts.CODEC_TYPE_H264 && nalType == 8:
		d.pendingPPS = append([]byte(nil), nal...)
		d.mu.Unlock()
		return
	}

	var data []byte
	if isIDR {
		// Commit pending parameter sets atomically with the matching IDR.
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
	d.mu.Unlock()

	data = append(data, annexBStartCode...)
	data = append(data, nal...)
	box := sdriver.AVBox{
		Data: data,
		PTS:  uint64(time.Since(d.streamStart).Milliseconds()),
	}
	d.sendVideoBox(box, true)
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
	for i := 0; i+3 <= len(data); i++ {
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			return i, 3
		}
		if i+4 <= len(data) && data[i] == 0 && data[i+1] == 0 && data[i+2] == 0 && data[i+3] == 1 {
			return i, 4
		}
	}
	return -1, 0
}
