// driver_linux.go
package rockchiphdmirx

import (
	"context"
	"log"
	"scrmux/sdriver"
	"scrmux/sdriver/rockchip-hdmirx/internal/input"
	"scrmux/sdriver/rockchip-hdmirx/internal/input/switchpro2"
	"scrmux/sdriver/rockchip-hdmirx/internal/input/usbkm"
	"scrmux/sdriver/rockchip-hdmirx/internal/video"
	"sync"
)

type Driver struct {
	cfg Config

	videoChan   chan sdriver.AVBox
	audioChan   chan sdriver.AVBox
	msgChan     chan sdriver.Event
	controlChan chan sdriver.Event

	video *video.Pipeline

	inputMu sync.RWMutex
	input   input.Backend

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

	d := &Driver{
		cfg:         cfg,
		videoChan:   make(chan sdriver.AVBox, 6),
		audioChan:   make(chan sdriver.AVBox, 16),
		msgChan:     make(chan sdriver.Event, 10),
		controlChan: make(chan sdriver.Event, 1),
		input:       input.NopBackend{},
		ctx:         ctx,
		cancel:      cancel,
		videoDone:   make(chan struct{}),
		meta: sdriver.MediaMeta{
			VideoCodec: cfg.VideoCodec,
			Width:      defaultWidth,
			Height:     defaultHeight,
			FPS:        uint32(cfg.FPS),
		},
	}

	// 启动前做一次最佳努力分辨率探测（无信号不报错）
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
	case DeviceTypePC:
		abilities |= sdriver.ABILITY_CAN_INPUT
	case DeviceTypeSwitch:
		abilities |= sdriver.ABILITY_CAN_GAMEPAD
	}
	// 后续蓝牙音频管线接入后启用：
	// if d.cfg.BTAudio {
	// 	abilities |= sdriver.ABILITY_CAN_AUDIO
	// }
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

		d.inputMu.Lock()
		backend := d.input
		d.input = input.NopBackend{}
		d.inputMu.Unlock()

		if backend != nil {
			_ = backend.Close()
		}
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
	// 通道满时淘汰一帧旧数据，确保新关键帧不被丢弃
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
