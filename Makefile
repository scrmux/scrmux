FROM debian:trixie-slim

ARG TARGETARCH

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

ENV DATA_DIR="/data"
RUN mkdir -p "$DATA_DIR"

ARG BINARY_PATH=dist/scrmux-linux-${TARGETARCH}
COPY --chmod=755 ${BINARY_PATH} ./scrmux

ENTRYPOINT ["./scrmux"]
