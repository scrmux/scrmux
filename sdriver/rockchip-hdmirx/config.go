// config.go
package rockchiphdmirx

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"scrmux/sdriver"
	"strconv"
	"strings"
)

func ConfigDescription() []sdriver.ConfigParamDescription {
	return []sdriver.ConfigParamDescription{
		{Name: "device", Type: "string", Required: false, Default: "auto", Description: "HDMI RX V4L2 device, e.g. /dev/video0"},
		{Name: "device_type", Type: "string", Required: true, Options: []string{"PC", "Switch 1/2", "View Only"}, Description: "HDMI RX device type"},
		// {Name: "ffmpeg", Type: "string", Required: false, Default: "/usr/lib/jellyfin-ffmpeg/ffmpeg", Description: "FFmpeg executable with RKMPP encoders"},
		// {Name: "video_codec", Type: "string", Required: true, Default: consts.CODEC_TYPE_H264, Options: []string{consts.CODEC_TYPE_H264, consts.CODEC_TYPE_H265}, Badge: true, Description: "hardware video codec"},
		{Name: "video_bit_rate", Type: "slider", Required: true, Default: 8, Unit: "Mbps", Min: 1, Max: 100, Step: 1, Badge: true, Description: "video bit rate"},
		{Name: "frame_rate", Type: "integer", Required: false, Default: 60, Options: []string{"30", "60", "90", "120"}, Description: "capture frame rate"},
		{Name: "resolution", Type: "string", Required: true, Default: "1920x1080", Options: []string{"3840x2160", "2560x1600", "2560x1440", "1920x1080", "1280x720"}, Badge: true, Description: "resolution (might not work)"},
		{Name: "gamepad_enable", Type: "boolean", Required: false, Default: true, Description: "Enable Switch 2 Pro Controller USB Gadget"},
		{Name: "gamepad_layout", Type: "string", Required: false, Default: "nintendo", Options: []string{"nintendo", "xbox"}, Description: "ABXY layout mapping"},
	}
}

func parseResolution(value string) (int, int, error) {
	if value == "" {
		value = "1920x1080"
	}
	parts := strings.Split(value, "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("resolution must be WIDTHxHEIGHT")
	}
	width, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid resolution width: %w", err)
	}
	height, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid resolution height: %w", err)
	}
	if width < 320 || width > 3840 || height < 240 || height > 2160 {
		return 0, 0, fmt.Errorf("resolution must be between 320x240 and 3840x2160")
	}
	return width, height, nil
}

func parsePositiveInt(value string, fallback int, name string) (int, error) {
	if value == "" {
		return fallback, nil
	}
	result, err := strconv.Atoi(value)
	if err != nil || result < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return result, nil
}

func normalizeBitRate(value string) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "8M", nil
	}
	lower := strings.ToLower(v)
	switch {
	case strings.HasSuffix(lower, "mbps"):
		v = strings.TrimSpace(v[:len(v)-4]) + "M"
		return v, nil
	case strings.HasSuffix(lower, "kbps"):
		v = strings.TrimSpace(v[:len(v)-4]) + "k"
		return v, nil
	case strings.HasSuffix(lower, "m") || strings.HasSuffix(lower, "k"):
		return v, nil
	}
	num, err := strconv.ParseFloat(v, 64)
	if err != nil || num <= 0 {
		return "", fmt.Errorf("invalid video_bit_rate %q", value)
	}
	// ConfigDescription slider passes Mbps (1-100); treat values <= 1000 as Mbps.
	if num <= 1000 {
		return v + "M", nil
	}
	return v, nil
}

func scaleBitRate(bitRate string, factor float64) string {
	if len(bitRate) < 2 {
		return bitRate
	}
	suffix := bitRate[len(bitRate)-1]
	if suffix != 'M' && suffix != 'm' && suffix != 'K' && suffix != 'k' {
		return bitRate
	}
	val, err := strconv.ParseFloat(bitRate[:len(bitRate)-1], 64)
	if err != nil || val <= 0 {
		return bitRate
	}
	return fmt.Sprintf("%d%c", int(val*factor+0.5), suffix)
}

func parseBitRateBps(bitRate string) int {
	v := strings.TrimSpace(bitRate)
	if v == "" {
		return 8_000_000
	}
	mult := 1.0
	last := v[len(v)-1]
	switch last {
	case 'M', 'm':
		mult = 1_000_000
		v = v[:len(v)-1]
	case 'K', 'k':
		mult = 1_000
		v = v[:len(v)-1]
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || n <= 0 {
		return 8_000_000
	}
	return int(n * mult)
}

//go:embed rk-hdmirx-enc/rk-hdmirx-enc
var nativeEncoder string

func releaseNativeEncoder() string {
	path := filepath.Join(os.TempDir(), "rk-hdmirx-enc")

	if err := os.WriteFile(path, []byte(nativeEncoder), 0755); err == nil {
		return path
	}
	return ""
}
