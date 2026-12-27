//go:build linux

package webservice // 改为你实际所在的 package 名

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// 替换为你 ./assets/raw_gadget.ko 的真实 SHA-256（sha256sum ./assets/raw_gadget.ko 获取）
const expectedPatchedRawGadgetSHA256 = "2a54306c9c45ecfd29ec9994bbee845f3c8d358244c036139e4432f0f73bec20"

func permHint(isRoot bool, reason string) string {
	if isRoot {
		return reason + "( Already root. If running in Docker, check device mounts and cgroup permissions )"
	}
	return reason + "; Please try running scrmux as root, or configure the correct device permissions"
}

func collectPlatformGroups(resp *SystemInfoResp, general *SystemCheckGroup) []SystemCheckGroup {
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		resp.Kernel = strings.TrimSpace(string(b))
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		resp.IsDocker = true
	}

	general.Checks = append(general.Checks, checkLibOpus())

	var groups []SystemCheckGroup

	if isRockchipOrGadgetHost() {
		groups = append(groups, SystemCheckGroup{
			ID:    "rockchip_hdmirx",
			Title: "Rockchip HDMI-RX & USB Gadget",
			Checks: []SystemCheckItem{
				checkDeviceRW(
					"mpp_service",
					"/dev/mpp_service",
					"RK3588 MPP hardware video encoder permission",
					permHint(resp.IsRoot, "Missing read/write permission will prevent zero-copy hardware encoding"),
					"sudo chmod 666 /dev/mpp_service",
				),
				checkHDMIRXVideo(resp.IsRoot),
				checkRawGadgetDevice(resp.IsRoot),
				checkRawGadgetModule(resp.Kernel),
				checkUDCState(),
				checkBLEWakeCaps(resp.IsDocker),
			},
		})
	}

	if hasBluetoothAdapter() {
		groups = append(groups, SystemCheckGroup{
			ID:    "bluetooth_audio",
			Title: "Bluetooth Audio (Optional)",
			Checks: []SystemCheckItem{
				checkBluetoothMainConf(),
				checkBluetoothdArgs(),
			},
		})
	}

	return groups
}
func isRockchipOrGadgetHost() bool {
	if _, err := os.Stat("/dev/mpp_service"); err == nil {
		return true
	}
	if b, err := os.ReadFile("/proc/device-tree/compatible"); err == nil && bytes.Contains(bytes.ToLower(b), []byte("rockchip")) {
		return true
	}
	if entries, err := os.ReadDir("/sys/class/udc"); err == nil && len(entries) > 0 {
		return true
	}
	return false
}

func checkPrivilege(isRoot bool) SystemCheckItem {
	if isRoot {
		return SystemCheckItem{
			ID:      "privilege",
			Name:    "Process Privilege",
			Status:  CheckOK,
			Value:   "root (euid=0)",
			Summary: "Running as root allows direct access to UDC, BLE wake, and hardware device nodes",
		}
	}
	return SystemCheckItem{
		ID:      "privilege",
		Name:    "Process Privilege",
		Status:  CheckWarn,
		Value:   fmt.Sprintf("non-root (euid=%d)", os.Geteuid()),
		Summary: "Running as non-root requires configuring permissions for raw-gadget, mpp_service, and video devices",
		Hint:    "It is recommended to run as root, or ensure all device nodes are authorized via udev rules",
		FixCmd:  "sudo ./scrmux",
	}
}

