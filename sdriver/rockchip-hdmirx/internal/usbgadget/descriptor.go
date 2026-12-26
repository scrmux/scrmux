// internal/usbgadget/descriptor.go
package usbgadget

import "encoding/binary"

const (
	EPAttrBulk      byte = 0x02
	EPAttrInterrupt byte = 0x03
)

// BuildUTF16StringDesc 构造标准 USB UTF-16LE 字符串描述符。
func BuildUTF16StringDesc(s string) []byte {
	runes := []rune(s)
	out := make([]byte, 2+len(runes)*2)
	out[0] = byte(len(out))
	out[1] = 0x03
	for i, r := range runes {
		binary.LittleEndian.PutUint16(out[2+i*2:4+i*2], uint16(r))
	}
	return out
}

// BuildEndpointDesc 构造供 USB_RAW_IOCTL_EP_ENABLE 使用的 9 字节 struct usb_endpoint_descriptor。
func BuildEndpointDesc(addr, attrs byte, maxPacket uint16, interval byte) [9]byte {
	return [9]byte{
		0x07, 0x05,
		addr,
		attrs,
		byte(maxPacket & 0xFF), byte(maxPacket >> 8),
		interval,
		0x00, 0x00,
	}
}
