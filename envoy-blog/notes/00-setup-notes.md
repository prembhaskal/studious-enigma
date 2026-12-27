# Post 0 notes: set up Envoy source navigation

Running log of what was actually done, so post 0 can be written from facts. Update as we go.

## 1. Pick and pin a version
- Chose the latest patch of the latest major: `v1.40.2` (commit `b2d89e0ae53916f28770771fbdd49c5c99c5c5a2`, 2026-10-27).
  Envoy cuts a major every quarter, so the next (1.41) is due around January 2027.
- Recorded in `envoy-blog/ENVOY_VERSION`; code links are permalinks to that SHA.

## 2. Keep a separate reading copy (git worktree)
```
cd ~/code/github.com/envoyproxy/envoy
git worktree add --detach ../envoy-v1.40.2 v1.40.2
```
- Main checkout stays on `main` for other work; the worktree is the frozen copy we read and index.
- Undo: `git worktree remove ../envoy-v1.40.2`.

## 3. Compilation database: what it is and why
- Editors (via clangd) need the exact compiler flags per file: include paths, defines, `-std=c++20`.
  `compile_commands.json` lists those. Envoy builds with Bazel, so flags come from Bazel, not CMake.
- Envoy ships `tools/gen_compilation_database.py`. It runs `bazel build` with an aspect
  (`@bazel-compdb//:aspects.bzl`) and output groups `compdb_files,header_files`. It does not link
  the whole binary, but it does fetch external dependencies and generate protobuf C++ sources and
  headers, which is the slow part.
- Envoy's own docs recommend a devcontainer. An old `compile_commands.json` in the main checkout
  came from that route and is unusable on the host: it points at `/build/...` and `/opt/llvm/bin/clang-18`.
- We build natively on macOS instead (arm64, Xcode 16.2, Bazel 8.8.1 via bazelisk, `--config=macos`).
- Scope: `//source/...` and `//contrib/golang/...` only. Skipping `//test/...` and the rest of
  `//contrib/...` keeps the build smaller; the blog is about the product code and the Go filter.

## 4. Snag: Bazel fails with a TLS error (corporate proxy)
Symptom, on the very first `bazel info`:
```
Error accessing registry https://raw.githubusercontent.com/envoyproxy/bazel-registry/...
TLS error: (certificate_unknown) PKIX path building failed ... unable to find valid certification path
```
Cause: the network does TLS inspection (the certificate for `raw.githubusercontent.com` is issued by
"Zscaler Intermediate Root CA"). curl and Node trust it through `SSL_CERT_FILE` / `NODE_EXTRA_CA_CERTS`,
but Bazel runs in its own bundled JDK, which only trusts the standard public CAs.

Fix (trust the proxy CA, do not disable verification):
1. Copy the JDK's default `cacerts` that Bazel ships (`$(bazel info install_base)/embedded_tools/jdk/lib/security/cacerts`).
2. Import only the Zscaler root from the system bundle with that JDK's `keytool`.
3. Point Bazel at it in a local, git-ignored `user.bazelrc` in the worktree:
```
startup --host_jvm_args=-Djavax.net.ssl.trustStore=<path>/cacerts
startup --host_jvm_args=-Djavax.net.ssl.trustStorePassword=changeit
```
Result: module resolution works. (Bazel warns the flag appears twice; harmless.)
The truststore lives outside the repo at `~/.config/envoy-bazel/cacerts`.

