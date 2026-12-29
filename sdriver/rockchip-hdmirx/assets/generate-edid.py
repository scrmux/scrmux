from pathlib import Path

def checksum(block: bytearray) -> int:
    return (256 - (sum(block[:127]) % 256)) % 256

def make_dtd(pixclk_10khz, hact, hblk, hfp, hsync, vact, vblk, vfp, vsync,
             hpos=True, vpos=True, hsize_mm=600, vsize_mm=340) -> bytes:
    flags = 0x18 | (0x04 if vpos else 0) | (0x02 if hpos else 0)
    return bytes([
        pixclk_10khz & 0xFF,
        (pixclk_10khz >> 8) & 0xFF,
        hact & 0xFF,
        hblk & 0xFF,
        (((hact >> 8) & 0x0F) << 4) | ((hblk >> 8) & 0x0F),
        vact & 0xFF,
        vblk & 0xFF,
        (((vact >> 8) & 0x0F) << 4) | ((vblk >> 8) & 0x0F),
        hfp & 0xFF,
        hsync & 0xFF,
        ((vfp & 0x0F) << 4) | (vsync & 0x0F),
        (((hfp >> 8) & 0x03) << 6) | (((hsync >> 8) & 0x03) << 4) |
        (((vfp >> 4) & 0x03) << 2) | ((vsync >> 4) & 0x03),
        hsize_mm & 0xFF,
        vsize_mm & 0xFF,
        (((hsize_mm >> 8) & 0x0F) << 4) | ((vsize_mm >> 8) & 0x0F),
        0x00,
        0x00,
        flags,
    ])

def cta_block(tag: int, payload: bytes) -> bytes:
    return bytes([(tag << 5) | len(payload)]) + payload

# === Block 0: EDID 1.3 (128B) ===
b0 = bytearray(128)
b0[0:8] = bytes([0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00])
b0[8:10] = bytes([0x49, 0x68])        # Manufacturer: "RKH"
b0[10:12] = bytes([0x88, 0x35])       # Product ID: 0x3588
b0[12:16] = bytes([0x03, 0x00, 0x00, 0x00])  # Serial +1 触发 Windows 刷新缓存
b0[16:20] = bytes([1, 36, 1, 3])
b0[20:25] = bytes([0x80, 60, 34, 120, 0x0A])

# sRGB / Rec.709 Chromaticity
rx, ry, gx, gy, bx, by, wx, wy = 655, 338, 307, 614, 154, 61, 320, 337
b0[25] = ((rx & 3) << 6) | ((ry & 3) << 4) | ((gx & 3) << 2) | (gy & 3)
b0[26] = ((bx & 3) << 6) | ((by & 3) << 4) | ((wx & 3) << 2) | (wy & 3)
b0[27:35] = bytes([rx >> 2, ry >> 2, gx >> 2, gy >> 2, bx >> 2, by >> 2, wx >> 2, wy >> 2])

# Established Timings + Standard Timings (1080p@60, 1080p@90, 1080p@120, 720p@60)
b0[35:38] = bytes([0x21, 0x08, 0x00])
b0[38:54] = bytes([
    0xD1, 0xC0,  # 1920x1080 @ 60 Hz
    0xD1, 0xDE,  # 1920x1080 @ 90 Hz
    0xD1, 0xFC,  # 1920x1080 @ 120 Hz
    0x81, 0xC0,  # 1280x720  @ 60 Hz
    0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01,
])

# DTD 1 (Preferred): 3840x2160 @ 60.00 Hz (594.00 MHz)
b0[54:72] = make_dtd(59400, 3840, 560, 176, 88, 2160, 90, 8, 10, hpos=True, vpos=True)
# DTD 2: 2560x1440 @ 120.00 Hz (497.75 MHz)
b0[72:90] = make_dtd(49775, 2560, 160, 48, 32, 1440, 85, 3, 5, hpos=True, vpos=False)
# Monitor Range Limits: 48-120 Hz, 30-220 kHz, Max 600 MHz
b0[90:108] = bytes([
    0x00, 0x00, 0x00, 0xFD, 0x00,
    48, 120, 30, 220, 60,
    0x00, 0x0A, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20,
])
# Monitor Name
b0[108:126] = bytes([0x00, 0x00, 0x00, 0xFC, 0x00]) + b"RK3588-120Hz\n"
b0[126] = 1
b0[127] = checksum(b0)

# === Block 1: CTA-861 Rev 3 (128B) ===
cta_blocks = b"".join([
    # Video Data Block: 4K60(97), 4K50(96), 4K30(95), 1080p120(63), 1080p60(16), 1080p50(31), 720p60(4), 480p60(1)
    cta_block(2, bytes([97, 96, 95, 63, 16, 31, 4, 1])),
    # Audio Data Block: 2ch LPCM 32/44.1/48kHz
    cta_block(1, bytes([0x09, 0x07, 0x07])),
    # Speaker Allocation: FL/FR
    cta_block(4, bytes([0x01, 0x00, 0x00])),
    # HDMI 1.4b VSDB: Max TMDS=340 MHz
    cta_block(3, bytes([0x03, 0x0C, 0x00, 0x10, 0x00, 0x00, 0x44])),
    # HDMI 2.0 HF-VSDB: Max TMDS=600 MHz, SCDC_Present=1, 8-bit SDR
    cta_block(3, bytes([0xD8, 0x5D, 0xC4, 0x01, 0x78, 0x80, 0x00])),
])

b1 = bytearray(128)
b1[0] = 0x02
b1[1] = 0x03
d = 4 + len(cta_blocks)  # 37
b1[2] = d
b1[3] = 0xF0
b1[4:d] = cta_blocks

# 5 个 DTD 槽位全给高分辨率（1080p@120 / 60 已由上方 CTA VDB 的 VIC 63 / 16 提供）
dtds_b1 = [
    # 2560x1600 @ 120.00 Hz (552.92 MHz, H+ V-)
    make_dtd(55292, 2560, 160, 48, 32, 1600, 94, 3, 6, hpos=True, vpos=False),
    # 2560x1600 @ 90.00 Hz (408.82 MHz, CVT-RB v1, H+ V-)
    make_dtd(40882, 2560, 160, 48, 32, 1600, 70, 3, 6, hpos=True, vpos=False),
    # 2560x1600 @ 60.00 Hz (268.63 MHz, H+ V-)
    make_dtd(26863, 2560, 160, 48, 32, 1600, 46, 3, 6, hpos=True, vpos=False),
    # 2560x1440 @ 90.00 Hz (367.93 MHz, CVT-RB v1, H+ V-)
    make_dtd(36793, 2560, 160, 48, 32, 1440, 63, 3, 5, hpos=True, vpos=False),
    # 2560x1440 @ 60.00 Hz (241.50 MHz, H+ V-)
    make_dtd(24150, 2560, 160, 48, 32, 1440, 41, 3, 5, hpos=True, vpos=False),
]
pos = d
for dtd in dtds_b1:
    b1[pos:pos + 18] = dtd
    pos += 18
b1[127] = checksum(b1)

edid = bytes(b0) + bytes(b1)
lines = [" ".join(f"{b:02x}" for b in edid[i:i+16]) for i in range(0, 256, 16)]
Path("/etc/edid/rk3588-4k60-1440p120.edid").write_text("\n".join(lines) + "\n")
print(f"Wrote {len(edid)} bytes, checksums: B0=0x{b0[127]:02x}, B1=0x{b1[127]:02x}")