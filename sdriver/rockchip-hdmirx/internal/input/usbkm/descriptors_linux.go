// internal/input/usbkm/descriptors.go
package usbkm

import (
	"encoding/binary"
	"scrmux/sdriver/rockchip-hdmirx/internal/audio"
	"scrmux/sdriver/rockchip-hdmirx/internal/usbgadget"
)

const (
	epAddrKeyboard byte = 0x81
	epAddrPointer  byte = 0x82
	epAddrPen      byte = 0x83

	AudioACIface   byte = 3
	AudioASIface   byte = 4
	AudioEPOutAddr byte = 0x04

	reportIDRelMouse byte = 0x01
	reportIDAbsMouse byte = 0x02
	reportIDPen      byte = 0x03
)

// USB Device Descriptor (Composite HID, Full-Speed, VID 0x1D6B:PID 0x0104)
var kmDeviceDescriptor = []byte{
	0x12,       // bLength
	0x01,       // bDescriptorType (Device)
	0x00, 0x02, // bcdUSB 2.00
	0x00,       // bDeviceClass (defined at interface level)
	0x00,       // bDeviceSubClass
	0x00,       // bDeviceProtocol
	0x40,       // bMaxPacketSize0 (64B)
	0x6B, 0x1D, // idVendor  (0x1D6B Linux Foundation)
	0x04, 0x01, // idProduct (0x0104 Multifunction Composite Gadget)
	0x00, 0x01, // bcdDevice 1.00
	0x01, // iManufacturer
	0x02, // iProduct
	0x03, // iSerialNumber
	0x01, // bNumConfigurations
}

// IF 0: Standard Boot Keyboard Report Descriptor (8B IN: [Mod, 0x00, K1..K6])
var kmKeyboardReportDesc = []byte{
	0x05, 0x01, // Usage Page (Generic Desktop)
	0x09, 0x06, // Usage (Keyboard)
	0xA1, 0x01, // Collection (Application)
	// Modifier byte (8 bits: LCtrl..RMeta)
	0x05, 0x07, //   Usage Page (Keyboard/Keypad)
	0x19, 0xE0, //   Usage Minimum (224)
	0x29, 0xE7, //   Usage Maximum (231)
	0x15, 0x00, //   Logical Minimum (0)
	0x25, 0x01, //   Logical Maximum (1)
	0x75, 0x01, //   Report Size (1)
	0x95, 0x08, //   Report Count (8)
	0x81, 0x02, //   Input (Data,Var,Abs)
	// Reserved byte
	0x95, 0x01, //   Report Count (1)
	0x75, 0x08, //   Report Size (8)
	0x81, 0x01, //   Input (Const)
	// LED Output report (5 bits + 3 bits padding, handled via EP0 SET_REPORT)
	0x95, 0x05, //   Report Count (5)
	0x75, 0x01, //   Report Size (1)
	0x05, 0x08, //   Usage Page (LEDs)
	0x19, 0x01, //   Usage Minimum (Num Lock)
	0x29, 0x05, //   Usage Maximum (Kana)
	0x91, 0x02, //   Output (Data,Var,Abs)
	0x95, 0x01, //   Report Count (1)
	0x75, 0x03, //   Report Size (3)
	0x91, 0x01, //   Output (Const)
	// 6-key rollover array
	0x95, 0x06, //   Report Count (6)
	0x75, 0x08, //   Report Size (8)
	0x15, 0x00, //   Logical Minimum (0)
	0x26, 0xFF, 0x00, // Logical Maximum (255)
	0x05, 0x07, //   Usage Page (Keyboard/Keypad)
	0x19, 0x00, //   Usage Minimum (0)
	0x29, 0xFF, //   Usage Maximum (255)
	0x81, 0x00, //   Input (Data,Array,Abs)
	0xC0, // End Collection
}

