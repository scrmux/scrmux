// pro2_proto_linux.go
package rockchiphdmirx

import (
	"crypto/aes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
)

const (
	pro2Serial          = "HEJ71001121240"
	pro2FactoryBase     = 0x13000
	pro2FactorySize     = 0x160
	pro2UserMotionBase  = 0x1FC000
	pro2UserMotionSize  = 0x80
	pro2FeatureButtons  = 0x01
	pro2FeatureSticks   = 0x02
	pro2FeatureIMU      = 0x04
	pro2FeatureMouse    = 0x10
	pro2FeatureRumble   = 0x20
	pro2FeatureMag      = 0x80
	pro2DefaultFeatMask = pro2FeatureButtons | pro2FeatureSticks | pro2FeatureIMU | pro2FeatureRumble
)

var (
	pro2PairingB1 = [16]byte{
		0x5C, 0xF6, 0xEE, 0x79, 0x2C, 0xDF, 0x05, 0xE1,
		0xBA, 0x2B, 0x63, 0x25, 0xC4, 0x1A, 0x5F, 0x10,
	}
	pro2FirmwareVersion = []byte{
		0x02, 0x09, 0x63, 0x02, 0x0C, 0x09, 0x09, 0x00, 0x00, 0x09, 0x09, 0x00,
	}
	pro2Cmd11Sub03 = []byte{
		0x01, 0x20, 0x03, 0x00, 0x00, 0x0A, 0xE8, 0x1C, 0x3B, 0x79,
		0x7D, 0x8B, 0x3A, 0x0A, 0xE8, 0x9C, 0x42, 0x58, 0xA0, 0x0B,
		0x42, 0x0A, 0xE8, 0x9C, 0x41, 0x58, 0xA0, 0x0B, 0x41,
	}
)

type pro2BondState struct {
	ConsoleMAC   string `json:"console_mac"`
	SecondaryMAC string `json:"secondary_mac,omitempty"`
	LTKHex       string `json:"ltk_hex,omitempty"`
}

type pro2Protocol struct {
	mu           sync.RWMutex
	factory      [pro2FactorySize]byte
	userMotion   [pro2UserMotionSize]byte
	identity     [64]byte
	ctrlInfo     [16]byte
	pairingInfo  [9]byte
	localBTAddr  [6]byte
	bondPath     string
	onConsoleMAC func(mac [6]byte)

	reportingEnabled bool
	reportID         byte
	featureMask      uint32
	enabledFeatures  uint32
	playerLED        byte

	pairHostMAC1 [6]byte
	pairHostMAC2 [6]byte
	pairLTK      [16]byte
	hasPairMAC   bool
	hasPairLTK   bool
}

func newPro2Protocol(localBTAddr [6]byte, bondPath string, onConsoleMAC func([6]byte)) *pro2Protocol {
	p := &pro2Protocol{
		localBTAddr:  localBTAddr,
		bondPath:     bondPath,
		onConsoleMAC: onConsoleMAC,
		reportID:     0x09,
		featureMask:  pro2DefaultFeatMask,
	}
	p.initFactoryData()
	p.loadBondFromDisk()
	return p
}

