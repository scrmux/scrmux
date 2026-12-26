// pro2_gadget_linux.go
package rockchiphdmirx

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	rawGadgetDev = "/dev/raw-gadget"

	// Linux UAPI <linux/usb/raw_gadget.h> ioctl numbers (arm64/x86_64)
	usbRawIoctlInit       = 0x41015500 // _IOW('U', 0, struct usb_raw_init = 257B)
	usbRawIoctlRun        = 0x00005501 // _IO('U', 1)
	usbRawIoctlEventFetch = 0x80085502 // _IOR('U', 2, struct usb_raw_event = 8B)
	usbRawIoctlEP0Write   = 0x40085503 // _IOW('U', 3, struct usb_raw_ep_io = 8B)
	usbRawIoctlEP0Read    = 0xC0085504 // _IOWR('U', 4, struct usb_raw_ep_io = 8B)
	usbRawIoctlEPEnable   = 0x40095505 // _IOW('U', 5, struct usb_endpoint_descriptor = 9B)
	usbRawIoctlEPDisable  = 0x40045506 // _IOW('U', 6, __u32)
	usbRawIoctlEPWrite    = 0x40085507 // _IOW('U', 7, struct usb_raw_ep_io = 8B)
	usbRawIoctlEPRead     = 0xC0085508 // _IOWR('U', 8, struct usb_raw_ep_io = 8B)
	usbRawIoctlConfigure  = 0x00005509 // _IO('U', 9)
	usbRawIoctlVbusDraw   = 0x4004550A // _IOW('U', 10, __u32)
	usbRawIoctlEP0Stall   = 0x0000550C // _IO('U', 12)

	usbSpeedFull      = 2 // USB_SPEED_FULL
	usbRawIOFlagsZero = 1 // USB_RAW_IO_FLAGS_ZERO

	usbRawEventConnect    = 1
	usbRawEventControl    = 2
	usbRawEventSuspend    = 3
	usbRawEventResume     = 4
	usbRawEventReset      = 5
	usbRawEventDisconnect = 6
)

// Exact 18-byte device descriptor from Nintendo Switch 2 Pro Controller (057E:2069).
var pro2DeviceDescriptor = []byte{
	0x12, 0x01, 0x00, 0x02, 0xEF, 0x02, 0x01, 0x40,
	0x7E, 0x05, 0x69, 0x20, 0x01, 0x01, 0x01, 0x02,
	0x03, 0x01,
}

// Exact 80-byte configuration descriptor including both IADs (IF0 HID + IF1 Vendor Bulk).
var pro2ConfigDescriptor = []byte{
	// Configuration Descriptor (9B): wTotalLength=80 (0x0050), 2 interfaces, 500mA
	0x09, 0x02, 0x50, 0x00, 0x02, 0x01, 0x04, 0xC0, 0xFA,
	// IAD 0 (8B): Interface 0, HID
	0x08, 0x0B, 0x00, 0x01, 0x03, 0x00, 0x00, 0x00,
	// Interface 0 (9B): HID, 2 endpoints
	0x09, 0x04, 0x00, 0x00, 0x02, 0x03, 0x00, 0x00, 0x05,
	// HID Descriptor (9B): bcdHID 1.11, Report Descriptor length = 97 (0x0061)
	0x09, 0x21, 0x11, 0x01, 0x00, 0x01, 0x22, 0x61, 0x00,
	// EP 0x81 Interrupt IN, 64B, 4ms
	0x07, 0x05, 0x81, 0x03, 0x40, 0x00, 0x04,
	// EP 0x01 Interrupt OUT, 64B, 4ms
	0x07, 0x05, 0x01, 0x03, 0x40, 0x00, 0x04,
	// IAD 1 (8B): Interface 1, Vendor
	0x08, 0x0B, 0x01, 0x01, 0xFF, 0x00, 0x00, 0x00,
	// Interface 1 (9B): Vendor Specific (0xFF), 2 endpoints
	0x09, 0x04, 0x01, 0x00, 0x02, 0xFF, 0x00, 0x00, 0x06,
	// EP 0x02 Bulk OUT, 64B
	0x07, 0x05, 0x02, 0x02, 0x40, 0x00, 0x00,
	// EP 0x82 Bulk IN, 64B
	0x07, 0x05, 0x82, 0x02, 0x40, 0x00, 0x00,
}

