---
layout: post
title: "Setting up Envoy source navigation"
date: 2026-12-27
---

Envoy is a large C++ code base, and reading it with plain text search gets old fast. This post gets you to the point where, in VS Code, you can jump from a call to its definition and list every caller of a function, across `source/` and the Go filter in `contrib/golang`. Every later post assumes this works.

## Where this fits
This is the base post. It has no earlier posts to link to. The rest of the series follows a connection from process start to bytes leaving the proxy, and each post points at code you can open and follow with the setup below.

## 1. Get the source
Clone Envoy from upstream:

```
git clone https://github.com/envoyproxy/envoy.git
cd envoy
git checkout v1.40.2
```

The code links in this blog point at the `v1.40.2` tag, so checking it out keeps your line numbers the same as mine. You can use any other release, but expect the line numbers to drift.

## 2. Generate the compilation database

### What it is and why you need it
An editor that understands C++ (here, clangd) has to parse each file the way the compiler would. That needs the exact flags for every file: include paths, `-D` defines, and the language standard (`-std=c++20`). Without them, clangd cannot find `#include`s and most of the code shows up as errors, so go-to-definition does not work.

Those flags are collected in a file called `compile_commands.json`, the *compilation database*. It has one entry per source file, with the directory and the full compiler command line. Envoy builds with Bazel, not CMake, so the flags have to come from Bazel.

### It is not a build
Generating the database does not build Envoy, and nothing gets linked. Bazel is only asked to work out the compiler command for each file. It still fetches external dependencies and generates the protobuf C++ sources and headers, because the code includes them. That is the slow part. Expect about 6 minutes the first time, with downloads, and about 2.5 minutes after the dependencies are cached. The Bazel cache grows to roughly 9 GB.

### What we ran on macOS
Envoy ships a script for this, `tools/gen_compilation_database.py`. It runs `bazel build` with an aspect that records the compile commands. We built natively on an Apple Silicon Mac with Xcode 16.2 and Bazel 8.8.1, installed through bazelisk.

```
BAZEL_BUILD_OPTION_LIST="--config=macos --keep_going --features=-layering_check" \
  python3 tools/gen_compilation_database.py //source/... //contrib/golang/...
```

- `--config=macos` selects Envoy's macOS settings from its `.bazelrc`.
- `//source/... //contrib/golang/...` limits the scope to the product code and the Go filter. Skipping `//test/...` and the rest of `contrib/` keeps the run smaller.
- `--keep_going` carries on past a target that fails, so one bad target does not stop the whole database.
- `--features=-layering_check` is needed on macOS. Without it the run analyzes thousands of targets and then writes no database. The error repeats once per target:

  ```
  Error in get_memory_inefficient_command_line: Invalid toolchain configuration:
  Cannot find variable named 'module_name'.
  ```

  The Apple toolchain (apple_support) has a `layering_check` feature whose flags use `-fmodule-name=%{module_name}`. The compilation database aspect does not supply that variable. Layering check only verifies dependency hygiene in real builds, so turning it off does not affect code navigation.

The result is `compile_commands.json` in the repo root (Envoy git-ignores it). Ours had about 1,600 entries and was 23 MB.

### The clang pieces macOS needs
You need Xcode, not just the Command Line Tools, because Bazel's Apple toolchain uses the Xcode SDK and compiler.

- Install Xcode and select it: `sudo xcode-select -s /Applications/Xcode.app/Contents/Developer`. Accept the license with `sudo xcodebuild -license accept`.
- clangd comes with it. `/usr/bin/clangd` forwards to the copy inside Xcode, which was Apple clangd 16 for us. A separate LLVM install is not required.
- Python 3 runs the generation script.

