//go:build !linux

package rockchiphdmirx

import "errors"

type driver struct {
}

func New(config map[string]string) (*driver, error) {
	return &driver{}, errors.New("not supported on non-linux platforms")
}
