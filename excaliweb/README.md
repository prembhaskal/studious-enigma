# Excaliweb

A cross-platform (macOS, Linux, Windows) Go port of [Excalidrive](../excalidrive). It wraps
[Excalidraw](https://github.com/excalidraw/excalidraw) to browse, open and save `.excalidraw`
files in a local folder, typically **Google Drive for desktop**. Drive does the syncing, so
there's no OAuth and no Drive API.

Instead of a native WKWebView window, `excaliweb` is a single Go binary that serves the UI and a
small JSON API on `127.0.0.1` and opens your browser. All file access happens in Go; the web UI
never touches the disk directly.

## Build and run

Needs Go 1.23+ and Node (Node is only needed to build the UI).

```sh
make build                         # builds the UI, embeds it, writes bin/excaliweb
make install                       # also copies it to ~/.local/bin

excaliweb                          # configured ROOT, else last folder, else Google Drive's My Drive
excaliweb ~/path/to/folder         # browse a folder
excaliweb arch/flow.excalidraw     # open a diagram (created empty if it doesn't exist)
excaliweb -no-open                 # just print the URL
excaliweb -no-app                  # use a normal browser tab instead of an app window
```

`make cross` builds binaries for macOS (arm64/amd64), Linux (amd64/arm64) and Windows (amd64).
They are pure Go (no CGO), so they cross-compile from any machine.

If Chrome, Edge, Chromium or Brave is installed, Excaliweb opens in a chromeless **app window**
(`--app`, with its own browser profile in the support dir) and quits when you close that window.
Otherwise, or with `-no-app`, it opens your default browser and runs until Ctrl+C.
Either way, closing with unsaved edits asks to save first.

## Configure the folder

`~/.config/excaliweb/config` (`%USERPROFILE%\.config\excaliweb\config` on Windows), see `config.example`:

```
ROOT=~/Google Drive/My Drive/excalidraw
```

Startup order: `ROOT` from the config, then the last folder picked with **Change…**, then an
auto-detected Google Drive folder (macOS `~/Library/CloudStorage/GoogleDrive-*/My Drive`,
Windows `<letter>:\My Drive`, or `~/Google Drive/My Drive`).

Settings, the Excalidraw library and backups live in the OS config dir
(`~/Library/Application Support/excaliweb`, `~/.config/excaliweb`, `%AppData%\excaliweb`).

## Saving is safe for synced files

Same rules as the Swift app (`internal/store`): refuse non-scenes; conflict check by sha256
against the version you opened; confirmation before emptying a diagram or dropping image data;
backup of the previous version (last 20, outside the synced folder); write to a temp file,
fsync, rename over the target; read back and compare.

## Differences from the macOS app

- **Browser tab, not a window:** no native menu bar. Shortcuts are Ctrl+S / Ctrl+Shift+S / Ctrl+O /
  Ctrl+B (⌘ on macOS). Ctrl/⌘+N is reserved by browsers, so use the **New** button.
- **Change folder:** opens the OS folder dialog (osascript on macOS, PowerShell on Windows, zenity or kdialog on Linux). Without one of those it asks for a typed path.
- **No NSFileCoordinator:** the temp file is written in the target's folder (hidden, `.excaliweb-*.tmp`)
  and renamed, so Drive may briefly see it.
- **Security:** the API only answers on loopback, checks the Host header, and needs a per-run secret
  cookie obtained from the launch URL, so other websites can't drive it.
- Not ported: the WKWebView self-test (`e2e/`).

## Develop

```sh
make test                                  # web (vitest) + Go
EXCALIWEB_ROOT=/tmp/diagrams go run . -web web/dist   # serve the UI from disk
```
