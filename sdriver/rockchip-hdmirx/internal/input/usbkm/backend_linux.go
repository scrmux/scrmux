// internal/input/usbkm/backend_linux.go
package usbkm

import (
	"context"
	"encoding/binary"
	"errors"
	"log"
	"math"
	"scrmux/sdriver"
	"scrmux/sdriver/rockchip-hdmirx/internal/audio"
	"scrmux/sdriver/rockchip-hdmirx/internal/usbgadget"
	"sync"
	"syscall"
	"time"
)

const (
	penFlagTip      byte = 1 << 0
	penFlagBarrel   byte = 1 << 1
	penFlagSecBtn   byte = 1 << 2
	penFlagEraser   byte = 1 << 3
	penFlagInvert   byte = 1 << 4
	penFlagInRange  byte = 1 << 5
	maxPendingQueue      = 64
)

type Config struct {
	Audio *audio.UAC1Sink
}

// Backend 通过 raw-gadget 向 PC 模拟复合 USB 键鼠与数位板手写笔（满足 input.Backend）。
type Backend struct {
	gadget *usbgadget.Device
	audio  *audio.UAC1Sink

	// Keyboard state & ordered queue
	kbMu   sync.Mutex
	kbMods byte
	kbKeys []byte // 最多 6 个并发普通键
	kbCh   chan [8]byte

	// Pointer state (Rel + Abs) & coalesced queue
	ptrMu      sync.Mutex
	ptrBtns    byte
	relDX      int32
	relDY      int32
	relWheelY  int32
	relWheelX  int32
	relDirty   bool
	ptrQueue   [][]byte
	ptrAbsNext []byte
	ptrSig     chan struct{}

	// Pen state & coalesced queue
	penMu       sync.Mutex
	penTipDown  bool
	penQueue    [][10]byte
	penMoveNext [10]byte
	penMoveHas  bool
	penSig      chan struct{}

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

func Start(parent context.Context, cfg Config) (*Backend, error) {
	ctx, cancel := context.WithCancel(parent)
	b := &Backend{
		audio:  cfg.Audio,
		kbCh:   make(chan [8]byte, maxPendingQueue),
		ptrSig: make(chan struct{}, 1),
		penSig: make(chan struct{}, 1),
		ctx:    ctx,
		cancel: cancel,
	}

	hooks := usbgadget.Hooks{
		OnReset: func() {
			b.Reset()
			if cfg.Audio != nil {
				cfg.Audio.OnReset()
			}
		},
	}
	if cfg.Audio != nil {
		hooks.OnClassControl = cfg.Audio.HandleClassControl
		hooks.OnSetInterface = cfg.Audio.HandleSetInterface
	}

	gadget, err := usbgadget.Start(parent, buildGadgetSpec(cfg.Audio), hooks)
	if err != nil {
		cancel()
		return nil, err
	}
	b.gadget = gadget
	if cfg.Audio != nil {
		cfg.Audio.Attach(gadget)
	}

	b.wg.Add(3)
	go b.keyboardLoop()
	go b.pointerLoop()
	go b.penLoop()
	return b, nil
}

func (b *Backend) HandleEvent(event sdriver.Event) error {
	switch e := event.(type) {
	case sdriver.KeyEvent:
		b.handleKey(e)
	case sdriver.MouseEvent:
		b.handleMouse(e)
	case sdriver.AbsMouseEvent:
		b.handleAbsMouse(e)
	case sdriver.TouchEvent:
		b.handleTouchAsAbsMouse(e)
	case sdriver.PenEvent:
		b.handlePen(e)
	}
	return nil
}

// Reset 清除全部按键、鼠标按钮与手写笔状态，并下发释放报告避免卡键。
func (b *Backend) Reset() {
	// 1. 释放键盘
	b.kbMu.Lock()
	hadKB := b.kbMods != 0 || len(b.kbKeys) > 0
	b.kbMods = 0
	b.kbKeys = b.kbKeys[:0]
	b.kbMu.Unlock()
	if hadKB {
		b.pushKBReport([8]byte{})
	}

	// 2. 释放鼠标按键（不归零绝对坐标，避免光标跳回左上角）
	b.ptrMu.Lock()
	hadBtns := b.ptrBtns != 0
	b.ptrBtns = 0
	b.relDX, b.relDY, b.relWheelX, b.relWheelY = 0, 0, 0, 0
	b.relDirty = false
	b.ptrQueue = b.ptrQueue[:0]
	b.ptrAbsNext = nil
	if hadBtns {
		b.ptrQueue = append(b.ptrQueue, packRelMouse(0, 0, 0, 0, 0))
	}
	b.ptrMu.Unlock()
	if hadBtns {
		b.notifyPtr()
	}

	// 3. 释放手写笔（离区）
	b.penMu.Lock()
	wasDown := b.penTipDown || b.penMoveHas || len(b.penQueue) > 0
	b.penTipDown = false
	b.penQueue = b.penQueue[:0]
	b.penMoveHas = false
	if wasDown {
		b.penQueue = append(b.penQueue, packPen(0, 0, 0, 0, 0, 0))
	}
	b.penMu.Unlock()
	if wasDown {
		b.notifyPen()
	}
}

func (b *Backend) Close() error {
	b.once.Do(func() {
		b.cancel()
		if b.gadget != nil {
			b.gadget.BeginClose()
		}
		if b.audio != nil {
			b.audio.Close()
		}

		done := make(chan struct{})
		go func() {
			b.wg.Wait()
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
				log.Printf("[usbkm] warning: workers timeout, forcing gadget close")
				break waitWorkers
			case <-ticker.C:
				if b.gadget != nil {
					b.gadget.KickWorkers()
				}
			}
		}

		if b.gadget != nil {
			b.gadget.FinishClose()
		}
	})
	return nil
}

