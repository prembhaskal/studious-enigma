# Post 1 research notes: big picture, one request's journey

Pinned to Envoy v1.40.2 (`b2d89e0ae5`). Paths are under `source/`. Line numbers are at that commit.
Base: https://github.com/envoyproxy/envoy/blob/b2d89e0ae53916f28770771fbdd49c5c99c5c5a2/source/

Status key: [read] = I read the surrounding code; [grep] = located by grep only, read the body before
making claims about behavior.

## The journey, in order

### 1. Process start (main thread)
- `main()` -> `MainCommon::main` — `exe/main.cc:16-24` [read]
- `MainCommonBase::run()` switches on mode (Serve / Validate / InitOnly); Serve calls `runServer()` — `exe/main_common.cc:80-90` [read]
- `InstanceBase::run()` builds a `RunHelper`, whose callback runs `startWorkers()` once init completes, then runs the **main dispatcher loop** (`dispatcher_->run(Block)`) — `server/server.cc:1087-1106` [read]
- Main thread owns: xDS, cluster manager, listener manager, admin, stats flush. It does not serve traffic.

### 2. Workers start
- `InstanceBase::startWorkers()` -> `listener_manager_->startWorkers(...)`; on completion notes "ready to take traffic" and tells a hot-restart parent to drain — `server/server.cc:966-983` [read]
- `WorkerImpl::threadRoutine` — each worker thread runs its own dispatcher event loop — `server/worker_impl.cc:171-182` [read]
- Takeaway for the post: N worker threads, one dispatcher each, no shared event loop. (Detail goes in post 3 and 4.)

### 3. Accept and balance (worker thread)
- `ActiveTcpListener::onAccept` — checks listener connection limit, then `onAcceptWorker` — `common/listener_manager/active_tcp_listener.cc:80-91` [read]
- `onAcceptWorker` — optionally asks `connection_balancer_.pickTargetHandler(*this)`; if another worker is picked, posts the socket to it — `active_tcp_listener.cc:109-134` [read]
- Balancers: `ExactConnectionBalancerImpl` (`common/network/connection_balancer_impl.cc:22`) vs `NopConnectionBalancerImpl` (`.h:51`) [grep]
- Then an `ActiveTcpSocket` runs listener filters (tls_inspector, proxy_protocol...) — `continueFilterChain` `common/listener_manager/active_tcp_socket.cc:137`, `newConnection` `:234` [grep]
- Server connection is created via `dispatcher().createServerConnection` — `common/listener_manager/active_stream_listener_base.cc:46` [grep]

### 4. Connection I/O (worker thread)
- `ConnectionImpl::onFileEvent` `common/network/connection_impl.cc:712` -> `onReadReady` `:758` -> `onRead` `:440` -> network filter manager [grep]
- `ConnectionImpl::initializeReadFilters` `:141`; network `FilterManagerImpl::initializeReadFilters` `common/network/filter_manager_impl.cc:41` [grep]
- Write path: `ConnectionImpl::write` `:583/:587`, `onWriteReady` `:859` [grep]

### 5. HTTP Connection Manager (a network filter)
- `ConnectionManagerImpl::onData` `common/http/conn_manager_impl.cc:604`; lazily `createCodec` `:583`; `codec_->dispatch(data)` `:635` [grep]
- Codec calls back `newStream` `:499` -> creates `ActiveStream` (ctor `:1075`) [grep]
- `ActiveStream::decodeHeaders` `:1557`; resolves route via `refreshCachedRoute` `:1766`; hands to filters with `filter_manager_.decodeHeaders` `:1813` [grep]
- HCM is registered as a network filter: `LEGACY_REGISTER_FACTORY(HttpConnectionManagerFilterConfigFactory, ...)` — `extensions/filters/network/http_connection_manager/config.cc:347` [grep]

### 6. HTTP filter chain, ending at the router
- `FilterManager::decodeHeaders` `common/http/filter_manager.cc:614`, iteration helper `commonDecodePrefix` `:623/:735` [grep]
- Router is just the last HTTP filter: `LEGACY_REGISTER_FACTORY(RouterFilterConfig, ...)` — `extensions/filters/http/router/config.cc:46` [grep]
- `Router::Filter::decodeHeaders` `common/router/router.cc:491`; `createConnPool` `:1007`; `UpstreamRequest::acceptHeadersFromRouter` `common/router/upstream_request.cc:415` [grep]
- Response comes back via `Filter::onUpstreamHeaders` `router.cc:1915`; retries `doRetry` `:2435`; resets `onUpstreamReset` `:1692` [grep]

### 7. Contrast: the L4-only path
- `tcp_proxy` is registered as a network filter instead of HCM — `extensions/filters/network/tcp_proxy/config.cc:30`; core in `common/tcp_proxy/tcp_proxy.cc` [grep]
- Good for the post: same listener/connection machinery, different network filter.

## Repo map (verified to exist at the tag)
- `source/exe` entrypoint · `source/server` process, workers, hot restart, drain, overload, admin
- `source/common/{event,thread_local,network,listener_manager,http,router,upstream,conn_pool,config,stats,tcp_proxy,tls,quic}` core
- `source/extensions/filters/{listener,network,http}` the pluggable filters (roughly 70 HTTP filter directories at this tag)
- `api/` xDS protobufs · `docs/` Envoy's own docs · `test/` · `changelogs/`

## To verify before writing prose (not yet read in depth)
- Exactly where each worker gets its own listening socket / SO_REUSEPORT behavior (post 5).
- How filter chain matching picks a chain in `ActiveTcpSocket::newConnection` (post 6).
- Whether `ConnectionManagerImpl` still creates the codec lazily for all protocol types (check `:604-635`).
- Whether Router is "just a filter" in every config path (e.g. upstream HTTP filters, `upstream_codec_filter.cc`).
- What changed vs. older versions that older blog posts online may describe (e.g. listener manager lives in `common/listener_manager`; HTTP/1 has both `balsa_parser.cc` and `legacy_parser_impl.cc`, so check which is the default).
