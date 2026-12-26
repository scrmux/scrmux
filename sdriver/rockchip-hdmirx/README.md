## Pre

After every restart:
```bash
sudo chmod 666 /dev/mpp_service
sudo modprobe raw_gadget
```

```bash
sudo vim /etc/bluetooth/main.conf

# Add these lines
[General]
Class = 0x240414
ControllerMode = dual
JustWorksRepairing = always

sudo systemctl restart bluetooth
```