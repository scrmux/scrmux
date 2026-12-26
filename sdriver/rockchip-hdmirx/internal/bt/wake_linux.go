// internal/bt/wake_linux.go
package bt

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	wakeAdvHandle   = 0x05
	wakeBurstDur    = 2 * time.Second
	wakeCooldownDur = 3 * time.Second
)

// Waker 通过 BLE 广播唤醒处于休眠状态的 Switch 2 主机。
type Waker struct {
	hciDev string
	devID  uint16

	mu          sync.Mutex
	consoleMAC  [6]byte
	hasMAC      bool
	lastTrigger time.Time
	burstCancel context.CancelFunc
	closed      bool

	active atomic.Bool
	wg     sync.WaitGroup
}

func NewWaker(hciDev string) *Waker {
	if hciDev == "" {
		hciDev = "hci0"
	}
	devID := uint16(0)
	if strings.HasPrefix(hciDev, "hci") {
		if n, err := strconv.Atoi(strings.TrimPrefix(hciDev, "hci")); err == nil && n >= 0 && n <= 0xFFFF {
			devID = uint16(n)
		}
	}
	return &Waker{
		hciDev: hciDev,
		devID:  devID,
	}
}

func (w *Waker) SetConsoleMAC(mac [6]byte) {
	w.mu.Lock()
	w.consoleMAC = mac
	w.hasMAC = true
	w.mu.Unlock()
}

// TriggerWake 异步发送 2 秒的 Switch 2 BLE 唤醒广播（带冷却保护）。
func (w *Waker) TriggerWake(parent context.Context) bool {
	w.mu.Lock()
	if w.closed || !w.hasMAC {
		w.mu.Unlock()
		return false
	}
	if w.active.Load() || time.Since(w.lastTrigger) < wakeCooldownDur {
		w.mu.Unlock()
		return false
	}
	mac := w.consoleMAC
	w.lastTrigger = time.Now()
	burstCtx, cancel := context.WithCancel(parent)
	w.burstCancel = cancel
	w.active.Store(true)
	w.wg.Add(1)
	w.mu.Unlock()

	go func() {
		defer w.wg.Done()
		defer func() {
			w.mu.Lock()
			w.burstCancel = nil
			w.active.Store(false)
			w.mu.Unlock()
			cancel()
		}()

		if err := w.sendWakeBeacon(burstCtx, mac, wakeBurstDur); err != nil {
			log.Printf("[pro2-wake] BLE wake failed on %s: %v", w.hciDev, err)
		}
	}()
	return true
}

// CancelWake 提前中止当前广播（例如主机已唤醒并恢复 USB 通信）。
func (w *Waker) CancelWake() {
	w.mu.Lock()
	cancel := w.burstCancel
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (w *Waker) Close() {
	w.mu.Lock()
	w.closed = true
	cancel := w.burstCancel
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
}

func (w *Waker) sendWakeBeacon(ctx context.Context, consoleMAC [6]byte, dur time.Duration) error {
	fd, err := openHCIRawSocket(w.devID)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)

	payload := buildSwitch2WakePayload(consoleMAC)

	status, err := w.startExtendedAdv(fd, payload)
	if err == nil && status == 0x00 {
		log.Printf("[pro2-wake] BLE Extended ADV_IND started on %s -> Switch 2 %s", w.hciDev, FormatMAC(consoleMAC))
		defer w.stopExtendedAdv(fd)
		waitWakeDuration(ctx, dur)
		return nil
	}

	if err == nil && (status == 0x01 || status == 0x0C) {
		if lStatus, lErr := w.startLegacyAdv(fd, payload); lErr != nil {
			return lErr
		} else if lStatus != 0x00 {
			return fmt.Errorf("legacy adv failed (hci status=0x%02x)", lStatus)
		}
		log.Printf("[pro2-wake] BLE Legacy ADV_IND started on %s -> Switch 2 %s", w.hciDev, FormatMAC(consoleMAC))
		defer w.stopLegacyAdv(fd)
		waitWakeDuration(ctx, dur)
		return nil
	}

	if err != nil {
		return err
	}
	return fmt.Errorf("extended adv failed (hci status=0x%02x)", status)
}