// IF 1: Dual-Mode Pointer Report Descriptor
//   - Report ID 1 (8B): [0x01, Buttons(1B), DX(int16), DY(int16), WheelY(int8), WheelX(int8)]
//   - Report ID 2 (6B): [0x02, Buttons(1B), X(uint16 0..65535), Y(uint16 0..65535)]
var kmPointerReportDesc = []byte{
	// ---- Report ID 1: Relative Mouse ----
	0x05, 0x01, // Usage Page (Generic Desktop)
	0x09, 0x02, // Usage (Mouse)
	0xA1, 0x01, // Collection (Application)
	0x85, reportIDRelMouse,
	0x09, 0x01, //   Usage (Pointer)
	0xA1, 0x00, //   Collection (Physical)
	// 5 Buttons + 3 padding bits
	0x05, 0x09, //     Usage Page (Button)
	0x19, 0x01, //     Usage Minimum (1)
	0x29, 0x05, //     Usage Maximum (5)
	0x15, 0x00, //     Logical Minimum (0)
	0x25, 0x01, //     Logical Maximum (1)
	0x95, 0x05, //     Report Count (5)
	0x75, 0x01, //     Report Size (1)
	0x81, 0x02, //     Input (Data,Var,Abs)
	0x95, 0x01, //     Report Count (1)
	0x75, 0x03, //     Report Size (3)
	0x81, 0x01, //     Input (Const)
	// Relative X, Y (int16: -32767..32767)
	0x05, 0x01, //     Usage Page (Generic Desktop)
	0x09, 0x30, //     Usage (X)
	0x09, 0x31, //     Usage (Y)
	0x16, 0x01, 0x80, // Logical Minimum (-32767)
	0x26, 0xFF, 0x7F, // Logical Maximum (32767)
	0x75, 0x10, //     Report Size (16)
	0x95, 0x02, //     Report Count (2)
	0x81, 0x06, //     Input (Data,Var,Rel)
	// Vertical Wheel (int8: -127..127)
	0x09, 0x38, //     Usage (Wheel)
	0x15, 0x81, //     Logical Minimum (-127)
	0x25, 0x7F, //     Logical Maximum (127)
	0x75, 0x08, //     Report Size (8)
	0x95, 0x01, //     Report Count (1)
	0x81, 0x06, //     Input (Data,Var,Rel)
	// Horizontal Wheel / AC Pan (int8: -127..127)
	0x05, 0x0C, //     Usage Page (Consumer)
	0x0A, 0x38, 0x02, // Usage (AC Pan)
	0x15, 0x81, //     Logical Minimum (-127)
	0x25, 0x7F, //     Logical Maximum (127)
	0x75, 0x08, //     Report Size (8)
	0x95, 0x01, //     Report Count (1)
	0x81, 0x06, //     Input (Data,Var,Rel)
	0xC0, //   End Collection (Physical)
	0xC0, // End Collection (Application)

	// ---- Report ID 2: Absolute Mouse ----
	0x05, 0x01, // Usage Page (Generic Desktop)
	0x09, 0x02, // Usage (Mouse)
	0xA1, 0x01, // Collection (Application)
	0x85, reportIDAbsMouse,
	0x09, 0x01, //   Usage (Pointer)
	0xA1, 0x00, //   Collection (Physical)
	// 5 Buttons + 3 padding bits
	0x05, 0x09, //     Usage Page (Button)
	0x19, 0x01, //     Usage Minimum (1)
	0x29, 0x05, //     Usage Maximum (5)
	0x15, 0x00, //     Logical Minimum (0)
	0x25, 0x01, //     Logical Maximum (1)
	0x95, 0x05, //     Report Count (5)
	0x75, 0x01, //     Report Size (1)
	0x81, 0x02, //     Input (Data,Var,Abs)
	0x95, 0x01, //     Report Count (1)
	0x75, 0x03, //     Report Size (3)
	0x81, 0x01, //     Input (Const)
	// Absolute X, Y (uint16: 0..65535，必须使用 4 字节 0x27/0x47 避免符号位被判成 -1)
	0x05, 0x01, //     Usage Page (Generic Desktop)
	0x09, 0x30, //     Usage (X)
	0x09, 0x31, //     Usage (Y)
	0x15, 0x00, //     Logical Minimum (0)
	0x27, 0xFF, 0xFF, 0x00, 0x00, // Logical Maximum (65535)
	0x35, 0x00, //     Physical Minimum (0)
	0x47, 0xFF, 0xFF, 0x00, 0x00, // Physical Maximum (65535)
	0x75, 0x10, //     Report Size (16)
	0x95, 0x02, //     Report Count (2)
	0x81, 0x02, //     Input (Data,Var,Abs)
	0xC0, //   End Collection (Physical)
	0xC0, // End Collection (Application)
}

