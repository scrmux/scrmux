// driver_linux.go
package rockchiphdmirx

import (
	"context"
	"fmt"
	"io"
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

	audioMu     sync.Mutex
	audioCloser io.Closer // 独立音频后端（BTA2DPSink 或 View Only 下的 StandaloneUAC1）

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

	nativeVideoEncPath, err := releaseNativeVideoEncoder()
	if err != nil {
		return nil, err
	}
	log.Printf("[rockchip-hdmirx] using zero-copy DMABUF encoder: %s", nativeVideoEncPath)

	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()

	meta := sdriver.MediaMeta{
		VideoCodec: cfg.VideoCodec,
		Width:      defaultWidth,
		Height:     defaultHeight,
	}
	if cfg.SupportsAudio() {
		meta.AudioCodec = consts.CODEC_TYPE_OPUS
	}

	d := &Driver{
		cfg:         cfg,
		streamStart: now,
		videoChan:   make(chan sdriver.AVBox, 6),
		audioChan:   make(chan sdriver.AVBox, 16),
		msgChan:     make(chan sdriver.Event, 32),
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
			FPS:           0, // Let the encoder detect the frame rate automatically
			NativeEncPath: nativeVideoEncPath,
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
		d.startIOBackends()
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
	if d.cfg.SupportsAudio() {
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
		audioCloser := d.audioCloser
		d.audioCloser = nil
		d.audioMu.Unlock()

		d.inputMu.Lock()
		backend := d.input
		d.input = input.NopBackend{}
		d.inputMu.Unlock()

		var wg sync.WaitGroup
		if audioCloser != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = audioCloser.Close()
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

func (d *Driver) startIOBackends() {
	wantUSBAudio := d.cfg.AudioSource == AudioSourceUSB

	var (
		backend input.Backend
		err     error
	)

	switch d.cfg.DeviceType {
	case DeviceTypeSwitch:
		var uac *audio.UAC1Sink
		if wantUSBAudio {
			uac = d.newCompositeUAC1(switchpro2.AudioACIface, switchpro2.AudioASIface, switchpro2.AudioEPOutAddr)
		}
		backend, err = switchpro2.Start(d.ctx, switchpro2.Config{
			HCIDevice: d.cfg.HCIDevice,
			BondPath:  d.cfg.BondPath,
			Audio:     uac,
			OnRumble:  d.onRumble,
		})

	case DeviceTypePC:
		var uac *audio.UAC1Sink
		if wantUSBAudio {
			uac = d.newCompositeUAC1(usbkm.AudioACIface, usbkm.AudioASIface, usbkm.AudioEPOutAddr)
		}
		backend, err = usbkm.Start(d.ctx, usbkm.Config{
			Audio: uac,
		})

	case DeviceTypeViewOnly:
		if wantUSBAudio {
			standalone, aerr := audio.StartStandaloneUAC1(d.ctx, d.streamStart, d.trySendAudioBox)
			if aerr != nil {
				d.notifyWarning(fmt.Sprintf("[usb-audio] USB audio unavailable: %v", aerr))
			} else {
				d.setAudioCloser(standalone)
			}
		}
	}

	if err != nil {
		d.notifyWarning(fmt.Sprintf("[rockchip-hdmirx] input backend for %q unavailable: %v", d.cfg.DeviceType, err))
	} else if backend != nil {
		d.inputMu.Lock()
		d.input = backend
		d.inputMu.Unlock()
	}

	if d.cfg.AudioSource == AudioSourceBluetooth {
		sink, berr := audio.StartBTA2DP(d.ctx, audio.BTA2DPConfig{
			HCIDevice:   d.cfg.HCIDevice,
			Alias:       d.cfg.BTAudioName,
			StreamStart: d.streamStart,
			OnFrame:     d.trySendAudioBox,
		})
		if berr != nil {
			d.notifyWarning(fmt.Sprintf("[bt-audio] Bluetooth audio unavailable: %v", berr))
		} else {
			d.setAudioCloser(sink)
		}
	}
}

func (d *Driver) newCompositeUAC1(acIface, asIface, epOutAddr byte) *audio.UAC1Sink {
	sink, err := audio.NewUAC1Sink(audio.UAC1Config{
		ACIface:     acIface,
		ASIface:     asIface,
		EPOutAddr:   epOutAddr,
		StreamStart: d.streamStart,
		OnFrame:     d.trySendAudioBox,
	})
	if err != nil {
		d.notifyWarning(fmt.Sprintf("[usb-audio] USB audio disabled: %v", err))
		return nil
	}
	return sink
}

func (d *Driver) setAudioCloser(c io.Closer) {
	d.audioMu.Lock()
	d.audioCloser = c
	d.audioMu.Unlock()
}

func (d *Driver) notifyWarning(msg string) {
	log.Print(msg)
	select {
	case d.msgChan <- sdriver.TextMsgEvent{Msg: msg}:
	default:
	}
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

func (d *Driver) onRumble(strong, weak uint8, durationMs uint16) {
	evt := sdriver.VibrationEvent{
		ControllerNumber: 0,
		StrongMagnitude:  strong,
		WeakMagnitude:    weak,
		DurationMs:       durationMs,
	}
	d.sendMu.RLock()
	defer d.sendMu.RUnlock()
	if d.closed {
		return
	}
	select {
	case d.msgChan <- evt:
		return
	default:
	}
	// 队列满时如果是停震包，挤掉一条旧事件确保停震必达
	if strong == 0 && weak == 0 {
		select {
		case <-d.msgChan:
		default:
		}
		select {
		case d.msgChan <- evt:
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
