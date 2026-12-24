package scrcpy

import (
	"embed"
	"scrmux/sdriver"
)

const (
	// SCRCPY_SERVER_LOCAL_PATH  = "/tmp/scrcpy-server"
	SCRCPY_SERVER_ANDROID_DST = "/data/local/tmp/scrcpy-server"
	SCRCPY_PROXY_PORT_DEFAULT = "27183"
	SCRCPY_VERSION            = "5.0.1"
	SCRCPY_EMBED_PATH         = "bin/scrcpy-server-v5.0.1"
)

//go:embed bin/scrcpy-server-v5.0.1
var scrcpyServerData embed.FS

// Receive an optional params
func ConfigDescription() []sdriver.ConfigParamDescription {

	return []sdriver.ConfigParamDescription{
		{
			Name:        "audio",
			Type:        "boolean",
			Required:    true,
			Default:     true,
			Badge:       true,
			Description: "enable audio stream",
		},
		{
			Name:        "control",
			Type:        "boolean",
			Required:    true,
			Default:     true,
			Badge:       true,
			Description: "enable control stream",
		},
		// {
		// 	Name:        "video_encoder",
		// 	Type:        "string",
		// 	Required:    false,
		// 	Badge:       true,
		// 	Options:     encoderList,
		// 	Description: "video encoder to use",
		// },
		{
			Name:        "video_bit_rate",
			Type:        "slider",
			Required:    true,
			Default:     8,
			Min:         1,
			Max:         100,
			Step:        1,
			Unit:        "Mbps",
			Badge:       true,
			Description: "video bit rate",
		},
		{
			Name:        "intra_refresh",
			Type:        "boolean",
			Required:    true,
			Default:     true,
			Description: "enable intra refresh for the video stream",
		},
		// {
		// 	Name:        "video_codec_options",
		// 	Type:        "string",
		// 	Required:    false,
		// 	Description: "overwrite video codec options, e.g. profile=1,level=4.1,bitrate=8000000",
		// },
		{
			Name:        "video_quality",
			Type:        "string",
			Required:    false,
			Default:     "1080p",
			Options:     []string{"720p", "1080p", "1440p", "2160p"},
			Description: "max video quality",
		},
		{
			Name:        "max_fps",
			Type:        "integer",
			Required:    false,
			Default:     60,
			Options:     []string{"30", "60", "90", "120"},
			Description: "maximum video frames per second, e.g. 60",
		},

		{
			Name:        "new_display",
			Type:        "boolean",
			Required:    false,
			Default:     false,
			Description: "whether to create a new virtual display for the session (Android 10+)",
		},
		{
			Name:        "new_display_resolution",
			Type:        "string",
			Required:    false,
			Default:     "1920x1080",
			Options:     []string{"3840x2160", "2560x1600", "2560x1440", "1920x1080", "1280x720"},
			Description: "new display resolution",
		},
		// {
		// 	Name:        "no_video_codec_options",
		// 	Type:        "boolean",
		// 	Required:    false,
		// 	Default:     false,
		// 	Description: "If you face issues with video streaming, you can try to enable this to remove video_codec_options options",
		// },
	}
}
