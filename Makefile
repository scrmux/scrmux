.PHONY: all build-web build-main clean ci

# --- 变量定义 ---
PATH := $(PATH):/usr/local/go/bin
GOOS ?= $(shell go env GOOS)
GOARCH ?= $(shell go env GOARCH)

EXE :=
ifeq ($(GOOS),windows)
	EXE := .exe
endif

# --- 版本信息自动获取 (支持外部传入覆盖) ---
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_TIME := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')

# --- 链接参数配置 ---
LDFLAGS := -s -w \
	-X 'main.Version=$(VERSION)' \
	-X 'main.Commit=$(COMMIT)' \
	-X 'main.BuildTime=$(BUILD_TIME)'

ifeq ($(GOOS),android)
	LDFLAGS += -checklinkname=0
endif

# --- 路径配置 ---
DIST_DIR ?= dist
SUFFIX ?= -$(GOOS)-$(GOARCH)
MAIN_OUT := $(DIST_DIR)/scrmux$(SUFFIX)$(EXE)

WEB_DIR := web
WEB_OUT := public/console
WEB_NODE_MODULES := $(WEB_DIR)/node_modules

all: build-web build-main

ci: build-main

build-web:
	@echo ">> [1/2] Building Web Console..."
	@if [ ! -d "$(WEB_NODE_MODULES)" ] || [ "$(WEB_DIR)/package-lock.json" -nt "$(WEB_NODE_MODULES)" ]; then \
		cd $(WEB_DIR) && npm ci --prefer-offline; \
	fi
	cd $(WEB_DIR) && npm run build
	
build-main:
	@echo ">> [2/2] Building Main App ($(VERSION)) for $(GOOS)/$(GOARCH)..."
	@echo "   Output: $(MAIN_OUT)"
	@mkdir -p $(dir $(MAIN_OUT))
	go build -v -ldflags "$(LDFLAGS)" -o "$(MAIN_OUT)" .

clean:
	rm -f scrmux*
	rm -rf dist
	find $(WEB_OUT) -mindepth 1 ! -name '.gitkeep' -delete
