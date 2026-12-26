// internal/input/usbkm/keymap.go
package usbkm

// USB HID Keyboard Modifier bits (Byte 0 of 8-byte boot keyboard report).
const (
	hidModLCtrl  byte = 1 << 0
	hidModLShift byte = 1 << 1
	hidModLAlt   byte = 1 << 2
	hidModLMeta  byte = 1 << 3
	hidModRCtrl  byte = 1 << 4
	hidModRShift byte = 1 << 5
	hidModRAlt   byte = 1 << 6
	hidModRMeta  byte = 1 << 7
)

// androidModifierMap 将 Android 修饰键 KeyCode 映射到 USB HID Modifier bit。
var androidModifierMap = map[uint32]byte{
	113: hidModLCtrl,  // KEYCODE_CTRL_LEFT
	59:  hidModLShift, // KEYCODE_SHIFT_LEFT
	57:  hidModLAlt,   // KEYCODE_ALT_LEFT
	117: hidModLMeta,  // KEYCODE_META_LEFT
	114: hidModRCtrl,  // KEYCODE_CTRL_RIGHT
	60:  hidModRShift, // KEYCODE_SHIFT_RIGHT
	58:  hidModRAlt,   // KEYCODE_ALT_RIGHT
	118: hidModRMeta,  // KEYCODE_META_RIGHT
}

// androidKeyToHID 将 Android KeyCode (AKEYCODE_*) 映射到 USB HID Usage ID (Page 0x07)。
var androidKeyToHID = map[uint32]byte{
	// Digits 0-9
	7:  0x27, // 0
	8:  0x1E, // 1
	9:  0x1F, // 2
	10: 0x20, // 3
	11: 0x21, // 4
	12: 0x22, // 5
	13: 0x23, // 6
	14: 0x24, // 7
	15: 0x25, // 8
	16: 0x26, // 9

	// Letters A-Z
	29: 0x04, // A
	30: 0x05, // B
	31: 0x06, // C
	32: 0x07, // D
	33: 0x08, // E
	34: 0x09, // F
	35: 0x0A, // G
	36: 0x0B, // H
	37: 0x0C, // I
	38: 0x0D, // J
	39: 0x0E, // K
	40: 0x0F, // L
	41: 0x10, // M
	42: 0x11, // N
	43: 0x12, // O
	44: 0x13, // P
	45: 0x14, // Q
	46: 0x15, // R
	47: 0x16, // S
	48: 0x17, // T
	49: 0x18, // U
	50: 0x19, // V
	51: 0x1A, // W
	52: 0x1B, // X
	53: 0x1C, // Y
	54: 0x1D, // Z

	// Arrows & Navigation
	19:  0x52, // DPAD_UP
	20:  0x51, // DPAD_DOWN
	21:  0x50, // DPAD_LEFT
	22:  0x4F, // DPAD_RIGHT
	92:  0x4B, // PAGE_UP
	93:  0x4E, // PAGE_DOWN
	122: 0x4A, // MOVE_HOME
	123: 0x4D, // MOVE_END
	124: 0x49, // INSERT
	112: 0x4C, // FORWARD_DEL (Delete)

	// Whitespace, Editing & Punctuation
	66:  0x28, // ENTER
	111: 0x29, // ESCAPE
	67:  0x2A, // DEL (Backspace)
	61:  0x2B, // TAB
	62:  0x2C, // SPACE
	69:  0x2D, // MINUS (-)
	70:  0x2E, // EQUALS (=)
	71:  0x2F, // LEFT_BRACKET ([)
	72:  0x30, // RIGHT_BRACKET (])
	73:  0x31, // BACKSLASH (\)
	74:  0x33, // SEMICOLON (;)
	75:  0x34, // APOSTROPHE (')
	68:  0x35, // GRAVE (`)
	55:  0x36, // COMMA (,)
	56:  0x37, // PERIOD (.)
	76:  0x38, // SLASH (/)

	// Locks & System Keys
	115: 0x39, // CAPS_LOCK
	120: 0x46, // SYSRQ (Print Screen)
	116: 0x47, // SCROLL_LOCK
	121: 0x48, // BREAK (Pause)
	82:  0x65, // MENU (Application)

	// Function Keys F1-F12
	131: 0x3A, // F1
	132: 0x3B, // F2
	133: 0x3C, // F3
	134: 0x3D, // F4
	135: 0x3E, // F5
	136: 0x3F, // F6
	137: 0x40, // F7
	138: 0x41, // F8
	139: 0x42, // F9
	140: 0x43, // F10
	141: 0x44, // F11
	142: 0x45, // F12

	// Numpad
	143: 0x53, // NUM_LOCK
	154: 0x54, // NUMPAD_DIVIDE
	155: 0x55, // NUMPAD_MULTIPLY
	156: 0x56, // NUMPAD_SUBTRACT
	157: 0x57, // NUMPAD_ADD
	160: 0x58, // NUMPAD_ENTER
	145: 0x59, // NUMPAD_1
	146: 0x5A, // NUMPAD_2
	147: 0x5B, // NUMPAD_3
	148: 0x5C, // NUMPAD_4
	149: 0x5D, // NUMPAD_5
	150: 0x5E, // NUMPAD_6
	151: 0x5F, // NUMPAD_7
	152: 0x60, // NUMPAD_8
	153: 0x61, // NUMPAD_9
	144: 0x62, // NUMPAD_0
	158: 0x63, // NUMPAD_DOT
	161: 0x67, // NUMPAD_EQUALS
	159: 0x85, // NUMPAD_COMMA

	// Volume & Japanese/IME keys
	164: 0x7F, // VOLUME_MUTE
	24:  0x80, // VOLUME_UP
	25:  0x81, // VOLUME_DOWN
	211: 0x88, // KATAKANA_HIRAGANA
	212: 0x89, // YEN
	213: 0x8A, // HENKAN
	214: 0x8B, // MUHENKAN
	218: 0x87, // RO (JIS backslash/underscore)
}

func mapMouseButtons(mask uint32) byte {
	// sdriver.BUTTON_PRIMARY..BUTTON_X2 恰好对应 HID Button 1..5 (bit 0..4)
	return byte(mask & 0x1F)
}
