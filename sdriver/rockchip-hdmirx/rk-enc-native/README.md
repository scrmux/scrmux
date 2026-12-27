## How to Compile
```bash
# Install jellyfin-ffmpeg first
ls -la /usr/include/rockchip/rk_mpi.h /usr/lib/aarch64-linux-gnu/librockchip_mpp.so* /usr/lib/jellyfin-ffmpeg/lib/librockchip_mpp.so* 2>/dev/null

git clone --depth 1 https://github.com/nyanmisaka/mpp.git /tmp/mpp-inc

gcc -O2 -Wall -Wextra sdriver/rockchip-hdmirx/rk-hdmirx-enc/rk-hdmirx-enc.c   -I/tmp/mpp-inc/inc   -L/usr/lib/jellyfin-ffmpeg/lib   -Wl,-rpath,/usr/lib/jellyfin-ffmpeg/lib   -lrockchip_mpp   -o sdriver/rockchip-hdmirx/rk-hdmirx-enc/rk-hdmirx-enc
```

```bash
gcc -O2 -Wall -o /tmp/rk-opus-enc ./rk-opus-enc.c -ldl
```