var pro2HIDDescriptor = []byte{
	0x09, 0x21, 0x11, 0x01, 0x00, 0x01, 0x22, 0x61, 0x00,
}

// Exact 97-byte (0x61) HID report descriptor from Nintendo Switch 2 Pro Controller.
var pro2HIDReportDescriptor = []byte{
	0x05, 0x01, 0x09, 0x05, 0xA1, 0x01, 0x85, 0x05, 0x05, 0xFF, 0x09, 0x01, 0x15, 0x00, 0x26, 0xFF,
	0x00, 0x95, 0x3F, 0x75, 0x08, 0x81, 0x02, 0x85, 0x09, 0x09, 0x01, 0x95, 0x02, 0x81, 0x02, 0x05,
	0x09, 0x19, 0x01, 0x29, 0x15, 0x25, 0x01, 0x95, 0x15, 0x75, 0x01, 0x81, 0x02, 0x95, 0x01, 0x75,
	0x03, 0x81, 0x03, 0x05, 0x01, 0x09, 0x01, 0xA1, 0x00, 0x09, 0x30, 0x09, 0x31, 0x09, 0x33, 0x09,
	0x35, 0x26, 0xFF, 0x0F, 0x95, 0x04, 0x75, 0x0C, 0x81, 0x02, 0xC0, 0x05, 0xFF, 0x09, 0x02, 0x26,
	0xFF, 0x00, 0x95, 0x34, 0x75, 0x08, 0x81, 0x02, 0x85, 0x02, 0x09, 0x01, 0x95, 0x3F, 0x91, 0x02,
	0xC0,
}

// 9-byte struct usb_endpoint_descriptor payloads for USB_RAW_IOCTL_EP_ENABLE.
var (
	epDescHIDIn   = [9]byte{0x07, 0x05, 0x81, 0x03, 0x40, 0x00, 0x04, 0x00, 0x00}
	epDescHIDOut  = [9]byte{0x07, 0x05, 0x01, 0x03, 0x40, 0x00, 0x04, 0x00, 0x00}
	epDescBulkOut = [9]byte{0x07, 0x05, 0x02, 0x02, 0x40, 0x00, 0x00, 0x00, 0x00}
	epDescBulkIn  = [9]byte{0x07, 0x05, 0x82, 0x02, 0x40, 0x00, 0x00, 0x00, 0x00}
)

// MS OS 1.0 Extended Compat ID (WINUSB on Interface 1) in case host queries 0xEE.
var pro2MSOSStringDesc = []byte{
	0x12, 0x03, 'M', 0, 'S', 0, 'F', 0, 'T', 0, '1', 0, '0', 0, '0', 0, 0x01, 0x00,
}

var pro2MSOSCompatID = []byte{
	0x28, 0x00, 0x00, 0x00, 0x00, 0x01, 0x04, 0x00,
	0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x01, 0x01, 'W', 'I', 'N', 'U', 'S', 'B',
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
}

type usbRawInit struct {
	driverName [128]byte
	deviceName [128]byte
	speed      uint8
}

type usbRawEvent struct {
	typ    uint32
	length uint32
	data   [64]byte
}

type usbRawEPIO struct {
	ep     uint16
	flags  uint16
	length uint32
	data   [512]byte
}

type pro2Gadget struct {
	fd         int
	udc        string
	driverName string
	strings    map[byte][]byte

	proto          *pro2Protocol
	epMu           sync.Mutex
	epHIDIn        atomic.Int32
	epHIDOut       atomic.Int32
	epBulkOut      atomic.Int32
	epBulkIn       atomic.Int32
	configured     atomic.Bool
	configuredOnce bool
	currentConfig  byte

	suspended  atomic.Bool
	onActivity func()

	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once

	closing    atomic.Bool
	ep0WG      sync.WaitGroup
	tidMu      sync.Mutex
	workerTIDs map[int]struct{}
}

