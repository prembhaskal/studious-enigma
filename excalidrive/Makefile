BIN_DIR ?= $(HOME)/.local/bin

.PHONY: build test test-web test-swift e2e install uninstall clean

build:
	./scripts/build.sh

test: test-web test-swift

test-web:
	cd web && { [ -d node_modules ] || npm ci; } && npm test

test-swift:
	cd macos && swift test

# Runs the real app against a temp folder (opens a window for a few seconds).
e2e: build
	./scripts/e2e.sh

install: build
	mkdir -p $(BIN_DIR)
	ln -sf $(CURDIR)/bin/excalidrive $(BIN_DIR)/excalidrive
	@echo "Installed $(BIN_DIR)/excalidrive"

uninstall:
	rm -f $(BIN_DIR)/excalidrive

clean:
	rm -rf build web/dist macos/.build
