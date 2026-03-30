BINARY     = logicanalyzer
MODULE     = github.com/DatanoiseTV/logicanalyzer-mcp
BUILD_DIR  = _build
PREFIX     = $(CURDIR)/$(BUILD_DIR)/prefix
NPROC      = $(shell nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 4)

# Submodule paths
DSVIEW_DIR    = third_party/DSView
LIBSIGROK_DIR = $(DSVIEW_DIR)/libsigrok4DSL
LIBDECODE_DIR = third_party/libsigrokdecode

# Sentinel files
SIGROK_BUILT = $(PREFIX)/lib/libsigrok4dsl.a

# System deps (from pkg-config)
GLIB_CFLAGS  = $(shell pkg-config --cflags glib-2.0 2>/dev/null)
GLIB_LIBS    = $(shell pkg-config --libs glib-2.0 2>/dev/null)
USB_CFLAGS   = $(shell pkg-config --cflags libusb-1.0 2>/dev/null)
USB_LIBS     = $(shell pkg-config --libs libusb-1.0 2>/dev/null)
ZLIB_LIBS    = $(shell pkg-config --libs zlib 2>/dev/null || echo "-lz")

# CGo flags for full build
FULL_CGO_ENV = \
	CGO_ENABLED=1 \
	CGO_CFLAGS="-I$(PREFIX)/include -I$(PREFIX)/include/libsigrok $(GLIB_CFLAGS) $(USB_CFLAGS)" \
	CGO_LDFLAGS="-L$(PREFIX)/lib -lsigrok4dsl $(GLIB_LIBS) $(USB_LIBS) $(ZLIB_LIBS)"

# ===========================================================================
# Main targets
# ===========================================================================

.PHONY: build build-full build-mcp test test-v clean help

## Pure Go build — no hardware, no CGo. Supports mock/replay, native + JS decoders.
build:
	CGO_ENABLED=0 go build -o $(BINARY) ./cmd/logicanalyzer/

## Full build — compiles libsigrok4DSL from submodule, enables DSLogic hardware
build-full: $(SIGROK_BUILT)
	$(FULL_CGO_ENV) \
	go build -tags "dslogic sigrokdecode" -o $(BINARY) ./cmd/logicanalyzer/
	@echo ""
	@echo "Build complete: ./$(BINARY) (with DSLogic hardware support)"

## MCP-only binary (pure Go)
build-mcp:
	CGO_ENABLED=0 go build -o $(BINARY)-mcp ./cmd/logicanalyzer/

## Run all tests (pure Go)
test:
	CGO_ENABLED=0 go test ./...

## Run tests verbose
test-v:
	CGO_ENABLED=0 go test -v ./...

## Run integration tests with hardware support
test-integration: $(SIGROK_BUILT)
	$(FULL_CGO_ENV) go test -tags "dslogic integration" -v ./...

## Build and start web viewer
serve: build
	./$(BINARY) serve

## Build and start MCP server
mcp: build
	./$(BINARY) mcp

## Clean all build artifacts
clean:
	rm -rf $(BUILD_DIR) $(BINARY) $(BINARY)-mcp

## Format Go code
fmt:
	go fmt ./...

## Run go vet
lint:
	go vet ./...

# ===========================================================================
# Dependency auto-build
# ===========================================================================

.PHONY: deps submodules check-deps install-deps

## Build libsigrok4DSL from submodule
deps: $(SIGROK_BUILT)
	@echo ""
	@echo "Dependencies built in $(PREFIX)"

## Initialize/update git submodules
submodules:
	@if [ ! -f "$(DSVIEW_DIR)/CMakeLists.txt" ]; then \
		echo "Initializing submodules..."; \
		git submodule update --init --recursive; \
	fi

## Check if system dependencies are available
check-deps:
	@echo "Checking system dependencies..."
	@which cmake >/dev/null 2>&1 || (echo "ERROR: cmake not found" && exit 1)
	@which pkg-config >/dev/null 2>&1 || (echo "ERROR: pkg-config not found" && exit 1)
	@pkg-config --exists glib-2.0 2>/dev/null || (echo "ERROR: glib-2.0 not found" && exit 1)
	@pkg-config --exists libusb-1.0 2>/dev/null || (echo "ERROR: libusb-1.0 not found" && exit 1)
	@echo "All system dependencies found."

## Install system dependencies (macOS via Homebrew, Linux via apt)
install-deps:
ifeq ($(shell uname),Darwin)
	brew install cmake pkg-config glib libusb libzip
else
	sudo apt-get install -y cmake pkg-config libglib2.0-dev libusb-1.0-0-dev libzip-dev
endif

# ---------------------------------------------------------------------------
# libsigrok4DSL (from DSView submodule, built with our CMake wrapper)
# ---------------------------------------------------------------------------

$(SIGROK_BUILT): | submodules check-deps _build_dir
	@echo ""
	@echo "=== Building libsigrok4DSL ==="
	@mkdir -p $(BUILD_DIR)/libsigrok4dsl
	cd $(BUILD_DIR)/libsigrok4dsl && cmake \
		-DCMAKE_INSTALL_PREFIX=$(PREFIX) \
		-DCMAKE_BUILD_TYPE=Release \
		$(CURDIR)/third_party/build-libsigrok 2>&1 | grep -v "^--" || true
	cd $(BUILD_DIR)/libsigrok4dsl && $(MAKE) -j$(NPROC) 2>&1 && $(MAKE) install 2>&1
	@echo "=== libsigrok4DSL done ==="

_build_dir:
	@mkdir -p $(PREFIX)/lib $(PREFIX)/include

# ===========================================================================
# Help
# ===========================================================================

help:
	@echo "logicanalyzer-mcp"
	@echo ""
	@echo "Quick start:"
	@echo "  make build           Pure Go build (no hardware needed)"
	@echo "  make install-deps    Install system dependencies"
	@echo "  make build-full      Full build with DSLogic hardware (auto-compiles C deps)"
	@echo ""
	@echo "Build targets:"
	@echo "  make build           Pure Go (mock/replay, native + JS decoders)"
	@echo "  make build-full      Full build (auto-compiles libsigrok4DSL from submodule)"
	@echo "  make build-mcp       MCP-only binary (pure Go)"
	@echo "  make deps            Build only the C dependencies"
	@echo ""
	@echo "Run targets:"
	@echo "  make serve           Start web viewer on :8080"
	@echo "  make mcp             Start MCP server on stdio"
	@echo ""
	@echo "Test targets:"
	@echo "  make test            Run all tests (pure Go)"
	@echo "  make test-v          Run tests verbose"
	@echo "  make test-integration  Run with hardware support"
	@echo ""
	@echo "Setup targets:"
	@echo "  make install-deps    Install system deps (brew/apt)"
	@echo "  make check-deps      Verify system dependencies"
	@echo "  make submodules      Init/update git submodules"
	@echo "  make clean           Remove build artifacts"
	@echo ""
	@echo "System requirements for build-full:"
	@echo "  macOS: brew install cmake pkg-config glib libusb libzip"
	@echo "  Linux: apt install cmake pkg-config libglib2.0-dev libusb-1.0-0-dev libzip-dev"
