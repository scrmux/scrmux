// nal_linux.go
package rockchiphdmirx

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"scrmux/consts"
	"strconv"
	"strings"
	"time"
)

var annexBStartCode = []byte{0x00, 0x00, 0x00, 0x01}
var startCode3 = []byte{0x00, 0x00, 0x01}

type staticKeyframe struct {
	vps        []byte
	sps        []byte
	pps        []byte
	slices     [][]byte
	bundled    []byte // annexBStartCode + [vps] + sps + pps + all IDR slices
	encoder    string
	nalSummary string
}

func generateNoSignalFrame(ffmpeg, codec, hwEncoder, outputFormat string, width, height, fps int) (*staticKeyframe, error) {
	if fps <= 0 {
		fps = 30
	}
	swEncoder := "libx264"
	if codec == consts.CODEC_TYPE_H265 {
		swEncoder = "libx265"
	}

	fontSize := height / 14
	if fontSize < 32 {
		fontSize = 32
	}
	size := fmt.Sprintf("%dx%d", width, height)
	fontPath := findSystemFont()

	buildFilter := func(useText bool, pixFmt string) string {
		if !useText {
			return fmt.Sprintf("smptebars=s=%s:r=%d,format=%s", size, fps, pixFmt)
		}
		if fontPath != "" {
			return fmt.Sprintf(
				"color=c=0x11151c:s=%s:r=%d,drawtext=fontfile='%s':text='NO SIGNAL':fontcolor=0xe2e8f0:fontsize=%d:x=(w-text_w)/2:y=(h-text_h)/2,format=%s",
				size, fps, fontPath, fontSize, pixFmt,
			)
		}
		return fmt.Sprintf(
			"color=c=0x11151c:s=%s:r=%d,drawtext=text='NO SIGNAL':fontcolor=0xe2e8f0:fontsize=%d:x=(w-text_w)/2:y=(h-text_h)/2,format=%s",
			size, fps, fontSize, pixFmt,
		)
	}

	type attempt struct {
		useText bool
		encoder string
		pixFmt  string
		isHW    bool
	}
	attempts := []attempt{
		{true, hwEncoder, "nv12", true},
		{true, swEncoder, "yuv420p", false},
		{false, hwEncoder, "nv12", true},
		{false, swEncoder, "yuv420p", false},
	}

	var lastErr error
	for _, a := range attempts {
		args := []string{
			"-hide_banner", "-loglevel", "error", "-nostdin",
			"-f", "lavfi", "-i", buildFilter(a.useText, a.pixFmt),
			"-frames:v", "1",
			"-c:v", a.encoder,
		}
		if a.isHW {
			if codec == consts.CODEC_TYPE_H265 {
				args = append(args, "-profile:v", "main")
			}
			args = append(args,
				"-b:v", "4M", "-maxrate", "4M", "-bufsize", "4M", "-rc_mode", "1",
				"-pix_fmt", "nv12",
				"-g", strconv.Itoa(fps*2), "-bf", "0",
			)
		} else {
			if codec == consts.CODEC_TYPE_H265 {
				args = append(args,
					"-profile:v", "main",
					"-x265-params", "repeat-headers=1:open-gop=0:bframes=0:scenecut=0:slices=1",
				)
			} else {
				args = append(args, "-profile:v", "baseline")
			}
			args = append(args, "-pix_fmt", "yuv420p", "-g", strconv.Itoa(fps*2), "-bf", "0")
		}
		args = append(args, "-f", outputFormat, "pipe:1")

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := exec.CommandContext(ctx, ffmpeg, args...)
		var out bytes.Buffer
		var stderr bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &stderr
		err := cmd.Run()
		cancel()
		if err != nil {
			lastErr = fmt.Errorf("encoder %s failed: %w (%s)", a.encoder, err, strings.TrimSpace(stderr.String()))
			continue
		}
		kf, err := extractKeyframe(out.Bytes(), codec, a.encoder)
		if err != nil {
			lastErr = err
			continue
		}
		return kf, nil
	}
	return nil, lastErr
}

