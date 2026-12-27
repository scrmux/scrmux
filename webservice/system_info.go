package webservice // 改为你实际所在的 package 名

import (
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"scrmux/consts"
	"strings"

	"github.com/gin-gonic/gin"
)

type CheckStatus string

const (
	CheckOK    CheckStatus = "ok"
	CheckWarn  CheckStatus = "warn"
	CheckError CheckStatus = "error"
	CheckInfo  CheckStatus = "info"
)

type SystemCheckItem struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Status  CheckStatus `json:"status"`
	Value   string      `json:"value"`
	Summary string      `json:"summary"`
	Hint    string      `json:"hint,omitempty"`
	FixCmd  string      `json:"fix_cmd,omitempty"`
}

type SystemCheckGroup struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Checks []SystemCheckItem `json:"checks"`
}

type SystemInfoResp struct {
	Disabled bool               `json:"disabled,omitempty"`
	OS       string             `json:"os"`
	Arch     string             `json:"arch"`
	Kernel   string             `json:"kernel,omitempty"`
	IsRoot   bool               `json:"is_root"`
	IsDocker bool               `json:"is_docker"`
	Groups   []SystemCheckGroup `json:"groups"`
}

// /api/system/info
func (wm *WebMaster) handleSystemInfo(c *gin.Context) {
	if consts.DEMO_MODE {
		c.JSON(http.StatusOK, SystemInfoResp{
			Disabled: true,
			OS:       runtime.GOOS,
			Arch:     runtime.GOARCH,
		})
		return
	}

	info := collectSystemInfo()
	c.JSON(http.StatusOK, info)
}

func collectSystemInfo() SystemInfoResp {
	resp := SystemInfoResp{
		OS:     runtime.GOOS,
		Arch:   runtime.GOARCH,
		IsRoot: os.Geteuid() == 0,
	}

	general := SystemCheckGroup{
		ID:    "general",
		Title: "General Runtime",
		Checks: []SystemCheckItem{
			checkFFmpeg(),
			checkADB(),
		},
	}

	extraGroups := collectPlatformGroups(&resp, &general)
	resp.Groups = append([]SystemCheckGroup{general}, extraGroups...)
	return resp
}

func checkFFmpeg() SystemCheckItem {
	const summary = "Used for Video decoding, audio transcoding, and media fallback pipelines in MCP tools"

	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return SystemCheckItem{
			ID:      "ffmpeg",
			Name:    "FFmpeg",
			Status:  CheckWarn,
			Value:   "Not found",
			Summary: summary,
			Hint:    "MCP and audio transcoding will not work without FFmpeg",
			FixCmd:  ffmpegInstallCmd(),
		}
	}

	ver := path
	if out, err := exec.Command(path, "-version").Output(); err == nil {
		if first, _, ok := strings.Cut(string(out), "\n"); ok {
			fields := strings.Fields(first)
			if len(fields) >= 3 {
				ver = fields[2] + " (" + path + ")"
			}
		}
	}

	return SystemCheckItem{
		ID:      "ffmpeg",
		Name:    "FFmpeg",
		Status:  CheckOK,
		Value:   ver,
		Summary: summary,
	}
}

func checkADB() SystemCheckItem {
	const summary = "Used for connecting and controlling Android devices (Scrcpy)"

	path, err := exec.LookPath("adb")
	if err != nil {
		if _, err1 := os.Stat("./adb.exe"); err1 == nil {
			path = "./adb.exe"
			err = nil
		}
		if _, err2 := os.Stat("./adb"); err2 == nil {
			path = "./adb"
			err = nil
		}
	}
	if err != nil {
		return SystemCheckItem{
			ID:      "adb",
			Name:    "ADB",
			Status:  CheckInfo,
			Value:   "Not in PATH (Auto-download)",
			Summary: summary,
			Hint:    "ADB not found in system PATH; will attempt to auto-download when connecting devices. If offline or network-restricted, please install manually and add to PATH",
			FixCmd:  adbInstallCmd(),
		}
	}

	ver := path
	if out, err := exec.Command(path, "version").Output(); err == nil {
		if first, _, ok := strings.Cut(string(out), "\n"); ok {
			first = strings.TrimSpace(first)
			if v, trimmed := strings.CutPrefix(first, "Android Debug Bridge version "); trimmed {
				ver = v + " (" + path + ")"
			}
		}
	}

	return SystemCheckItem{
		ID:      "adb",
		Name:    "ADB",
		Status:  CheckOK,
		Value:   ver,
		Summary: summary,
	}
}

func ffmpegInstallCmd() string {
	switch runtime.GOOS {
	case "windows":
		return "winget install Gyan.FFmpeg"
	case "darwin":
		return "brew install ffmpeg"
	default:
		return "sudo apt install -y ffmpeg"
	}
}

func adbInstallCmd() string {
	switch runtime.GOOS {
	case "windows":
		return "winget install Google.PlatformTools"
	case "darwin":
		return "brew install android-platform-tools"
	default:
		return "sudo apt install -y adb"
	}
}
