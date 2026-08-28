BINARY = sshmgr
PREFIX = /usr/local
VERSION = $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME = $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS = -ldflags "-X main.version=$(VERSION) -X main.buildTime=$(BUILD_TIME)"

# 支持的平台
PLATFORMS = linux/amd64 darwin/amd64 windows/amd64

.PHONY: build install install-local uninstall clean help all-platforms linux darwin macos windows

# 默认构建当前平台
build:
	go build $(LDFLAGS) -o $(BINARY) .

# 平台特定构建
$(BINARY)-linux-amd64:
	@echo "Building for linux/amd64..."
	GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o $@ .

$(BINARY)-darwin-amd64:
	@echo "Building for darwin/amd64..."
	GOOS=darwin GOARCH=amd64 go build $(LDFLAGS) -o $@ .

$(BINARY)-windows-amd64.exe:
	@echo "Building for windows/amd64..."
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o $@ .

# 便捷目标
linux: $(BINARY)-linux-amd64

darwin: $(BINARY)-darwin-amd64

macos: darwin

windows: $(BINARY)-windows-amd64.exe

# 构建所有平台 (并行构建)
all-platforms: linux darwin windows
	@echo "All builds completed!"

# 安装当前平台版本
install: build
	@echo "Installing $(BINARY) to $(PREFIX)/bin/..."
	@mkdir -p $(PREFIX)/bin
	@install -m 0755 $(BINARY) $(PREFIX)/bin/
	@echo "✓ Installed to $(PREFIX)/bin/$(BINARY)"
	@echo "You can now run: $(BINARY) --help"

# 卸载
uninstall:
	@echo "Removing $(BINARY) from $(PREFIX)/bin/..."
	@rm -f $(PREFIX)/bin/$(BINARY)
	@echo "✓ Uninstalled $(BINARY)"

# 本地安装（不需要sudo，安装到用户目录）
install-local: build
	@echo "Installing $(BINARY) to $(HOME)/.local/bin/..."
	@mkdir -p $(HOME)/.local/bin
	@install -m 0755 $(BINARY) $(HOME)/.local/bin/
	@echo "✓ Installed to $(HOME)/.local/bin/$(BINARY)"
	@echo "You can now run: $(BINARY) --help"
	@echo ""
	@echo "Note: Make sure $(HOME)/.local/bin is in your PATH"

# 清理构建文件
clean:
	rm -f $(BINARY) $(BINARY)-*

# 帮助信息
help:
	@echo "Available targets:"
	@echo "  build              - Build for current platform"
	@echo "  linux              - Build for Linux amd64"
	@echo "  darwin/macos       - Build for macOS amd64"
	@echo "  windows            - Build for Windows amd64"
	@echo "  all-platforms      - Build for all supported platforms"
	@echo "  install            - Install binary to $(PREFIX)/bin (requires sudo)"
	@echo "  install-local      - Install binary to ~/.local/bin (no sudo required)"
	@echo "  uninstall          - Remove installed binary"
	@echo "  clean              - Remove build artifacts"
	@echo "  help               - Show this help message"
	@echo ""
	@echo "Platform-specific builds:"
	@echo "  $(BINARY)-linux-amd64         - Linux 64-bit"
	@echo "  $(BINARY)-darwin-amd64       - macOS 64-bit"
	@echo "  $(BINARY)-windows-amd64.exe  - Windows 64-bit"