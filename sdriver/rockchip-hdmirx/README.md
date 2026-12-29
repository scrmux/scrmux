## Prerequisites

You can also check `About` page in the web console.

### Give BLE cap
```bash
sudo setcap cap_net_raw,cap_net_admin+eip ./scrmux
```

### After every restart:
```bash
sudo chmod 666 /dev/mpp_service
sudo modprobe raw_gadget
```

### Add udev rules
```bash
echo "KERNEL==\"raw-gadget\", MODE=\"0660\", OWNER=\"$(whoami)\"" | sudo tee /etc/udev/rules.d/99-raw-gadget.rules
echo "raw_gadget" | sudo tee /etc/modules-load.d/raw-gadget.conf

sudo udevadm control --reload-rules
sudo udevadm trigger /dev/raw-gadget
ls -l /dev/raw-gadget
```

### Replace raw_gadget
```bash
# Replace raw_gadget with patched version
ORIG=/lib/modules/$(uname -r)/kernel/drivers/usb/gadget/legacy/raw_gadget.ko
[ -f "${ORIG}.bak" ] || sudo cp -a "$ORIG" "${ORIG}.bak"
sudo cp ./assets/raw_gadget.ko "$ORIG"
sudo depmod -a

echo "raw_gadget" | sudo tee /etc/modules-load.d/raw_gadget.conf

sudo modprobe -r raw_gadget
sudo modprobe raw_gadget
sudo udevadm trigger /dev/raw-gadget
```

### Install ffmpeg
```bash
sudo apt install ffmpeg
```

### Configure board bluetooth if use bluetooth audio (M.2 WIFI DEVICE REQUIRED)
```bash
sudo vim /etc/bluetooth/main.conf

# Add these lines
[General]
Class = 0x240414
ControllerMode = dual
JustWorksRepairing = always

sudo mkdir -p /etc/systemd/system/bluetooth.service.d
cat <<'EOF' | sudo tee /etc/systemd/system/bluetooth.service.d/override.conf
[Service]
ExecStart=
ExecStart=/usr/libexec/bluetooth/bluetoothd --noplugin=sap,avrcp
EOF
sudo systemctl daemon-reload
sudo systemctl restart bluetooth

```

### Enable YUV444
```bash
sudo python3 ./assets/generate-edid.py

# Every restart will lost this edid. Run it after every restart.
sudo v4l2-ctl -d /dev/video0 --set-edid=pad=0,file=/etc/edid/rk3588-4k60-1440p120.edid

# Use this to run it automatically
sudo tee /etc/systemd/system/rk-hdmirx-edid.service > /dev/null <<'UNIT'
[Unit]
Description=Load custom 4K60/1440p120/1080p120 EDID for RK3588 HDMI-IN
After=dev-video0.device
Wants=dev-video0.device

[Service]
Type=oneshot
ExecStart=/usr/bin/v4l2-ctl -d /dev/video0 --set-edid=pad=0,file=/etc/edid/rk3588-4k60-1440p120.edid
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
UNIT

sudo systemctl daemon-reload
sudo systemctl enable --now rk-hdmirx-edid.service

```

