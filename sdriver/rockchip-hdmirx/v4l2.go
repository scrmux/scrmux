package rockchiphdmirx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	v4l2CmdTimeout = 1 * time.Second
)

type signalState int

const (
	signalUnknown signalState = iota
	signalLost
	signalLocked
)

func (d *Driver) probeSignal(parent context.Context) signalInfo {
	ctx, cancel := context.WithTimeout(parent, v4l2CmdTimeout)
	defer cancel()

	output, err := exec.CommandContext(ctx, "v4l2-ctl", "--query-dv-timings", "--device", d.device).CombinedOutput()
	text := string(output)
	if err != nil {
		lower := strings.ToLower(text)
		// Some kernels return EBUSY if queried during streaming; don't treat as signal loss.
		if strings.Contains(lower, "busy") {
			return signalInfo{state: signalUnknown}
		}
		if strings.Contains(lower, "link") ||
			strings.Contains(lower, "nolink") ||
			strings.Contains(lower, "no lock") ||
			strings.Contains(lower, "nolck") ||
			strings.Contains(lower, "out of range") ||
			strings.Contains(lower, "no signal") ||
			strings.Contains(lower, "input/output error") {
			return signalInfo{state: signalLost}
		}
		return signalInfo{state: signalUnknown}
	}

	var width, height int
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != "Active" {
			continue
		}
		switch fields[1] {
		case "width:":
			width, _ = strconv.Atoi(fields[2])
		case "height:":
			height, _ = strconv.Atoi(fields[2])
		}
	}
	if width >= 320 && height >= 240 {
		return signalInfo{state: signalLocked, width: width, height: height}
	}
	return signalInfo{state: signalLost}
}

func (d *Driver) applyDVTimings(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, v4l2CmdTimeout)
	defer cancel()

	output, err := exec.CommandContext(ctx, "v4l2-ctl", "--set-dv-bt-timings", "query", "--device", d.device).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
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
