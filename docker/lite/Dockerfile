FROM alpine:latest

ARG TARGETARCH
ARG BINARY_PATH=dist/scrmux-linux-${TARGETARCH}

RUN apk add --no-cache \
    android-tools \
    ffmpeg \
    libopus0 \
    mesa-va-gallium \
    v4l-utils \
    ca-certificates \
    tzdata \
    && if [ "$TARGETARCH" = "amd64" ] || [ "$(uname -m)" = "x86_64" ]; then \
        apk add --no-cache intel-media-driver onevpl-intel-gpu; \
    fi

WORKDIR /scrmux

# 若使用默认参数，会自动匹配 dist/scrmux-linux-amd64 或 dist/scrmux-linux-arm64
COPY --chmod=755 ${BINARY_PATH} ./scrmux

# 确保运行时数据目录存在（若用 go:embed，无需再拷贝 public/console）
ENV DATA_DIR="/data"
RUN mkdir -p "$DATA_DIR" && chmod +x "$DATA_DIR"

ENTRYPOINT ["./scrmux"]