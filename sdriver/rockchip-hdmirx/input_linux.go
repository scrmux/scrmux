package rockchiphdmirx

import (
	"scrmux/sdriver"
	"syscall"
)

func (d *Driver) SendEvent(event sdriver.Event) error {
	switch e := event.(type) {
	case sdriver.GamepadEvent:
		// log.Println("Gamepad event:", e)
		if d.gamepad != nil {
			d.gamepad.Update(e)
		}
		// Switch 2 is sleeping (NO-SIGNAL): pressing HOME triggers BLE wake beacon.
		if d.bleWake != nil && d.inNoSig.Load() && (e.Buttons&gsBtnSpecial) != 0 {
			d.bleWake.TriggerAsync()
		}
		return nil
	case sdriver.IDRReqEvent:
		d.RequestIDR(true)
		return nil
	default:
		return nil
	}
}

func (d *Driver) RequestIDR(firstFrame bool) {
	// 正在零拷贝推流时，直接发 SIGUSR1 让硬件 VPU 下一帧产出最新画面真 IDR
	if d.nativeEnc != "" && d.signalActiveCmd(syscall.SIGUSR1) {
		return
	}

	d.mu.RLock()
	var bundled []byte
	if len(d.lastKeyPkt) > 0 {
		bundled = append([]byte(nil), d.lastKeyPkt...)
	} else {
		for _, nal := range [][]byte{d.lastVPS, d.lastSPS, d.lastPPS} {
			if len(nal) > 0 {
				bundled = append(bundled, annexBStartCode...)
				bundled = append(bundled, nal...)
			}
		}
		for _, slice := range d.lastIDRSlices {
			if len(slice) > 0 {
				bundled = append(bundled, annexBStartCode...)
				bundled = append(bundled, slice...)
			}
		}
	}
	d.mu.RUnlock()
	if len(bundled) > 0 {
		d.trySendVideoBox(sdriver.AVBox{Data: bundled, NoDuration: true})
	}
}
