// device.go
package rockchiphdmirx

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
)

var deviceTreeProperties = []string{
	"/sys/firmware/devicetree/base/model",
	"/proc/device-tree/model",
	"/sys/firmware/devicetree/base/compatible",
	"/proc/device-tree/compatible",
}

type Device struct {
	DeviceID string `json:"device_id"`
	IP       string `json:"device_ip"`
	Port     int    `json:"device_port"`
}

func (d Device) GetType() string     { return "rockchip-hdmirx" }
func (d Device) GetDeviceID() string { return d.DeviceID }
func (d Device) GetIP() string       { return d.IP }
func (d Device) GetPort() int        { return d.Port }

// GetDevices reports the local HDMI RX on a Rockchip board.
func GetDevices() ([]Device, error) {
	hostname, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	if !hasMPPDevice() || !hasHDMIRXDevice() {
		return nil, nil
	}

	return []Device{{
		DeviceID: hostname,
		IP:       "127.0.0.1",
		Port:     0,
	}}, nil
}

func hasMPPDevice() bool {
	_, err := os.Stat("/dev/mpp_service")
	return err == nil
}

func hasHDMIRXDevice() bool {
	entries, err := filepath.Glob("/sys/class/video4linux/video*/name")
	if err != nil {
		return false
	}
	for _, path := range entries {
		name, err := os.ReadFile(path)
		if err != nil || !strings.Contains(strings.ToLower(string(name)), "hdmirx") {
			continue
		}
		devName := filepath.Base(filepath.Dir(path)) // 例如 video0
		if _, err := os.Stat(filepath.Join("/dev", devName)); err == nil {
			return true
		}
	}
	return false
}

func isRK3588() bool {
	for _, path := range deviceTreeProperties {
		property, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if strings.Contains(strings.ToLower(string(property)), "rk3588") {
			return true
		}
	}
	return false
}