func checkLibOpus() SystemCheckItem {
	// 1. 优先通过 ldconfig -p 查找动态链接库缓存
	if out, err := exec.Command("ldconfig", "-p").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "libopus.so.0") {
				if _, p, ok := strings.Cut(line, "=>"); ok {
					return SystemCheckItem{
						ID:      "libopus",
						Name:    "libopus (libopus.so.0)",
						Status:  CheckOK,
						Value:   strings.TrimSpace(p),
						Summary: "Used for USB UAC1 audio low-latency 20ms direct encoding (rk-opus-enc)",
					}
				}
			}
		}
	}

	// 2. 回退常见路径检查
	candidates := []string{
		"/usr/lib/aarch64-linux-gnu/libopus.so.0",
		"/usr/lib/x86_64-linux-gnu/libopus.so.0",
		"/usr/lib/libopus.so.0",
		"/usr/local/lib/libopus.so.0",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return SystemCheckItem{
				ID:      "libopus",
				Name:    "libopus (libopus.so.0)",
				Status:  CheckOK,
				Value:   p,
				Summary: "Used for USB UAC1 audio low-latency 20ms direct encoding (rk-opus-enc)",
			}
		}
	}

	return SystemCheckItem{
		ID:      "libopus",
		Name:    "libopus (libopus.so.0)",
		Status:  CheckError,
		Value:   "Not found",
		Summary: "Used for USB UAC1 audio low-latency 20ms direct encoding (rk-opus-enc)",
		Hint:    "If missing, it will fall back to FFmpeg, which may cause about 85ms buffer jitter on FFmpeg 7.1",
		FixCmd:  "sudo apt install -y libopus0",
	}
}

func checkDeviceRW(id, devPath, summary, failHint, fixCmd string) SystemCheckItem {
	f, err := os.OpenFile(devPath, os.O_RDWR, 0)
	if err == nil {
		_ = f.Close()
		return SystemCheckItem{
			ID:      id,
			Name:    devPath,
			Status:  CheckOK,
			Value:   "Read / Write OK",
			Summary: summary,
		}
	}

	if os.IsNotExist(err) {
		return SystemCheckItem{
			ID:      id,
			Name:    devPath,
			Status:  CheckError,
			Value:   "Missing",
			Summary: summary,
			Hint:    "Device node does not exist, please ensure the kernel driver is loaded or the device is mounted in Docker",
		}
	}

	return SystemCheckItem{
		ID:      id,
		Name:    devPath,
		Status:  CheckError,
		Value:   "Permission denied",
		Summary: summary,
		Hint:    failHint,
		FixCmd:  fixCmd,
	}
}

func checkHDMIRXVideo(isRoot bool) SystemCheckItem {
	matches, _ := filepath.Glob("/sys/class/video4linux/video*/name")
	for _, m := range matches {
		b, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(b))
		if !strings.Contains(strings.ToLower(name), "hdmirx") {
			continue
		}
		devName := filepath.Base(filepath.Dir(m))
		devPath := "/dev/" + devName
		f, err := os.OpenFile(devPath, os.O_RDWR, 0)
		if err == nil {
			_ = f.Close()
			return SystemCheckItem{
				ID:      "hdmirx_v4l2",
				Name:    "HDMI-RX V4L2",
				Status:  CheckOK,
				Value:   fmt.Sprintf("%s (%s)", devPath, name),
				Summary: "Rockchip HDMI-RX Video Capture Node",
			}
		}
		return SystemCheckItem{
			ID:      "hdmirx_v4l2",
			Name:    "HDMI-RX V4L2",
			Status:  CheckError,
			Value:   fmt.Sprintf("%s permission denied", devPath),
			Summary: "Rockchip HDMI-RX Video Capture Node",
			Hint:    permHint(isRoot, "No permission to open HDMI-RX video node"),
			FixCmd:  fmt.Sprintf("sudo usermod -aG video $(whoami) && sudo chmod 666 %s", devPath),
		}
	}

	return SystemCheckItem{
		ID:      "hdmirx_v4l2",
		Name:    "HDMI-RX V4L2",
		Status:  CheckWarn,
		Value:   "Not detected",
		Summary: "Rockchip HDMI-RX Video Capture Node",
		Hint:    "No hdmirx device found in /sys/class/video4linux, please check device tree/kernel support",
	}
}

