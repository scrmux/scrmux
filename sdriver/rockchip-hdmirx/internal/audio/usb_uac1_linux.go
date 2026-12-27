// internal/audio/usb_uac1_linux.go
package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"math"
	"scrmux/sdriver"
	"scrmux/sdriver/rockchip-hdmirx/internal/usbgadget"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	uac1ReqSetCur byte = 0x01
	uac1ReqGetCur byte = 0x81
	uac1ReqGetMin byte = 0x82
	uac1ReqGetMax byte = 0x83
	uac1ReqGetRes byte = 0x84

	uac1FUMuteCtrl   byte = 0x01
	uac1FUVolumeCtrl byte = 0x02

	// Feature Unit 音量范围（1/256 dB）：-64.0 dB ~ 0.0 dB，步进 1.0 dB
	uac1VolMin int16 = -16384
	uac1VolMax int16 = 0
	uac1VolRes int16 = 256

	pcmQueueDepth = 64 // 约 64ms 缓冲，避免 ffmpeg 写入抖动阻塞 1ms ISO 读包
)

type pcmPacket struct {
	n   int
	buf [uac1MaxPacketSize]byte
}

type UAC1Config struct {
	ACIface     byte
	ASIface     byte
	EPOutAddr   byte
	FFmpegPath  string
	StreamStart time.Time
	OnFrame     func(box sdriver.AVBox)
}

// UAC1Sink 可挂载到任意 usbgadget.Device 上，接管 UAC1 控制请求与 ISO OUT 音频流。
type UAC1Sink struct {
	cfg UAC1Config

	devMu sync.RWMutex
	dev   *usbgadget.Device

	volMu   sync.Mutex
	muted   bool
	volDB   int16
	gainQ15 atomic.Int32 // 0..32768（32768 = 0dB 直通）

	streamMu     sync.Mutex
	streamCancel context.CancelFunc
	isoDone      chan struct{}
	encDone      chan struct{}
	closed       bool
}

func NewUAC1Sink(cfg UAC1Config) (*UAC1Sink, error) {
	if cfg.FFmpegPath == "" {
		p, err := FindFFmpeg()
		if err != nil {
			return nil, err
		}
		cfg.FFmpegPath = p
	}
	if cfg.StreamStart.IsZero() {
		cfg.StreamStart = time.Now()
	}

	s := &UAC1Sink{
		cfg:   cfg,
		volDB: uac1VolMax,
	}
	s.gainQ15.Store(32768)
	return s, nil
}

func (s *UAC1Sink) Config() UAC1Config {
	return s.cfg
}

func (s *UAC1Sink) Attach(dev *usbgadget.Device) {
	s.devMu.Lock()
	s.dev = dev
	s.devMu.Unlock()
}

func (s *UAC1Sink) device() *usbgadget.Device {
	s.devMu.RLock()
	d := s.dev
	s.devMu.RUnlock()
	return d
}

// HandleClassControl 处理 UAC1 Feature Unit（静音/音量）和 Endpoint（采样率）类控制请求。
func (s *UAC1Sink) HandleClassControl(pkt usbgadget.SetupPacket, outData []byte) ([]byte, bool) {
	recipient := pkt.ReqType & 0x1F

	// 1. Endpoint 控制请求（部分主机会下发 48kHz 采样率查询/设置）
	if recipient == 0x02 && pkt.Index == uint16(s.cfg.EPOutAddr) {
		cs := byte(pkt.Value >> 8)
		if cs != 0x01 {
			return nil, false
		}
		if !pkt.IsIn() && pkt.Req == uac1ReqSetCur {
			return nil, true
		}
		if pkt.IsIn() && pkt.Req == uac1ReqGetCur {
			return []byte{0x80, 0xBB, 0x00}, true // 48000 Hz
		}
		return nil, false
	}

	// 2. AudioControl Interface Feature Unit 请求
	if recipient != 0x01 || byte(pkt.Index&0xFF) != s.cfg.ACIface {
		return nil, false
	}
	unitID := byte(pkt.Index >> 8)
	if unitID != uac1FeatureUnitID {
		return nil, false
	}

	cs := byte(pkt.Value >> 8)
	switch cs {
	case uac1FUMuteCtrl:
		if !pkt.IsIn() && pkt.Req == uac1ReqSetCur {
			if len(outData) >= 1 {
				s.setMuted(outData[0] != 0)
			}
			return nil, true
		}
		if pkt.IsIn() && pkt.Req == uac1ReqGetCur {
			s.volMu.Lock()
			m := s.muted
			s.volMu.Unlock()
			if m {
				return []byte{1}, true
			}
			return []byte{0}, true
		}

	case uac1FUVolumeCtrl:
		if !pkt.IsIn() && pkt.Req == uac1ReqSetCur {
			if len(outData) >= 2 {
				v := int16(binary.LittleEndian.Uint16(outData[:2]))
				s.setVolume(v)
			}
			return nil, true
		}
		if pkt.IsIn() {
			var v int16
			switch pkt.Req {
			case uac1ReqGetCur:
				s.volMu.Lock()
				v = s.volDB
				s.volMu.Unlock()
			case uac1ReqGetMin:
				v = uac1VolMin
			case uac1ReqGetMax:
				v = uac1VolMax
			case uac1ReqGetRes:
				v = uac1VolRes
			default:
				return nil, false
			}
			resp := make([]byte, 2)
			binary.LittleEndian.PutUint16(resp, uint16(v))
			return resp, true
		}
	}

	return nil, false
}