### On Linux or WSL
The command differs. Envoy's own flow there runs `ci/do_ci.sh refresh_compdb`, which uses Envoy's LLVM toolchain, so the macOS-only flags above are not needed. Envoy's docs recommend a devcontainer, and the place to start is [`tools/vscode/README.md`](https://github.com/envoyproxy/envoy/blob/{{ site.envoy.commit }}/tools/vscode/README.md) in the repo, plus `ci/do_ci.sh` and `tools/gen_compilation_database.py` themselves. A database generated inside a devcontainer points at `/build/...` and a container-only clang, so it cannot be used from the host. Either open the editor inside the container, or generate the database on the machine where you read the code.

### Check it without an editor
clangd can test one file on its own:

```
clangd --check=source/common/listener_manager/active_tcp_listener.cc --compile-commands-dir=.
```

It should build its preamble with no missing includes. The two "errors" it prints at the end are refactoring-tweak probes, not problems in the code.

Two properties of the database are worth knowing:

- Headers are not listed. clangd infers a header's flags from a nearby `.cc` file, so `filter_manager.h` and the like still work.
- Generated files such as protobuf `.pb.h` headers live under `bazel-out/`. Keep the Bazel cache around, and regenerate the database after changing protos or `BUILD` files.

## 3. Set up VS Code