func (w *Waker) startExtendedAdv(fd int, payload [31]byte) (byte, error) {
	_, _ = hciSendCmd(fd, opLESetExtAdvEnable, []byte{0x00, 0x01, wakeAdvHandle, 0x00, 0x00, 0x00})
	_, _ = hciSendCmd(fd, opLERemoveAdvSet, []byte{wakeAdvHandle})

	params := []byte{
		wakeAdvHandle,
		0x13, 0x00, // Connectable + Scannable + Legacy (ADV_IND)
		0x20, 0x00, 0x00, // Min interval: 20ms
		0x40, 0x00, 0x00, // Max interval: 40ms
		0x07,                               // Channels 37/38/39
		0x00,                               // Own addr: Public
		0x00,                               // Peer addr type
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, // Peer addr
		0x00, // Filter policy: allow all
		0x7F, // Tx power: controller default
		0x01, // Primary PHY: LE 1M
		0x00, // Max skip
		0x01, // Secondary PHY: LE 1M
		0x00, // SID
		0x00, // Scan req notify: off
	}
	if st, err := hciSendCmd(fd, opLESetExtAdvParams, params); err != nil || st != 0x00 {
		return st, err
	}

	dataCmd := make([]byte, 4+len(payload))
	dataCmd[0] = wakeAdvHandle
	dataCmd[1] = 0x03 // Complete data
	dataCmd[2] = 0x01 // Do not fragment
	dataCmd[3] = byte(len(payload))
	copy(dataCmd[4:], payload[:])
	if st, err := hciSendCmd(fd, opLESetExtAdvData, dataCmd); err != nil || st != 0x00 {
		_, _ = hciSendCmd(fd, opLERemoveAdvSet, []byte{wakeAdvHandle})
		return st, err
	}

	enableCmd := []byte{0x01, 0x01, wakeAdvHandle, 0x00, 0x00, 0x00}
	if st, err := hciSendCmd(fd, opLESetExtAdvEnable, enableCmd); err != nil || st != 0x00 {
		_, _ = hciSendCmd(fd, opLERemoveAdvSet, []byte{wakeAdvHandle})
		return st, err
	}
	return 0x00, nil
}

func (w *Waker) stopExtendedAdv(fd int) {
	_, _ = hciSendCmd(fd, opLESetExtAdvEnable, []byte{0x00, 0x01, wakeAdvHandle, 0x00, 0x00, 0x00})
	_, _ = hciSendCmd(fd, opLERemoveAdvSet, []byte{wakeAdvHandle})
}

func (w *Waker) startLegacyAdv(fd int, payload [31]byte) (byte, error) {
	_, _ = hciSendCmd(fd, opLESetAdvEnable, []byte{0x00})

	params := []byte{
		0x20, 0x00, // Min interval 20ms
		0x40, 0x00, // Max interval 40ms
		0x00,                               // ADV_IND
		0x00,                               // Own addr: Public
		0x00,                               // Peer addr type
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, // Peer addr
		0x07, // Channels 37/38/39
		0x00, // Filter policy
	}
	if st, err := hciSendCmd(fd, opLESetAdvParams, params); err != nil || st != 0x00 {
		return st, err
	}

	dataCmd := make([]byte, 32)
	dataCmd[0] = byte(len(payload))
	copy(dataCmd[1:], payload[:])
	if st, err := hciSendCmd(fd, opLESetAdvData, dataCmd); err != nil || st != 0x00 {
		return st, err
	}

	return hciSendCmd(fd, opLESetAdvEnable, []byte{0x01})
}

func (w *Waker) stopLegacyAdv(fd int) {
	_, _ = hciSendCmd(fd, opLESetAdvEnable, []byte{0x00})
}

func buildSwitch2WakePayload(consoleMAC [6]byte) [31]byte {
	var p [31]byte
	// Flags (02 01 06) + Manufacturer Specific (1B FF 53 05) + Pro 2 wake header (057E:2069, flag=0x81)
	copy(p[0:17], []byte{
		0x02, 0x01, 0x06,
		0x1B, 0xFF, 0x53, 0x05,
		0x01, 0x00, 0x03,
		0x7E, 0x05, 0x69, 0x20,
		0x00, 0x01, 0x81,
	})
	// Switch 2 console MAC in little-endian (reversed) byte order
	for i := 0; i < 6; i++ {
		p[17+i] = consoleMAC[5-i]
	}
	p[23] = 0x0F
	return p
}

func waitWakeDuration(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