func startPro2Gadget(parent context.Context, serial string, proto *pro2Protocol) (*pro2Gadget, error) {
	if serial == "" {
		serial = pro2Serial
	}

	udc, err := findUDC()
	if err != nil {
		return nil, err
	}

	// RK3588 uses dwc3-gadget + fc000000.usb; fallback to driver==udc for dwc2 boards.
	candidates := []string{"dwc3-gadget", udc}
	var (
		fd         = -1
		driverUsed string
		lastErr    error
	)

	for _, drv := range candidates {
		tryFD, err := openAndRunRawGadget(drv, udc)
		if err == nil {
			fd = tryFD
			driverUsed = drv
			break
		}
		lastErr = err
	}
	if fd < 0 {
		return nil, fmt.Errorf("raw-gadget init/run failed for UDC %s: %w", udc, lastErr)
	}

	ctx, cancel := context.WithCancel(parent)
	g := &pro2Gadget{
		fd:         fd,
		udc:        udc,
		driverName: driverUsed,
		strings: map[byte][]byte{
			0x00: {0x04, 0x03, 0x09, 0x04}, // en-US
			0x01: buildUTF16StringDesc("Nintendo"),
			0x02: buildUTF16StringDesc("Switch 2 Pro Controller"),
			0x03: buildUTF16StringDesc(serial),
			0x04: buildUTF16StringDesc("Pro Controller 2"),
			0x05: buildUTF16StringDesc("HID"),
			0x06: buildUTF16StringDesc("Vendor"),
			0xEE: pro2MSOSStringDesc,
		},
		proto:      proto,
		workerTIDs: make(map[int]struct{}),
		ctx:        ctx,
		cancel:     cancel,
	}
	g.epHIDIn.Store(-1)
	g.epHIDOut.Store(-1)
	g.epBulkOut.Store(-1)
	g.epBulkIn.Store(-1)

	g.ep0WG.Add(1)
	go g.ep0Loop()

	log.Printf("[pro2-usb] raw-gadget 057E:2069 bound (driver=%s, udc=%s)", driverUsed, udc)
	return g, nil
}

