#!/usr/bin/env bash
# Builds build/Excalidrive.app: web UI (Vite) + Swift shell, ad-hoc signed.
set -euo pipefail
cd "$(dirname "$0")/.."

echo "==> web"
(cd web && { [ -d node_modules ] || npm ci; } && npm run build --silent)

echo "==> swift"
(cd macos && swift build -c release)
BIN="$(cd macos && swift build -c release --show-bin-path)/Excalidrive"

echo "==> bundle"
APP=build/Excalidrive.app
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp "$BIN" "$APP/Contents/MacOS/Excalidrive"
cp macos/Info.plist "$APP/Contents/Info.plist"
cp -R web/dist "$APP/Contents/Resources/web"
codesign --force --sign - "$APP" >/dev/null 2>&1
echo "Built $(pwd)/$APP"
