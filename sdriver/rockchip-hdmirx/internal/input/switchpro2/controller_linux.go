// internal/input/switchpro2/controller_linux.go
package switchpro2

import (
	"context"
	"encoding/hex"
	"errors"
	"log"
	"scrmux/sdriver"
	"scrmux/sdriver/rockchip-hdmirx/internal/audio"
	"scrmux/sdriver/rockchip-hdmirx/internal/bt"
	"scrmux/sdriver/rockchip-hdmirx/internal/usbgadget"
	"sync"
	"syscall"
	"time"
)

// Moonlight / Sunshine GamepadEvent.Buttons 位定义（按物理布局）。
const (
	gsBtnUp       uint32 = 0x0001
	gsBtnDown     uint32 = 0x0002
	gsBtnLeft     uint32 = 0x0004
	gsBtnRight    uint32 = 0x0008
	gsBtnPlay     uint32 = 0x0010 // Start / Plus
	gsBtnBack     uint32 = 0x0020 // Back / Minus
	gsBtnLS       uint32 = 0x0040
	gsBtnRS       uint32 = 0x0080
	gsBtnLB       uint32 = 0x0100 // L
	gsBtnRB       uint32 = 0x0200 // R
	gsBtnSpecial  uint32 = 0x0400 // Guide / HOME
	gsBtnA        uint32 = 0x1000 // Bottom -> Switch B
	gsBtnB        uint32 = 0x2000 // Right  -> Switch A
	gsBtnX        uint32 = 0x4000 // Left   -> Switch Y
	gsBtnY        uint32 = 0x8000 // Top    -> Switch X
	gsBtnTouchpad uint32 = 0x00100000
	gsBtnMisc     uint32 = 0x00200000
	gsBtnC        uint32 = 0x00400000
)

type Config struct {
	HCIDevice string
	BondPath  string
	Audio     *audio.UAC1Sink
	OnRumble  RumbleCallback
}

type inputState struct {
	buttons uint32
	lt      uint8
	rt      uint8
	lx      int16
	ly      int16
	rx      int16
	ry      int16
}

