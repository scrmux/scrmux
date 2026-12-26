package rockchiphdmirx

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	afBluetooth = 31
	btprotoHCI  = 1
	solHCI      = 0
	hciFilterOp = 2

	hciPktCommand = 0x01
	hciPktEvent   = 0x04
	evtCmdComp    = 0x0E

	// Legacy LE Advertising opcodes (OGF 0x08)
	cmdLESetAdvParams = 0x2006
	cmdLESetAdvData   = 0x2008
	cmdLESetAdvEnable = 0x200A

	// Extended LE Advertising opcodes (required on Intel AX210 when BlueZ uses ext-adv)
	cmdLESetExtAdvParams = 0x2036
	cmdLESetExtAdvData   = 0x2037
	cmdLESetExtAdvEnable = 0x2039

	wakeAdvHandle = 0x01
	wakeBurstTime = 1800 * time.Millisecond
	wakeCooldown  = 3 * time.Second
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
}

type switch2BLEWaker struct {
	mu           sync.Mutex
	hciDev       uint16
	consoleMAC   [6]byte
	hasTargetMAC bool
	waking       bool
	lastWakeAt   time.Time
}

func newSwitch2BLEWaker(hciDev uint16, initialConsoleMAC string) *switch2BLEWaker {
	w := &switch2BLEWaker{hciDev: hciDev}
	if initialConsoleMAC != "" {
		if mac, err := parseMAC(initialConsoleMAC); err == nil {
			w.consoleMAC = mac
			w.hasTargetMAC = true
			log.Printf("[pro2-wake] configured target Switch 2 BT MAC: %s", formatMAC(mac))
		} else {
			log.Printf("[pro2-wake] invalid switch2_bt_mac %q: %v", initialConsoleMAC, err)
		}
	}
	return w
}

func (w *switch2BLEWaker) SetConsoleMAC(mac [6]byte) {
	w.mu.Lock()
	w.consoleMAC = mac
	w.hasTargetMAC = true
	w.mu.Unlock()
}

// TriggerAsync fires a non-blocking 1.8s Switch 2 BLE wake beacon burst (with 3s cooldown).
func (w *switch2BLEWaker) TriggerAsync() {
	w.mu.Lock()
	if !w.hasTargetMAC {
		w.mu.Unlock()
		log.Printf("[pro2-wake] HOME wake ignored: Switch 2 BT MAC unknown (pair over USB once or set switch2_bt_mac)")
		return
	}
	if w.waking || time.Since(w.lastWakeAt) < wakeCooldown {
		w.mu.Unlock()
		return
	}
	target := w.consoleMAC
	w.waking = true
	w.lastWakeAt = time.Now()
	w.mu.Unlock()

	go func() {
		defer func() {
			w.mu.Lock()
			w.waking = false
			w.mu.Unlock()
		}()
		if err := w.sendWakeBurst(target); err != nil {
			log.Printf("[pro2-wake] BLE wake failed: %v", err)
		} else {
			log.Printf("[pro2-wake] BLE wake burst sent to Switch 2 (%s)", formatMAC(target))
		}
	}()
}

// buildSwitch2WakeAdv builds the exact 31-byte Nintendo Switch 2 BLE wake advertisement.
func buildSwitch2WakeAdv(consoleMAC [6]byte) [31]byte {
	var adv [31]byte
	// 0..2: Flags (LE General Discoverable, BR/EDR Not Supported)
	adv[0], adv[1], adv[2] = 0x02, 0x01, 0x06
	// 3..4: Length 27 (0x1B), AD Type 0xFF (Manufacturer Specific Data)
	adv[3], adv[4] = 0x1B, 0xFF
	// 5..6: Nintendo Company ID 0x0553 (LE)
	adv[5], adv[6] = 0x53, 0x05
	// 7..9: Constant header
	adv[7], adv[8], adv[9] = 0x01, 0x00, 0x03
	// 10..11: USB VID 0x057E (LE)
	adv[10], adv[11] = 0x7E, 0x05
	// 12..13: Pro Controller 2 PID 0x2069 (LE)
	adv[12], adv[13] = 0x69, 0x20
	// 14..16: Constant 00 01 + Wake flag 0x81
	adv[14], adv[15], adv[16] = 0x00, 0x01, 0x81
	// 17..22: Target Switch 2 BT MAC address reversed
	for i := 0; i < 6; i++ {
		adv[17+i] = consoleMAC[5-i]
	}
	// 23..30: 0x0F followed by 7 reserved zero bytes
	adv[23] = 0x0F
	return adv
}

