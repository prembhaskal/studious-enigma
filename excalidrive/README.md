# Excalidrive

A small personal macOS app that wraps [Excalidraw](https://github.com/excalidraw/excalidraw)
to browse, open and save `.excalidraw` files right inside the local **Google Drive for desktop**
folder. Drive itself does the syncing, so there's no OAuth and no Drive API.

## Use

```sh
make install                      # builds the app, links `excalidrive` into ~/.local/bin

excalidrive                       # configured ROOT (see below), else last folder, else Drive's My Drive
excalidrive ~/path/to/folder      # browse a folder
excalidrive arch/flow.excalidraw  # open a diagram (creates an empty one if it doesn't exist)
excalidrive --rebuild             # rebuild after pulling changes
```

- **Sidebar:** recent diagrams, plus folders and `.excalidraw` files in the current folder.
  Use the filter box to narrow the list. **Change…** (⌘O) picks another root folder.
- **⌘N** new diagram · **⌘S** save · **⇧⌘S** save a copy · **⌘B** toggle sidebar.
- **Export PNG** writes `<name>.png` next to the diagram, at 2× scale with the scene embedded.
  In Google Docs, use *Insert › Image › Drive* to add it. You can also drop the PNG back into
  Excalidraw to edit it. Check **PNG on save** to refresh the PNG on every save.
- The Excalidraw library is stored in `~/Library/Application Support/Excalidrive/`.

## Configure the folder

Put the startup folder in `~/.config/excalidrive/config`, which lives outside the repo
(see `config.example`):

```sh
mkdir -p ~/.config/excalidrive
echo 'ROOT=~/Google Drive/My Drive/excalidraw' > ~/.config/excalidrive/config
```

Startup order: `ROOT` from the config → the last folder picked with **Change…** →
the auto-detected `GoogleDrive-*/My Drive`. **Change…** and `excalidrive <folder>` still
switch folders while the app runs, but the configured `ROOT` applies again on the next launch.

## How saving avoids corrupting synced files

All file access is native (Swift). The web UI never touches the disk directly.
`macos/Sources/ExcalidriveCore/FileStore.swift` handles saves like this:

1. Refuse anything that doesn't parse as an Excalidraw scene.
2. **Conflict check:** if the file's sha256 differs from the version you opened (for example,
   Drive synced an edit from another machine), the app asks whether to save your version as a
   `name (conflict <time>).excalidraw` copy or overwrite the file.
   When the window regains focus, a changed file is reloaded automatically if you have no
   unsaved edits.
3. **Data-loss guard:** if a save would empty a non-empty diagram, or drop image data that
   exists on disk, the app asks for confirmation first.
4. **Backup:** before the file is replaced, the previous version is copied to
   `~/Library/Application Support/Excalidrive/backups/<path>/`, outside the synced folder.
   The last 20 versions are kept per file.
5. **Atomic write:** new bytes go to a temp file and are fsynced. The temp file is then
   swapped in with `FileManager.replaceItemAt` inside an `NSFileCoordinator` write, so Drive
   never sees a partial file.
6. The file is read back and compared with what was written.

Embedded images live in the scene's `files` map, and the app round-trips them unchanged.
`customData` and other element fields are preserved too. A test covers both.

## Layout

```
bin/excalidrive      CLI launcher (`open -a` the bundle; builds it on first run)
scripts/build.sh     web build + swift build + assemble/ad-hoc-sign build/Excalidrive.app
scripts/e2e.sh       runs e2e/flow.js inside the real app against a temp folder
web/                 Vite + React UI around @excalidraw/excalidraw (fonts bundled, works offline)
macos/               SwiftPM: ExcalidriveCore (file rules, unit-tested) + Excalidrive (AppKit/WKWebView shell)
```

The UI is served from the app bundle through a custom `excalidrive://` URL scheme. JS calls
native code through `window.webkit.messageHandlers.native` (see `web/src/native.ts` and
`macos/Sources/Excalidrive/Bridge.swift`).

## Develop

```sh
make test     # vitest (paths, scene round-trip) + XCTest (FileStore)
make e2e      # opens the app for a few seconds and drives open/edit/save/conflict/export
```

Set `EXCALIDRIVE_DEBUG=1` when running the binary directly
(`build/Excalidrive.app/Contents/MacOS/Excalidrive`) to forward the web console to stderr.
The web view can also be inspected from Safari's Develop menu.

Requirements: macOS 13 or later, Xcode command-line tools (Swift 5.10+), and Node 20.
