BIN_DIR ?= $(HOME)/.local/bin

.PHONY: build web test test-web test-go install clean cross

build: web
	go build -o bin/excaliweb .

# Build the UI and copy it where the Go binary embeds it from.
web:
	cd web && { [ -d node_modules ] || npm ci; } && npm run build --silent
	find internal/webui/dist -mindepth 1 ! -name .gitkeep -delete
	cp -R web/dist/. internal/webui/dist/

test: test-web test-go

test-web:
	cd web && { [ -d node_modules ] || npm ci; } && npm test

test-go:
	go vet ./...
	go test ./...

install: build
	mkdir -p $(BIN_DIR)
	cp bin/excaliweb $(BIN_DIR)/excaliweb
	@echo "Installed $(BIN_DIR)/excaliweb"

# Single-file binaries for every OS (pure Go, no CGO). Needs `make web` first.
cross: web
	GOOS=darwin  GOARCH=arm64 go build -o bin/excaliweb-darwin-arm64 .
	GOOS=darwin  GOARCH=amd64 go build -o bin/excaliweb-darwin-amd64 .
	GOOS=linux   GOARCH=amd64 go build -o bin/excaliweb-linux-amd64 .
	GOOS=linux   GOARCH=arm64 go build -o bin/excaliweb-linux-arm64 .
	GOOS=windows GOARCH=amd64 go build -o bin/excaliweb-windows-amd64.exe .

clean:
	rm -rf bin web/dist
	find internal/webui/dist -mindepth 1 ! -name .gitkeep -delete
