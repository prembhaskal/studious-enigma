# How Envoy Works: topic outline (DRAFT, pinned to Envoy v1.40.2)

Spine: the life of a connection, from process start to bytes leaving the proxy.
Each post is one node in the mind-map; post 1 is also the index.

## Post 0 (base post): Setting up Envoy source navigation
Pin a release tag, use a git worktree so the reading copy never moves, generate a compilation
database (`compile_commands.json`) with Bazel, and wire it to clangd so go-to-definition and
find-references work across `source/` and `contrib/golang`. Includes the real snags hit along the
way (see `notes/00-setup-notes.md`). Reference post: later posts assume you can jump around the code.

## A. Foundations: threads and events
1. Big picture: process model, repo map, one request's journey
2. Startup and bootstrap (`server/server.cc`, init manager)
3. Dispatcher and event loop (`common/event/dispatcher_impl.cc`)
4. Threading model: main vs workers, thread-local slots (`server/worker_impl.cc`, `common/thread_local`)

## B. L4: connections
5. Listeners: LDS, sockets, SO_REUSEPORT, connection balancing (`common/listener_manager`)
6. Accept path: `ActiveTcpListener`, listener filters, filter chain matching
7. `ConnectionImpl`: read/write paths, buffers, watermarks (`common/network`, `common/buffer`)
8. Network filter chain and `tcp_proxy` (`common/tcp_proxy`)
9. Transport sockets and TLS (`common/tls`)

## C. HTTP
10. HTTP Connection Manager: `ConnectionManagerImpl`, `ActiveStream`
11. Codecs: HTTP/1 (Balsa), HTTP/2 (nghttp2), HTTP/3 (QUIC)
12. HTTP filter manager: decode/encode iteration, buffering, local replies
13. Routing: route config, RDS, virtual hosts, matching
14. Router filter: retries, timeouts, shadowing
15. Upstream side: cluster manager, connection pools, H3 pool grid
16. Load balancing, health checking, outlier detection
17. Flow control and backpressure, end to end (cross-cutting)

## D. Control plane and lifecycle
18. xDS: gRPC mux, SotW vs delta, ADS, warming
19. Hot restart and draining

## E. Cross-cutting and extensions
20. Stats: symbol table, thread-local store, flushing
21. Access logs, `StreamInfo`, tracing
22. Extension system: factory registry, typed config, build-time selection
23. Native C++ HTTP filters: anatomy of a filter, case studies `ext_authz`, `ext_proc`
24. Wasm filters: proxy-wasm ABI, VM runtimes, plugin/context lifecycle, Rust SDK (`extensions/common/wasm`, `extensions/filters/http/wasm`)
25. Go extension filters: cgo bridge, goroutines vs worker threads, async processing and state machine (`contrib/golang/filters/http/source`: `golang_filter.cc`, `processor_state.cc`, `cgo.cc`, `go/`)
26. Dynamic modules: shared-library ABI, Rust/Go/C SDKs (`extensions/dynamic_modules`, `extensions/filters/http/dynamic_modules`)
27. Capstone: choosing between C++, Wasm, Go, and dynamic modules (performance, isolation, safety, upgrade story, build/deploy)
28. Overload manager, watchdog, admin interface

Note: the Go extension lives under `contrib/`, not `source/extensions`. Posts 23-27 are where hands-on experience (Go filters, Wasm/Rust, some C++) can anchor the writing.

Optional "what's new in 1.40" posts: reverse tunnels, AI/agent protocol filters.
