// v4l2_linux.go
package rockchiphdmirx

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Linux 64-bit V4L2 ioctl numbers (arm64 / amd64).
const (
	vidiocQueryDVTimings = 0x80845663 // _IOR('V', 99, struct v4l2_dv_timings)  size=132
	vidiocSubscribeEvent = 0x4020565a // _IOW('V', 90, struct v4l2_event_subscription) size=32
	vidiocDQEvent        = 0x80885659 // _IOR('V', 89, struct v4l2_event)       size=136

	v4l2EventSourceChange = 5
	v4l2DvBt6561120       = 0
)

type signalState int

const (
	signalUnknown signalState = iota
	signalLost
	signalLocked
)

type signalInfo struct {
	state  signalState
	width  int
	height int
}

type v4l2EventSubscription struct {
	Type     uint32
	ID       uint32
	Flags    uint32
	Reserved [5]uint32
}

type v4l2Monitor struct {
	device    string
	fd        int
	epfd      int
	hasEvents bool
}

func openV4L2Monitor(device string) *v4l2Monitor {
	m := &v4l2Monitor{device: device, fd: -1, epfd: -1}
	fd, err := syscall.Open(device, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		log.Printf("[rockchip-hdmirx] open V4L2 monitor %s failed: %v", device, err)
		return m
	}
	m.fd = fd

	sub := v4l2EventSubscription{Type: v4l2EventSourceChange}
	if err := ioctlPtr(fd, vidiocSubscribeEvent, unsafe.Pointer(&sub)); err != nil {
		log.Printf("[rockchip-hdmirx] V4L2_EVENT_SOURCE_CHANGE unavailable (%v), falling back to ioctl polling", err)
		return m
	}

	epfd, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		log.Printf("[rockchip-hdmirx] epoll_create1 failed (%v), falling back to ioctl polling", err)
		return m
	}
	ev := syscall.EpollEvent{
		Events: syscall.EPOLLPRI,
		Fd:     int32(fd),
	}
	if err := syscall.EpollCtl(epfd, syscall.EPOLL_CTL_ADD, fd, &ev); err != nil {
		_ = syscall.Close(epfd)
		log.Printf("[rockchip-hdmirx] epoll_ctl failed (%v), falling back to ioctl polling", err)
		return m
	}

	m.epfd = epfd
	m.hasEvents = true
	log.Printf("[rockchip-hdmirx] subscribed to V4L2_EVENT_SOURCE_CHANGE on %s", device)
	return m
}

func (m *v4l2Monitor) Close() {
	if m == nil {
		return
	}
	if m.epfd >= 0 {
		_ = syscall.Close(m.epfd)
		m.epfd = -1
	}
	if m.fd >= 0 {
		_ = syscall.Close(m.fd)
		m.fd = -1
	}
	m.hasEvents = false
}

// Probe queries live HDMI timings directly via VIDIOC_QUERY_DV_TIMINGS (no subprocess).
func (m *v4l2Monitor) Probe() signalInfo {
	if m == nil || m.fd < 0 {
		return probeSignalDevice(m.device)
	}
	return queryDVTimingsFD(m.fd)
}

// WaitEvent blocks up to timeout, returning true immediately if V4L2_EVENT_SOURCE_CHANGE fires.
func (m *v4l2Monitor) WaitEvent(ctx context.Context, timeout time.Duration) bool {
	if m == nil || !m.hasEvents {
		sleepCtx(ctx, timeout)
		return false
	}

	deadline := time.Now().Add(timeout)
	var events [1]syscall.EpollEvent

	for {
		if ctx.Err() != nil {
			return false
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return false
		}
		// Cap each epoll_wait slice to 150ms so ctx cancellation stays responsive.
		waitMs := int(rem.Milliseconds())
		if waitMs > 150 {
			waitMs = 150
		}
		if waitMs < 1 {
			waitMs = 1
		}

		n, err := syscall.EpollWait(m.epfd, events[:], waitMs)
		if err != nil {
			if errors.Is(err, syscall.EINTR) {
				continue
			}
			log.Printf("[rockchip-hdmirx] epoll_wait failed (%v), disabling event mode", err)
			m.hasEvents = false
			return false
		}
		if n > 0 {
			m.drainEvents()
			return true
		}
	}
}

func (m *v4l2Monitor) drainEvents() {
	var raw [136]byte // sizeof(struct v4l2_event) on 64-bit Linux
	for i := 0; i < 16; i++ {
		if err := ioctlPtr(m.fd, vidiocDQEvent, unsafe.Pointer(&raw[0])); err != nil {
			return
		}
	}
}

func probeSignalDevice(device string) signalInfo {
	fd, err := syscall.Open(device, syscall.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return signalInfo{state: signalUnknown}
	}
	defer syscall.Close(fd)
	return queryDVTimingsFD(fd)
}

func queryDVTimingsFD(fd int) signalInfo {
	// struct v4l2_dv_timings is __attribute__((packed)), 132 bytes:
	//   [0:4]  type (uint32, 0 = V4L2_DV_BT_656_1120)
	//   [4:8]  bt.width  (uint32)
	//   [8:12] bt.height (uint32)
	var buf [132]byte
	if err := ioctlPtr(fd, vidiocQueryDVTimings, unsafe.Pointer(&buf[0])); err != nil {
		switch {
		case errors.Is(err, syscall.EBUSY):
			return signalInfo{state: signalUnknown}
		case errors.Is(err, syscall.ENOLINK),
			errors.Is(err, syscall.ENOLCK),
			errors.Is(err, syscall.ERANGE),
			errors.Is(err, syscall.EIO),
			errors.Is(err, syscall.ENODATA),
			errors.Is(err, syscall.EAGAIN):
			return signalInfo{state: signalLost}
		default:
			return signalInfo{state: signalUnknown}
		}
	}

	dvType := binary.LittleEndian.Uint32(buf[0:4])
	if dvType != v4l2DvBt6561120 {
		return signalInfo{state: signalUnknown}
	}
	width := int(binary.LittleEndian.Uint32(buf[4:8]))
	height := int(binary.LittleEndian.Uint32(buf[8:12]))
	if width >= 320 && height >= 240 {
		return signalInfo{state: signalLocked, width: width, height: height}
	}
	return signalInfo{state: signalLost}
}

func ioctlPtr(fd int, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

func findDevice(requested string) (string, error) {
	if requested != "" && requested != "auto" {
		if _, err := os.Stat(requested); err != nil {
			return "", fmt.Errorf("HDMI RX device %q is unavailable: %w", requested, err)
		}
		return requested, nil
	}
	entries, err := os.ReadDir("/dev")
	if err != nil {
		return "", fmt.Errorf("scan video devices: %w", err)
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "video") {
			continue
		}
		path := filepath.Join("/dev", entry.Name())
		name, err := os.ReadFile(filepath.Join("/sys/class/video4linux", entry.Name(), "name"))
		if err == nil && (bytes.Contains(bytes.ToLower(name), []byte("hdmirx")) ||
			bytes.Contains(bytes.ToLower(name), []byte("hdmi rx")) ||
			bytes.Contains(bytes.ToLower(name), []byte("synopsys"))) {
			return path, nil
		}
	}
	return "", errors.New("no HDMI RX V4L2 device found; set driver_config.device to /dev/videoX")
}