func checkRawGadgetDevice(isRoot bool) SystemCheckItem {
	item := checkDeviceRW(
		"raw_gadget_dev",
		"/dev/raw-gadget",
		"USB OTG device simulation interface (Pro 2 handle, PC keyboard and mouse, and USB audio)",
		permHint(isRoot, "Insufficient permissions, unable to bind UDC"),
		`echo 'KERNEL=="raw-gadget", MODE="0660", OWNER="'$(whoami)'"' | sudo tee /etc/udev/rules.d/99-raw-gadget.rules && sudo udevadm control --reload-rules && sudo udevadm trigger /dev/raw-gadget`,
	)
	if item.Value == "Missing" {
		item.Hint = "Kernel module raw_gadget is not loaded (it is recommended to write to /etc/modules-load.d/raw-gadget.conf for automatic loading at boot)"
		item.FixCmd = "sudo modprobe raw_gadget && echo raw_gadget | sudo tee /etc/modules-load.d/raw-gadget.conf"
	}
	return item
}

func checkRawGadgetModule(kernel string) SystemCheckItem {
	loaded := false
	if _, err := os.Stat("/sys/module/raw_gadget"); err == nil {
		loaded = true
	}

	koPath := filepath.Join("/lib/modules", kernel, "kernel/drivers/usb/gadget/legacy/raw_gadget.ko")
	data, err := os.ReadFile(koPath)
	if err != nil {
		return SystemCheckItem{
			ID:      "raw_gadget_ko",
			Name:    "raw_gadget.ko (ISO Ring Patch)",
			Status:  CheckWarn,
			Value:   "Module file not found",
			Summary: "Verify whether raw_gadget.ko contains the 16-URB ISO ring buffer patch",
			Hint:    fmt.Sprintf("Module file %s not found, unable to check patch status (compressed module .ko.xz/.ko.zst needs to be decompressed for verification)", koPath),
		}
	}

	sum := sha256.Sum256(data)
	hashHex := hex.EncodeToString(sum[:])
	shortHash := hashHex[:12]

	// 1. 精确匹配预编译补丁 SHA-256；2. 回退检查 ELF 符号字符串（兼容其他内核版本自编译的补丁）
	hashMatched := expectedPatchedRawGadgetSHA256 != "" && strings.EqualFold(hashHex, expectedPatchedRawGadgetSHA256)
	symbolMatched := bytes.Contains(data, []byte("gadget_iso_out_complete"))

	loadTag := "loaded"
	if !loaded {
		loadTag = "not loaded"
	}

	if hashMatched || symbolMatched {
		matchKind := "hash matched"
		if !hashMatched {
			matchKind = "ISO ring symbol detected"
		}
		status := CheckOK
		hint := ""
		fixCmd := ""
		if !loaded {
			status = CheckWarn
			hint = "The module on disk has been patched, but it is not currently loaded into the kernel"
			fixCmd = "sudo modprobe raw_gadget"
		}
		return SystemCheckItem{
			ID:      "raw_gadget_ko",
			Name:    "raw_gadget.ko (ISO Ring Patch)",
			Status:  status,
			Value:   fmt.Sprintf("Patched (%s, %s, sha256:%s)", matchKind, loadTag, shortHash),
			Summary: "16-URB ISO ring buffer patch, ensures zero packet loss for USB audio at 1000 pkts/s",
			Hint:    hint,
			FixCmd:  fixCmd,
		}
	}

	return SystemCheckItem{
		ID:      "raw_gadget_ko",
		Name:    "raw_gadget.ko (ISO Ring Patch)",
		Status:  CheckWarn,
		Value:   fmt.Sprintf("Stock module (%s, sha256:%s)", loadTag, shortHash),
		Summary: "16-URB ISO ring buffer patch, ensures zero packet loss for USB audio at 1000 pkts/s",
		Hint:    "Currently using the stock single-URB module, USB audio on Switch/PC may experience intermittent packet loss at 250~333 pkts/s; please replace with the patched version as per the README",
		FixCmd:  fmt.Sprintf("sudo cp ./assets/raw_gadget.ko %s && sudo depmod -a && sudo modprobe -r raw_gadget && sudo modprobe raw_gadget", koPath),
	}
}

