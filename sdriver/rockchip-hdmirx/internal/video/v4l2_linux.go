// internal/video/v4l2_linux.go
package video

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

type SignalState int

const (
	SignalUnknown SignalState = iota
	SignalLost
	SignalLocked
)

type SignalInfo struct {
	State  SignalState
	Width  int
	Height int
}

type v4l2EventSubscription struct {
	Type     uint32
	ID       uint32
	Flags    uint32
	Reserved [5]uint32
}

type Monitor struct {
	device    string
	fd        int
	epfd      int
	hasEvents bool
}

func OpenMonitor(device string) *Monitor {
	m := &Monitor{device: device, fd: -1, epfd: -1}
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

func (m *Monitor) HasEvents() bool {
	return m != nil && m.hasEvents
}

func (m *Monitor) Close() {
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

// Probe 通过 VIDIOC_QUERY_DV_TIMINGS 实时探测 HDMI 时序状态。
func (m *Monitor) Probe() SignalInfo {
	if m == nil {
		return SignalInfo{State: SignalUnknown}
	}
	if m.fd < 0 {
		return ProbeSignalDevice(m.device)
	}
	return queryDVTimingsFD(m.fd)
}

// WaitEvent 阻塞等待直到超时或收到 V4L2_EVENT_SOURCE_CHANGE 事件。
func (m *Monitor) WaitEvent(ctx context.Context, timeout time.Duration) bool {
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
		// 单次 epoll_wait 上限 150ms，确保 context 取消能快速响应。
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

func (m *Monitor) drainEvents() {
	var raw [136]byte // sizeof(struct v4l2_event) on 64-bit Linux
	for i := 0; i < 16; i++ {
		if err := ioctlPtr(m.fd, vidiocDQEvent, unsafe.Pointer(&raw[0])); err != nil {
			return
		}
	}
}

func ProbeSignalDevice(device string) SignalInfo {
	fd, err := syscall.Open(device, syscall.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return SignalInfo{State: SignalUnknown}
	}
	defer syscall.Close(fd)
	return queryDVTimingsFD(fd)
}

func queryDVTimingsFD(fd int) SignalInfo {
	// struct v4l2_dv_timings (__attribute__((packed)), 132 bytes):
	//   [0:4]  type (uint32, 0 = V4L2_DV_BT_656_1120)
	//   [4:8]  bt.width  (uint32)
	//   [8:12] bt.height (uint32)
	var buf [132]byte
	if err := ioctlPtr(fd, vidiocQueryDVTimings, unsafe.Pointer(&buf[0])); err != nil {
		switch {
		case errors.Is(err, syscall.EBUSY):
			return SignalInfo{State: SignalUnknown}
		case errors.Is(err, syscall.ENOLINK),
			errors.Is(err, syscall.ENOLCK),
			errors.Is(err, syscall.ERANGE),
			errors.Is(err, syscall.EIO),
			errors.Is(err, syscall.ENODATA),
			errors.Is(err, syscall.EAGAIN):
			return SignalInfo{State: SignalLost}
		default:
			return SignalInfo{State: SignalUnknown}
		}
	}

	dvType := binary.LittleEndian.Uint32(buf[0:4])
	if dvType != v4l2DvBt6561120 {
		return SignalInfo{State: SignalUnknown}
	}
	width := int(binary.LittleEndian.Uint32(buf[4:8]))
	height := int(binary.LittleEndian.Uint32(buf[8:12]))
	if width >= 320 && height >= 240 {
		return SignalInfo{State: SignalLocked, Width: width, Height: height}
	}
	return SignalInfo{State: SignalLost}
}

func ioctlPtr(fd int, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

func FindDevice(requested string) (string, error) {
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

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