func (w *switch2BLEWaker) sendWakeBurst(consoleMAC [6]byte) error {
	fd, err := openRawHCISocket(w.hciDev)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)

	adv := buildSwitch2WakeAdv(consoleMAC)

	// Try legacy LE advertising first; Intel AX210 running under BlueZ typically returns
	// 0x0C (Command Disallowed) and transparently falls back to LE Extended Advertising.
	status, err := w.startLegacyAdv(fd, adv)
	if err == nil && status == 0x00 {
		time.Sleep(wakeBurstTime)
		_, _ = hciSendCmd(fd, cmdLESetAdvEnable, []byte{0x00})
		return nil
	}

	if err := w.startExtAdv(fd, adv); err != nil {
		return fmt.Errorf("legacy status=0x%02x (%v); ext-adv failed: %w", status, err, err)
	}
	time.Sleep(wakeBurstTime)
	_, _ = hciSendCmd(fd, cmdLESetExtAdvEnable, []byte{0x00, 0x01, wakeAdvHandle, 0x00, 0x00, 0x00})
	return nil
}

func (w *switch2BLEWaker) startLegacyAdv(fd int, adv [31]byte) (byte, error) {
	_, _ = hciSendCmd(fd, cmdLESetAdvEnable, []byte{0x00})

	// Interval 20-40ms (0x0020..0x0040), ADV_NONCONN_IND (0x03), Public addr (0x00), ch 37/38/39 (0x07)
	params := []byte{
		0x20, 0x00, // min interval
		0x40, 0x00, // max interval
		0x03, // ADV_NONCONN_IND
		0x00, // own addr type: Public (AX210 MAC)
		0x00, // peer addr type
		0, 0, 0, 0, 0, 0,
		0x07, // channels 37, 38, 39
		0x00, // filter policy
	}
	if st, err := hciSendCmd(fd, cmdLESetAdvParams, params); err != nil || st != 0x00 {
		return st, err
	}

	data := make([]byte, 32)
	data[0] = 31
	copy(data[1:], adv[:])
	if st, err := hciSendCmd(fd, cmdLESetAdvData, data); err != nil || st != 0x00 {
		return st, err
	}
	return hciSendCmd(fd, cmdLESetAdvEnable, []byte{0x01})
}

func (w *switch2BLEWaker) startExtAdv(fd int, adv [31]byte) error {
	_, _ = hciSendCmd(fd, cmdLESetExtAdvEnable, []byte{0x00, 0x01, wakeAdvHandle, 0x00, 0x00, 0x00})

	// Legacy ADV_NONCONN_IND property (0x0010), 20-40ms, ch 37/38/39, Public addr, LE 1M PHY.
	params := []byte{
		wakeAdvHandle,
		0x10, 0x00, // Adv_Event_Properties: legacy non-connectable non-scannable
		0x20, 0x00, 0x00, // Primary_Adv_Interval_Min (3B LE)
		0x40, 0x00, 0x00, // Primary_Adv_Interval_Max (3B LE)
		0x07,             // Primary_Adv_Channel_Map (37/38/39)
		0x00,             // Own_Address_Type: Public
		0x00,             // Peer_Address_Type
		0, 0, 0, 0, 0, 0, // Peer_Address
		0x00, // Filter policy
		0x7F, // Tx power: host no preference
		0x01, // Primary PHY: LE 1M
		0x00, // Secondary max skip
		0x01, // Secondary PHY: LE 1M
		0x00, // Adv SID
		0x00, // Scan req notification disable
	}
	if st, err := hciSendCmd(fd, cmdLESetExtAdvParams, params); err != nil || st != 0x00 {
		return fmt.Errorf("SetExtAdvParams status=0x%02x err=%v", st, err)
	}

	data := make([]byte, 4+31)
	data[0] = wakeAdvHandle
	data[1] = 0x03 // Complete data
	data[2] = 0x01 // Minimize fragmentation
	data[3] = 31
	copy(data[4:], adv[:])
	if st, err := hciSendCmd(fd, cmdLESetExtAdvData, data); err != nil || st != 0x00 {
		return fmt.Errorf("SetExtAdvData status=0x%02x err=%v", st, err)
	}

	enable := []byte{0x01, 0x01, wakeAdvHandle, 0x00, 0x00, 0x00}
	if st, err := hciSendCmd(fd, cmdLESetExtAdvEnable, enable); err != nil || st != 0x00 {
		return fmt.Errorf("SetExtAdvEnable status=0x%02x err=%v", st, err)
	}
	return nil
}

