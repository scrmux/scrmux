//go:build !linux

// driver_other.go
package rockchiphdmirx

import (
	"errors"
	"scrmux/sdriver"
)

type driver struct {
}

func New(config map[string]string) (*driver, error) {
	return &driver{}, errors.New("not supported on non-linux platforms")
}

func (d *driver) GetReceivers() (<-chan sdriver.AVBox, <-chan sdriver.AVBox, chan sdriver.Event, chan sdriver.Event) {
	return nil, nil, nil, nil
}
func (d *driver) SendEvent(event sdriver.Event) error {
	return errors.New("not supported on non-linux platforms")
}

func (d *driver) Start() error {
	return errors.New("not supported on non-linux platforms")
}

// func (d *driver) Pause() {}

func (d *driver) RequestIDR(force bool) {
}

func (d *driver) Capabilities() sdriver.DriverCaps {
	return sdriver.DriverCaps{}
}

// func (d *driver) CanControl() bool
// func (d *driver) CodecInfo() (videoCodec string, audioCodec string)
func (d *driver) MediaMeta() sdriver.MediaMeta {
	return sdriver.MediaMeta{}
}

func (d *driver) Stop() {
}