// ---------------- Keyboard ----------------

func (b *Backend) handleKey(e sdriver.KeyEvent) {
	isDown := e.Action == sdriver.INPUT_ACTION_DOWN
	isUp := e.Action == sdriver.INPUT_ACTION_UP || e.Action == sdriver.INPUT_ACTION_CANCEL
	if !isDown && !isUp {
		return
	}

	b.kbMu.Lock()
	changed := false

	if modBit, ok := androidModifierMap[e.KeyCode]; ok {
		prev := b.kbMods
		if isDown {
			b.kbMods |= modBit
		} else {
			b.kbMods &^= modBit
		}
		changed = b.kbMods != prev
	} else if usage, ok := androidKeyToHID[e.KeyCode]; ok {
		if isDown {
			found := false
			for _, k := range b.kbKeys {
				if k == usage {
					found = true
					break
				}
			}
			if !found {
				if len(b.kbKeys) >= 6 {
					// 满 6 键时淘汰最早按下的键，保持最新按键响应
					copy(b.kbKeys, b.kbKeys[1:])
					b.kbKeys[5] = usage
				} else {
					b.kbKeys = append(b.kbKeys, usage)
				}
				changed = true
			}
		} else {
			for i, k := range b.kbKeys {
				if k == usage {
					b.kbKeys = append(b.kbKeys[:i], b.kbKeys[i+1:]...)
					changed = true
					break
				}
			}
		}
	}

	var report [8]byte
	if changed {
		report[0] = b.kbMods
		copy(report[2:], b.kbKeys)
	}
	b.kbMu.Unlock()

	if changed {
		b.pushKBReport(report)
	}
}

func (b *Backend) pushKBReport(rep [8]byte) {
	select {
	case b.kbCh <- rep:
	default:
		// 队列满时挤掉最旧一帧，优先保证最新按键状态
		select {
		case <-b.kbCh:
		default:
		}
		select {
		case b.kbCh <- rep:
		default:
		}
	}
}

