// driver_linux.go
package rockchiphdmirx

import (
	"context"
	"fmt"
	"log"
	"scrmux/consts"
	"scrmux/sdriver"
	"scrmux/sdriver/rockchip-hdmirx/internal/audio"
	"scrmux/sdriver/rockchip-hdmirx/internal/input"
	"scrmux/sdriver/rockchip-hdmirx/internal/input/switchpro2"
	"scrmux/sdriver/rockchip-hdmirx/internal/input/usbkm"
	"scrmux/sdriver/rockchip-hdmirx/internal/video"
	"sync"
	"time"
)

type Driver struct {
	cfg         Config
	streamStart time.Time

	videoChan   chan sdriver.AVBox
	audioChan   chan sdriver.AVBox
	msgChan     chan sdriver.Event
	controlChan chan sdriver.Event

	video *video.Pipeline

	inputMu sync.RWMutex
	input   input.Backend

	audioMu sync.Mutex
	btAudio *audio.BTA2DPSink

	ctx       context.Context
	cancel    context.CancelFunc
	startOnce sync.Once
	stopOnce  sync.Once
	videoDone chan struct{}

	sendMu sync.RWMutex
	closed bool

	metaMu sync.RWMutex
	meta   sdriver.MediaMeta
}

func New(rawConfig map[string]string) (*Driver, error) {
	cfg, err := parseConfig(rawConfig)
	if err != nil {
		return nil, err
	}

	device, err := video.FindDevice(cfg.Device)
	if err != nil {
		return nil, err
	}
	cfg.Device = device

	nativeEncPath, err := releaseNativeEncoder()
	if err != nil {
		return nil, err
	}
	log.Printf("[rockchip-hdmirx] using zero-copy DMABUF encoder: %s", nativeEncPath)

	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()

	meta := sdriver.MediaMeta{
		VideoCodec: cfg.VideoCodec,
		Width:      defaultWidth,
		Height:     defaultHeight,
		FPS:        uint32(cfg.FPS),
	}
	if cfg.BTAudio {
		meta.AudioCodec = consts.CODEC_TYPE_OPUS
	}

	d := &Driver{
		cfg:         cfg,
		streamStart: now,
		videoChan:   make(chan sdriver.AVBox, 6),
		audioChan:   make(chan sdriver.AVBox, 16),
		msgChan:     make(chan sdriver.Event, 10),
		controlChan: make(chan sdriver.Event, 1),
		input:       input.NopBackend{},
		ctx:         ctx,
		cancel:      cancel,
		videoDone:   make(chan struct{}),
		meta:        meta,
	}

	if sig := video.ProbeSignalDevice(cfg.Device); sig.State == video.SignalLocked {
		d.meta.Width = uint32(sig.Width)
		d.meta.Height = uint32(sig.Height)
		log.Printf("[rockchip-hdmirx] detected initial HDMI resolution %dx%d", sig.Width, sig.Height)
	}

	d.video = video.NewPipeline(
		video.Config{
			Device:        cfg.Device,
			Codec:         cfg.VideoCodec,
			BitRateBps:    cfg.BitRateBps,
			FPS:           cfg.FPS,
			NativeEncPath: nativeEncPath,
			NoSignalFrame: noSignalFrame(cfg.VideoCodec),
			StreamStart:   now,
		},
		video.Callbacks{
			OnFrame:      d.onVideoFrame,
			OnMetaChange: d.setMetaResolution,
			OnSignalLost: func() {
				d.currentInput().Reset()
			},
		},
	)

	return d, nil
}

func (d *Driver) GetReceivers() (<-chan sdriver.AVBox, <-chan sdriver.AVBox, chan sdriver.Event, chan sdriver.Event) {
	return d.videoChan, d.audioChan, d.msgChan, d.controlChan
}

func (d *Driver) Start() error {
	d.startOnce.Do(func() {
		d.startInputBackend()
		d.startAudioBackend()
		go func() {
			defer close(d.videoDone)
			defer d.closeChannels()
			d.video.Run(d.ctx)
		}()
	})
	return nil
}

func (d *Driver) SendEvent(event sdriver.Event) error {
	if _, ok := event.(sdriver.IDRReqEvent); ok {
		d.RequestIDR(true)
		return nil
	}
	return d.currentInput().HandleEvent(event)
}