// IF 2: Digitizer Stylus Report Descriptor
//   - Report ID 3 (10B): [0x03, Flags(1B), X(uint16), Y(uint16), Pressure(uint16), XTilt(int8), YTilt(int8)]
var kmPenReportDesc = []byte{
	0x05, 0x0D, // Usage Page (Digitizers)
	0x09, 0x02, // Usage (Pen)
	0xA1, 0x01, // Collection (Application)
	0x85, reportIDPen,
	0x09, 0x20, //   Usage (Stylus)
	0xA1, 0x00, //   Collection (Physical)
	// Flags: Tip(0), Barrel(1), SecondaryBarrel(2), Eraser(3), Invert(4), InRange(5), Pad(6..7)
	0x09, 0x42, //     Usage (Tip Switch)
	0x09, 0x44, //     Usage (Barrel Switch)
	0x09, 0x5A, //     Usage (Secondary Barrel Switch)
	0x09, 0x45, //     Usage (Eraser)
	0x09, 0x3C, //     Usage (Invert)
	0x09, 0x32, //     Usage (In Range)
	0x15, 0x00, //     Logical Minimum (0)
	0x25, 0x01, //     Logical Maximum (1)
	0x75, 0x01, //     Report Size (1)
	0x95, 0x06, //     Report Count (6)
	0x81, 0x02, //     Input (Data,Var,Abs)
	0x95, 0x02, //     Report Count (2)
	0x81, 0x03, //     Input (Const,Var,Abs)
	// Absolute X, Y (0..65535)
	0x05, 0x01, //     Usage Page (Generic Desktop)
	0x09, 0x30, //     Usage (X)
	0x09, 0x31, //     Usage (Y)
	0x15, 0x00, //     Logical Minimum (0)
	0x27, 0xFF, 0xFF, 0x00, 0x00, // Logical Maximum (65535)
	0x35, 0x00, //     Physical Minimum (0)
	0x47, 0xFF, 0xFF, 0x00, 0x00, // Physical Maximum (65535)
	0x55, 0x00, //     Unit Exponent (0)
	0x65, 0x00, //     Unit (None)
	0x75, 0x10, //     Report Size (16)
	0x95, 0x02, //     Report Count (2)
	0x81, 0x02, //     Input (Data,Var,Abs)
	// Tip Pressure (0..65535)
	0x05, 0x0D, //     Usage Page (Digitizers)
	0x09, 0x30, //     Usage (Tip Pressure)
	0x15, 0x00, //     Logical Minimum (0)
	0x27, 0xFF, 0xFF, 0x00, 0x00, // Logical Maximum (65535)
	0x35, 0x00, //     Physical Minimum (0)
	0x45, 0x00, //     Physical Maximum (0 - undefined)
	0x75, 0x10, //     Report Size (16)
	0x95, 0x01, //     Report Count (1)
	0x81, 0x02, //     Input (Data,Var,Abs)
	// X Tilt, Y Tilt (-90..90 degrees)
	0x09, 0x3D, //     Usage (X Tilt)
	0x09, 0x3E, //     Usage (Y Tilt)
	0x15, 0xA6, //     Logical Minimum (-90)
	0x25, 0x5A, //     Logical Maximum (90)
	0x35, 0xA6, //     Physical Minimum (-90)
	0x45, 0x5A, //     Physical Maximum (90)
	0x55, 0x00, //     Unit Exponent (0)
	0x65, 0x14, //     Unit (English Rotation / Degrees)
	0x75, 0x08, //     Report Size (8)
	0x95, 0x02, //     Report Count (2)
	0x81, 0x02, //     Input (Data,Var,Abs)
	0xC0, //   End Collection (Physical)
	0xC0, // End Collection (Application)
}

func makeHIDDesc(reportDescLen int) []byte {
	desc := []byte{
		0x09, 0x21, // bLength=9, bDescriptorType=HID
		0x11, 0x01, // bcdHID 1.11
		0x00,       // bCountryCode
		0x01,       // bNumDescriptors
		0x22,       // bDescriptorType (Report)
		0x00, 0x00, // wDescriptorLength (filled below)
	}
	binary.LittleEndian.PutUint16(desc[7:9], uint16(reportDescLen))
	return desc
}

