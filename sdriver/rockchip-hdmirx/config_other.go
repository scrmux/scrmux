//go:build !linux

// config.go
package rockchiphdmirx

import (
	_ "embed"
	"scrmux/sdriver"
)

func ConfigDescription() []sdriver.ConfigParamDescription {
	return []sdriver.ConfigParamDescription{}
}