func (p *pro2Protocol) initFactoryData() {
	for i := range p.factory {
		p.factory[i] = 0xFF
	}
	for i := range p.userMotion {
		p.userMotion[i] = 0xFF
	}
	for i := range p.identity {
		p.identity[i] = 0xFF
	}

	writeFac := func(addr uint32, b []byte) {
		off := int(addr - pro2FactoryBase)
		if off >= 0 && off+len(b) <= len(p.factory) {
			copy(p.factory[off:], b)
		}
	}

	var serial [16]byte
	copy(serial[:], []byte(pro2Serial))

	blk := []byte{
		0x01, 0xAD, 0xD9, 0x9A, 0x55, 0x56, 0x65, 0xA0,
		0x00, 0x0A, 0xA0, 0x00, 0x0A, 0xE2, 0x20, 0x0E,
		0xE2, 0x20, 0x0E, 0x9A, 0xAD, 0xD9, 0x9A, 0xAD,
		0xD9, 0x0A, 0xA5, 0x50, 0x0A, 0xA5, 0x50, 0x2F,
		0xF6, 0x62, 0x2F, 0xF6, 0x62, 0x0A, 0xFF, 0xFF,
	}

	writeFac(0x13000, []byte{0x01, 0x00})
	writeFac(0x13002, serial[:])
	writeFac(0x13012, []byte{0x7E, 0x05}) // VID 057E
	writeFac(0x13014, []byte{0x69, 0x20}) // PID 2069
	writeFac(0x13016, []byte{0x01, 0x06, 0x01})
	writeFac(0x13019, []byte{0x23, 0x23, 0x23}) // Body
	writeFac(0x1301C, []byte{0xA0, 0xA0, 0xA0}) // Buttons
	writeFac(0x1301F, []byte{0xE6, 0xE6, 0xE6}) // Highlight
	writeFac(0x13022, []byte{0x32, 0x32, 0x32}) // Grip
	writeFac(0x13040, []byte{
		0x16, 0xF4, 0xD3, 0x41, 0x48, 0xCE, 0x85, 0xBA,
		0xF1, 0x05, 0x71, 0xBA, 0x1F, 0x27, 0xCB, 0x3B,
	})
	writeFac(0x13080, blk)
	// idealStickCal := []byte{0x00, 0x08, 0x80, 0xFF, 0xF7, 0x7F, 0x00, 0x08, 0x80}
	writeFac(0x130A8, []byte{0xA3, 0xA7, 0x87, 0x35, 0x06, 0x5F, 0x1C, 0xC6, 0x5C})
	writeFac(0x130C0, blk)
	writeFac(0x130E8, []byte{0xB1, 0xA8, 0x83, 0xB6, 0x35, 0x5E, 0x27, 0x26, 0x64})
	writeFac(0x13100, []byte{
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x2D, 0x10, 0xA7, 0x3D,
		0xE7, 0x49, 0x35, 0x3C, 0xA4, 0x2D, 0x20, 0x41,
	})
	writeFac(0x13140, []byte{0x00, 0xD7, 0xA3, 0xBC, 0x41, 0xD7, 0xA3, 0xBC, 0x41})

	copy(p.identity[:0x25], p.factory[:0x25])

	p.ctrlInfo = [16]byte{
		0x01, 0x01, 0x05, 0x00, 0x00, 0x00, 0x0C, 0x00,
		0x00, 0x00,
		p.localBTAddr[5], p.localBTAddr[4], p.localBTAddr[3],
		p.localBTAddr[2], p.localBTAddr[1], p.localBTAddr[0],
	}
	p.pairingInfo = [9]byte{
		0x01, 0x04, 0x01,
		p.localBTAddr[5], p.localBTAddr[4], p.localBTAddr[3],
		p.localBTAddr[2], p.localBTAddr[1], p.localBTAddr[0],
	}
}

func (p *pro2Protocol) ResetSession() {
	p.mu.Lock()
	p.reportingEnabled = false
	p.reportID = 0x09
	p.featureMask = pro2DefaultFeatMask
	p.enabledFeatures = 0
	p.mu.Unlock()
}

func (p *pro2Protocol) ReportingState() (enabled bool, reportID byte, featureMask uint32) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.reportingEnabled, p.reportID, p.enabledFeatures
}

// HandleEP0Vendor handles Switch 2 device-level vendor control requests on EP0.
func (p *pro2Protocol) HandleEP0Vendor(reqType, req byte, wLength uint16) (resp []byte, statusOnly bool, handled bool) {
	isIn := (reqType & 0x80) != 0

	p.mu.RLock()
	defer p.mu.RUnlock()

	if isIn && req == 0x03 {
		n := int(wLength)
		if n > len(p.identity) {
			n = len(p.identity)
		}
		out := make([]byte, n)
		copy(out, p.identity[:n])
		return out, false, true
	}
	if isIn && req == 0x02 {
		n := int(wLength)
		if n > len(p.ctrlInfo) {
			n = len(p.ctrlInfo)
		}
		out := make([]byte, n)
		copy(out, p.ctrlInfo[:n])
		return out, false, true
	}
	if !isIn && req == 0x04 {
		return nil, true, true
	}
	return nil, false, false
}

