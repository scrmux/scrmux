FROM debian:trixie-slim

ARG TARGETARCH
ARG BINARY_PATH=dist/scrmux-linux-${TARGETARCH}

RUN set -eux; \
    export DEBIAN_FRONTEND=noninteractive; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        adb \
        ffmpeg \
        libopus0 \
        mesa-va-drivers \
        ca-certificates \
        tzdata; \
    if [ "${TARGETARCH:-}" = "amd64" ] || [ "$(dpkg --print-architecture)" = "amd64" ]; then \
        apt-get install -y --no-install-recommends \
            intel-media-va-driver \
            libvpl2 \
            libmfx-gen1.2; \
    fi; \
    rm -rf /var/lib/apt/lists/*

WORKDIR /scrmux

# 若使用默认参数，会自动匹配 dist/scrmux-linux-amd64 或 dist/scrmux-linux-arm64
COPY --chmod=755 ${BINARY_PATH} ./scrmux

# 确保运行时数据目录存在（若用 go:embed，无需再拷贝 public/console）
ENV DATA_DIR="/data"
RUN mkdir -p "$DATA_DIR" && chmod +x "$DATA_DIR"

ENTRYPOINT ["./scrmux"]