func buildGadgetSpec(uac1 *audio.UAC1Sink) usbgadget.Spec {
	kbHID := makeHIDDesc(len(kmKeyboardReportDesc))
	ptrHID := makeHIDDesc(len(kmPointerReportDesc))
	penHID := makeHIDDesc(len(kmPenReportDesc))

	cfg := make([]byte, 0, 84)
	cfg = append(cfg,
		0x09, 0x02, 0x00, 0x00,
		0x03, // bNumInterfaces = 3
		0x01, 0x00, 0xA0, 0xFA,
	)

	// IF 0: Boot Keyboard
	cfg = append(cfg, 0x09, 0x04, 0x00, 0x00, 0x01, 0x03, 0x01, 0x01, 0x04)
	cfg = append(cfg, kbHID...)
	cfg = append(cfg, 0x07, 0x05, epAddrKeyboard, usbgadget.EPAttrInterrupt, 0x08, 0x00, 0x01)

	// IF 1: Relative + Absolute Pointer
	cfg = append(cfg, 0x09, 0x04, 0x01, 0x00, 0x01, 0x03, 0x00, 0x00, 0x05)
	cfg = append(cfg, ptrHID...)
	cfg = append(cfg, 0x07, 0x05, epAddrPointer, usbgadget.EPAttrInterrupt, 0x10, 0x00, 0x01)

	// IF 2: Digitizer Stylus
	cfg = append(cfg, 0x09, 0x04, 0x02, 0x00, 0x01, 0x03, 0x00, 0x00, 0x06)
	cfg = append(cfg, penHID...)
	cfg = append(cfg, 0x07, 0x05, epAddrPen, usbgadget.EPAttrInterrupt, 0x10, 0x00, 0x04)

	binary.LittleEndian.PutUint16(cfg[2:4], uint16(len(cfg)))

	devDesc := append([]byte(nil), kmDeviceDescriptor...)
	stringsMap := map[byte][]byte{
		0x00: {0x04, 0x03, 0x09, 0x04},
		0x01: usbgadget.BuildUTF16StringDesc("Scrmux"),
		0x02: usbgadget.BuildUTF16StringDesc("Scrmux Composite HID"),
		0x03: usbgadget.BuildUTF16StringDesc("SCRMUX-KM-0001"),
		0x04: usbgadget.BuildUTF16StringDesc("Keyboard"),
		0x05: usbgadget.BuildUTF16StringDesc("Pointer"),
		0x06: usbgadget.BuildUTF16StringDesc("Stylus"),
	}

	if uac1 != nil {
		// 启用 IAD 复合音频时使用 USB-IF 标准的 0xEF/0x02/0x01 设备类，确保 Windows/macOS 正确加载复合驱动
		devDesc[4], devDesc[5], devDesc[6] = 0xEF, 0x02, 0x01
		stringsMap[0x07] = usbgadget.BuildUTF16StringDesc("Audio")
		c := uac1.Config()
		cfg = audio.AppendUAC1ToConfig(cfg, c.ACIface, c.ASIface, c.EPOutAddr, 0x07)
	}

	return usbgadget.Spec{
		Name:       "usbkm",
		Speed:      usbgadget.SpeedFull,
		DeviceDesc: devDesc,
		ConfigDesc: cfg,
		Strings:    stringsMap,
		HIDDescs: map[uint16][]byte{
			0: kbHID,
			1: ptrHID,
			2: penHID,
		},
		ReportDescs: map[uint16][]byte{
			0: kmKeyboardReportDesc,
			1: kmPointerReportDesc,
			2: kmPenReportDesc,
		},
		Endpoints: [][9]byte{
			usbgadget.BuildEndpointDesc(epAddrKeyboard, usbgadget.EPAttrInterrupt, 8, 1),
			usbgadget.BuildEndpointDesc(epAddrPointer, usbgadget.EPAttrInterrupt, 16, 1),
			usbgadget.BuildEndpointDesc(epAddrPen, usbgadget.EPAttrInterrupt, 16, 4),
		},
		MaxPowerUnits: 250,
	}
}