func openRawHCISocket(devID uint16) (int, error) {
	fd, err := syscall.Socket(afBluetooth, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, btprotoHCI)
	if err != nil {
		return -1, fmt.Errorf("socket(AF_BLUETOOTH): %w", err)
	}

	sa := sockaddrHCI{Family: afBluetooth, Dev: devID, Channel: 0}
	if _, _, errno := syscall.Syscall(syscall.SYS_BIND, uintptr(fd), uintptr(unsafe.Pointer(&sa)), unsafe.Sizeof(sa)); errno != 0 {
		_ = syscall.Close(fd)
		return -1, fmt.Errorf("bind hci%d: %w", devID, errno)
	}

	flt := hciFilter{
		TypeMask:  1 << hciPktEvent,
		EventMask: [2]uint32{1 << evtCmdComp, 0},
		Opcode:    0,
	}
	if _, _, errno := syscall.Syscall6(syscall.SYS_SETSOCKOPT,
		uintptr(fd), solHCI, hciFilterOp,
		uintptr(unsafe.Pointer(&flt)), unsafe.Sizeof(flt), 0); errno != 0 {
		_ = syscall.Close(fd)
		return -1, fmt.Errorf("setsockopt HCI_FILTER: %w", errno)
	}

	tv := syscall.Timeval{Sec: 1, Usec: 0}
	_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	return fd, nil
}

func hciSendCmd(fd int, opcode uint16, params []byte) (byte, error) {
	pkt := make([]byte, 4+len(params))
	pkt[0] = hciPktCommand
	binary.LittleEndian.PutUint16(pkt[1:3], opcode)
	pkt[3] = byte(len(params))
	copy(pkt[4:], params)

	if _, err := syscall.Write(fd, pkt); err != nil {
		return 0xFF, err
	}

	resp := make([]byte, 260)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		n, err := syscall.Read(fd, resp)
		if err != nil {
			return 0xFF, err
		}
		// [0x04, 0x0E, plen, numPkts, opLo, opHi, status, ...]
		if n >= 7 && resp[0] == hciPktEvent && resp[1] == evtCmdComp {
			if binary.LittleEndian.Uint16(resp[4:6]) == opcode {
				return resp[6], nil
			}
		}
	}
	return 0xFF, fmt.Errorf("timeout waiting for HCI 0x%04x complete", opcode)
}

const hciGetDevInfo = 0x800448D3 // _IOR('H', 211, int)
func readLocalHCIMAC(hciName string) ([6]byte, error) {
	var out [6]byte
	var devID uint16
	_, _ = fmt.Sscanf(hciName, "hci%d", &devID)

	fd, err := syscall.Socket(afBluetooth, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, btprotoHCI)
	if err != nil {
		return out, fmt.Errorf("socket(AF_BLUETOOTH): %w", err)
	}
	defer syscall.Close(fd)

	// struct hci_dev_info: dev_id(u16, off 0), name([8]byte, off 2), bdaddr([6]byte LE, off 10)
	var di [128]byte
	binary.LittleEndian.PutUint16(di[0:2], devID)
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), hciGetDevInfo, uintptr(unsafe.Pointer(&di[0]))); errno != 0 {
		return out, fmt.Errorf("HCIGETDEVINFO hci%d: %w", devID, errno)
	}
	// 内核 bdaddr_t 为小端序，反转为标准 MAC 顺序
	for i := 0; i < 6; i++ {
		out[i] = di[15-i]
	}
	if out == ([6]byte{}) {
		return out, fmt.Errorf("hci%d returned zero MAC (ensure adapter is powered on)", devID)
	}
	return out, nil
}

func parseMAC(s string) ([6]byte, error) {
	var out [6]byte
	clean := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), ":", ""), "-", "")
	if len(clean) != 12 {
		return out, errors.New("MAC must be 6 hex bytes")
	}
	b, err := hex.DecodeString(clean)
	if err != nil || len(b) != 6 {
		return out, errors.New("invalid MAC hex")
	}
	copy(out[:], b)
	return out, nil
}