// HandleSetInterface 响应主机对 AudioStreaming 接口 Alt 0 / Alt 1 的切换。
func (s *UAC1Sink) HandleSetInterface(iface, alt uint16) error {
	if iface != uint16(s.cfg.ASIface) {
		return nil
	}

	switch alt {
	case 0:
		log.Printf("[usb-audio] AS iface %d -> Alt 0 (idle)", iface)
		s.stopStream(false)
		return nil

	case 1:
		dev := s.device()
		if dev == nil {
			return fmt.Errorf("gadget not attached")
		}
		log.Printf("[usb-audio] AS iface %d -> Alt 1 (48kHz 16-bit stereo)", iface)
		s.stopStream(false)
		if err := dev.EnableEndpoint(uac1ISOEndpointDesc(s.cfg.EPOutAddr)); err != nil {
			return err
		}
		s.startStream(dev)
		return nil

	default:
		return fmt.Errorf("unsupported alt setting %d", alt)
	}
}

func (s *UAC1Sink) OnReset() {
	s.stopStream(false)
}

func (s *UAC1Sink) Close() {
	s.streamMu.Lock()
	s.closed = true
	s.streamMu.Unlock()
	s.stopStream(true)
}

type streamStats struct {
	isoPkts      atomic.Uint64
	pcmBytes     atomic.Uint64
	isoErrs      atomic.Uint64
	drops        atomic.Uint64
	opusPkts     atomic.Uint64
	lastOpusNs   atomic.Int64
	maxOpusGapUs atomic.Int64
}

func (s *UAC1Sink) startStream(dev *usbgadget.Device) {
	s.streamMu.Lock()
	if s.closed {
		s.streamMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	isoDone := make(chan struct{})
	encDone := make(chan struct{})
	s.streamCancel = cancel
	s.isoDone = isoDone
	s.encDone = encDone
	s.streamMu.Unlock()

	pcmCh := make(chan pcmPacket, pcmQueueDepth)
	stats := &streamStats{}

	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				// log.Printf("[usb-audio] stats: iso=%d pkts/s (%d B/s, errs=%d, drops=%d) opus=%d pkts/s maxGap=%.1fms",
				// 	stats.isoPkts.Swap(0),
				// 	stats.pcmBytes.Swap(0),
				// 	stats.isoErrs.Swap(0),
				// 	stats.drops.Swap(0),
				// 	stats.opusPkts.Swap(0),
				// 	float64(stats.maxOpusGapUs.Swap(0))/1000.0,
				// )
			}
		}
	}()

	go s.isoReadLoop(ctx, dev, pcmCh, stats, isoDone)
	go s.encodeLoop(ctx, pcmCh, stats, encDone)
}

