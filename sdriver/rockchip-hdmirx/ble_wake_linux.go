// ble_wake_linux.go
package rockchiphdmirx

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	afBluetooth   = 31
	btProtoHCI    = 1
	hciChannelRaw = 0
	solHCI        = 0
	optHCIFilter  = 2

	hciCommandPkt  = 0x01
	hciEventPkt    = 0x04
	evtCmdComplete = 0x0E
	evtCmdStatus   = 0x0F

	// OGF=0x08 (LE Controller, 0x08<<10 = 0x2000)
	opLESetAdvParams    = 0x2006
	opLESetAdvData      = 0x2008
	opLESetAdvEnable    = 0x200A
	opLESetExtAdvParams = 0x2036
	opLESetExtAdvData   = 0x2037
	opLESetExtAdvEnable = 0x2039
	opLERemoveAdvSet    = 0x203C

	wakeAdvHandle   = 0x01
	wakeBurstDur    = 2 * time.Second
	wakeCooldownDur = 3 * time.Second
)

type sockaddrHCI struct {
	Family  uint16
	Dev     uint16
	Channel uint16
}

type hciFilter struct {
	TypeMask  uint32
	EventMask [2]uint32
	Opcode    uint16
	_         uint16
}

type bleWaker struct {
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

func newBLEWaker(hciDev string) *bleWaker {
	if hciDev == "" {
		hciDev = "hci0"
	}
	devID := uint16(0)
	if strings.HasPrefix(hciDev, "hci") {
		if n, err := strconv.Atoi(strings.TrimPrefix(hciDev, "hci")); err == nil && n >= 0 && n <= 0xFFFF {
			devID = uint16(n)
		}
	}
	return &bleWaker{
		hciDev: hciDev,
		devID:  devID,
	}
}

func (w *bleWaker) SetConsoleMAC(mac [6]byte) {
	w.mu.Lock()
	w.consoleMAC = mac
	w.hasMAC = true
	w.mu.Unlock()
}

// TriggerWake asynchronously sends a 2-second Switch 2 BLE wake beacon with cooldown protection.
func (w *bleWaker) TriggerWake(parent context.Context) bool {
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
			if w.burstCancel != nil {
				w.burstCancel = nil
			}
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

// CancelWake aborts any active advertising burst early (e.g. once Switch 2 wakes and resumes USB).
func (w *bleWaker) CancelWake() {
	w.mu.Lock()
	cancel := w.burstCancel
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Close cancels any active wake burst and blocks until the HCI adapter stops advertising.
func (w *bleWaker) Close() {
	w.mu.Lock()
	w.closed = true
	cancel := w.burstCancel
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.wg.Wait()
}

func (w *bleWaker) sendWakeBeacon(ctx context.Context, consoleMAC [6]byte, dur time.Duration) error {
	fd, err := openHCIRawSocket(w.devID)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)

	payload := buildSwitch2WakePayload(consoleMAC)

	// Prefer BT 5.0 Extended Advertising (required on AX210 / modern Linux kernels).
	status, err := w.startExtendedAdv(fd, payload)
	if err == nil && status == 0x00 {
		log.Printf("[pro2-wake] BLE Extended ADV_IND started on %s -> Switch 2 %s", w.hciDev, formatMAC(consoleMAC))
		defer w.stopExtendedAdv(fd)
		waitWakeDuration(ctx, dur)
		return nil
	}

	// Fallback to BT 4.x Legacy Advertising if controller rejects extended commands.
	if err == nil && (status == 0x01 || status == 0x0C) {
		if lStatus, lErr := w.startLegacyAdv(fd, payload); lErr != nil {
			return lErr
		} else if lStatus != 0x00 {
			return fmt.Errorf("legacy adv failed (hci status=0x%02x)", lStatus)
		}
		log.Printf("[pro2-wake] BLE Legacy ADV_IND started on %s -> Switch 2 %s", w.hciDev, formatMAC(consoleMAC))
		defer w.stopLegacyAdv(fd)
		waitWakeDuration(ctx, dur)
		return nil
	}

	if err != nil {
		return err
	}
	return fmt.Errorf("extended adv failed (hci status=0x%02x)", status)
}

func (w *bleWaker) startExtendedAdv(fd int, payload [31]byte) (byte, error) {
	// Clean any stale handle before configuring.
	_, _ = hciSendCmd(fd, opLESetExtAdvEnable, []byte{0x00, 0x01, wakeAdvHandle, 0x00, 0x00, 0x00})
	_, _ = hciSendCmd(fd, opLERemoveAdvSet, []byte{wakeAdvHandle})

	// 25-byte LE Set Extended Advertising Parameters: handle=1, Legacy ADV_IND (0x0013), 20..40ms, Public MAC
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

func (w *bleWaker) stopExtendedAdv(fd int) {
	_, _ = hciSendCmd(fd, opLESetExtAdvEnable, []byte{0x00, 0x01, wakeAdvHandle, 0x00, 0x00, 0x00})
	_, _ = hciSendCmd(fd, opLERemoveAdvSet, []byte{wakeAdvHandle})
}

func (w *bleWaker) startLegacyAdv(fd int, payload [31]byte) (byte, error) {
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

func (w *bleWaker) stopLegacyAdv(fd int) {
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

func openHCIRawSocket(devID uint16) (int, error) {
	fd, err := syscall.Socket(afBluetooth, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, btProtoHCI)
	if err != nil {
		return -1, fmt.Errorf("socket(AF_BLUETOOTH): %w", err)
	}

	sa := sockaddrHCI{
		Family:  afBluetooth,
		Dev:     devID,
		Channel: hciChannelRaw,
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_BIND, uintptr(fd), uintptr(unsafe.Pointer(&sa)), unsafe.Sizeof(sa)); errno != 0 {
		_ = syscall.Close(fd)
		return -1, fmt.Errorf("bind(hci%d): %w", devID, errno)
	}

	flt := hciFilter{
		TypeMask: 1 << hciEventPkt,
		EventMask: [2]uint32{
			(1 << evtCmdComplete) | (1 << evtCmdStatus),
			0,
		},
	}
	if _, _, errno := syscall.Syscall6(syscall.SYS_SETSOCKOPT, uintptr(fd), solHCI, optHCIFilter,
		uintptr(unsafe.Pointer(&flt)), unsafe.Sizeof(flt), 0); errno != 0 {
		_ = syscall.Close(fd)
		return -1, fmt.Errorf("setsockopt(HCI_FILTER): %w", errno)
	}

	tv := syscall.Timeval{Sec: 1, Usec: 0}
	_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	return fd, nil
}

func hciSendCmd(fd int, opcode uint16, params []byte) (byte, error) {
	pkt := make([]byte, 4+len(params))
	pkt[0] = hciCommandPkt
	binary.LittleEndian.PutUint16(pkt[1:3], opcode)
	pkt[3] = byte(len(params))
	copy(pkt[4:], params)

	if _, err := syscall.Write(fd, pkt); err != nil {
		return 0xFF, fmt.Errorf("hci write 0x%04x: %w", opcode, err)
	}

	var buf [260]byte
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		n, err := syscall.Read(fd, buf[:])
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			return 0xFF, fmt.Errorf("hci read reply 0x%04x: %w", opcode, err)
		}
		if n < 6 || buf[0] != hciEventPkt {
			continue
		}
		switch buf[1] {
		case evtCmdComplete:
			if n >= 7 && binary.LittleEndian.Uint16(buf[4:6]) == opcode {
				return buf[6], nil
			}
		case evtCmdStatus:
			if n >= 7 && binary.LittleEndian.Uint16(buf[5:7]) == opcode {
				return buf[3], nil
			}
		}
	}
	return 0xFF, fmt.Errorf("hci reply timeout for 0x%04x", opcode)
}

func readLocalBTAddr(hciDev string) ([6]byte, error) {
	if hciDev == "" {
		hciDev = "hci0"
	}
	raw, err := os.ReadFile("/sys/class/bluetooth/" + hciDev + "/address")
	if err != nil {
		return [6]byte{}, err
	}
	return parseMAC(strings.TrimSpace(string(raw)))
}

func parseMAC(s string) ([6]byte, error) {
	var out [6]byte
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 6 {
		return out, fmt.Errorf("invalid MAC %q", s)
	}
	for i, part := range parts {
		v, err := strconv.ParseUint(part, 16, 8)
		if err != nil {
			return out, fmt.Errorf("invalid MAC byte %q: %w", part, err)
		}
		out[i] = byte(v)
	}
	return out, nil
}
