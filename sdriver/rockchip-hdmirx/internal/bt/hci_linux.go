// internal/bt/hci_linux.go
package bt

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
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
	hciGetDevInfo = 0x800448d3 // _IOR('H', 211, int)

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

// 对应 Linux 内核 include/net/bluetooth/hci_sock.h 的 struct hci_dev_info（92 字节）
type hciDevInfo struct {
	DevID      uint16
	Name       [8]byte
	BDAddr     [6]byte // 内核 bdaddr_t 为小端序（LSB 在前）
	Flags      uint32
	Type       uint8
	Features   [8]byte
	_          [3]byte
	PktType    uint32
	LinkPolicy uint32
	LinkMode   uint32
	ACLMTU     uint16
	ACLPkts    uint16
	SCOMTU     uint16
	SCOPkts    uint16
	Stat       [10]uint32
}

func parseHCIDevID(hciDev string) (uint16, error) {
	s := strings.TrimSpace(hciDev)
	if s == "" {
		return 0, nil
	}
	s = strings.TrimPrefix(strings.ToLower(s), "hci")
	id, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("invalid HCI device %q: %w", hciDev, err)
	}
	return uint16(id), nil
}

func ReadLocalAddr(hciDev string) ([6]byte, error) {
	var mac [6]byte
	devID, err := parseHCIDevID(hciDev)
	if err != nil {
		return mac, err
	}

	fd, err := syscall.Socket(afBluetooth, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, btProtoHCI)
	if err != nil {
		return mac, fmt.Errorf("socket(AF_BLUETOOTH): %w", err)
	}
	defer syscall.Close(fd)

	di := hciDevInfo{DevID: devID}
	if _, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(fd),
		uintptr(hciGetDevInfo),
		uintptr(unsafe.Pointer(&di)),
	); errno != 0 {
		return mac, fmt.Errorf("HCIGETDEVINFO(hci%d): %w", devID, errno)
	}

	// 翻转小端序 bdaddr_t 为与 ParseMAC/FormatMAC 一致的标准大端序
	for i := 0; i < 6; i++ {
		mac[i] = di.BDAddr[5-i]
	}
	if mac == ([6]byte{}) {
		return mac, fmt.Errorf("hci%d MAC is all zeros (adapter may be down)", devID)
	}
	return mac, nil
}

func ParseMAC(s string) ([6]byte, error) {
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

func FormatMAC(m [6]byte) string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", m[0], m[1], m[2], m[3], m[4], m[5])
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
