// internal/input/switchpro2/rumble.go
package switchpro2

import (
	"sync"
	"time"
)

const (
	rumbleReportID       = 0x02
	rumbleMinInterval    = 40 * time.Millisecond  // 节流上限 ~25Hz
	rumbleWatchdogPeriod = 150 * time.Millisecond // 停包自动归零超时
	rumbleDurationMs     = 140                    // 略大于节流周期，确保前端 playEffect 无缝衔接
	rumbleJumpThreshold  = 32                     // 幅度突变阈值，立即推送
)

// RumbleCallback 向上层上报归并后的双马达震动强度与建议持续时长。
type RumbleCallback func(strong, weak uint8, durationMs uint16)

type rumbleTracker struct {
	cb RumbleCallback

	mu       sync.Mutex
	active   bool
	lastS    uint8
	lastW    uint8
	lastSent time.Time
	timer    *time.Timer
	closed   bool
}

func newRumbleTracker(cb RumbleCallback) *rumbleTracker {
	return &rumbleTracker{cb: cb}
}

// FeedPacket 解析 EP 0x01 收到的 Switch 2 HID OUT 震动报告。
func (r *rumbleTracker) FeedPacket(pkt []byte) {
	if r == nil || r.cb == nil || len(pkt) < 33 || pkt[0] != rumbleReportID {
		return
	}

	lowL, highL := parseSideRumble(pkt[1:17])
	lowR, highR := parseSideRumble(pkt[17:33])

	maxLow := max(lowL, lowR)
	maxHigh := max(highL, highR)

	strong := scaleAmp10To8(maxLow)
	weak := scaleAmp10To8(maxHigh)
	r.update(strong, weak)
}

func parseSideRumble(block []byte) (maxLow, maxHigh uint16) {
	hdr := block[0]
	if (hdr & 0x40) == 0 {
		return 0, 0
	}
	count := int((hdr >> 4) & 0x03)
	if count == 0 {
		return 0, 0
	}
	if count > 3 {
		count = 3
	}

	for i := 0; i < count; i++ {
		b := block[1+i*5 : 1+(i+1)*5]
		v := uint64(b[0]) |
			uint64(b[1])<<8 |
			uint64(b[2])<<16 |
			uint64(b[3])<<24 |
			uint64(b[4])<<32

		lowAmp := uint16((v >> 10) & 0x3FF)
		highAmp := uint16((v >> 30) & 0x3FF)
		if lowAmp > maxLow {
			maxLow = lowAmp
		}
		if highAmp > maxHigh {
			maxHigh = highAmp
		}
	}
	return maxLow, maxHigh
}

// scaleAmp10To8 将 10-bit (0..1023) HD Rumble 振幅映射到 8-bit (0..255)。
// 若实测普通手柄震感偏轻，可将此处的 >>2 调整为带增益的线性或伽马映射。
func scaleAmp10To8(amp uint16) uint8 {
	if amp == 0 {
		return 0
	}
	v := amp >> 2
	if v == 0 {
		return 1 // 保留极轻震动，避免非零被截断为 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func (r *rumbleTracker) update(strong, weak uint8) {
	now := time.Now()
	isZero := strong == 0 && weak == 0

	var (
		shouldEmit bool
		dur        uint16
	)

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}

	if isZero {
		if r.timer != nil {
			r.timer.Stop()
		}
		if r.active {
			r.active = false
			r.lastS, r.lastW = 0, 0
			r.lastSent = now
			shouldEmit = true
			dur = 0
		}
	} else {
		jump := absDiff(strong, r.lastS) >= rumbleJumpThreshold ||
			absDiff(weak, r.lastW) >= rumbleJumpThreshold

		if !r.active || jump || now.Sub(r.lastSent) >= rumbleMinInterval {
			r.active = true
			r.lastS, r.lastW = strong, weak
			r.lastSent = now
			shouldEmit = true
			dur = rumbleDurationMs
		}

		if r.timer == nil {
			r.timer = time.AfterFunc(rumbleWatchdogPeriod, r.onSilenceTimeout)
		} else {
			r.timer.Reset(rumbleWatchdogPeriod)
		}
	}
	r.mu.Unlock()

	if shouldEmit {
		r.cb(strong, weak, dur)
	}
}

func (r *rumbleTracker) onSilenceTimeout() {
	r.mu.Lock()
	if r.closed || !r.active {
		r.mu.Unlock()
		return
	}
	r.active = false
	r.lastS, r.lastW = 0, 0
	r.mu.Unlock()

	r.cb(0, 0, 0)
}

func (r *rumbleTracker) Reset() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.timer != nil {
		r.timer.Stop()
	}
	wasActive := r.active
	r.active = false
	r.lastS, r.lastW = 0, 0
	r.mu.Unlock()

	if wasActive && r.cb != nil {
		r.cb(0, 0, 0)
	}
}

func (r *rumbleTracker) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.closed = true
	if r.timer != nil {
		r.timer.Stop()
	}
	r.active = false
	r.mu.Unlock()
}

func absDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
