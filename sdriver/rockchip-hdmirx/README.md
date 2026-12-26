## Pre

### Must run `scrmux` as root.

### After every restart:
```bash
sudo chmod 666 /dev/mpp_service
sudo modprobe raw_gadget

sudo apt install ffmpeg
```

### Configure board bluetooth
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