func (b *Backend) keyboardLoop() {
	defer b.wg.Done()
	defer b.gadget.RegisterWorker()()

	for {
		select {
		case <-b.ctx.Done():
			return
		case rep := <-b.kbCh:
			b.writeEP(epAddrKeyboard, rep[:])
		}
	}
}

// ---------------- Pointer (Rel + Abs Mouse & Touch) ----------------

func (b *Backend) handleMouse(e sdriver.MouseEvent) {
	mask := mapMouseButtons(e.Buttons)

	b.ptrMu.Lock()
	prevBtns := b.ptrBtns
	btnEvent := false

	switch e.Action {
	case sdriver.INPUT_ACTION_DOWN:
		b.ptrBtns |= mask
		btnEvent = true
	case sdriver.INPUT_ACTION_UP:
		if mask == 0 {
			b.ptrBtns = 0
		} else {
			b.ptrBtns &^= mask
		}
		btnEvent = true
	case sdriver.INPUT_ACTION_CANCEL:
		b.ptrBtns = 0
		btnEvent = prevBtns != 0
	}

	b.relDX += e.DX
	b.relDY += e.DY
	b.relWheelY += int32(e.WheelDeltaY)
	b.relWheelX += int32(e.WheelDeltaX)

	if btnEvent {
		// 按键边沿前先把累计位移打包入队，保证点击发生在正确位置
		b.flushRelToQueueLocked()
		if len(b.ptrQueue) < maxPendingQueue {
			b.ptrQueue = append(b.ptrQueue, packRelMouse(b.ptrBtns, 0, 0, 0, 0))
		}
	} else if e.DX != 0 || e.DY != 0 || e.WheelDeltaX != 0 || e.WheelDeltaY != 0 {
		b.relDirty = true
	}
	b.ptrMu.Unlock()

	b.notifyPtr()
}

func (b *Backend) handleAbsMouse(e sdriver.AbsMouseEvent) {
	x := clampUint16(e.PosX)
	y := clampUint16(e.PosY)
	mask := mapMouseButtons(e.Buttons)

	b.ptrMu.Lock()
	isEdge := false
	switch e.Action {
	case sdriver.INPUT_ACTION_DOWN:
		b.ptrBtns |= mask
		isEdge = true
	case sdriver.INPUT_ACTION_UP:
		if mask == 0 {
			b.ptrBtns = 0
		} else {
			b.ptrBtns &^= mask
		}
		isEdge = true
	case sdriver.INPUT_ACTION_CANCEL:
		b.ptrBtns = 0
		isEdge = true
	}

	pkt := packAbsMouse(b.ptrBtns, x, y)
	if isEdge {
		b.ptrAbsNext = nil
		if len(b.ptrQueue) < maxPendingQueue {
			b.ptrQueue = append(b.ptrQueue, pkt)
		}
	} else {
		// 连续绝对移动覆盖最新位置，避免队列积压延迟
		b.ptrAbsNext = pkt
	}
	b.ptrMu.Unlock()

	b.notifyPtr()
}

func (b *Backend) handleTouchAsAbsMouse(e sdriver.TouchEvent) {
	btns := uint32(0)
	if e.Action == sdriver.INPUT_ACTION_DOWN || e.Action == sdriver.INPUT_ACTION_UP {
		btns = sdriver.BUTTON_PRIMARY
	}
	b.handleAbsMouse(sdriver.AbsMouseEvent{
		Action:  e.Action,
		PosX:    e.PosX,
		PosY:    e.PosY,
		Buttons: btns,
	})
}

func (b *Backend) flushRelToQueueLocked() {
	for b.relDX != 0 || b.relDY != 0 || b.relWheelY != 0 || b.relWheelX != 0 {
		dx := clampInt16(b.relDX)
		dy := clampInt16(b.relDY)
		wy := clampInt8(b.relWheelY)
		wx := clampInt8(b.relWheelX)
		b.relDX -= int32(dx)
		b.relDY -= int32(dy)
		b.relWheelY -= int32(wy)
		b.relWheelX -= int32(wx)
		if len(b.ptrQueue) < maxPendingQueue {
			b.ptrQueue = append(b.ptrQueue, packRelMouse(b.ptrBtns, dx, dy, wy, wx))
		}
	}
	b.relDirty = false
}

