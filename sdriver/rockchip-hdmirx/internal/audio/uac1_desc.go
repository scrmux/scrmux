// internal/audio/uac1_desc.go
package audio

import (
	"encoding/binary"
	"scrmux/sdriver/rockchip-hdmirx/internal/usbgadget"
)

const (
	uac1InputTerminalID  byte   = 0x01
	uac1FeatureUnitID    byte   = 0x02
	uac1OutputTerminalID byte   = 0x03
	uac1MaxPacketSize    uint16 = 200 // 48kHz * 2ch * 2B = 192B/ms + Adaptive 时钟漂移余量
	uac1EPAttrIsoAdapt   byte   = 0x09
)

// BuildUAC1Descriptors 构造标准 UAC 1.0 扬声器接口组（IAD + AudioControl + AudioStreaming Alt0/Alt1，共 109B）。
func BuildUAC1Descriptors(acIface, asIface, epOutAddr, iFunc byte) []byte {
	return []byte{
		// IAD (8B): Audio Function (AC + AS)
		0x08, 0x0B, acIface, 0x02, 0x01, 0x00, 0x00, iFunc,

		// Standard AudioControl Interface (9B)
		0x09, 0x04, acIface, 0x00, 0x00, 0x01, 0x01, 0x00, iFunc,

		// Class-Specific AC Interface Header (9B): bcdADC=1.00, wTotalLength=40 (0x0028)
		0x09, 0x24, 0x01, 0x00, 0x01, 0x28, 0x00, 0x01, asIface,

		// Input Terminal (12B): ID=1, USB Streaming (0x0101), 2ch Stereo (L+R)
		0x0C, 0x24, 0x02, uac1InputTerminalID, 0x01, 0x01, 0x00, 0x02, 0x03, 0x00, 0x00, 0x00,

		// Feature Unit (10B): ID=2, Src=1, ControlSize=1, Master=Mute+Volume(0x03), L=0, R=0
		0x0A, 0x24, 0x06, uac1FeatureUnitID, uac1InputTerminalID, 0x01, 0x03, 0x00, 0x00, 0x00,

		// Output Terminal (9B): ID=3, Speaker (0x0301), Src=2
		0x09, 0x24, 0x03, uac1OutputTerminalID, 0x01, 0x03, 0x00, uac1FeatureUnitID, 0x00,

		// Standard AudioStreaming Interface Alt 0 (9B): Zero-Bandwidth
		0x09, 0x04, asIface, 0x00, 0x00, 0x01, 0x02, 0x00, 0x00,

		// Standard AudioStreaming Interface Alt 1 (9B): Active 1 ISO OUT Endpoint
		0x09, 0x04, asIface, 0x01, 0x01, 0x01, 0x02, 0x00, 0x00,

		// Class-Specific AS General (7B): TerminalLink=1, Delay=1ms, Format=PCM (0x0001)
		0x07, 0x24, 0x01, uac1InputTerminalID, 0x01, 0x01, 0x00,

		// Class-Specific AS Format Type I (11B): 2ch, 2B subframe, 16-bit, 48000 Hz (0x00BB80)
		0x0B, 0x24, 0x02, 0x01, 0x02, 0x02, 0x10, 0x01, 0x80, 0xBB, 0x00,

		// Standard AS Isochronous OUT Endpoint (9B, UAC1 audio endpoint size)
		0x09, 0x05, epOutAddr, uac1EPAttrIsoAdapt,
		byte(uac1MaxPacketSize & 0xFF), byte(uac1MaxPacketSize >> 8),
		0x01, 0x00, 0x00,

		// Class-Specific AS Isochronous Audio Data Endpoint (7B)
		0x07, 0x25, 0x01, 0x00, 0x00, 0x00, 0x00,
	}
}

// AppendUAC1ToConfig 将 UAC1 接口组追加到已有配置描述符末尾，并更新 wTotalLength 和 bNumInterfaces。
func AppendUAC1ToConfig(baseConfig []byte, acIface, asIface, epOutAddr, iFunc byte) []byte {
	uac := BuildUAC1Descriptors(acIface, asIface, epOutAddr, iFunc)
	out := make([]byte, len(baseConfig)+len(uac))
	copy(out, baseConfig)
	copy(out[len(baseConfig):], uac)

	out[4] += 2 // 增加 AC + AS 两个接口
	binary.LittleEndian.PutUint16(out[2:4], uint16(len(out)))
	return out
}

func uac1ISOEndpointDesc(epOutAddr byte) [9]byte {
	return usbgadget.BuildEndpointDesc(epOutAddr, uac1EPAttrIsoAdapt, uac1MaxPacketSize, 1)
}