func (d *Driver) RequestIDR(force bool) {
	d.video.RequestIDR()
}

func (d *Driver) Capabilities() sdriver.DriverCaps {
	abilities := sdriver.ABILITY_CAN_VIDEO
	switch d.cfg.DeviceType {
	case DeviceTypeSwitch:
		abilities |= sdriver.ABILITY_CAN_GAMEPAD
	case DeviceTypePC:
		abilities |= sdriver.ABILITY_CAN_INPUT
	}
	if d.cfg.BTAudio {
		abilities |= sdriver.ABILITY_CAN_AUDIO
	}
	return sdriver.DriverCaps{
		Abilities: byte(abilities),
		Platform:  sdriver.PLATFORM_OTHER,
		Protocol:  sdriver.PROTOCOL_OTHER,
	}
}

func (d *Driver) MediaMeta() sdriver.MediaMeta {
	d.metaMu.RLock()
	defer d.metaMu.RUnlock()
	return d.meta
}

func (d *Driver) Stop() {
	d.stopOnce.Do(func() {
		d.cancel()
		d.video.KillActive()

		d.audioMu.Lock()
		btSink := d.btAudio
		d.btAudio = nil
		d.audioMu.Unlock()

		d.inputMu.Lock()
		backend := d.input
		d.input = input.NopBackend{}
		d.inputMu.Unlock()

		var wg sync.WaitGroup
		if btSink != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = btSink.Close()
			}()
		}
		if backend != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = backend.Close()
			}()
		}
		wg.Wait()
	})
}

func (d *Driver) startInputBackend() {
	var (
		backend input.Backend
		err     error
	)

	switch d.cfg.DeviceType {
	case DeviceTypeSwitch:
		backend, err = switchpro2.Start(d.ctx, switchpro2.Config{
			HCIDevice: d.cfg.HCIDevice,
			BondPath:  d.cfg.BondPath,
		})
	case DeviceTypePC:
		backend, err = usbkm.Start(d.ctx)
	default:
		return
	}

	if err != nil {
		log.Printf("[rockchip-hdmirx] warning: input backend for %q unavailable: %v", d.cfg.DeviceType, err)
		return
	}

	d.inputMu.Lock()
	d.input = backend
	d.inputMu.Unlock()
}

func (d *Driver) startAudioBackend() {
	if !d.cfg.BTAudio {
		return
	}
	sink, err := audio.StartBTA2DP(d.ctx, audio.BTA2DPConfig{
		HCIDevice:   d.cfg.HCIDevice,
		Alias:       d.cfg.BTAudioName,
		StreamStart: d.streamStart,
		OnFrame:     d.trySendAudioBox,
	})
	if err != nil {
		msg := fmt.Sprintf("[bt-audio] Bluetooth audio unavailable: %v", err)
		log.Print(msg)
		select {
		case d.msgChan <- sdriver.TextMsgEvent{Msg: msg}:
		default:
		}
		return
	}

	d.audioMu.Lock()
	d.btAudio = sink
	d.audioMu.Unlock()
}

func (d *Driver) currentInput() input.Backend {
	d.inputMu.RLock()
	backend := d.input
	d.inputMu.RUnlock()
	if backend == nil {
		return input.NopBackend{}
	}
	return backend
}

func (d *Driver) setMetaResolution(width, height int) {
	d.metaMu.Lock()
	d.meta.Width = uint32(width)
	d.meta.Height = uint32(height)
	d.metaMu.Unlock()
}

func (d *Driver) onVideoFrame(box sdriver.AVBox, isIDR bool) bool {
	if isIDR {
		return d.sendVideoBoxFresh(box)
	}
	return d.trySendVideoBox(box)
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

func (d *Driver) trySendAudioBox(box sdriver.AVBox) {
	d.sendMu.RLock()
	defer d.sendMu.RUnlock()
	if d.closed {
		return
	}
	select {
	case d.audioChan <- box:
	default:
		// 下游消费跟不上时丢弃最旧音频包，保持实时性
		select {
		case <-d.audioChan:
		default:
		}
		select {
		case d.audioChan <- box:
		default:
		}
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