func (s *UAC1Sink) stopStream(waitEncoder bool) {
	s.streamMu.Lock()
	cancel := s.streamCancel
	isoDone := s.isoDone
	encDone := s.encDone
	s.streamCancel = nil
	s.isoDone = nil
	s.encDone = nil
	s.streamMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if dev := s.device(); dev != nil {
		dev.DisableEndpoint(s.cfg.EPOutAddr)
		dev.KickWorkers()
	}

	if isoDone != nil {
		select {
		case <-isoDone:
		case <-time.After(300 * time.Millisecond):
			if dev := s.device(); dev != nil {
				dev.KickWorkers()
			}
			select {
			case <-isoDone:
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
	if waitEncoder && encDone != nil {
		select {
		case <-encDone:
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

// isoReadLoop 绑定独立 OS 线程，零堆分配收取 1ms ISO OUT PCM 包。
func (s *UAC1Sink) isoReadLoop(ctx context.Context, dev *usbgadget.Device, pcmCh chan<- pcmPacket, stats *streamStats, done chan<- struct{}) {
	defer close(done)
	defer close(pcmCh)
	defer dev.RegisterWorker()()

	var pkt pcmPacket
	for {
		if ctx.Err() != nil {
			return
		}
		n, err := dev.EPRead(s.cfg.EPOutAddr, pkt.buf[:])
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(err, syscall.EINTR) || errors.Is(err, syscall.EXDEV) {
				stats.isoErrs.Add(1)
				continue // EXDEV 是漏帧，立刻继续读，绝不 sleep
			}
			stats.isoErrs.Add(1)
			if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.ESHUTDOWN) ||
				errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EINVAL) {
				time.Sleep(1 * time.Millisecond)
				continue
			}
			log.Printf("[usb-audio] ISO EP 0x%02x read error: %v", s.cfg.EPOutAddr, err)
			continue
		}

		n &^= 3
		if n <= 0 {
			continue
		}
		stats.isoPkts.Add(1)
		stats.pcmBytes.Add(uint64(n))
		pkt.n = n

		select {
		case pcmCh <- pkt:
		default:
			stats.drops.Add(1)
		}
	}
}
func (s *UAC1Sink) encodeLoop(ctx context.Context, pcmCh <-chan pcmPacket, stats *streamStats, done chan<- struct{}) {
	defer close(done)

	var (
		transcoder *opusTranscoder
		batch      [4096]byte
		batchLen   int

		loggedPkts int
		prevPTS    uint64
	)
	defer func() {
		if transcoder != nil {
			transcoder.Close()
		}
	}()

	for pkt := range pcmCh {
		if ctx.Err() != nil {
			return
		}
		if transcoder == nil {
			var err error
			transcoder, err = startPCMToOpus(ctx, s.cfg.FFmpegPath, s.cfg.StreamStart, func(opusPkt []byte, pts uint64) {
				nowNs := time.Now().UnixNano()
				var gapUs int64
				if prev := stats.lastOpusNs.Swap(nowNs); prev > 0 {
					gapUs = (nowNs - prev) / 1000
					for {
						old := stats.maxOpusGapUs.Load()
						if gapUs <= old || stats.maxOpusGapUs.CompareAndSwap(old, gapUs) {
							break
						}
					}
				}
				if loggedPkts < 10 {
					log.Printf("[usb-audio] pkt#%d len=%d pts=%d dPTS=%d gap=%.1fms",
						loggedPkts, len(opusPkt), pts, pts-prevPTS, float64(gapUs)/1000.0)
					loggedPkts++
				}
				prevPTS = pts
				stats.opusPkts.Add(1)
				if s.cfg.OnFrame != nil {
					s.cfg.OnFrame(sdriver.AVBox{
						Data: opusPkt,
						PTS:  pts,
						Type: 1,
					})
				}
			})
			if err != nil {
				log.Printf("[usb-audio] start PCM->Opus transcoder failed: %v", err)
				return
			}
			log.Printf("[usb-audio] PCM->Opus streaming active")
		}

		data := pkt.buf[:pkt.n]
		applyGainQ15(data, s.gainQ15.Load())

		copy(batch[batchLen:], data)
		batchLen += len(data)
		if batchLen < 768 {
			continue // 攒满 20ms (3840B) 再写一次 pipe，避免 1000 次/秒碎包写入
		}

		if err := transcoder.Write(batch[:batchLen]); err != nil {
			if ctx.Err() == nil {
				log.Printf("[usb-audio] write PCM to ffmpeg failed: %v", err)
			}
			return
		}
		batchLen = 0
	}
}

func (s *UAC1Sink) setMuted(m bool) {
	s.volMu.Lock()
	s.muted = m
	vol := s.volDB
	s.volMu.Unlock()
	s.recomputeGain(m, vol)
}

func (s *UAC1Sink) setVolume(v int16) {
	if v < uac1VolMin {
		v = uac1VolMin
	}
	if v > uac1VolMax {
		v = uac1VolMax
	}
	s.volMu.Lock()
	s.volDB = v
	m := s.muted
	s.volMu.Unlock()
	s.recomputeGain(m, v)
}

func (s *UAC1Sink) recomputeGain(muted bool, vol int16) {
	if muted || vol <= uac1VolMin {
		s.gainQ15.Store(0)
		return
	}
	if vol >= 0 {
		s.gainQ15.Store(32768)
		return
	}
	gain := int32(math.Round(math.Pow(10, float64(vol)/5120.0) * 32768.0))
	if gain < 0 {
		gain = 0
	}
	if gain > 32768 {
		gain = 32768
	}
	s.gainQ15.Store(gain)
}

func applyGainQ15(pcm []byte, gain int32) {
	if gain >= 32768 {
		return
	}
	if gain <= 0 {
		clear(pcm)
		return
	}
	for i := 0; i+1 < len(pcm); i += 2 {
		sample := int16(binary.LittleEndian.Uint16(pcm[i : i+2]))
		scaled := (int32(sample) * gain) >> 15
		binary.LittleEndian.PutUint16(pcm[i:i+2], uint16(int16(scaled)))
	}
}

// ---------------- Standalone UAC1 Device (View Only 模式专用) ----------------

var standaloneUAC1DeviceDesc = []byte{
	0x12, 0x01, 0x00, 0x02,
	0xEF, 0x02, 0x01, // Miscellaneous / Common Class / IAD
	0x40,
	0x6B, 0x1D, // VID 0x1D6B
	0x01, 0x01, // PID 0x0101 (Audio Gadget)
	0x00, 0x01,
	0x01, 0x02, 0x03,
	0x01,
}

var standaloneUAC1BaseConfig = []byte{
	0x09, 0x02, 0x09, 0x00,
	0x00, // bNumInterfaces 由 AppendUAC1ToConfig 自动 +2
	0x01, 0x00, 0xC0, 0xFA,
}

// StandaloneUAC1 在 View Only 模式下单独模拟一个标准 UAC1 USB 声卡。
type StandaloneUAC1 struct {
	gadget *usbgadget.Device
	sink   *UAC1Sink
	once   sync.Once
}

func StartStandaloneUAC1(parent context.Context, streamStart time.Time, onFrame func(box sdriver.AVBox)) (*StandaloneUAC1, error) {
	const (
		acIface   byte = 0
		asIface   byte = 1
		epOutAddr byte = 0x01
	)

	sink, err := NewUAC1Sink(UAC1Config{
		ACIface:     acIface,
		ASIface:     asIface,
		EPOutAddr:   epOutAddr,
		StreamStart: streamStart,
		OnFrame:     onFrame,
	})
	if err != nil {
		return nil, err
	}

	spec := usbgadget.Spec{
		Name:       "usb-audio",
		Speed:      usbgadget.SpeedFull,
		DeviceDesc: standaloneUAC1DeviceDesc,
		ConfigDesc: AppendUAC1ToConfig(standaloneUAC1BaseConfig, acIface, asIface, epOutAddr, 0x04),
		Strings: map[byte][]byte{
			0x00: {0x04, 0x03, 0x09, 0x04},
			0x01: usbgadget.BuildUTF16StringDesc("Scrmux"),
			0x02: usbgadget.BuildUTF16StringDesc("Scrmux USB Audio"),
			0x03: usbgadget.BuildUTF16StringDesc("SCRMUX-UAC1-0001"),
			0x04: usbgadget.BuildUTF16StringDesc("Audio"),
		},
		MaxPowerUnits: 250,
	}

	dev, err := usbgadget.Start(parent, spec, usbgadget.Hooks{
		OnClassControl: sink.HandleClassControl,
		OnSetInterface: sink.HandleSetInterface,
		OnReset:        sink.OnReset,
	})
	if err != nil {
		return nil, err
	}
	sink.Attach(dev)

	return &StandaloneUAC1{
		gadget: dev,
		sink:   sink,
	}, nil
}

func (u *StandaloneUAC1) Close() error {
	u.once.Do(func() {
		if u.gadget != nil {
			u.gadget.BeginClose()
		}
		if u.sink != nil {
			u.sink.Close()
		}
		if u.gadget != nil {
			u.gadget.FinishClose()
		}
	})
	return nil
}