func extractKeyframe(raw []byte, codec, encoder string) (*staticKeyframe, error) {
	kf := staticKeyframe{encoder: encoder}
	var nalTags []string
	seenIDR := false
	buf := raw

loop:
	for len(buf) > 0 {
		first, firstLen := findStartCode(buf)
		if first < 0 {
			break
		}
		buf = buf[first+firstLen:]
		next, _ := findStartCode(buf)
		var nal []byte
		if next < 0 {
			nal = buf
			buf = nil
		} else {
			nal = buf[:next]
			buf = buf[next:]
		}
		if len(nal) == 0 {
			continue
		}
		nalType, ok := parseNALType(nal, codec)
		if !ok {
			continue
		}
		nalTags = append(nalTags, fmt.Sprintf("%d:%dB", nalType, len(nal)))

		switch {
		case codec == consts.CODEC_TYPE_H265 && nalType == 32:
			if seenIDR {
				break loop
			}
			kf.vps = append([]byte(nil), nal...)
		case codec == consts.CODEC_TYPE_H265 && nalType == 33:
			if seenIDR {
				break loop
			}
			kf.sps = append([]byte(nil), nal...)
		case codec == consts.CODEC_TYPE_H265 && nalType == 34:
			if seenIDR {
				break loop
			}
			kf.pps = append([]byte(nil), nal...)
		case codec == consts.CODEC_TYPE_H264 && nalType == 7:
			if seenIDR {
				break loop
			}
			kf.sps = append([]byte(nil), nal...)
		case codec == consts.CODEC_TYPE_H264 && nalType == 8:
			if seenIDR {
				break loop
			}
			kf.pps = append([]byte(nil), nal...)
		case isIDRNAL(codec, nalType):
			seenIDR = true
			kf.slices = append(kf.slices, append([]byte(nil), nal...))
		default:
			if seenIDR && isFrameBoundaryOrNonIDRVCL(codec, nalType) {
				break loop
			}
		}
	}

	if len(kf.sps) == 0 || len(kf.pps) == 0 || len(kf.slices) == 0 ||
		(codec == consts.CODEC_TYPE_H265 && len(kf.vps) == 0) {
		return nil, fmt.Errorf("generated stream missing VPS/SPS/PPS/IDR (nals=%v)", nalTags)
	}
	for _, nal := range [][]byte{kf.vps, kf.sps, kf.pps} {
		if len(nal) > 0 {
			kf.bundled = append(kf.bundled, annexBStartCode...)
			kf.bundled = append(kf.bundled, nal...)
		}
	}
	for _, slice := range kf.slices {
		kf.bundled = append(kf.bundled, annexBStartCode...)
		kf.bundled = append(kf.bundled, slice...)
	}
	kf.nalSummary = "[" + strings.Join(nalTags, " ") + "]"
	return &kf, nil
}

func isFrameBoundaryOrNonIDRVCL(codec string, nalType byte) bool {
	if codec == consts.CODEC_TYPE_H265 {
		return nalType == 35 || (nalType <= 31 && !isIDRNAL(codec, nalType))
	}
	return nalType == 9 || (nalType >= 1 && nalType <= 4)
}

func parseNALType(nal []byte, codec string) (byte, bool) {
	if codec == consts.CODEC_TYPE_H265 {
		if len(nal) < 2 {
			return 0, false
		}
		return (nal[0] >> 1) & 0x3f, true
	}
	if len(nal) < 1 {
		return 0, false
	}
	return nal[0] & 0x1f, true
}

func isIDRNAL(codec string, nalType byte) bool {
	if codec == consts.CODEC_TYPE_H265 {
		return nalType >= 19 && nalType <= 21
	}
	return nalType == 5
}

func findSystemFont() string {
	candidates := []string{
		"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
		"/usr/share/fonts/truetype/freefont/FreeSansBold.ttf",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
