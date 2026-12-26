// pro2_hid_linux.go
package rockchiphdmirx

import (
	"context"
	"encoding/hex"
	"errors"
	"log"
	"scrmux/sdriver"
	"sync"
	"syscall"
	"time"
)

// Moonlight / Sunshine GamepadEvent.Buttons bit definitions.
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
	gsBtnA        uint32 = 0x1000 // Bottom
	gsBtnB        uint32 = 0x2000 // Right
	gsBtnX        uint32 = 0x4000 // Left
	gsBtnY        uint32 = 0x8000 // Top
	gsBtnTouchpad uint32 = 0x00100000
	gsBtnMisc     uint32 = 0x00200000

	gsBtnC uint32 = 0x00400000
)

type pro2InputState struct {
	buttons uint32
	lt      uint8
	rt      uint8
	lx      int16
	ly      int16
	rx      int16
	ry      int16
}

type pro2Controller struct {
	gadget   *pro2Gadget
	proto    *pro2Protocol
	swapABXY bool // true = Nintendo physical layout (Xbox A->B, B->A, X->Y, Y->X)
	invertY  bool

	waker    *bleWaker
	lastHome bool

	stateMu sync.RWMutex
	state   pro2InputState

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

func startPro2Controller(parent context.Context, localBTAddr [6]byte, bondPath string, swapABXY, invertY bool, onConsoleMAC func([6]byte)) (*pro2Controller, error) {
	proto := newPro2Protocol(localBTAddr, bondPath, onConsoleMAC)
	waker := newBLEWaker("hci0")
	gadget, err := startPro2Gadget(parent, pro2Serial, proto)
	if err != nil {
		return nil, err
	}
	gadget.SetOnActivity(waker.CancelWake)
	ctx, cancel := context.WithCancel(parent)
	c := &pro2Controller{
		gadget:   gadget,
		proto:    proto,
		swapABXY: swapABXY,
		invertY:  invertY,
		ctx:      ctx,
		cancel:   cancel,
		waker:    waker,
	}

	c.wg.Add(3)
	go c.bulkLoop()
	go c.hidOutLoop()
	go c.hidInLoop()
	return c, nil
}

func (c *pro2Controller) Update(e sdriver.GamepadEvent) {
	c.stateMu.Lock()
	if (e.ActiveGamepadMask & (1 << (e.ControllerNumber & 0x03))) == 0 {
		c.state = pro2InputState{}
	} else {
		c.state = pro2InputState{
			buttons: e.Buttons,
			lt:      e.LeftTrigger,
			rt:      e.RightTrigger,
			lx:      e.LeftStickX,
			ly:      e.LeftStickY,
			rx:      e.RightStickX,
			ry:      e.RightStickY,
		}
	}
	c.stateMu.Unlock()
}

func (c *pro2Controller) ResetInput() {
	c.stateMu.Lock()
	c.state = pro2InputState{}
	c.stateMu.Unlock()
}

func (c *pro2Controller) Close() {
	c.once.Do(func() {
		c.cancel()
		if c.gadget != nil {
			c.gadget.BeginClose()
		}

		if c.waker != nil {
			c.waker.Close()
		}

		done := make(chan struct{})
		go func() {
			c.wg.Wait()
			close(done)
		}()

		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
	waitWorkers:
		for {
			select {
			case <-done:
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
}

// bulkLoop reads commands from Interface 1 Bulk OUT (ep1) and sends replies on Bulk IN (ep2).
func (c *pro2Controller) bulkLoop() {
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

		n, err := c.gadget.ReadBulk(rawBuf[:])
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

		written, werr := c.gadget.WriteBulk(reply)
		log.Printf("[pro2-bulk] TX (%dB, wrote=%dB): %s", len(reply), written, hex.EncodeToString(reply))
		if werr != nil && c.ctx.Err() == nil {
			log.Printf("[pro2-bulk] ep2 IN write error: %v", werr)
		}
	}
}

// hidOutLoop drains rumble/output reports (0x02) on Interface 0 Interrupt OUT so host never stalls.
func (c *pro2Controller) hidOutLoop() {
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
		n, err := c.gadget.ReadHID(buf[:])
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
		if n > 0 {
			log.Printf("[pro2-hid] RX (%dB): %s", n, hex.EncodeToString(buf[:n]))
		}
	}
}

// hidInLoop streams 64-byte HID input reports every 4ms once enabled by host 0x03/0x0D.
func (c *pro2Controller) hidInLoop() {
	defer c.wg.Done()
	ticker := time.NewTicker(4 * time.Millisecond)
	defer ticker.Stop()

	var counter byte
	var pkt [64]byte

	var lastSticks [4]int16

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			if !c.gadget.IsConfigured() {
				continue
			}
			enabled, reportID, featureMask := c.proto.ReportingState()
			if !enabled {
				continue
			}

			c.stateMu.RLock()
			st := c.state
			c.stateMu.RUnlock()

			counter++
			if reportID == 0x05 {
				c.packReport05(&pkt, counter, st)
			} else {
				c.packReport09(&pkt, counter, featureMask, st)
			}
			// ============
			curSticks := [4]int16{st.lx, st.ly, st.rx, st.ry}
			if curSticks != lastSticks {
				lastSticks = curSticks
				// log.Printf("[pro2-hid] TX stick pkt[0:16]=%s (lx=%d ly=%d rx=%d ry=%d)",
				// hex.EncodeToString(pkt[:16]), st.lx, st.ly, st.rx, st.ry)
			}
			// ===============
			if err := c.gadget.WriteHID(pkt[:]); err != nil &&
				!errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.ESHUTDOWN) {
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
}

// packReport09 encodes the default 64-byte Switch 2 Pro Controller HID report (ID 0x09).
func (c *pro2Controller) packReport09(pkt *[64]byte, counter byte, featureMask uint32, st pro2InputState) {
	clear(pkt[:])
	pkt[0] = 0x09
	pkt[1] = counter
	pkt[2] = 0x25

	b := st.buttons
	btnB, btnA, btnY, btnX := c.resolveABXY(b)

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

	// Byte 5: system & back buttons (Home, Capture, GR, GL, C)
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

	packStick12(pkt[6:9], scaleAxis12(st.lx, false), scaleAxis12(st.ly, c.invertY))
	packStick12(pkt[9:12], scaleAxis12(st.rx, false), scaleAxis12(st.ry, c.invertY))

	pkt[12] = 0x30
}

// packReport05 encodes the alternate 64-byte HID report (ID 0x05) if selected by host 0x03/0x0A.
func (c *pro2Controller) packReport05(pkt *[64]byte, counter byte, st pro2InputState) {
	clear(pkt[:])
	pkt[0] = 0x05
	pkt[1] = counter
	pkt[2] = 0x90

	b := st.buttons
	btnB, btnA, btnY, btnX := c.resolveABXY(b)

	// Byte 4: right buttons (Y=0x01, X=0x02, B=0x04, A=0x08, R=0x40, ZR=0x80)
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

	// Byte 5: shared buttons (-, +, RS, LS, Home, Capture)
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

	// Byte 6: left buttons (Down=0x01, Up=0x02, Right=0x04, Left=0x08, L=0x40, ZL=0x80)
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

	packStick12(pkt[10:13], scaleAxis12(st.lx, false), scaleAxis12(st.ly, c.invertY))
	packStick12(pkt[13:16], scaleAxis12(st.rx, false), scaleAxis12(st.ry, c.invertY))
}

func (c *pro2Controller) resolveABXY(b uint32) (btnB, btnA, btnY, btnX bool) {
	if c.swapABXY {
		// Physical Nintendo layout: Xbox A(bottom)->B, B(right)->A, X(left)->Y, Y(top)->X.
		return (b & gsBtnA) != 0, (b & gsBtnB) != 0, (b & gsBtnX) != 0, (b & gsBtnY) != 0
	}
	return (b & gsBtnB) != 0, (b & gsBtnA) != 0, (b & gsBtnY) != 0, (b & gsBtnX) != 0
}

func scaleAxis12(v int16, invert bool) uint16 {
	val := int32(v)
	if invert {
		val = -val
		if val > 32767 {
			val = 32767
		}
	}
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