**Install:** [clangd](https://marketplace.visualstudio.com/items?itemName=llvm-vs-code-extensions.vscode-clangd) (`llvm-vs-code-extensions.vscode-clangd`). Envoy's own docs (`tools/vscode/README.md`) recommend it.

**Remove or disable:** Microsoft's C/C++ extension (`ms-vscode.cpptools`), or at least its IntelliSense engine. It runs its own parser next to clangd, and the two give conflicting results. Setting `"C_Cpp.intelliSenseEngine": "disabled"` is enough if you want to keep the extension for debugging.

Settings that help (in your workspace or `settings.json`):

```json
{
  "clangd.arguments": [
    "--compile-commands-dir=${workspaceFolder}",
    "--background-index",
    "--header-insertion=never",
    "--limit-results=500"
  ],
  "C_Cpp.intelliSenseEngine": "disabled",
  "files.watcherExclude": { "**/bazel-*/**": true },
  "search.exclude": { "**/bazel-*": true, "**/compile_commands.json": true },
  "files.exclude": { "**/bazel-*": true }
}
```

- `--compile-commands-dir` points clangd at the database.
- `--background-index` builds a cross-file index in the background. It uses a lot of CPU on the first run, and find-references is only complete once it finishes.
- `--header-insertion=never` stops clangd from adding `#include` lines when you accept a completion.
- The `bazel-*` excludes stop VS Code from searching and watching the Bazel symlinks, which lead into the multi-gigabyte cache.

**Smoke test** once indexing settles:

- Go to definition from `ActiveTcpListener::onAccept` into `ConnectionBalancer::pickTargetHandler`. See {% include src.html path="source/common/listener_manager/active_tcp_listener.cc" %}.
- Find references on `FilterManager::decodeHeaders`.

## Gotchas

### Bazel fails with a TLS error behind a corporate proxy
If your network inspects TLS (we hit this with Zscaler), the first Bazel command fails while fetching the module registry:

```
Error accessing registry https://raw.githubusercontent.com/envoyproxy/bazel-registry/...
TLS error: (certificate_unknown) PKIX path building failed ... unable to find valid certification path
```

The proxy re-signs HTTPS traffic with its own root CA. `curl` and Node trust it, because your machine, or variables like `SSL_CERT_FILE` and `NODE_EXTRA_CA_CERTS`, include that root. Bazel runs in its own bundled JDK, which only trusts the public CAs and knows nothing about the proxy.

Fix it by trusting the proxy's root, not by disabling verification:

1. Export the proxy root certificate as PEM, from Keychain Access or from your system CA bundle, to `zscaler-root.pem`.
2. Copy the default truststore out of Bazel's bundled JDK, and import the root into the copy using that JDK's own `keytool`:

   ```
   mkdir -p ~/.config/envoy-bazel
   JDK=$(dirname "$(dirname "$(find /private/var/tmp/_bazel_$USER/install -name keytool | head -1)")")
   cp "$JDK/lib/security/cacerts" ~/.config/envoy-bazel/cacerts
   chmod u+w ~/.config/envoy-bazel/cacerts
   "$JDK/bin/keytool" -importcert -noprompt -alias proxy-root \
     -file zscaler-root.pem -keystore ~/.config/envoy-bazel/cacerts -storepass changeit
   ```

3. Point Bazel at the new truststore in `user.bazelrc` in the Envoy checkout. Envoy git-ignores this file:

   ```
   startup --host_jvm_args=-Djavax.net.ssl.trustStore=/Users/<you>/.config/envoy-bazel/cacerts
   startup --host_jvm_args=-Djavax.net.ssl.trustStorePassword=changeit
   ```

   Replace `/Users/<you>` with your own home directory. Bazel does not expand `~` here.

Bazel may warn that the flag appears twice. That is harmless. Keep the truststore outside the repo.

### Other things that bit us
- **No database after a long run.** That is the `module_name` error above, so add `--features=-layering_check`.
- **A stale database.** After changing protos or `BUILD` files, rerun the script. After `bazel clean`, `.pb.h` files disappear and clangd reports missing includes until you regenerate. See "When navigation stops working" below.
- **A database from a devcontainer.** Its `/build/...` paths do not exist on the host, so clangd finds no include paths. Generate it where you read the code.

## When navigation stops working
It can, weeks after everything worked. The cause is almost always the same, and the fix is cheap if you know it.

### Why it happens
The database does not contain the code's dependencies, only pointers to them. Every entry has a `directory` field, which is Bazel's execution root, and the include paths, the generated `.pb.h` headers and the external dependencies are all relative to it. The database is only valid while that Bazel output tree still matches what it was when you generated the database.

Typical ways that stops being true:

- **`bazel clean`:** the generated headers disappear. `bazel clean --expunge` or deleting Bazel's output directory removes the whole tree.
- **Moving or renaming the checkout:** Bazel keys its output directory on the workspace path, so you get a new one and the old database points at the old one.
- **Switching tags or pulling:** new files are not in the database, and dependency and generated-header paths can change.
- **Upgrading Bazel, Xcode or the toolchain:** the paths in the database no longer match what Bazel would produce today.
- **Using a database from somewhere else:** one generated in a devcontainer or on another machine points at paths that do not exist here.

A reboot alone should not do it. Bazel's default output location is a per-user directory, and the usual OS temp cleaners do not target it. If you want to be sure, you can move it somewhere you control with `--output_user_root` in `user.bazelrc`, at the cost of regenerating once.

### How to tell
The symptoms are red squiggles on `#include` lines, go-to-definition that does nothing, and missing `.pb.h` files. Two checks confirm it:

1. Take the `directory` value from any entry in `compile_commands.json` and see whether that directory still exists. If it does not, the database is stale.
2. Run the `clangd --check` command from step 2. Missing includes in its output mean the same thing.

### How to fix it
Rerun the generation command from step 2, then restart the clangd server in VS Code (command palette: "clangd: Restart language server"). That is all the database needs.

What you set up once should still be in place, because none of it lives in the Bazel output tree: the clangd and VS Code settings, and the truststore and `user.bazelrc` from the proxy gotcha. Two cases need a little more:

- **A new checkout or worktree:** copy `user.bazelrc` into it, or the TLS error returns.
- **A rotated proxy root certificate:** import the new root into the truststore again.

If you regenerate often, put the command, the `user.bazelrc` copy and the `clangd --check` in a small script so you do not have to remember them.

## What changed recently
Envoy cuts a new major release every quarter, so file layout and line numbers move. If a step here fails on a newer tag, start with `tools/vscode/README.md` and `tools/gen_compilation_database.py` in that tag, and compare with `v1.40.2`, the tag this post used.

## Next
Post 1 is the big picture: the process model, a map of the repo, and one request's journey through Envoy. It is also the index to the rest of the series.