func openAndRunRawGadget(driverName, deviceName string) (int, error) {
	fd, err := syscall.Open(rawGadgetDev, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1, fmt.Errorf("open %s: %w", rawGadgetDev, err)
	}

	var initArg usbRawInit
	copy(initArg.driverName[:], driverName)
	copy(initArg.deviceName[:], deviceName)
	initArg.speed = usbSpeedFull

	if _, err := rawIoctl(fd, usbRawIoctlInit, uintptr(unsafe.Pointer(&initArg))); err != nil {
		_ = syscall.Close(fd)
		return -1, fmt.Errorf("USB_RAW_IOCTL_INIT(%s,%s): %w", driverName, deviceName, err)
	}
	var runErr error
	for i := 0; i < 10; i++ {
		if _, runErr = rawIoctl(fd, usbRawIoctlRun, 0); runErr == nil {
			return fd, nil
		}
		if !errors.Is(runErr, syscall.EBUSY) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Close(fd)
	return -1, fmt.Errorf("USB_RAW_IOCTL_RUN(%s,%s): %w", driverName, deviceName, runErr)
}

func (g *pro2Gadget) IsConfigured() bool {
	return g.configured.Load()
}

// RegisterWorker pins the calling goroutine to an OS thread and registers its TID
// so BeginClose/KickWorkers can interrupt blocking raw-gadget ioctls with SIGURG.
func (g *pro2Gadget) RegisterWorker() func() {
	runtime.LockOSThread()
	tid := syscall.Gettid()
	g.tidMu.Lock()
	g.workerTIDs[tid] = struct{}{}
	g.tidMu.Unlock()
	return func() {
		g.tidMu.Lock()
		delete(g.workerTIDs, tid)
		g.tidMu.Unlock()
		runtime.UnlockOSThread()
	}
}

func (g *pro2Gadget) KickWorkers() {
	pid := os.Getpid()
	g.tidMu.Lock()
	tids := make([]int, 0, len(g.workerTIDs))
	for tid := range g.workerTIDs {
		tids = append(tids, tid)
	}
	g.tidMu.Unlock()
	for _, tid := range tids {
		_ = syscall.Tgkill(pid, tid, syscall.SIGURG)
	}
}

func (g *pro2Gadget) BeginClose() {
	g.closing.Store(true)
	g.cancel()
	g.disableAllEndpoints()
	g.KickWorkers()
}

func (g *pro2Gadget) FinishClose() {
	g.once.Do(func() {
		done := make(chan struct{})
		go func() {
			g.ep0WG.Wait()
			close(done)
		}()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
	waitEP0:
		for {
			select {
			case <-done:
				break waitEP0
			case <-ticker.C:
				g.KickWorkers()
			}
		}
		if g.fd >= 0 {
			_ = syscall.Close(g.fd)
			g.fd = -1
		}
		log.Printf("[pro2-usb] raw-gadget closed and UDC released")
	})
}

func (g *pro2Gadget) Close() {
	g.BeginClose()
	g.FinishClose()
}
func (g *pro2Gadget) ReadBulk(dst []byte) (int, error) {
	ep := g.epBulkOut.Load()
	if ep < 0 {
		return 0, syscall.EAGAIN
	}
	return g.epRead(uint16(ep), dst)
}

func (g *pro2Gadget) WriteBulk(src []byte) (int, error) {
	ep := g.epBulkIn.Load()
	if ep < 0 {
		return 0, syscall.EAGAIN
	}
	total := 0
	for total < len(src) {
		n, err := g.epWrite(uint16(ep), src[total:])
		if err != nil {
			return total, err
		}
		if n <= 0 {
			return total, io.ErrShortWrite
		}
		total += n
	}
	return total, nil
}

func (g *pro2Gadget) WriteHID(src []byte) error {
	ep := g.epHIDIn.Load()
	if ep < 0 {
		return syscall.EAGAIN
	}
	_, err := g.epWrite(uint16(ep), src)
	return err
}

func (g *pro2Gadget) epWrite(ep uint16, src []byte) (int, error) {
	if g.ctx.Err() != nil {
		return 0, syscall.ESHUTDOWN
	}
	var ioBuf usbRawEPIO
	ioBuf.ep = ep
	n := len(src)
	if n > len(ioBuf.data) {
		n = len(ioBuf.data)
	}
	ioBuf.length = uint32(n)
	copy(ioBuf.data[:n], src[:n])

	r, err := rawIoctl(g.fd, usbRawIoctlEPWrite, uintptr(unsafe.Pointer(&ioBuf)))
	return r, err
}

func (g *pro2Gadget) ReadHID(dst []byte) (int, error) {
	ep := g.epHIDOut.Load()
	if ep < 0 {
		return 0, syscall.EAGAIN
	}
	return g.epRead(uint16(ep), dst)
}

func (g *pro2Gadget) epRead(ep uint16, dst []byte) (int, error) {
	if g.ctx.Err() != nil {
		return 0, syscall.ESHUTDOWN
	}
	var ioBuf usbRawEPIO
	ioBuf.ep = ep
	n := len(dst)
	if n > len(ioBuf.data) {
		n = len(ioBuf.data)
	}
	ioBuf.length = uint32(n)

	r, err := rawIoctl(g.fd, usbRawIoctlEPRead, uintptr(unsafe.Pointer(&ioBuf)))
	if err != nil {
		return 0, err
	}
	if r > n {
		r = n
	}
	copy(dst, ioBuf.data[:r])
	return r, nil
}

func (g *pro2Gadget) ep0Loop() {
	defer g.ep0WG.Done()
	defer g.RegisterWorker()()
	var ev usbRawEvent
	for {
		if g.closing.Load() || g.ctx.Err() != nil {
			return
		}
		ev.typ = 0
		ev.length = uint32(len(ev.data))

		_, err := rawIoctl(g.fd, usbRawIoctlEventFetch, uintptr(unsafe.Pointer(&ev)))
		if err != nil {
			if g.closing.Load() || g.ctx.Err() != nil {
				return
			}
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			log.Printf("[pro2-usb] EVENT_FETCH ended: %v", err)
			return
		}

		switch ev.typ {
		case usbRawEventConnect:
			log.Printf("[pro2-usb] event: CONNECT")
		case usbRawEventReset:
			log.Printf("[pro2-usb] event: RESET")
			g.suspended.Store(false)
			g.disableAllEndpoints()
			if g.proto != nil {
				g.proto.ResetSession()
			}
		case usbRawEventDisconnect:
			log.Printf("[pro2-usb] event: DISCONNECT")
			g.suspended.Store(false)
			g.disableAllEndpoints()
			if g.proto != nil {
				g.proto.ResetSession()
			}
		case usbRawEventSuspend:
			log.Printf("[pro2-usb] event: SUSPEND")
			g.suspended.Store(true)
		case usbRawEventResume:
			log.Printf("[pro2-usb] event: RESUME")
			g.suspended.Store(false)
			if g.onActivity != nil {
				g.onActivity()
			}
		case usbRawEventControl:
			if ev.length < 8 {
				continue
			}
			g.handleControl(ev.data[:8])
		}
	}
}

func (g *pro2Gadget) handleControl(ctrl []byte) {
	reqType := ctrl[0]
	req := ctrl[1]
	wValue := binary.LittleEndian.Uint16(ctrl[2:4])
	wIndex := binary.LittleEndian.Uint16(ctrl[4:6])
	wLength := binary.LittleEndian.Uint16(ctrl[6:8])

	isIn := (reqType & 0x80) != 0
	reqClass := reqType & 0x60 // 0x00=Standard, 0x20=Class, 0x40=Vendor

	switch reqClass {
	case 0x00: // Standard USB requests
		g.handleStandardReq(reqType, req, wValue, wIndex, wLength, isIn)

	case 0x20: // HID Class requests
		switch req {
		case 0x0A, 0x0B: // SET_IDLE, SET_PROTOCOL
			_ = g.ep0Read(0)
		case 0x09: // SET_REPORT
			data, _ := g.ep0ReadData(int(wLength))
			log.Printf("[pro2-ep0] HID SET_REPORT val=0x%04x len=%d data=%s", wValue, len(data), hex.EncodeToString(data))
		case 0x01: // GET_REPORT
			g.ep0WriteTrim(make([]byte, 64), wLength)
		case 0x02: // GET_IDLE
			g.ep0WriteTrim([]byte{0x00}, wLength)
		case 0x03: // GET_PROTOCOL
			g.ep0WriteTrim([]byte{0x01}, wLength)
		default:
			log.Printf("[pro2-ep0] unhandled CLASS reqType=0x%02x req=0x%02x val=0x%04x idx=0x%04x len=%d",
				reqType, req, wValue, wIndex, wLength)
			g.ep0Stall()
		}

	case 0x40: // Vendor requests (Switch 2 EP0 handshake & MS OS 1.0)
		log.Printf("[pro2-ep0] VENDOR reqType=0x%02x req=0x%02x val=0x%04x idx=0x%04x len=%d",
			reqType, req, wValue, wIndex, wLength)
		if g.proto != nil {
			if resp, statusOnly, handled := g.proto.HandleEP0Vendor(reqType, req, wLength); handled {
				if statusOnly {
					_ = g.ep0Read(int(wLength))
				} else {
					g.ep0WriteTrim(resp, wLength)
				}
				return
			}
		}
		if isIn && req == 0x01 && wIndex == 0x0004 {
			g.ep0WriteTrim(pro2MSOSCompatID, wLength)
			return
		}
		if !isIn {
			data, _ := g.ep0ReadData(int(wLength))
			if len(data) > 0 {
				log.Printf("[pro2-ep0] VENDOR OUT data=%s", hex.EncodeToString(data))
			}
			return
		}
		g.ep0Stall()

	default:
		g.ep0Stall()
	}
}

func (g *pro2Gadget) handleStandardReq(reqType, req byte, wValue, wIndex, wLength uint16, isIn bool) {
	switch req {
	case 0x06: // GET_DESCRIPTOR
		descType := byte(wValue >> 8)
		descIdx := byte(wValue & 0xFF)
		switch descType {
		case 0x01: // Device
			g.ep0WriteTrim(pro2DeviceDescriptor, wLength)
		case 0x02: // Configuration
			g.ep0WriteTrim(pro2ConfigDescriptor, wLength)
		case 0x03: // String
			if s, ok := g.strings[descIdx]; ok {
				g.ep0WriteTrim(s, wLength)
			} else {
				g.ep0Stall()
			}
		case 0x21: // HID Descriptor
			g.ep0WriteTrim(pro2HIDDescriptor, wLength)
		case 0x22: // HID Report Descriptor
			g.ep0WriteTrim(pro2HIDReportDescriptor, wLength)
		default:
			// e.g. 0x06 DEVICE_QUALIFIER on Full-Speed device -> STALL
			g.ep0Stall()
		}

	case 0x09: // SET_CONFIGURATION
		cfgVal := byte(wValue & 0xFF)
		log.Printf("[pro2-ep0] SET_CONFIGURATION(%d)", cfgVal)
		if cfgVal == 0 {
			g.disableAllEndpoints()
			g.currentConfig = 0
		} else {
			if err := g.enableAllEndpoints(); err != nil {
				log.Printf("[pro2-ep0] enable endpoints failed: %v", err)
				g.ep0Stall()
				return
			}
			g.currentConfig = cfgVal
		}
		_ = g.ep0Read(0) // Status stage ACK for OUT control request

	case 0x08: // GET_CONFIGURATION
		g.ep0WriteTrim([]byte{g.currentConfig}, wLength)

	case 0x00: // GET_STATUS
		if reqType == 0x80 {
			g.ep0WriteTrim([]byte{0x01, 0x00}, wLength) // Self-powered
		} else {
			g.ep0WriteTrim([]byte{0x00, 0x00}, wLength)
		}

	case 0x0A: // GET_INTERFACE
		g.ep0WriteTrim([]byte{0x00}, wLength)

	case 0x0B: // SET_INTERFACE
		_ = g.ep0Read(0)

	case 0x01, 0x03: // CLEAR_FEATURE, SET_FEATURE
		_ = g.ep0Read(0)

	default:
		log.Printf("[pro2-ep0] unhandled STD reqType=0x%02x req=0x%02x val=0x%04x idx=0x%04x len=%d",
			reqType, req, wValue, wIndex, wLength)
		if isIn {
			g.ep0Stall()
		} else {
			_ = g.ep0Read(int(wLength))
		}
	}
}

func (g *pro2Gadget) enableAllEndpoints() error {
	g.epMu.Lock()
	defer g.epMu.Unlock()

	g.disableEndpointsLocked()

	hHIDIn, err := g.enableOneEP(&epDescHIDIn)
	if err != nil {
		return fmt.Errorf("enable EP 0x81 (HID IN): %w", err)
	}
	hHIDOut, err := g.enableOneEP(&epDescHIDOut)
	if err != nil {
		g.disableOneEP(hHIDIn)
		return fmt.Errorf("enable EP 0x01 (HID OUT): %w", err)
	}
	hBulkOut, err := g.enableOneEP(&epDescBulkOut)
	if err != nil {
		g.disableOneEP(hHIDOut)
		g.disableOneEP(hHIDIn)
		return fmt.Errorf("enable EP 0x02 (Bulk OUT): %w", err)
	}
	hBulkIn, err := g.enableOneEP(&epDescBulkIn)
	if err != nil {
		g.disableOneEP(hBulkOut)
		g.disableOneEP(hHIDOut)
		g.disableOneEP(hHIDIn)
		return fmt.Errorf("enable EP 0x82 (Bulk IN): %w", err)
	}

	_, _ = rawIoctl(g.fd, usbRawIoctlVbusDraw, 250) // 250 * 2mA = 500mA
	if !g.configuredOnce {
		_, _ = rawIoctl(g.fd, usbRawIoctlConfigure, 0)
		g.configuredOnce = true
	}

	g.epHIDIn.Store(int32(hHIDIn))
	g.epHIDOut.Store(int32(hHIDOut))
	g.epBulkOut.Store(int32(hBulkOut))
	g.epBulkIn.Store(int32(hBulkIn))
	g.configured.Store(true)
	g.suspended.Store(false)
	if g.onActivity != nil {
		g.onActivity()
	}

	log.Printf("[pro2-usb] endpoints enabled: hidIn=%d hidOut=%d bulkOut=%d bulkIn=%d",
		hHIDIn, hHIDOut, hBulkOut, hBulkIn)
	return nil
}

func (g *pro2Gadget) disableAllEndpoints() {
	g.epMu.Lock()
	defer g.epMu.Unlock()
	g.disableEndpointsLocked()
}

func (g *pro2Gadget) disableEndpointsLocked() {
	g.configured.Store(false)
	for _, slot := range []*atomic.Int32{&g.epHIDIn, &g.epHIDOut, &g.epBulkOut, &g.epBulkIn} {
		h := slot.Swap(-1)
		if h >= 0 {
			g.disableOneEP(int(h))
		}
	}
}

func (g *pro2Gadget) enableOneEP(desc *[9]byte) (int, error) {
	return rawIoctl(g.fd, usbRawIoctlEPEnable, uintptr(unsafe.Pointer(desc)))
}

func (g *pro2Gadget) disableOneEP(handle int) {
	_, _ = rawIoctl(g.fd, usbRawIoctlEPDisable, uintptr(handle))
}

func (g *pro2Gadget) ep0WriteTrim(data []byte, wLength uint16) {
	n := len(data)
	if n > int(wLength) {
		n = int(wLength)
	}
	if n > 512 {
		n = 512
	}
	var ioBuf usbRawEPIO
	ioBuf.length = uint32(n)
	if n < int(wLength) && n > 0 && n%64 == 0 {
		ioBuf.flags = usbRawIOFlagsZero
	}
	copy(ioBuf.data[:n], data[:n])
	if _, err := rawIoctl(g.fd, usbRawIoctlEP0Write, uintptr(unsafe.Pointer(&ioBuf))); err != nil {
		if g.ctx.Err() == nil {
			log.Printf("[pro2-ep0] EP0_WRITE(%dB) error: %v", n, err)
		}
	}
}

func (g *pro2Gadget) ep0Read(length int) error {
	_, err := g.ep0ReadData(length)
	return err
}

func (g *pro2Gadget) ep0ReadData(length int) ([]byte, error) {
	if length > 512 {
		length = 512
	}
	var ioBuf usbRawEPIO
	ioBuf.length = uint32(length)
	r, err := rawIoctl(g.fd, usbRawIoctlEP0Read, uintptr(unsafe.Pointer(&ioBuf)))
	if err != nil {
		return nil, err
	}
	if r < 0 || r > length {
		r = length
	}
	out := make([]byte, r)
	copy(out, ioBuf.data[:r])
	return out, nil
}

func (g *pro2Gadget) ep0Stall() {
	_, _ = rawIoctl(g.fd, usbRawIoctlEP0Stall, 0)
}

func rawIoctl(fd int, req uintptr, arg uintptr) (int, error) {
	r1, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, arg)
	if errno != 0 {
		return int(r1), errno
	}
	return int(r1), nil
}

func buildUTF16StringDesc(s string) []byte {
	runes := []rune(s)
	out := make([]byte, 2+len(runes)*2)
	out[0] = byte(len(out))
	out[1] = 0x03
	for i, r := range runes {
		binary.LittleEndian.PutUint16(out[2+i*2:4+i*2], uint16(r))
	}
	return out
}

func findUDC() (string, error) {
	entries, err := os.ReadDir("/sys/class/udc")
	if err != nil {
		return "", fmt.Errorf("read /sys/class/udc: %w", err)
	}
	for _, e := range entries {
		name := strings.TrimSpace(e.Name())
		if name != "" {
			return name, nil
		}
	}
	return "", errors.New("no USB Device Controller found in /sys/class/udc")
}

func (g *pro2Gadget) IsSuspended() bool {
	return g.suspended.Load()
}

func (g *pro2Gadget) SetOnActivity(fn func()) {
	g.onActivity = fn
}
