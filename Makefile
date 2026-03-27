BINARY = logicanalyzer
MODULE = github.com/DatanoiseTV/logicanalyzer-mcp

# Paths to third-party submodules
DSVIEW_DIR     = third_party/DSView
LIBSIGROK_DIR  = $(DSVIEW_DIR)/libsigrok4DSL
LIBDECODE_DIR  = third_party/libsigrokdecode
LIBUSB_DIR     = third_party/libusb

# Build output for C libraries
BUILD_DIR = _build
PREFIX    = $(CURDIR)/$(BUILD_DIR)/prefix

# Default: pure Go build (no hardware, no CGo)
.PHONY: build
build:
	CGO_ENABLED=0 go build -o $(BINARY) ./cmd/logicanalyzer/

# Full build with DSLogic hardware + sigrokdecode support
.PHONY: build-full
build-full: $(PREFIX)/lib/libsigrok.a $(PREFIX)/lib/libsigrokdecode.a
	CGO_ENABLED=1 \
	CGO_CFLAGS="-I$(PREFIX)/include" \
	CGO_LDFLAGS="-L$(PREFIX)/lib" \
	PKG_CONFIG_PATH="$(PREFIX)/lib/pkgconfig" \
	go build -tags "dslogic sigrokdecode" -o $(BINARY) ./cmd/logicanalyzer/

# MCP-only binary
.PHONY: build-mcp
build-mcp:
	CGO_ENABLED=0 go build -o $(BINARY)-mcp ./cmd/logicanalyzer/

# --- Tests ---

.PHONY: test
test:
	CGO_ENABLED=0 go test ./...

.PHONY: test-v
test-v:
	CGO_ENABLED=0 go test ./... -v

.PHONY: test-integration
test-integration: build-full
	CGO_ENABLED=1 go test -tags "dslogic integration" ./...

# --- C library builds ---

# libusb
$(PREFIX)/lib/libusb-1.0.a: | $(BUILD_DIR)
	cd $(LIBUSB_DIR) && ./autogen.sh 2>/dev/null; \
	./configure --prefix=$(PREFIX) --enable-static --disable-shared --disable-udev && \
	$(MAKE) -j$$(nproc 2>/dev/null || sysctl -n hw.ncpu) && \
	$(MAKE) install

# libsigrok4DSL (depends on libusb)
$(PREFIX)/lib/libsigrok.a: $(PREFIX)/lib/libusb-1.0.a | $(BUILD_DIR)
	cd $(LIBSIGROK_DIR) && \
	PKG_CONFIG_PATH="$(PREFIX)/lib/pkgconfig" \
	CFLAGS="-I$(PREFIX)/include" \
	LDFLAGS="-L$(PREFIX)/lib" \
	./configure --prefix=$(PREFIX) --enable-static --disable-shared 2>/dev/null || true
	@echo "NOTE: libsigrok4DSL configure may need manual adjustment for your platform."
	@echo "      Check $(LIBSIGROK_DIR)/config.log for details."

# libsigrokdecode
$(PREFIX)/lib/libsigrokdecode.a: | $(BUILD_DIR)
	cd $(LIBDECODE_DIR) && ./autogen.sh 2>/dev/null; \
	./configure --prefix=$(PREFIX) --enable-static --disable-shared && \
	$(MAKE) -j$$(nproc 2>/dev/null || sysctl -n hw.ncpu) && \
	$(MAKE) install

$(BUILD_DIR):
	mkdir -p $(BUILD_DIR)/prefix

# --- Submodules ---

.PHONY: submodules
submodules:
	git submodule update --init --recursive

# --- Utilities ---

.PHONY: clean
clean:
	rm -rf $(BUILD_DIR) $(BINARY) $(BINARY)-mcp

.PHONY: serve
serve: build
	./$(BINARY) serve

.PHONY: mcp
mcp: build
	./$(BINARY) mcp

.PHONY: fmt
fmt:
	go fmt ./...

.PHONY: lint
lint:
	go vet ./...

# --- Info ---

.PHONY: help
help:
	@echo "logicanalyzer-mcp build targets:"
	@echo ""
	@echo "  make build        Pure Go build (no hardware, mock/replay only)"
	@echo "  make build-full   Full build with DSLogic + sigrokdecode (requires C deps)"
	@echo "  make build-mcp    MCP-only binary"
	@echo "  make test         Run all tests"
	@echo "  make test-v       Run tests verbose"
	@echo "  make serve        Build and start web viewer"
	@echo "  make mcp          Build and start MCP server"
	@echo "  make submodules   Init/update git submodules"
	@echo "  make clean        Remove build artifacts"
	@echo "  make fmt          Format Go code"
	@echo "  make lint         Run go vet"
