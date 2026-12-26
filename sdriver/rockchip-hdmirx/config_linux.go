// config.go
package rockchiphdmirx

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"scrmux/consts"
	"scrmux/sdriver"
	"strconv"
	"strings"
)

const (
	defaultHCIDev = "hci0"
	defaultWidth  = 1920
	defaultHeight = 1080
)

// DeviceType 定义目标设备类型，决定自动启用的输入后端。
type DeviceType string

const (
	DeviceTypeSwitch   DeviceType = "Switch 1/2"
	DeviceTypePC       DeviceType = "PC"
	DeviceTypeViewOnly DeviceType = "View Only"
)

// Config 为校验后的强类型驱动配置。
type Config struct {
	Device      string
	DeviceType  DeviceType
	VideoCodec  string
	BitRateBps  int
	FPS         int
	HCIDevice   string
	BondPath    string
	BTAudio     bool
	BTAudioName string
}

func ConfigDescription() []sdriver.ConfigParamDescription {
	return []sdriver.ConfigParamDescription{
		{
			Name:        "device_type",
			Type:        "string",
			Required:    true,
			Default:     string(DeviceTypeSwitch),
			Options:     []string{string(DeviceTypeSwitch), string(DeviceTypePC), string(DeviceTypeViewOnly)},
			Badge:       true,
			Description: "Target device (Switch 1/2: Pro2 gamepad, PC: USB keyboard/mouse/pen)",
		},
		{
			Name:        "video_bit_rate",
			Type:        "slider",
			Required:    true,
			Default:     8,
			Unit:        "Mbps",
			Min:         1,
			Max:         100,
			Step:        1,
			Badge:       true,
			Description: "Video bit rate",
		},
		{
			Name:        "frame_rate",
			Type:        "integer",
			Required:    false,
			Default:     60,
			Options:     []string{"30", "60", "90", "120"},
			Description: "Target capture frame rate",
		},
		{
			Name:        "bt_audio",
			Type:        "boolean",
			Required:    false,
			Default:     false,
			Description: "Enable Bluetooth A2DP speaker mode for audio capture (requires ffmpeg & bluetoothd)",
		},
		{
			Name:        "device",
			Type:        "string",
			Required:    false,
			Default:     "auto",
			Description: "HDMI RX V4L2 device, e.g. /dev/video0",
		},
	}
}

func parseConfig(raw map[string]string) (Config, error) {
	devType, err := parseDeviceType(raw["device_type"])
	if err != nil {
		return Config{}, err
	}

	codec, err := parseVideoCodec(raw["video_codec"])
	if err != nil {
		return Config{}, err
	}

	bitRateMbps, err := parseIntRange(raw["video_bit_rate"], 8, 1, 100, "video_bit_rate")
	if err != nil {
		return Config{}, err
	}

	fps, err := parseIntRange(raw["frame_rate"], 60, 1, 120, "frame_rate")
	if err != nil {
		return Config{}, err
	}

	device := strings.TrimSpace(raw["device"])
	if device == "" {
		device = "auto"
	}

	return Config{
		Device:      device,
		DeviceType:  devType,
		VideoCodec:  codec,
		BitRateBps:  bitRateMbps * 1_000_000,
		FPS:         fps,
		HCIDevice:   defaultHCIDev,
		BondPath:    defaultBondPath(),
		BTAudio:     strings.EqualFold(strings.TrimSpace(raw["bt_audio"]), "true"),
		BTAudioName: "Scrmux Audio Receiver",
	}, nil
}

func parseDeviceType(value string) (DeviceType, error) {
	v := DeviceType(strings.TrimSpace(value))
	switch v {
	case DeviceTypeSwitch, DeviceTypePC, DeviceTypeViewOnly:
		return v, nil
	case "":
		return DeviceTypeViewOnly, nil
	default:
		return "", fmt.Errorf("unsupported device_type %q", value)
	}
}

func parseVideoCodec(value string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" {
		return consts.CODEC_TYPE_H264, nil
	}
	if v != consts.CODEC_TYPE_H264 && v != consts.CODEC_TYPE_H265 {
		return "", fmt.Errorf("video_codec must be %s or %s", consts.CODEC_TYPE_H264, consts.CODEC_TYPE_H265)
	}
	return v, nil
}

func parseIntRange(value string, fallback, minVal, maxVal int, name string) (int, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minVal || n > maxVal {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", name, minVal, maxVal)
	}
	return n, nil
}

func defaultBondPath() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "scrmux", "switch2_bond.json")
	}
	return filepath.Join(os.TempDir(), "scrmux_switch2_bond.json")
}

//go:embed rk-hdmirx-enc/rk-hdmirx-enc
var nativeEncoder []byte

//go:embed assets/nosignal.h264
var noSignalH264 []byte

//go:embed assets/nosignal.h265
var noSignalH265 []byte

func noSignalFrame(codec string) []byte {
	if codec == consts.CODEC_TYPE_H265 {
		return noSignalH265
	}
	return noSignalH264
}

// releaseNativeEncoder 原子化释放嵌入式零拷贝编码器，避免重启时触发 ETXTBSY。
func releaseNativeEncoder() (string, error) {
	if len(nativeEncoder) == 0 {
		return "", fmt.Errorf("embedded rk-hdmirx-enc is empty")
	}
	path := filepath.Join(os.TempDir(), "rk-hdmirx-enc")

	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, nativeEncoder) {
		_ = os.Chmod(path, 0755)
		return path, nil
	}

	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, nativeEncoder, 0755); err != nil {
		return "", fmt.Errorf("write native encoder: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("install native encoder: %w", err)
	}
	return path, nil
}