// Controller 实现 Switch 2 Pro 手柄 USB 模拟及休眠 BLE 唤醒（满足 input.Backend）。
type Controller struct {
	gadget *usbgadget.Device
	proto  *protocol
	waker  *bt.Waker
	audio  *audio.UAC1Sink
	rumble *rumbleTracker

	stateMu  sync.RWMutex
	state    inputState
	lastHome bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

func Start(parent context.Context, cfg Config) (*Controller, error) {
	localMAC, err := bt.ReadLocalAddr(cfg.HCIDevice)
	if err != nil {
		log.Printf("[pro2-usb] warning: unable to read %s MAC (%v), using fallback", cfg.HCIDevice, err)
		localMAC = [6]byte{0x94, 0x53, 0xFF, 0xED, 0xED, 0xE1}
	}

	waker := bt.NewWaker(cfg.HCIDevice)
	proto := newProtocol(localMAC, cfg.BondPath, waker.SetConsoleMAC)

	hooks := usbgadget.Hooks{
		OnVendorControl: proto.HandleEP0Vendor,
		OnReset: func() {
			proto.ResetSession()
			if cfg.Audio != nil {
				cfg.Audio.OnReset()
			}
		},
		OnActivity: waker.CancelWake,
	}
	if cfg.Audio != nil {
		hooks.OnClassControl = cfg.Audio.HandleClassControl
		hooks.OnSetInterface = cfg.Audio.HandleSetInterface
	}

	gadget, err := usbgadget.Start(parent, buildGadgetSpec(pro2Serial, cfg.Audio), hooks)
	if err != nil {
		waker.Close()
		return nil, err
	}
	if cfg.Audio != nil {
		cfg.Audio.Attach(gadget)
	}

	ctx, cancel := context.WithCancel(parent)
	c := &Controller{
		gadget: gadget,
		proto:  proto,
		waker:  waker,
		audio:  cfg.Audio,
		ctx:    ctx,
		cancel: cancel,
		rumble: newRumbleTracker(cfg.OnRumble),
	}

	c.wg.Add(3)
	go c.bulkLoop()
	go c.hidOutLoop()
	go c.hidInLoop()
	return c, nil
}

func (c *Controller) HandleEvent(event sdriver.Event) error {
	e, ok := event.(sdriver.GamepadEvent)
	if !ok {
		return nil
	}

	c.stateMu.Lock()
	if (e.ActiveGamepadMask & (1 << (e.ControllerNumber & 0x03))) == 0 {
		c.state = inputState{}
	} else {
		c.state = inputState{
			buttons: e.Buttons,
			lt:      e.LeftTrigger,
			rt:      e.RightTrigger,
			lx:      e.LeftStickX,
			ly:      e.LeftStickY,
			rx:      e.RightStickX,
			ry:      e.RightStickY,
		}
	}
	homeNow := (c.state.buttons & gsBtnSpecial) != 0
	homeEdge := homeNow && !c.lastHome
	c.lastHome = homeNow
	c.stateMu.Unlock()

	if homeEdge && c.waker != nil {
		reporting, _, _ := c.proto.ReportingState()
		if !c.gadget.IsConfigured() || c.gadget.IsSuspended() || !reporting {
			c.waker.TriggerWake(c.ctx)
		}
	}
	return nil
}

func (c *Controller) Reset() {
	c.stateMu.Lock()
	c.state = inputState{}
	c.lastHome = false
	c.rumble.Reset()
	c.stateMu.Unlock()
}

// Close() 中按顺序释放音频并给 waitWorkers 加上 1.5s 超时：
func (c *Controller) Close() error {
	c.once.Do(func() {
		c.cancel()
		if c.gadget != nil {
			c.gadget.BeginClose()
		}
		if c.audio != nil {
			c.audio.Close()
		}
		if c.waker != nil {
			c.waker.Close()
		}
		if c.rumble != nil {
			c.rumble.Close()
		}

		done := make(chan struct{})
		go func() {
			c.wg.Wait()
			close(done)
		}()

		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		deadline := time.NewTimer(1500 * time.Millisecond)
		defer deadline.Stop()
	waitWorkers:
		for {
			select {
			case <-done:
				break waitWorkers
			case <-deadline.C:
				log.Printf("[pro2-usb] warning: workers timeout, forcing gadget close")
				break waitWorkers
			case <-ticker.C:
				if c.gadget != nil {
					c.gadget.KickWorkers()
				}
			}
		}

		if c.gadget != nil {
			c.gadget.FinishClose()
		}
	})
	return nil
}

func (c *Controller) bulkLoop() {
	defer c.wg.Done()
	defer c.gadget.RegisterWorker()()

	var rawBuf [128]byte
	for {
		if c.ctx.Err() != nil {
			return
		}
		if !c.gadget.IsConfigured() {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		n, err := c.gadget.EPRead(epAddrBulkOut, rawBuf[:])
		if err != nil {
			if c.ctx.Err() != nil {
				return
			}
			if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.ESHUTDOWN) ||
				errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) ||
				errors.Is(err, syscall.EINTR) || errors.Is(err, syscall.EINVAL) {
				time.Sleep(30 * time.Millisecond)
				continue
			}
			log.Printf("[pro2-bulk] ep2 OUT read error: %v", err)
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if n == 0 {
			continue
		}

		log.Printf("[pro2-bulk] RX (%dB): %s", n, hex.EncodeToString(rawBuf[:n]))
		reply := c.proto.HandleBulkCommand(rawBuf[:n])
		if len(reply) == 0 {
			continue
		}
		log.Printf("[pro2-bulk] TX reply: %s", hex.EncodeToString(reply))
		written, werr := c.gadget.EPWriteAll(epAddrBulkIn, reply)
		log.Printf("[pro2-bulk] TX (%dB, wrote=%dB): %s", len(reply), written, hex.EncodeToString(reply))
		if werr != nil && c.ctx.Err() == nil {
			log.Printf("[pro2-bulk] ep2 IN write error: %v", werr)
		}
	}
}

func (c *Controller) hidOutLoop() {
	defer c.wg.Done()
	defer c.gadget.RegisterWorker()()

	var buf [64]byte
	for {
		if c.ctx.Err() != nil {
			return
		}
		if !c.gadget.IsConfigured() {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		n, err := c.gadget.EPRead(epAddrHIDOut, buf[:])
		if err != nil {
			if c.ctx.Err() != nil {
				return
			}
			if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.ESHUTDOWN) ||
				errors.Is(err, syscall.EINTR) || errors.Is(err, syscall.EINVAL) {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		c.rumble.FeedPacket(buf[:n])
		// if n > 0 {
		// 	log.Printf("[pro2-hid] RX (%dB): %s", n, hex.EncodeToString(buf[:n]))
		// }
	}
}

func (c *Controller) hidInLoop() {
	defer c.wg.Done()
	defer c.gadget.RegisterWorker()()

	ticker := time.NewTicker(4 * time.Millisecond)
	defer ticker.Stop()

	var counter byte
	var pkt [64]byte

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			if !c.gadget.IsConfigured() {
				continue
			}
			enabled, reportID, _ := c.proto.ReportingState()
			if !enabled {
				continue
			}

			c.stateMu.RLock()
			st := c.state
			c.stateMu.RUnlock()

			counter++
			if reportID == 0x05 {
				packReport05(&pkt, counter, st)
			} else {
				packReport09(&pkt, counter, st)
			}

			if _, err := c.gadget.EPWrite(epAddrHIDIn, pkt[:]); err != nil &&
				!errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.ESHUTDOWN) {
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
}

// packReport09 编码默认 64 字节 Switch 2 Pro 手柄报告 (ID 0x09)。
func packReport09(pkt *[64]byte, counter byte, st inputState) {
	clear(pkt[:])
	pkt[0] = 0x09
	pkt[1] = counter
	pkt[2] = 0x25

	b := st.buttons
	btnB := (b & gsBtnA) != 0
	btnA := (b & gsBtnB) != 0
	btnY := (b & gsBtnX) != 0
	btnX := (b & gsBtnY) != 0

	// Byte 3: right cluster (B, A, Y, X, R, ZR, +, RS)
	var b3 byte
	if btnB {
		b3 |= 0x01
	}
	if btnA {
		b3 |= 0x02
	}
	if btnY {
		b3 |= 0x04
	}
	if btnX {
		b3 |= 0x08
	}
	if (b & gsBtnRB) != 0 {
		b3 |= 0x10
	}
	if st.rt > 32 {
		b3 |= 0x20
	}
	if (b & gsBtnPlay) != 0 {
		b3 |= 0x40
	}
	if (b & gsBtnRS) != 0 {
		b3 |= 0x80
	}

	// Byte 4: left cluster (Down, Right, Left, Up, L, ZL, -, LS)
	var b4 byte
	if (b & gsBtnDown) != 0 {
		b4 |= 0x01
	}
	if (b & gsBtnRight) != 0 {
		b4 |= 0x02
	}
	if (b & gsBtnLeft) != 0 {
		b4 |= 0x04
	}
	if (b & gsBtnUp) != 0 {
		b4 |= 0x08
	}
	if (b & gsBtnLB) != 0 {
		b4 |= 0x10
	}
	if st.lt > 32 {
		b4 |= 0x20
	}
	if (b & gsBtnBack) != 0 {
		b4 |= 0x40
	}
	if (b & gsBtnLS) != 0 {
		b4 |= 0x80
	}

	// Byte 5: system & back buttons (Home, Capture, C)
	var b5 byte
	if (b & gsBtnSpecial) != 0 {
		b5 |= 0x01
	}
	if (b & (gsBtnMisc | gsBtnTouchpad)) != 0 {
		b5 |= 0x02
	}
	if (b & gsBtnC) != 0 {
		b5 |= 0x10
	}

	pkt[3] = b3
	pkt[4] = b4
	pkt[5] = b5

	packStick12(pkt[6:9], scaleAxis12(st.lx), scaleAxis12(st.ly))
	packStick12(pkt[9:12], scaleAxis12(st.rx), scaleAxis12(st.ry))
	pkt[12] = 0x30
	pkt[14] = 0x05
}

// packReport05 编码备用 64 字节报告 (ID 0x05)。
func packReport05(pkt *[64]byte, counter byte, st inputState) {
	clear(pkt[:])
	pkt[0] = 0x05
	pkt[1] = counter
	pkt[2] = 0x90

	b := st.buttons
	btnB := (b & gsBtnA) != 0
	btnA := (b & gsBtnB) != 0
	btnY := (b & gsBtnX) != 0
	btnX := (b & gsBtnY) != 0

	var b4 byte
	if btnY {
		b4 |= 0x01
	}
	if btnX {
		b4 |= 0x02
	}
	if btnB {
		b4 |= 0x04
	}
	if btnA {
		b4 |= 0x08
	}
	if (b & gsBtnRB) != 0 {
		b4 |= 0x40
	}
	if st.rt > 32 {
		b4 |= 0x80
	}

	var b5 byte
	if (b & gsBtnBack) != 0 {
		b5 |= 0x01
	}
	if (b & gsBtnPlay) != 0 {
		b5 |= 0x02
	}
	if (b & gsBtnRS) != 0 {
		b5 |= 0x04
	}
	if (b & gsBtnLS) != 0 {
		b5 |= 0x08
	}
	if (b & gsBtnSpecial) != 0 {
		b5 |= 0x10
	}
	if (b & (gsBtnMisc | gsBtnTouchpad)) != 0 {
		b5 |= 0x20
	}

	var b6 byte
	if (b & gsBtnDown) != 0 {
		b6 |= 0x01
	}
	if (b & gsBtnUp) != 0 {
		b6 |= 0x02
	}
	if (b & gsBtnRight) != 0 {
		b6 |= 0x04
	}
	if (b & gsBtnLeft) != 0 {
		b6 |= 0x08
	}
	if (b & gsBtnLB) != 0 {
		b6 |= 0x40
	}
	if st.lt > 32 {
		b6 |= 0x80
	}

	pkt[4] = b4
	pkt[5] = b5
	pkt[6] = b6

	packStick12(pkt[10:13], scaleAxis12(st.lx), scaleAxis12(st.ly))
	packStick12(pkt[13:16], scaleAxis12(st.rx), scaleAxis12(st.ry))
}

func scaleAxis12(v int16) uint16 {
	val := int32(v)
	if val == 0 {
		return 0x800
	}
	scaled := 0x800 + (val*0x600)/32767
	if scaled < 0x200 {
		return 0x200
	}
	if scaled > 0xE00 {
		return 0xE00
	}
	return uint16(scaled)
}

func packStick12(dst []byte, x, y uint16) {
	dst[0] = byte(x & 0xFF)
	dst[1] = byte(((x >> 8) & 0x0F) | ((y & 0x0F) << 4))
	dst[2] = byte((y >> 4) & 0xFF)
}
