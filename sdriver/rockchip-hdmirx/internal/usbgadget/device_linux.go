// internal/usbgadget/device_linux.go
package usbgadget

import (
	"context"
	"encoding/binary"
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

	// Linux UAPI <linux/usb/raw_gadget.h> ioctl numbers (arm64 / x86_64)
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

	SpeedFull uint8 = 2 // USB_SPEED_FULL
	SpeedHigh uint8 = 3 // USB_SPEED_HIGH

	usbRawIOFlagsZero = 1 // USB_RAW_IO_FLAGS_ZERO

	usbRawEventConnect    = 1
	usbRawEventControl    = 2
	usbRawEventSuspend    = 3
	usbRawEventResume     = 4
	usbRawEventReset      = 5
	usbRawEventDisconnect = 6
)

// Spec 描述一个完整 USB 设备的静态描述符与默认激活端点。
type Spec struct {
	Name          string
	Speed         uint8
	DeviceDesc    []byte
	ConfigDesc    []byte
	Strings       map[byte][]byte
	HIDDescs      map[uint16][]byte // key: Interface Index (wIndex)
	ReportDescs   map[uint16][]byte // key: Interface Index (wIndex)
	Endpoints     [][9]byte         // SET_CONFIGURATION 时自动启用的默认端点（不含 Alt>=1 的动态 ISO 端点）
	MaxPowerUnits uint32            // VbusDraw 单位为 2mA，默认 250 (=500mA)
}

// SetupPacket 表示 EP0 收到的 8 字节 USB Control Setup 包。
type SetupPacket struct {
	ReqType byte
	Req     byte
	Value   uint16
	Index   uint16
	Length  uint16
}

func (s SetupPacket) IsIn() bool {
	return (s.ReqType & 0x80) != 0
}