// HandleBulkCommand processes Interface 1 Vendor Bulk OUT packets and returns Bulk IN replies.
func (p *pro2Protocol) HandleBulkCommand(req []byte) []byte {
	if len(req) < 8 {
		log.Printf("[pro2-bulk] short packet (%dB): %s", len(req), hex.EncodeToString(req))
		return nil
	}

	cmd := req[0]
	transport := req[2]
	sub := req[3]

	// Reject firmware update stages cleanly; emulated firmware already reports current.
	if cmd == 0x0D && sub != 0x01 {
		log.Printf("[pro2-bulk] ignoring fw-update stage 0x0D/0x%02x", sub)
		return nil
	}

	switch cmd {
	case 0x03: // Init / select report ID
		return p.handleControlCmd(transport, sub, req)

	case 0x07:
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, []byte{0x00})

	case 0x16:
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, make([]byte, 24))

	case 0x15: // USB cable Bluetooth pairing
		return p.handlePairingCmd(transport, sub, req)

	case 0x09: // Player LEDs
		if sub == 0x07 && len(req) > 8 {
			p.mu.Lock()
			p.playerLED = req[8]
			p.mu.Unlock()
			log.Printf("[pro2-bulk] player LED = 0x%02x", req[8])
		}
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, nil)

	case 0x0C: // Feature select (uses 0x10, 0x78 status bytes)
		return p.handleFeatureCmd(transport, sub, req)

	case 0x02: // SPI Flash read/write
		return p.handleFlashCmd(transport, sub, req)

	case 0x10: // Firmware version
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, pro2FirmwareVersion)

	case 0x0D:
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, nil)

	case 0x0B:
		if sub == 0x03 {
			return p.buildReply(cmd, transport, sub, 0x00, 0xF8, []byte{0xA5, 0x0E, 0x00, 0x00})
		}
		if sub == 0x04 {
			return p.buildReply(cmd, transport, sub, 0x00, 0xF8, []byte{0x34, 0x00, 0x83, 0x00})
		}
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, nil)

	case 0x11:
		if sub == 0x01 {
			return p.buildReply(cmd, transport, sub, 0x00, 0xF8, []byte{0x03, 0x00, 0x00, 0x00})
		}
		if sub == 0x03 {
			return p.buildReply(cmd, transport, sub, 0x00, 0xF8, pro2Cmd11Sub03)
		}
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, nil)

	case 0x01: // NFC version query
		if sub == 0x0C {
			return p.buildReply(cmd, transport, sub, 0x00, 0xF8, []byte{0x61, 0x12, 0x50, 0x10})
		}
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, nil)
	case 0x18:
		if sub == 0x01 {
			return p.buildReply(cmd, transport, sub, 0x00, 0xF8,
				[]byte{0x00, 0x00, 0x40, 0xF0, 0x00, 0x00, 0x60, 0x00})
		}
		if sub == 0x03 {
			var v byte
			if len(req) > 8 {
				v = req[8]
			}
			return p.buildReply(cmd, transport, sub, 0x00, 0xF8, []byte{v})
		}
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, nil)
	default:
		log.Printf("[pro2-bulk] unhandled cmd=0x%02x sub=0x%02x raw=%s", cmd, sub, hex.EncodeToString(req))
		return p.buildReply(cmd, transport, sub, 0x00, 0xF8, nil)
	}
}

func (p *pro2Protocol) handleControlCmd(transport, sub byte, req []byte) []byte {
	switch sub {
	case 0x0D, 0x03:
		return p.buildReply(0x03, transport, sub, 0x00, 0xF8, []byte{0x01, 0x00, 0x00, 0x00})
	case 0x0A:
		repID := byte(0x09)
		if len(req) > 8 && (req[8] == 0x05 || req[8] == 0x09) {
			repID = req[8]
		}
		p.mu.Lock()
		p.reportID = repID
		p.reportingEnabled = true
		p.mu.Unlock()
		log.Printf("[pro2-bulk] streaming ENABLED via 0x03/0x0A (reportID=0x%02x)", repID)
		return p.buildReply(0x03, transport, sub, 0x00, 0xF8, nil)
	default:
		return p.buildReply(0x03, transport, sub, 0x00, 0xF8, nil)
	}
}