func checkUDCState() SystemCheckItem {
	entries, err := os.ReadDir("/sys/class/udc")
	if err != nil || len(entries) == 0 {
		return SystemCheckItem{
			ID:      "udc_state",
			Name:    "USB Device Controller (UDC)",
			Status:  CheckError,
			Value:   "Not found",
			Summary: "OTG port hardware controller status",
			Hint:    "/sys/class/udc is empty, please ensure the board's OTG port is in peripheral/otg mode",
		}
	}

	udc := entries[0].Name()
	fnBytes, _ := os.ReadFile(filepath.Join("/sys/class/udc", udc, "function"))
	stateBytes, _ := os.ReadFile(filepath.Join("/sys/class/udc", udc, "state"))
	fn := strings.TrimSpace(string(fnBytes))
	state := strings.TrimSpace(string(stateBytes))

	if fn == "" || fn == "USB Raw Gadget" {
		val := fmt.Sprintf("%s (state=%s, driver=%s)", udc, state, valueOr(fn, "idle"))
		return SystemCheckItem{
			ID:      "udc_state",
			Name:    "USB Device Controller (UDC)",
			Status:  CheckOK,
			Value:   val,
			Summary: "OTG port hardware controller status",
		}
	}

	return SystemCheckItem{
		ID:      "udc_state",
		Name:    "USB Device Controller (UDC)",
		Status:  CheckWarn,
		Value:   fmt.Sprintf("%s busy by %s", udc, fn),
		Summary: "OTG port hardware controller status",
		Hint:    "UDC is currently occupied by another Gadget driver, starting USB handle/audio will report device or resource busy",
		FixCmd:  "grep -H . /sys/kernel/config/usb_gadget/*/UDC 2>/dev/null",
	}
}

func hasBluetoothAdapter() bool {
	entries, err := os.ReadDir("/sys/class/bluetooth")
	return err == nil && len(entries) > 0
}

func checkBluetoothMainConf() SystemCheckItem {
	b, err := os.ReadFile("/etc/bluetooth/main.conf")
	if err != nil {
		return SystemCheckItem{
			ID:      "bt_main_conf",
			Name:    "/etc/bluetooth/main.conf",
			Status:  CheckInfo,
			Value:   "Not found",
			Summary: "Optional: only required when using Bluetooth A2DP audio",
		}
	}

	text := string(b)
	var missing []string
	for _, req := range []string{"Class = 0x240414", "ControllerMode = dual", "JustWorksRepairing = always"} {
		if !containsActiveConfLine(text, req) {
			missing = append(missing, req)
		}
	}
	if len(missing) == 0 {
		return SystemCheckItem{
			ID:      "bt_main_conf",
			Name:    "/etc/bluetooth/main.conf",
			Status:  CheckOK,
			Value:   "Configured",
			Summary: "Optional: only required when using Bluetooth A2DP audio",
		}
	}

	return SystemCheckItem{
		ID:      "bt_main_conf",
		Name:    "/etc/bluetooth/main.conf",
		Status:  CheckInfo,
		Value:   "Missing: " + strings.Join(missing, ", "),
		Summary: "Optional: can be ignored if Bluetooth audio is not enabled",
		Hint:    "When enabling Bluetooth audio, add the missing configurations under [General] and restart the bluetooth service",
	}
}

func checkBluetoothdArgs() SystemCheckItem {
	out, err := exec.Command("ps", "-eo", "args").Output()
	if err != nil {
		return SystemCheckItem{
			ID:      "bt_daemon",
			Name:    "bluetoothd",
			Status:  CheckInfo,
			Value:   "Unknown",
			Summary: "Optional: it is recommended to disable sap,avrcp plugins for Bluetooth audio",
		}
	}

	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "bluetoothd") {
			if strings.Contains(line, "--noplugin=") && strings.Contains(line, "sap") && strings.Contains(line, "avrcp") {
				return SystemCheckItem{
					ID:      "bt_daemon",
					Name:    "bluetoothd",
					Status:  CheckOK,
					Value:   strings.TrimSpace(line),
					Summary: "Optional: it is recommended to disable sap,avrcp plugins for Bluetooth audio",
				}
			}
			return SystemCheckItem{
				ID:      "bt_daemon",
				Name:    "bluetoothd",
				Status:  CheckInfo,
				Value:   strings.TrimSpace(line),
				Summary: "Optional: can be ignored if Bluetooth audio is not enabled",
				Hint:    "When using Bluetooth audio, it is recommended to add --noplugin=sap,avrcp via systemd override",
			}
		}
	}

	return SystemCheckItem{
		ID:      "bt_daemon",
		Name:    "bluetoothd",
		Status:  CheckInfo,
		Value:   "Not running",
		Summary: "Optional: only required when using Bluetooth A2DP audio",
	}
}