func (b *Backend) notifyPtr() {
	select {
	case b.ptrSig <- struct{}{}:
	default:
	}
}

func (b *Backend) nextPtrPacket() ([]byte, bool) {
	b.ptrMu.Lock()
	defer b.ptrMu.Unlock()

	if len(b.ptrQueue) > 0 {
		pkt := b.ptrQueue[0]
		b.ptrQueue = b.ptrQueue[1:]
		return pkt, true
	}
	if b.ptrAbsNext != nil {
		pkt := b.ptrAbsNext
		b.ptrAbsNext = nil
		return pkt, true
	}
	if b.relDirty || b.relDX != 0 || b.relDY != 0 || b.relWheelY != 0 || b.relWheelX != 0 {
		dx := clampInt16(b.relDX)
		dy := clampInt16(b.relDY)
		wy := clampInt8(b.relWheelY)
		wx := clampInt8(b.relWheelX)
		b.relDX -= int32(dx)
		b.relDY -= int32(dy)
		b.relWheelY -= int32(wy)
		b.relWheelX -= int32(wx)
		b.relDirty = b.relDX != 0 || b.relDY != 0 || b.relWheelY != 0 || b.relWheelX != 0
		return packRelMouse(b.ptrBtns, dx, dy, wy, wx), true
	}
	return nil, false
}

func (b *Backend) pointerLoop() {
	defer b.wg.Done()
	defer b.gadget.RegisterWorker()()

	for {
		select {
		case <-b.ctx.Done():
			return
		case <-b.ptrSig:
			for {
				pkt, ok := b.nextPtrPacket()
				if !ok {
					break
				}
				if !b.writeEP(epAddrPointer, pkt) {
					return
				}
			}
		}
	}
}

// ---------------- Pen / Stylus ----------------

func (b *Backend) handlePen(e sdriver.PenEvent) {
	b.penMu.Lock()
	inRange := true
	isEdge := false

	switch e.Action {
	case sdriver.INPUT_ACTION_DOWN:
		b.penTipDown = true
		isEdge = true
	case sdriver.INPUT_ACTION_UP:
		b.penTipDown = false
		isEdge = true
	case sdriver.INPUT_ACTION_HOVER:
		b.penTipDown = false
	case sdriver.INPUT_ACTION_BUTTON_ONLY:
		isEdge = true
	case sdriver.INPUT_ACTION_HOVER_LEAVE, sdriver.INPUT_ACTION_CANCEL:
		b.penTipDown = false
		inRange = false
		isEdge = true
	}

	var flags byte
	if inRange {
		flags |= penFlagInRange
		if e.ToolType == sdriver.PEN_TOOL_ERASER {
			flags |= penFlagInvert
			if b.penTipDown {
				flags |= penFlagEraser
			}
		} else if b.penTipDown {
			flags |= penFlagTip
		}
		if (e.Buttons & sdriver.PEN_BTN_PRIMARY) != 0 {
			flags |= penFlagBarrel
		}
		if (e.Buttons & sdriver.PEN_BTN_SECONDARY) != 0 {
			flags |= penFlagSecBtn
		}
	}

	pressure := e.Pressure
	if !b.penTipDown || !inRange {
		pressure = 0
	}
	tiltX, tiltY := computePenTilt(e.Tilt, e.Rotation)
	rep := packPen(flags, e.PosX, e.PosY, pressure, tiltX, tiltY)

	if isEdge {
		b.penMoveHas = false
		if len(b.penQueue) < maxPendingQueue {
			b.penQueue = append(b.penQueue, rep)
		}
	} else {
		b.penMoveNext = rep
		b.penMoveHas = true
	}
	b.penMu.Unlock()

	b.notifyPen()
}

func (b *Backend) notifyPen() {
	select {
	case b.penSig <- struct{}{}:
	default:
	}
}