## 4b. Snag: first run fails in the compdb aspect on macOS
First attempt (no extra features) analyzed ~2700 targets in ~6 minutes, then no `compile_commands.json`
was written. Errors, repeated per target:
```
aspect on cc_library rule @@abseil-cpp+//absl/base:config:
Error in get_memory_inefficient_command_line: Invalid toolchain configuration:
Cannot find variable named 'module_name'.
```
Cause: apple_support's Apple toolchain defines a `layering_check` feature whose flags use
`-fmodule-name=%{module_name}` (`apple_support+/crosstool/cc_toolchain_config.bzl`). The compdb aspect
asks Bazel for the command line but does not supply that variable. On Linux, Envoy uses a different
toolchain, so the script works there unchanged.
Fix: add `--features=-layering_check` (a build-correctness check we don't need to index code).

## 5. Generate the database
```
cd ~/code/github.com/envoyproxy/envoy-v1.40.2
BAZEL_BUILD_OPTION_LIST="--config=macos --keep_going --features=-layering_check" \
  python3 tools/gen_compilation_database.py //source/... //contrib/golang/...
```
Output: `compile_commands.json` in the worktree root (git-ignored by Envoy).

Result (second run): about 2.5 minutes once dependencies were cached (first run ~6 minutes including
the downloads), 1587 entries (1438 under `source/`, 29 under `contrib/`, 119 under `test/`), 23 MB.
Bazel's cache is ~9 GB at `/private/var/tmp/_bazel_pbhaskal`. Remove with `bazel clean --expunge`.

Things to know about the database:
- The script leaves out headers. clangd infers a header's flags from a nearby `.cc`, so headers
  like `filter_manager.h` still work.
- Entries use `directory` = the Bazel execroot and paths relative to it; the execroot symlinks back
  to the worktree, and clangd matched worktree files to those entries without extra config.
- Generated files (protobuf `.pb.h`) live under `bazel-out/`, so keep that Bazel cache around.
  Regenerate after changing protos or BUILD files.

Check with clangd itself, no editor needed:
```
clangd --check=source/common/listener_manager/active_tcp_listener.cc --compile-commands-dir=.
```
Built a ~80 MB preamble in 2.5 s with no missing includes. The "2 errors" it prints are
refactoring-tweak probes (`ExtractFunction`), not code problems.

## 6. Wire up the editor: VS Code + clangd
- A workspace file outside the repo keeps the worktree clean:
  `~/code/github.com/envoyproxy/envoy-v1.40.2.code-workspace`. Open it with `code <that file>`.
- Settings in it: clangd pointed at the worktree's `compile_commands.json`, `--background-index`
  (builds a cross-file index in the background; first run uses CPU for a while),
  `--header-insertion=never`, and the Bazel `bazel-*` symlinks hidden from search and the file
  watcher so VS Code does not wander into the 9 GB cache.
- Envoy's docs recommend `vscode-clangd` and disabling Microsoft C/C++ IntelliSense; the
  workspace sets `C_Cpp.intelliSenseEngine` to `disabled` for that.
- `vscode-clangd` is already installed on this machine.
- Smoke test once indexing settles: go-to-definition from `ActiveTcpListener::onAccept` into
  `ConnectionBalancer::pickTargetHandler`; find-references on `FilterManager::decodeHeaders`.
- Check: go-to-definition from `ActiveTcpListener::onAccept` into `ConnectionBalancer::pickTargetHandler`, and find-references on `FilterManager::decodeHeaders`.

## 7. Keeping it working: what we found on this machine (checked 2026-12-27)
Question: can the database go stale weeks later, and what do I redo? Findings below are specific to
this laptop (macOS, Apple Silicon, Xcode 16.2, Bazel 8.8.1) and these paths.

### What the database points at
- Worktree: `~/code/github.com/envoyproxy/envoy-v1.40.2` (the only worktree the blog reads).
- `compile_commands.json` there: 1587 entries, 23 MB, entries have `file`, `directory`, `command`
  (one string, ~15 KB for `active_tcp_listener.cc`, 162 `-I`/`-isystem`/`-iquote` paths).
- Every entry has the same `directory`:
  `/private/var/tmp/_bazel_pbhaskal/b6121da8dd108ff67a77c443b72a080d/execroot/_main`
  and the include paths (`external/abseil-cpp+`, ..., `bazel-out/.../*.pb.h`) and even the compiler
  (`bazel-out/darwin_arm64-opt-exec-ST-d57f47055a04/bin/external/apple_support+/crosstool/wrapped_clang`)
  are relative to it. The command also keeps unresolved `__BAZEL_XCODE_SDKROOT__`,
  `__BAZEL_XCODE_DEVELOPER_DIR__` and `__BAZEL_EXECUTION_ROOT__` placeholders; clangd copes today.
- Bazel output base is `/private/var/tmp/_bazel_pbhaskal/b6121da8...` (7.5 GB), plus `cache` (1.3 GB) and
  `install` (183 MB) beside it. The `bazel-*` symlinks in the worktree point into it.

### clangd check run (works)
`clangd --check=source/common/listener_manager/active_tcp_listener.cc --compile-commands-dir=.`
from the worktree: Apple clangd 16.0.0 (`/usr/bin/clangd` forwards to
`/Applications/Xcode_16.2.app/.../XcodeDefault.xctoolchain/usr/bin/clangd`), loaded the database,
built an ~82 MB preamble in 2.72 s, ~4.4 s total, "All checks completed, 2 errors" (the two
`ExtractFunction` tweak probes, not code problems).

### Will a reboot or macOS cleanup delete it?
- Checked: `/usr/libexec/tmp_cleaner` (launchd job `com.apple.tmp_cleaner`, daily at midnight) only
  cleans `/tmp` with a 3-day rule. It does not touch `/private/var/tmp`.
- Evidence: `/private/var/tmp` still holds `sh-thd-*` files last modified 2026-11-23, 34 days old.
- Not tested: a real reboot. Last boot was 2026-12-25 20:06, the Bazel output base was created
  2026-12-26, so it has not been through one yet. macOS upgrades and "free up disk space" tools
  are also untested.
- Escape hatch if it ever bites: `startup --output_user_root=$HOME/.cache/bazel` in `user.bazelrc`
  (changes the output base, so regenerate once).

### Staleness evidence already on disk
- `~/code/github.com/envoyproxy/envoy/compile_commands.json` (main checkout, dated 2025-04-13,
  2967 entries) points at `/build/bazel_root/base-envoy-compdb/execroot/envoy`, a devcontainer path.
  The directory does not exist here and all 65 include dirs in its first entry are missing. That is
  the "database from a devcontainer" failure, and it is the likely shape of the breakage seen before.

### What survives a regeneration (checked present)
| Piece | Location | Survives? |
|---|---|---|
| Proxy-trusting truststore | `~/.config/envoy-bazel/cacerts` | yes, outside repo and Bazel cache |
| Truststore flags | `~/code/github.com/envoyproxy/envoy-v1.40.2/user.bazelrc` (git-ignored) | yes, unless the worktree is recreated |
| `--features=-layering_check` | part of the command line, not state | yes |
| Bazel version | `.bazelversion` = 8.8.1 (bazelisk) | yes |
| clangd and VS Code settings | `~/code/github.com/envoyproxy/envoy-v1.40.2.code-workspace` | yes |

### Refresh recipe (what to run when navigation breaks)
1. Is it stale? From the worktree, the database's `directory` must exist:
   `ls /private/var/tmp/_bazel_pbhaskal/b6121da8dd108ff67a77c443b72a080d/execroot/_main`
   (the hash changes if the worktree moves or after `--expunge`; read it from the database).
2. Regenerate:
```
cd ~/code/github.com/envoyproxy/envoy-v1.40.2
BAZEL_BUILD_OPTION_LIST="--config=macos --keep_going --features=-layering_check" \
  python3 tools/gen_compilation_database.py //source/... //contrib/golang/...
```
3. Verify: the `clangd --check` command above.
4. VS Code: command palette, "clangd: Restart language server".
- New worktree: copy `user.bazelrc` over first, or the TLS error returns.
- Zscaler rotates its root: re-import it into `~/.config/envoy-bazel/cacerts` with the keytool from
  Bazel's bundled JDK (step 4 above).
- Open item: a `refresh-compdb.sh` wrapping steps 1-3 is not written yet.