func containsActiveConfLine(content, target string) bool {
	normTarget := strings.ReplaceAll(strings.ToLower(target), " ", "")
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.ReplaceAll(strings.ToLower(line), " ", "") == normTarget {
			return true
		}
	}
	return false
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

const (
	capNetAdmin uint = 12 // CAP_NET_ADMIN
	capNetRaw   uint = 13 // CAP_NET_RAW
)

func checkBLEWakeCaps(isDocker bool) SystemCheckItem {
	if !hasBluetoothAdapter() {
		return SystemCheckItem{
			ID:      "ble_wake_caps",
			Name:    "BLE Wake (HCI Capabilities)",
			Status:  CheckInfo,
			Value:   "No Bluetooth adapter",
			Summary: "Used for Switch 2 sleep BLE wake-up (hci write)",
			Hint:    "No Bluetooth adapter detected, can be ignored if BLE wake-up for sleeping Switch 2 is not needed",
		}
	}

	hasAdmin := hasEffectiveCap(capNetAdmin)
	hasRaw := hasEffectiveCap(capNetRaw)
	if hasAdmin && hasRaw {
		return SystemCheckItem{
			ID:      "ble_wake_caps",
			Name:    "BLE Wake (HCI Capabilities)",
			Status:  CheckOK,
			Value:   "CAP_NET_ADMIN, CAP_NET_RAW OK",
			Summary: "Used for Switch 2 sleep BLE wake-up (hci write)",
		}
	}

	var missing []string
	if !hasAdmin {
		missing = append(missing, "CAP_NET_ADMIN")
	}
	if !hasRaw {
		missing = append(missing, "CAP_NET_RAW")
	}

	if isDocker {
		return SystemCheckItem{
			ID:      "ble_wake_caps",
			Name:    "BLE Wake (HCI Capabilities)",
			Status:  CheckWarn,
			Value:   "Missing: " + strings.Join(missing, ", "),
			Summary: "Used for Switch 2 sleep BLE wake-up (hci write)",
			Hint:    "The container lacks network/Bluetooth raw socket capabilities, BLE wake-up will report operation not permitted; please add the necessary container startup parameters",
			FixCmd:  "--cap-add=NET_ADMIN --cap-add=NET_RAW",
		}
	}

	exePath := "./scrmux"
	if p, err := os.Executable(); err == nil {
		if realPath, err := filepath.EvalSymlinks(p); err == nil {
			exePath = realPath
		} else {
			exePath = p
		}
	}

	return SystemCheckItem{
		ID:      "ble_wake_caps",
		Name:    "BLE Wake (HCI Capabilities)",
		Status:  CheckWarn,
		Value:   "Missing: " + strings.Join(missing, ", "),
		Summary: "Used for Switch 2 sleep BLE wake-up (hci write)",
		Hint:    "Missing HCI raw socket capabilities, BLE wake-up for Switch 2 will report operation not permitted; try running as root, or grant capabilities to the current binary (needs to be reset after recompilation)",
		FixCmd:  fmt.Sprintf("sudo setcap cap_net_raw,cap_net_admin+eip %s", exePath),
	}
}

func hasEffectiveCap(capBit uint) bool {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "CapEff:") {
			continue
		}
		hexVal := strings.TrimSpace(strings.TrimPrefix(line, "CapEff:"))
		mask, err := strconv.ParseUint(hexVal, 16, 64)
		if err != nil {
			return false
		}
		return (mask & (1 << capBit)) != 0
	}
	return false
}