// Hooks 允许上层设备挂接自定义类请求、厂商请求、接口切换与状态回调。
type Hooks struct {
	OnClassControl  func(s SetupPacket, outData []byte) (resp []byte, handled bool)
	OnVendorControl func(s SetupPacket, outData []byte) (resp []byte, handled bool)
	OnSetInterface  func(iface, alt uint16) error
	OnReset         func()
	OnActivity      func()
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

// Device 封装单个 /dev/raw-gadget 实例的生命周期、EP0 状态机与端点 I/O。
type Device struct {
	fd         int
	udc        string
	driverName string
	spec       Spec
	hooks      Hooks

	epMu           sync.Mutex
	eps            [256]atomic.Int32 // 按 bEndpointAddress 直接索引，-1 表示未启用
	altSettings    map[uint16]byte
	configured     atomic.Bool
	configuredOnce bool
	currentConfig  byte
	suspended      atomic.Bool

	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once

	closing    atomic.Bool
	ep0WG      sync.WaitGroup
	tidMu      sync.Mutex
	workerTIDs map[int]struct{}
}

func Start(parent context.Context, spec Spec, hooks Hooks) (*Device, error) {
	if spec.Name == "" {
		spec.Name = "usb-gadget"
	}
	if spec.Speed == 0 {
		spec.Speed = SpeedFull
	}
	if spec.MaxPowerUnits == 0 {
		spec.MaxPowerUnits = 250
	}

	udc, err := findUDC()
	if err != nil {
		return nil, err
	}

	// RK3588 使用 dwc3-gadget + fc000000.usb；兼容 dwc2 等 driver==udc 的板卡。
	candidates := []string{"dwc3-gadget", udc}
	var (
		fd         = -1
		driverUsed string
		errs       []error
	)
	for _, drv := range candidates {
		tryFD, err := openAndRunRawGadget(drv, udc, spec.Speed)
		if err == nil {
			fd = tryFD
			driverUsed = drv
			break
		}
		errs = append(errs, err)
	}
	if fd < 0 {
		return nil, fmt.Errorf("raw-gadget init/run failed for UDC %s: %w", udc, errors.Join(errs...))
	}

	ctx, cancel := context.WithCancel(parent)
	d := &Device{
		fd:          fd,
		udc:         udc,
		driverName:  driverUsed,
		spec:        spec,
		hooks:       hooks,
		altSettings: make(map[uint16]byte),
		workerTIDs:  make(map[int]struct{}),
		ctx:         ctx,
		cancel:      cancel,
	}
	for i := range d.eps {
		d.eps[i].Store(-1)
	}

	d.ep0WG.Add(1)
	go d.ep0Loop()

	log.Printf("[%s] raw-gadget bound (driver=%s, udc=%s, defaultEPs=%d)",
		spec.Name, driverUsed, udc, len(spec.Endpoints))
	return d, nil
}

func openAndRunRawGadget(driverName, deviceName string, speed uint8) (int, error) {
	var lastErr error
	for i := 0; i < 20; i++ {
		fd, err := syscall.Open(rawGadgetDev, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
		if err != nil {
			return -1, fmt.Errorf("open %s: %w", rawGadgetDev, err)
		}

		var initArg usbRawInit
		copy(initArg.driverName[:], driverName)
		copy(initArg.deviceName[:], deviceName)
		initArg.speed = speed

		if _, err := rawIoctl(fd, usbRawIoctlInit, uintptr(unsafe.Pointer(&initArg))); err != nil {
			_ = syscall.Close(fd)
			return -1, fmt.Errorf("USB_RAW_IOCTL_INIT(%s,%s): %w", driverName, deviceName, err)
		}

		_, runErr := rawIoctl(fd, usbRawIoctlRun, 0)
		if runErr == nil {
			return fd, nil
		}
		_ = syscall.Close(fd) // 失败后内核已将该 fd 置为 STATE_DEV_FAILED，必须关闭重开
		lastErr = fmt.Errorf("USB_RAW_IOCTL_RUN(%s,%s): %w", driverName, deviceName, runErr)

		if !errors.Is(runErr, syscall.EBUSY) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return -1, lastErr
}

func (d *Device) IsConfigured() bool {
	return d.configured.Load()
}

func (d *Device) IsSuspended() bool {
	return d.suspended.Load()
}

// EnableEndpoint 动态启用单个端点（例如 UAC1 AudioStreaming 切换到 Alt 1 时的 ISO OUT 端点）。
func (d *Device) EnableEndpoint(desc [9]byte) error {
	d.epMu.Lock()
	defer d.epMu.Unlock()

	if d.closing.Load() || d.fd < 0 {
		return syscall.ESHUTDOWN
	}

	addr := desc[2]
	if old := d.eps[addr].Swap(-1); old >= 0 {
		_, _ = rawIoctl(d.fd, usbRawIoctlEPDisable, uintptr(old))
	}

	h, err := rawIoctl(d.fd, usbRawIoctlEPEnable, uintptr(unsafe.Pointer(&desc)))
	if err != nil {
		return fmt.Errorf("enable EP 0x%02x: %w", addr, err)
	}
	d.eps[addr].Store(int32(h))
	log.Printf("[%s] dynamic EP 0x%02x enabled (handle=%d)", d.spec.Name, addr, h)
	return nil
}

// DisableEndpoint 动态禁用单个端点并唤醒阻塞在该端点上的读/写协程。
func (d *Device) DisableEndpoint(epAddr byte) {
	d.epMu.Lock()
	h := d.eps[epAddr].Swap(-1)
	if h >= 0 && d.fd >= 0 {
		_, _ = rawIoctl(d.fd, usbRawIoctlEPDisable, uintptr(h))
		log.Printf("[%s] dynamic EP 0x%02x disabled", d.spec.Name, epAddr)
	}
	d.epMu.Unlock()
}

// RegisterWorker 将当前协程绑定到 OS 线程并登记 TID，便于关闭或端点切换时通过 SIGURG 打断阻塞 ioctl。
func (d *Device) RegisterWorker() func() {
	runtime.LockOSThread()
	tid := syscall.Gettid()
	d.tidMu.Lock()
	d.workerTIDs[tid] = struct{}{}
	d.tidMu.Unlock()
	return func() {
		d.tidMu.Lock()
		delete(d.workerTIDs, tid)
		d.tidMu.Unlock()
		runtime.UnlockOSThread()
	}
}

func (d *Device) KickWorkers() {
	pid := os.Getpid()
	d.tidMu.Lock()
	tids := make([]int, 0, len(d.workerTIDs))
	for tid := range d.workerTIDs {
		tids = append(tids, tid)
	}
	d.tidMu.Unlock()
	for _, tid := range tids {
		_ = syscall.Tgkill(pid, tid, syscall.SIGURG)
	}
}

func (d *Device) BeginClose() {
	d.closing.Store(true)
	d.configured.Store(false)
	d.cancel()
	d.KickWorkers()
	time.Sleep(20 * time.Millisecond)
	d.disableAllEndpoints()
}

func (d *Device) FinishClose() {
	d.once.Do(func() {
		done := make(chan struct{})
		go func() {
			d.ep0WG.Wait()
			close(done)
		}()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		deadline := time.NewTimer(1500 * time.Millisecond)
		defer deadline.Stop()
	waitEP0:
		for {
			select {
			case <-done:
				break waitEP0
			case <-deadline.C:
				log.Printf("[%s] warning: ep0Loop timeout, forcing fd close", d.spec.Name)
				break waitEP0
			case <-ticker.C:
				d.KickWorkers()
			}
		}
		if d.fd >= 0 {
			_ = syscall.Close(d.fd)
			d.fd = -1
		}
		log.Printf("[%s] raw-gadget closed and UDC released", d.spec.Name)
	})
}

func (d *Device) Close() {
	d.BeginClose()
	d.FinishClose()
}

func (d *Device) epHandle(epAddr byte) (uint16, bool) {
	h := d.eps[epAddr].Load()
	if h < 0 {
		return 0, false
	}
	return uint16(h), true
}

func (d *Device) EPRead(epAddr byte, dst []byte) (int, error) {
	if !d.configured.Load() {
		return 0, syscall.EAGAIN
	}
	if d.ctx.Err() != nil {
		return 0, syscall.ESHUTDOWN
	}
	ep, ok := d.epHandle(epAddr)
	if !ok {
		return 0, syscall.EAGAIN
	}

	var ioBuf usbRawEPIO
	ioBuf.ep = ep
	n := len(dst)
	if n > len(ioBuf.data) {
		n = len(ioBuf.data)
	}
	ioBuf.length = uint32(n)

	r, err := rawIoctl(d.fd, usbRawIoctlEPRead, uintptr(unsafe.Pointer(&ioBuf)))
	if err != nil {
		return 0, err
	}
	if r > n {
		r = n
	}
	copy(dst, ioBuf.data[:r])
	return r, nil
}

func (d *Device) EPWrite(epAddr byte, src []byte) (int, error) {
	if !d.configured.Load() || d.suspended.Load() {
		return 0, syscall.EAGAIN
	}
	if d.ctx.Err() != nil {
		return 0, syscall.ESHUTDOWN
	}
	ep, ok := d.epHandle(epAddr)
	if !ok {
		return 0, syscall.EAGAIN
	}

	var ioBuf usbRawEPIO
	ioBuf.ep = ep
	n := len(src)
	if n > len(ioBuf.data) {
		n = len(ioBuf.data)
	}
	ioBuf.length = uint32(n)
	copy(ioBuf.data[:n], src[:n])

	return rawIoctl(d.fd, usbRawIoctlEPWrite, uintptr(unsafe.Pointer(&ioBuf)))
}

func (d *Device) EPWriteAll(epAddr byte, src []byte) (int, error) {
	total := 0
	for total < len(src) {
		n, err := d.EPWrite(epAddr, src[total:])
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

func (d *Device) ep0Loop() {
	defer d.ep0WG.Done()
	defer d.RegisterWorker()()

	var ev usbRawEvent
	for {
		if d.closing.Load() || d.ctx.Err() != nil {
			return
		}
		ev.typ = 0
		ev.length = uint32(len(ev.data))

		_, err := rawIoctl(d.fd, usbRawIoctlEventFetch, uintptr(unsafe.Pointer(&ev)))
		if err != nil {
			if d.closing.Load() || d.ctx.Err() != nil {
				return
			}
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			log.Printf("[%s] EVENT_FETCH ended: %v", d.spec.Name, err)
			return
		}

		switch ev.typ {
		case usbRawEventConnect:
			log.Printf("[%s] event: CONNECT", d.spec.Name)
		case usbRawEventReset:
			log.Printf("[%s] event: RESET", d.spec.Name)
			d.suspended.Store(false)
			d.disableAllEndpoints()
			if d.hooks.OnReset != nil {
				d.hooks.OnReset()
			}
		case usbRawEventDisconnect:
			log.Printf("[%s] event: DISCONNECT", d.spec.Name)
			d.suspended.Store(false)
			d.disableAllEndpoints()
			if d.hooks.OnReset != nil {
				d.hooks.OnReset()
			}
		case usbRawEventSuspend:
			log.Printf("[%s] event: SUSPEND", d.spec.Name)
			d.suspended.Store(true)
		case usbRawEventResume:
			log.Printf("[%s] event: RESUME", d.spec.Name)
			d.suspended.Store(false)
			if d.hooks.OnActivity != nil {
				d.hooks.OnActivity()
			}
		case usbRawEventControl:
			if ev.length < 8 {
				continue
			}
			d.handleControl(ev.data[:8])
		}
	}
}

func (d *Device) handleControl(ctrl []byte) {
	pkt := SetupPacket{
		ReqType: ctrl[0],
		Req:     ctrl[1],
		Value:   binary.LittleEndian.Uint16(ctrl[2:4]),
		Index:   binary.LittleEndian.Uint16(ctrl[4:6]),
		Length:  binary.LittleEndian.Uint16(ctrl[6:8]),
	}
	// log.Printf("[%s][ep0] rt=0x%02x req=0x%02x val=0x%04x idx=0x%04x len=%d",
	// d.spec.Name, pkt.ReqType, pkt.Req, pkt.Value, pkt.Index, pkt.Length)
	switch pkt.ReqType & 0x60 {
	case 0x00:
		d.handleStandardReq(pkt)
	case 0x20:
		d.handleClassReq(pkt)
	case 0x40:
		d.handleVendorReq(pkt)
	default:
		d.ep0Stall()
	}
}

func (d *Device) handleStandardReq(pkt SetupPacket) {
	switch pkt.Req {
	case 0x06: // GET_DESCRIPTOR
		descType := byte(pkt.Value >> 8)
		descIdx := byte(pkt.Value & 0xFF)
		switch descType {
		case 0x01: // Device
			d.ep0WriteTrim(d.spec.DeviceDesc, pkt.Length)
		case 0x02: // Configuration
			d.ep0WriteTrim(d.spec.ConfigDesc, pkt.Length)
		case 0x03: // String
			if s, ok := d.spec.Strings[descIdx]; ok {
				d.ep0WriteTrim(s, pkt.Length)
			} else {
				d.ep0Stall()
			}
		case 0x21: // HID Descriptor
			if desc, ok := d.spec.HIDDescs[pkt.Index]; ok {
				d.ep0WriteTrim(desc, pkt.Length)
			} else {
				d.ep0Stall()
			}
		case 0x22: // HID Report Descriptor
			if desc, ok := d.spec.ReportDescs[pkt.Index]; ok {
				d.ep0WriteTrim(desc, pkt.Length)
			} else {
				d.ep0Stall()
			}
		default:
			d.ep0Stall()
		}

	case 0x09: // SET_CONFIGURATION
		cfgVal := byte(pkt.Value & 0xFF)
		log.Printf("[%s] SET_CONFIGURATION(%d)", d.spec.Name, cfgVal)
		if cfgVal == 0 {
			d.disableAllEndpoints()
			d.currentConfig = 0
		} else {
			if err := d.enableDefaultEndpoints(); err != nil {
				log.Printf("[%s] enable endpoints failed: %v", d.spec.Name, err)
				d.ep0Stall()
				return
			}
			d.currentConfig = cfgVal
		}
		_ = d.ep0Read(0)

	case 0x08: // GET_CONFIGURATION
		d.ep0WriteTrim([]byte{d.currentConfig}, pkt.Length)

	case 0x00: // GET_STATUS
		if pkt.ReqType == 0x80 {
			d.ep0WriteTrim([]byte{0x01, 0x00}, pkt.Length) // Self-powered
		} else {
			d.ep0WriteTrim([]byte{0x00, 0x00}, pkt.Length)
		}

	case 0x0A: // GET_INTERFACE
		d.epMu.Lock()
		alt := d.altSettings[pkt.Index]
		d.epMu.Unlock()
		d.ep0WriteTrim([]byte{alt}, pkt.Length)

	case 0x0B: // SET_INTERFACE
		if d.hooks.OnSetInterface != nil {
			if err := d.hooks.OnSetInterface(pkt.Index, pkt.Value); err != nil {
				log.Printf("[%s] SET_INTERFACE(iface=%d, alt=%d) rejected: %v",
					d.spec.Name, pkt.Index, pkt.Value, err)
				d.ep0Stall()
				return
			}
		}
		d.epMu.Lock()
		d.altSettings[pkt.Index] = byte(pkt.Value)
		d.epMu.Unlock()
		_ = d.ep0Read(0)

	case 0x01, 0x03: // CLEAR_FEATURE, SET_FEATURE
		_ = d.ep0Read(0)

	default:
		if pkt.IsIn() {
			d.ep0Stall()
		} else {
			_ = d.ep0Read(int(pkt.Length))
		}
	}
}

func (d *Device) handleClassReq(pkt SetupPacket) {
	if !pkt.IsIn() {
		outData, _ := d.ep0ReadData(int(pkt.Length))
		if d.hooks.OnClassControl != nil {
			d.hooks.OnClassControl(pkt, outData)
		}
		return
	}

	if d.hooks.OnClassControl != nil {
		if resp, handled := d.hooks.OnClassControl(pkt, nil); handled {
			d.ep0WriteTrim(resp, pkt.Length)
			return
		}
	}

	// 标准 HID Class IN 兜底响应
	switch pkt.Req {
	case 0x01: // GET_REPORT
		n := int(pkt.Length)
		if n == 0 || n > 64 {
			n = 64
		}
		d.ep0WriteTrim(make([]byte, n), pkt.Length)
	case 0x02: // GET_IDLE
		d.ep0WriteTrim([]byte{0x00}, pkt.Length)
	case 0x03: // GET_PROTOCOL
		d.ep0WriteTrim([]byte{0x01}, pkt.Length)
	default:
		d.ep0Stall()
	}
}

func (d *Device) handleVendorReq(pkt SetupPacket) {
	if !pkt.IsIn() {
		outData, _ := d.ep0ReadData(int(pkt.Length))
		if d.hooks.OnVendorControl != nil {
			d.hooks.OnVendorControl(pkt, outData)
		}
		return
	}

	if d.hooks.OnVendorControl != nil {
		if resp, handled := d.hooks.OnVendorControl(pkt, nil); handled {
			d.ep0WriteTrim(resp, pkt.Length)
			return
		}
	}
	d.ep0Stall()
}

func (d *Device) enableDefaultEndpoints() error {
	d.epMu.Lock()
	defer d.epMu.Unlock()

	d.disableEndpointsLocked()

	type bound struct {
		addr   byte
		handle int
	}
	enabled := make([]bound, 0, len(d.spec.Endpoints))

	for i := range d.spec.Endpoints {
		desc := d.spec.Endpoints[i]
		h, err := rawIoctl(d.fd, usbRawIoctlEPEnable, uintptr(unsafe.Pointer(&desc)))
		if err != nil {
			for _, b := range enabled {
				_, _ = rawIoctl(d.fd, usbRawIoctlEPDisable, uintptr(b.handle))
			}
			return fmt.Errorf("enable EP 0x%02x: %w", desc[2], err)
		}
		enabled = append(enabled, bound{addr: desc[2], handle: h})
	}

	_, _ = rawIoctl(d.fd, usbRawIoctlVbusDraw, uintptr(d.spec.MaxPowerUnits))
	if !d.configuredOnce {
		_, _ = rawIoctl(d.fd, usbRawIoctlConfigure, 0)
		d.configuredOnce = true
	}

	for _, b := range enabled {
		d.eps[b.addr].Store(int32(b.handle))
	}
	d.configured.Store(true)
	d.suspended.Store(false)

	if d.hooks.OnActivity != nil {
		d.hooks.OnActivity()
	}
	log.Printf("[%s] %d default endpoints enabled", d.spec.Name, len(enabled))
	return nil
}

func (d *Device) disableAllEndpoints() {
	d.epMu.Lock()
	defer d.epMu.Unlock()
	d.disableEndpointsLocked()
}

func (d *Device) disableEndpointsLocked() {
	d.configured.Store(false)
	clear(d.altSettings)
	for i := range d.eps {
		if h := d.eps[i].Swap(-1); h >= 0 && d.fd >= 0 {
			_, _ = rawIoctl(d.fd, usbRawIoctlEPDisable, uintptr(h))
		}
	}
}

func (d *Device) ep0WriteTrim(data []byte, wLength uint16) {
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
	if _, err := rawIoctl(d.fd, usbRawIoctlEP0Write, uintptr(unsafe.Pointer(&ioBuf))); err != nil {
		if d.ctx.Err() == nil {
			log.Printf("[%s] EP0_WRITE(%dB) error: %v", d.spec.Name, n, err)
		}
	}
}

func (d *Device) ep0Read(length int) error {
	_, err := d.ep0ReadData(length)
	return err
}

func (d *Device) ep0ReadData(length int) ([]byte, error) {
	if length > 512 {
		length = 512
	}
	var ioBuf usbRawEPIO
	ioBuf.length = uint32(length)
	r, err := rawIoctl(d.fd, usbRawIoctlEP0Read, uintptr(unsafe.Pointer(&ioBuf)))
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

func (d *Device) ep0Stall() {
	// log.Printf("[%s][ep0] STALL", d.spec.Name)
	_, _ = rawIoctl(d.fd, usbRawIoctlEP0Stall, 0)
}

func rawIoctl(fd int, req uintptr, arg uintptr) (int, error) {
	r1, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, arg)
	if errno != 0 {
		return int(r1), errno
	}
	return int(r1), nil
}

func findUDC() (string, error) {
	entries, err := os.ReadDir("/sys/class/udc")
	if err != nil {
		return "", fmt.Errorf("read /sys/class/udc: %w", err)
	}
	for _, e := range entries {
		if name := strings.TrimSpace(e.Name()); name != "" {
			return name, nil
		}
	}
	return "", errors.New("no USB Device Controller found in /sys/class/udc")
}
