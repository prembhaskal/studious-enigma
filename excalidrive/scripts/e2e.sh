#!/usr/bin/env bash
# End-to-end test: launches the built app against a throwaway folder and runs e2e/flow.js inside it.
set -euo pipefail
cd "$(dirname "$0")/.."
APP_BIN="build/Excalidrive.app/Contents/MacOS/Excalidrive"
[ -x "$APP_BIN" ] || ./scripts/build.sh

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/root/sub" "$TMP/support"
PNG="iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
cat > "$TMP/root/sub/diagram.excalidraw" <<JSON
{"type":"excalidraw","version":2,"source":"e2e","elements":[
 {"id":"rect-1","type":"rectangle","x":0,"y":0,"width":120,"height":60,"angle":0,"strokeColor":"#1e1e1e","backgroundColor":"transparent","fillStyle":"solid","strokeWidth":2,"strokeStyle":"solid","roughness":1,"opacity":100,"groupIds":[],"frameId":null,"roundness":null,"seed":1,"version":1,"versionNonce":1,"isDeleted":false,"boundElements":null,"updated":1,"link":null,"locked":false,"index":"a0","customData":{"docRef":"keep"}},
 {"id":"img-1","type":"image","x":200,"y":0,"width":40,"height":40,"angle":0,"strokeColor":"transparent","backgroundColor":"transparent","fillStyle":"solid","strokeWidth":2,"strokeStyle":"solid","roughness":1,"opacity":100,"groupIds":[],"frameId":null,"roundness":null,"seed":2,"version":1,"versionNonce":2,"isDeleted":false,"boundElements":null,"updated":1,"link":null,"locked":false,"index":"a1","fileId":"img-file","status":"saved","scale":[1,1],"crop":null}],
 "appState":{"viewBackgroundColor":"#ffffff"},
 "files":{"img-file":{"id":"img-file","mimeType":"image/png","dataURL":"data:image/png;base64,$PNG","created":1}}}
JSON

EXCALIDRIVE_ROOT="$TMP/root" EXCALIDRIVE_SUPPORT_DIR="$TMP/support" \
EXCALIDRIVE_SELFTEST="$PWD/e2e/flow.js" EXCALIDRIVE_SNAPSHOT="${EXCALIDRIVE_SNAPSHOT:-$TMP/shot.png}" \
  "$APP_BIN"

# Checks from outside the app.
fail() { echo "E2E FAIL: $*" >&2; exit 1; }
ls -A "$TMP/root/sub" | grep -vqE '^diagram( \(conflict [0-9 -]+\))?\.(excalidraw|png)$' && fail "stray files: $(ls -A "$TMP/root/sub")"
ls "$TMP/root/sub"/*.png >/dev/null 2>&1 || fail "no PNG exported"
file "$TMP/root/sub"/*.png | grep -q "PNG image data" || fail "PNG is not a PNG"
[ "$(find "$TMP/support/backups" -name '*.excalidraw' | wc -l)" -ge 2 ] || fail "expected backups"
echo "E2E PASS"