func (p *pro2Protocol) handleFeatureCmd(transport, sub byte, req []byte) []byte {
	switch sub {
	case 0x01:
		var f byte
		if len(req) > 8 {
			f = req[8]
		}
		d := make([]byte, 12)
		if (f & pro2FeatureButtons) != 0 {
			d[4] = 0x07
		}
		if (f & pro2FeatureSticks) != 0 {
			d[5] = 0x07
		}
		if (f & pro2FeatureIMU) != 0 {
			d[6] = 0x01
		}
		if (f & pro2FeatureMag) != 0 {
			d[7] = 0x01
		}
		if (f & pro2FeatureMouse) != 0 {
			d[8] = 0x01
		}
		if (f & pro2FeatureRumble) != 0 {
			d[9] = 0x03
		}
		return p.buildReply(0x0C, transport, sub, 0x10, 0x78, d)

	case 0x06:
		d := make([]byte, 40)
		if len(req) > 12 {
			d[4] = req[12]
		}
		return p.buildReply(0x0C, transport, sub, 0x10, 0x78, d)

	default:
		var mask uint32
		if len(req) >= 12 {
			mask = binary.LittleEndian.Uint32(req[8:12])
		}
		p.mu.Lock()
		switch sub {
		case 0x02:
			p.featureMask = mask
		case 0x03:
			p.featureMask &^= mask
			p.enabledFeatures &^= mask
		case 0x04:
			p.enabledFeatures |= (mask & p.featureMask)
		case 0x05:
			p.enabledFeatures &^= mask
		}
		p.mu.Unlock()
		return p.buildReply(0x0C, transport, sub, 0x10, 0x78, make([]byte, 4))
	}
}

func (p *pro2Protocol) handleFlashCmd(transport, sub byte, req []byte) []byte {
	var addr uint32
	if len(req) >= 16 {
		addr = binary.LittleEndian.Uint32(req[12:16])
	}

	switch sub {
	case 0x04:
		var length int
		if len(req) > 8 {
			length = int(req[8])
		}
		if length > 0x50 {
			length = 0x50
		}
		d := make([]byte, 8+length)
		d[0] = byte(length)
		if len(req) >= 16 {
			copy(d[4:8], req[12:16])
		}
		p.memRead(addr, d[8:])
		return p.buildReply(0x02, transport, sub, 0x00, 0xF8, d)

	case 0x01:
		const length = 0x40
		d := make([]byte, 8+length)
		d[0] = length
		if len(req) >= 16 {
			copy(d[4:8], req[12:16])
		}
		p.memRead(addr, d[8:])
		return p.buildReply(0x02, transport, sub, 0x00, 0xF8, d)

	case 0x05:
		d := make([]byte, 8)
		if len(req) >= 16 {
			copy(d[4:8], req[12:16])
		}
		if len(req) > 16 {
			declared := 0
			if req[5] >= 8 {
				declared = int(req[5] - 8)
			}
			avail := len(req) - 16
			wlen := declared
			if wlen == 0 || wlen > avail {
				wlen = avail
			}
			p.mu.Lock()
			for i := 0; i < wlen; i++ {
				a := addr + uint32(i)
				if a >= pro2UserMotionBase && a < pro2UserMotionBase+pro2UserMotionSize {
					p.userMotion[a-pro2UserMotionBase] = req[16+i]
				}
			}
			p.mu.Unlock()
		}
		return p.buildReply(0x02, transport, sub, 0x00, 0xF8, d)

	default:
		return p.buildReply(0x02, transport, sub, 0x00, 0xF8, nil)
	}
}

func (p *pro2Protocol) memRead(addr uint32, out []byte) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for i := range out {
		a := addr + uint32(i)
		switch {
		case a >= pro2FactoryBase && a < pro2FactoryBase+pro2FactorySize:
			out[i] = p.factory[a-pro2FactoryBase]
		case a >= pro2UserMotionBase && a < pro2UserMotionBase+pro2UserMotionSize:
			out[i] = p.userMotion[a-pro2UserMotionBase]
		case a == 0x1FA000:
			out[i] = 0x00
		default:
			out[i] = 0xFF
		}
	}
}