func (b *Backend) nextPenPacket() ([10]byte, bool) {
	b.penMu.Lock()
	defer b.penMu.Unlock()

	if len(b.penQueue) > 0 {
		pkt := b.penQueue[0]
		b.penQueue = b.penQueue[1:]
		return pkt, true
	}
	if b.penMoveHas {
		pkt := b.penMoveNext
		b.penMoveHas = false
		return pkt, true
	}
	return [10]byte{}, false
}

func (b *Backend) penLoop() {
	defer b.wg.Done()
	defer b.gadget.RegisterWorker()()

	for {
		select {
		case <-b.ctx.Done():
			return
		case <-b.penSig:
			for {
				pkt, ok := b.nextPenPacket()
				if !ok {
					break
				}
				if !b.writeEP(epAddrPen, pkt[:]) {
					return
				}
			}
		}
	}
}

// ---------------- Helpers ----------------

func (b *Backend) writeEP(epAddr byte, data []byte) bool {
	if b.ctx.Err() != nil {
		return false
	}
	if !b.gadget.IsConfigured() || b.gadget.IsSuspended() {
		return true
	}
	if _, err := b.gadget.EPWrite(epAddr, data); err != nil {
		if b.ctx.Err() != nil {
			return false
		}
		if !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.ESHUTDOWN) && !errors.Is(err, syscall.EINTR) {
			time.Sleep(10 * time.Millisecond)
		}
	}
	return true
}

func packRelMouse(buttons byte, dx, dy int16, wheelY, wheelX int8) []byte {
	pkt := make([]byte, 8)
	pkt[0] = reportIDRelMouse
	pkt[1] = buttons
	binary.LittleEndian.PutUint16(pkt[2:4], uint16(dx))
	binary.LittleEndian.PutUint16(pkt[4:6], uint16(dy))
	pkt[6] = byte(wheelY)
	pkt[7] = byte(wheelX)
	return pkt
}

func packAbsMouse(buttons byte, x, y uint16) []byte {
	pkt := make([]byte, 6)
	pkt[0] = reportIDAbsMouse
	pkt[1] = buttons
	binary.LittleEndian.PutUint16(pkt[2:4], x)
	binary.LittleEndian.PutUint16(pkt[4:6], y)
	return pkt
}

func packPen(flags byte, x, y, pressure uint16, tiltX, tiltY int8) [10]byte {
	var pkt [10]byte
	pkt[0] = reportIDPen
	pkt[1] = flags
	binary.LittleEndian.PutUint16(pkt[2:4], x)
	binary.LittleEndian.PutUint16(pkt[4:6], y)
	binary.LittleEndian.PutUint16(pkt[6:8], pressure)
	pkt[8] = byte(tiltX)
	pkt[9] = byte(tiltY)
	return pkt
}

func computePenTilt(tilt uint8, rotation uint16) (int8, int8) {
	if tilt == sdriver.PEN_TILT_UNKNOWN || tilt == 0 || rotation == sdriver.PEN_ROT_UNKNOWN {
		return 0, 0
	}
	if tilt > 90 {
		tilt = 90
	}
	rad := float64(rotation%360) * math.Pi / 180.0
	tx := int32(math.Round(float64(tilt) * math.Sin(rad)))
	ty := int32(math.Round(float64(tilt) * math.Cos(rad)))
	return clampInt8Range(tx, -90, 90), clampInt8Range(ty, -90, 90)
}

func clampUint16(v uint32) uint16 {
	if v > 65535 {
		return 65535
	}
	return uint16(v)
}

func clampInt16(v int32) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32767 {
		return -32767
	}
	return int16(v)
}

func clampInt8(v int32) int8 {
	return clampInt8Range(v, -127, 127)
}

func clampInt8Range(v, minVal, maxVal int32) int8 {
	if v > maxVal {
		return int8(maxVal)
	}
	if v < minVal {
		return int8(minVal)
	}
	return int8(v)
}