func (p *pro2Protocol) handlePairingCmd(transport, sub byte, req []byte) []byte {
	log.Printf("[pro2-pair] cmd 0x15/0x%02x len=%d raw=%s", sub, len(req), hex.EncodeToString(req))

	switch sub {
	case 0x01:
		if len(req) >= 16 {
			p.mu.Lock()
			for i := 0; i < 6; i++ {
				p.pairHostMAC1[i] = req[15-i]
			}
			if len(req) >= 22 {
				for i := 0; i < 6; i++ {
					p.pairHostMAC2[i] = req[21-i]
				}
			} else {
				p.pairHostMAC2 = p.pairHostMAC1
				p.pairHostMAC2[5]--
			}
			p.hasPairMAC = true
			p.mu.Unlock()
			log.Printf("[pro2-pair] captured console BT MAC1=%s MAC2=%s",
				formatMAC(p.pairHostMAC1), formatMAC(p.pairHostMAC2))
		}
		return p.buildReply(0x15, transport, sub, 0x00, 0xF8, p.pairingInfo[:])

	case 0x04:
		// LTK = rev16(A1) ^ rev16(B1); reply is 17 bytes: [0x01, B1(16)]
		if len(req) >= 25 {
			var a1r, b1r [16]byte
			rev16(req[9:25], a1r[:])
			rev16(pro2PairingB1[:], b1r[:])
			p.mu.Lock()
			for i := 0; i < 16; i++ {
				p.pairLTK[i] = a1r[i] ^ b1r[i]
			}
			p.hasPairLTK = true
			p.mu.Unlock()
			log.Printf("[pro2-pair] derived LTK=%s", hex.EncodeToString(p.pairLTK[:]))
		}
		d := make([]byte, 17)
		d[0] = 0x01
		copy(d[1:], pro2PairingB1[:])
		return p.buildReply(0x15, transport, sub, 0x00, 0xF8, d)

	case 0x02:
		// Challenge response B2 = AES128_ECB(LTK, rev16(A2)); reply is 17 bytes: [0x01, B2(16)]
		d := make([]byte, 17)
		d[0] = 0x01
		if len(req) >= 25 {
			p.mu.RLock()
			ltk := p.pairLTK
			hasLTK := p.hasPairLTK
			p.mu.RUnlock()
			if hasLTK {
				var a2r [16]byte
				rev16(req[9:25], a2r[:])
				if block, err := aes.NewCipher(ltk[:]); err == nil {
					block.Encrypt(d[1:17], a2r[:])
					log.Printf("[pro2-pair] answered challenge B2=%s", hex.EncodeToString(d[1:17]))
				}
			}
		}
		return p.buildReply(0x15, transport, sub, 0x00, 0xF8, d)

	case 0x03:
		p.commitBond()
		return p.buildReply(0x15, transport, sub, 0x00, 0xF8, []byte{0x01})

	default:
		return p.buildReply(0x15, transport, sub, 0x00, 0xF8, nil)
	}
}

func (p *pro2Protocol) commitBond() {
	p.mu.RLock()
	if !p.hasPairMAC {
		p.mu.RUnlock()
		return
	}
	mac1 := p.pairHostMAC1
	mac2 := p.pairHostMAC2
	ltk := p.pairLTK
	p.mu.RUnlock()

	log.Printf("[pro2-pair] committed Switch 2 bond: console=%s", formatMAC(mac1))
	if p.onConsoleMAC != nil {
		p.onConsoleMAC(mac1)
	}
	p.saveBondToDisk(pro2BondState{
		ConsoleMAC:   formatMAC(mac1),
		SecondaryMAC: formatMAC(mac2),
		LTKHex:       hex.EncodeToString(ltk[:]),
	})
}

func (p *pro2Protocol) saveBondToDisk(st pro2BondState) {
	if p.bondPath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p.bondPath), 0755)
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(p.bondPath, b, 0600); err != nil {
		log.Printf("[pro2-pair] failed to persist bond to %s: %v", p.bondPath, err)
	}
}

func (p *pro2Protocol) loadBondFromDisk() {
	if p.bondPath == "" {
		return
	}
	raw, err := os.ReadFile(p.bondPath)
	if err != nil {
		return
	}
	var st pro2BondState
	if err := json.Unmarshal(raw, &st); err != nil {
		return
	}
	mac1, err := parseMAC(st.ConsoleMAC)
	if err != nil {
		return
	}
	if p.onConsoleMAC != nil {
		p.onConsoleMAC(mac1)
	}
	log.Printf("[pro2-pair] loaded saved Switch 2 bond from %s (console=%s)", p.bondPath, st.ConsoleMAC)
}

func (p *pro2Protocol) buildReply(cmd, transport, sub, st0, st1 byte, data []byte) []byte {
	reply := make([]byte, 8+len(data))
	reply[0] = cmd
	reply[1] = 0x01
	reply[2] = transport
	reply[3] = sub
	reply[4] = st0
	reply[5] = st1
	reply[6] = 0x00
	reply[7] = 0x00
	copy(reply[8:], data)
	return reply
}

func rev16(in, out []byte) {
	for i := 0; i < 16; i++ {
		out[i] = in[15-i]
	}
}

func formatMAC(m [6]byte) string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", m[0], m[1], m[2], m[3], m[4], m[5])
}
