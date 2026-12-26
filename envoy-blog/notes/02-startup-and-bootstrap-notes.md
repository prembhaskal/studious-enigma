# Post 2 research notes: startup and bootstrap

Pinned to Envoy v1.40.2 (`b2d89e0ae5`). Paths are under `source/` unless they start with another top-level dir. Line numbers are at that commit.
Base: https://github.com/envoyproxy/envoy/blob/b2d89e0ae53916f28770771fbdd49c5c99c5c5a2/source/

Status key: [read] = I read the function body; [grep] = located by grep only, read the body before making claims about behavior.

## Startup sequence, in order (Serve mode)

### 1. `main()` to a constructed `Instance` (all on the main thread)
1. `main()` -> `MainCommon::main(argc, argv)` — `exe/main.cc:16` [read]
2. `MainCommon::main` makes a `Thread::MainThread` marker, then `std::make_unique<MainCommon>(argc, argv)` inside try/catch — `exe/main_common.cc:158-192` [read]. `NoServingException` (from `--help`/`--version`/`--hot-restart-version`) returns `EXIT_SUCCESS`; `MalformedArgvException` and `EnvoyException` return `EXIT_FAILURE` — `main_common.cc:178-187` [read]
3. `MainCommon` member init builds `OptionsImpl` first (TCLAP parse), then `MainCommonBase` — `main_common.cc:141-146` [read]
4. `OptionsImpl` ctor: TCLAP `CmdLine` at `server/options_impl.cc:70`; flags such as `-c/--config-path` `:95`, `--config-yaml` `:97-99`, `--mode` `:171`; `--help`/parse exit becomes `NoServingException` `:220`; mode string -> `Server::Mode::{Serve,Validate,InitOnly}` `:250-257`; `--concurrency` default from `OptionsImplPlatform::getCpuCount()` `:289`, else `max(1, value)` `:295` [read]
5. `StrippedMainBase` ctor (via `MainCommonBase`): disable extensions, optional core dump; for Serve/InitOnly it builds the **hot restarter**, `ThreadLocal::InstanceImpl` and `ThreadLocalStoreImpl` (stats) — `exe/stripped_main_base.cc:44-75` [read]. The root init manager is a member default-constructed as `Init::ManagerImpl("Server")` — `exe/stripped_main_base.h:91` [read]
6. `MainCommonBase` ctor: out-of-memory handler, logging `Logger::Context`, then `init(...)` — `main_common.cc:53-78` [read]
7. `StrippedMainBase::init` calls the `createFunction()` lambda — `stripped_main_base.cc:77-96`, lambda at `main_common.cc:34-50` [read]. The lambda does: `getLocalAddress` -> `new Server::InstanceImpl(...)` (constructor) -> `server->initialize(local_address, component_factory)`. **The whole of `InstanceBase::initialize` runs inside the `MainCommon` constructor, before `run()`**.
8. Back in `main`: `main_common->run()` -> `MainCommonBase::run()` switches on mode: Serve -> `runServer()` -> `server_->run()`; Validate -> `Server::validateConfig`; InitOnly -> returns true — `main_common.cc:80-106`, `exe/stripped_main_base.h:63-66` [read]

### 2. `InstanceBase` constructor (`server/server.cc:79-110`) [read]
Builds, in the init list: `Api::Impl` (`api_`), **main dispatcher** `api_->allocateDispatcher("main_thread")`, `AccessLogManager`, main-thread connection handler `handler_` (via `getHandler`, factory `envoy.connection_handler.default`, `:66-75`, init-list `:102`), `worker_factory_`, contexts; body registers `server_contexts_` as the `ServerFactoryContextInstance` (`:109`). `Init::Manager& init_manager_` is a reference to the `"Server"` manager from step 5 (`server.h:370`) [read].
- Split to note: `InstanceBase` (`server/server.h:240`) holds the logic; `InstanceImpl` (`server/instance_impl.h:10`, `instance_impl.cc`) is a thin subclass supplying `createOverloadManager`, `maybeCreateGuardDog`, `maybeCreateHdsDelegate`, heap shrinker [read]

### 3. `InstanceBase::initialize` -> `initializeOrThrow` (`server.cc:419` / `:460`) [read]
`initialize()` (`:419-458`): optional file logger (`:421-437`), `restarter_.initialize(*dispatcher_, *this)` `:439`, `drain_manager_ = createDrainManager` `:440`, then `initializeOrThrow` `:441`. On exception it logs critical, `terminate()`s and rethrows.

`initializeOrThrow` order (each line is the statement itself):
1. `thread_local_.registerThread(*dispatcher_, true)` — main thread joins TLS first — `:474`
2. `InstanceUtil::loadBootstrapConfig` — `:477` (defn `:375-408`): `--config-path` file loaded first, `--config-yaml` is a **merge on top** (`MergeFrom`), then `Options::configProto()` merged, then `MessageUtil::validate`. Fails if all three are empty.
3. stats tag producer / matcher / histogram settings — `:561-565`; `ServerStats` (`server.*` counters/gauges) `:569`; `initialization_timer_` `:586`; `failHealthcheck(false)` -> `live_=true` `:596`
4. `LocalInfoImpl` (node, zone, cluster) `:649`; `InitialImpl initial_config` (admin address, runtime layers, flags path) `:654`
5. `restarter_.sendParentAdminShutdownRequest()` (hot restart: learn parent's start time) `:658`
6. `AdminImpl` object created `:670`; `SecretManagerImpl` `:681`; `loadServerFlags` (checks for `<flags_path>/drain`) `:683`
7. **Runtime** `component_factory.createRuntime` `:687` (-> `InstanceUtil::createRuntime` `:986`), then **overload manager** `:691`, `null_overload_manager_` `:696`, bootstrap extensions created `:698-706`, fatal actions `:708-726`
8. **Listener manager created** (factory `envoy.listener_manager_impl.default`, or `bootstrap.listener_manager`) `:737-757`. Its constructor creates one `Worker` object per `--concurrency` (dispatcher + `tls_.registerThread(..., false)`, **no thread yet**) — `common/listener_manager/listener_manager_impl.cc:450-474`, `server/worker_impl.cc:40-71` [read]
9. `runtime().onWorkerThreadsRegistered()` `:763`; `stats_store_.initializeThreading(...)` `:767`
10. `raiseFileLimits` `:793`
11. **Admin socket**: `admin_->startHttpListener` `:814` (creates socket and calls `listen()` immediately: `server/admin/admin.cc:54-62`), `admin_->addListenerToHandler(handler_.get())` `:827` — served by the **main thread's** handler [read]. Cluster manager does not exist yet.
12. `ContextManagerImpl` (TLS) `:831`, `HttpServerPropertiesCacheManager` `:834`, `XdsManagerImpl` `:841`, `ProdClusterManagerFactory` `:844`, bootstrap ext `onWorkerThreadInitialized` `:851`
13. **`config_.initialize(bootstrap_, *this, *cluster_manager_factory_)`** `:858` -> `MainImpl::initialize` (`server/configuration_impl.cc:112`) [read]: tracers; `StatsConfigImpl`; static secrets; `clusterManagerFromProto` + `cluster_manager_->initialize(bootstrap)` (`:141-144`); **static listeners** via `listenerManager().addOrUpdateListener(..., added_via_api=false)` (`:149-153`); watchdogs; stats sinks config
14. `bootstrap_config_loaded_ = true` `:862` (validation visitor switches static -> dynamic)
15. `listener_manager_->createLdsApi(...)` if LDS configured `:875` (adds the "LDS" init target)
16. `runtime().initialize(clusterManager())` `:881` (creates RTDS subscriptions); `clusterManager().setPrimaryClustersInitializedCb(...)` `:883`
17. Stats sinks + flush timer `:886-895`; bootstrap ext `onServerInitialized` `:899`; main-thread and worker `GuardDog` objects `:904-908`
- The in-code comment at `:774-787` states the intended order: static bootstrap -> cluster manager + primary clusters -> services -> RTDS (via primary clusters) -> secondary clusters -> rest of dynamic config.

### 4. Inside `ClusterManagerImpl::initialize` (`common/upstream/cluster_manager_impl.cc:375`) [read]
Load primary clusters (`:401-414`) -> `xds_manager_.initializeAdsConnections` `:417` -> load static EDS (secondary) clusters `:420-436` -> `tls_.set(ThreadLocalClusterManagerImpl)` for main + all registered workers `:455` -> create CDS api `:476` -> `init_helper_.addCluster` for each (primary ones start `cluster.initialize` immediately) `:489` -> `init_helper_.onStaticLoadComplete()` `:494` -> start ADS mux if no blocking ADS cluster `:500`.
- State machine is `ClusterManagerInitHelper::State` (`cluster_manager_impl.h:131`, enum `:142-163`): Loading -> WaitingForPrimaryInitializationToComplete -> WaitingToStartSecondaryInitialization -> WaitingToStartCdsInitialization -> CdsInitialized -> AllClustersInitialized; logic in `maybeFinishInitialize` `cluster_manager_impl.cc:198-257` [read]
- Primary-done callback fires `InstanceBase::onClusterManagerPrimaryInitializationComplete` (`server.cc:913`) -> `runtime().startRtdsSubscriptions` -> `onRuntimeReady` (`:918`) -> `clusterManager().initializeSecondaryClusters` (`:922`); also sets up HDS if configured [read]

### 5. `InstanceBase::run` (`server.cc:1087`) [read]
1. Builds `RunHelper` with a post-init lambda `{ notifyCallbacksForStage(PostInit); startWorkers(); }` — `:1088-1095`
2. `RunHelper` ctor (`:1011-1085`): signal handlers (SIGTERM, SIGINT, SIGUSR1 reopen logs, SIGHUP eaten) `:1026-1046`; `overload_manager.start()` `:1049`; warns if no global connection limit; **`cm.setInitializedCb(...)`** `:1067` — when the cluster manager reaches AllClustersInitialized the callback logs `"all clusters initialized. initializing init manager"` `:1078`, pauses RDS (`ScopedResume`) and calls **`init_manager.initialize(init_watcher_)`** `:1079`. `setInitializedCb` fires immediately if already initialized (`cluster_manager_impl.cc:285-291`).
3. Watchdog for main thread; `dispatcher_->post(Startup stage callbacks)` `:1105`; `dispatcher_->run(Block)` `:1106` — main loop; startup completes asynchronously inside this loop.

### 6. How startup ends
- Server `ManagerImpl` counts targets; each `ready()` decrements; at zero `ready()` sets `state_ = Initialized` **then** calls the watcher — `common/init/manager_impl.cc:80-101` [read]. Watcher = `RunHelper::init_watcher_` -> post-init lambda (`server.cc:1016-1019`, lambda built at `:1092-1095`) -> `startWorkers` [read]
- `InstanceBase::startWorkers` `:966` -> `ListenerManagerImpl::startWorkers` (`listener_manager_impl.cc:1147`) [read]: log `"all dependencies initialized. starting workers"` `:1149`; for each active listener `doFinalPreWorkerListenerInit` `:1170`, `addListenerToWorker` for every worker `:1178`; then `worker->start` (spawns the thread, `worker_impl.cc:113-131`) `:1208`; waits for all workers to be running `:1216`. Callback fires when every (listener x worker) add completes (`:1179-1184`) or immediately if no listeners `:1218-1221`
- Callback body (`server.cc:969-983`): `initialization_timer_->complete()`, `updateServerStats`, `workers_started_ = true`, `hooks_.onWorkersStarted()`, `restarter_.drainParentListeners()`, `drain_manager_->startParentShutdownSequence()` [read]
- `/ready` and `server.state` are derived from the **server init manager state** plus `live_`: Uninitialized=PRE_INITIALIZING, Initializing=INITIALIZING, Initialized=LIVE (or DRAINING if healthcheck failed) — `server/utils.cc:11-24`, `server/admin/server_info_handler.cc:71-78`, `server.cc:295` [read]

## The init manager, targets, watchers (`common/init/`)
- Interface and design notes: `envoy/init/manager.h:36` (states `:42-54`). Public docs: `docs/root/intro/arch_overview/operations/init.rst` [read]
- `Init::ManagerImpl` (`manager_impl.h:28`): `add(target)` — Uninitialized: store handle (`manager_impl.cc:22-26`); Initializing: init the target immediately (`:27-33`); Initialized: `ASSERT(false)` (`:34-36`). `initialize(watcher)` starts every stored target in insertion order (`:40-64`); an already-destroyed target counts as ready (`:58-62`) [read]
- `TargetImpl(name, fn)` (`target_impl.cc:27`, class `target_impl.h:58`): `fn` runs when manager initializes it; the target calls `ready()` (`:44`) to signal. `SharedTargetImpl` (`:62`, class `target_impl.h:96`) can be added to several managers and runs `fn` once. Handles (`TargetHandleImpl`, `WatcherHandleImpl`) hold `weak_ptr`s so destroyed targets/watchers are safe — `target_impl.cc:10-23`, `watcher_impl.cc:10-22` [read]
- Init managers are **nested**: `"Server"` (root) -> per-listener `Listener-local-init-manager` -> RDS/SDS/filter-config targets; RTDS has its own `ManagerImpl{"RTDS"}` (`common/runtime/runtime_impl.h:260`, driven by `startRtdsSubscriptions` `runtime_impl.cc:561`); each cluster has `Cluster <name>` (`upstream/upstream_impl.cc:1798`); RDS subscription has `local_init_manager_` (`rds/rds_route_config_subscription.h:116`).
- What lands in the **server** manager: each static listener's `listener_init_target_` (`listener_manager/listener_impl.cc:516`, whose fn initializes the listener's own manager `:377-378`, ready signalled from `local_init_watcher_` `:395-403` when `!workers_started_`) and the `"LDS"` target (`lds_api.cc:46`) [read]. Static listeners are added during step 13, LDS in step 15, so listener targets initialize first, then LDS subscription starts (`lds_api.cc:30`).
- After workers start `workers_started_` is true, so new listeners warm via `onListenerWarmed` instead of touching the (already Initialized) server manager (`listener_impl.cc:395-399`, `:514-516`) [read]
- Admin `/init_dump` only dumps **listener** unready targets (warming listeners if workers started, else active) — `server/admin/init_dump_handler.cc:28-57` [read]

## Validate mode (`--mode validate`)
- `MainCommonBase::run` -> `Server::validateConfig` (`server/config_validation/server.cc:27`): builds a `ValidationInstance` (`:49`), prints `configuration '<path>' OK`, `shutdown()` — `[read]`. `ValidationInstance::initialize` (`:90`) is a stripped copy of the normal flow: same `loadBootstrapConfig`, runtime, overload manager, **`envoy.listener_manager_impl.validation`** listener manager (`:161-166`; factory `extensions/listener_managers/validation_listener_manager/`), `ValidationAdmin`, `ValidationClusterManagerFactory`, `config_.initialize`; no sockets, no workers; it initializes the init manager from the cluster-manager callback (`:192`) [read]
- Note: `StrippedMainBase` skips hot restarter/TLS/stats in Validate mode (`stripped_main_base.cc:71-73`); `server()` is null (`stripped_main_base.h:69`) [read]

## Key types and who owns them
| Class | File | Role | Thread |
|---|---|---|---|
| `MainCommon` / `MainCommonBase` / `StrippedMainBase` | `exe/main_common.h:88/:30`, `exe/stripped_main_base.h:36` | owns options, TLS, stats store, restarter, root init manager, `server_` | main |
| `OptionsImpl` | `server/options_impl.h:24` | TCLAP parse of CLI flags | main |
| `InstanceBase` / `InstanceImpl` | `server/server.h:240`, `server/instance_impl.h:10` | the server; owns dispatcher, admin, runtime, secret mgr, listener mgr, `config_` (-> cluster mgr) | main |
| `RunHelper` | `server/server.h:162` | signals, overload start, cluster-manager-initialized -> init manager -> workers | main |
| `Init::ManagerImpl` / `TargetImpl` / `WatcherImpl` | `common/init/*.h` (`:28`, `target_impl.h:58`, `watcher_impl.h:52`) | init coordination | main (not thread safe) |
| `MainImpl` / `InitialImpl` | `server/configuration_impl.h:118/:192` | applies bootstrap: cluster mgr, static listeners, sinks / reads admin+runtime config | main |
| `ClusterManagerImpl` + `ClusterManagerInitHelper` | `common/upstream/cluster_manager_impl.h:232/:131` | cluster lifecycle + init phases; per-thread `ThreadLocalClusterManagerImpl` | main + TLS copy on each worker |
| `ListenerManagerImpl` | `common/listener_manager/listener_manager_impl.h:244` | owns `Worker`s, listeners, LDS | main |
| `WorkerImpl` | `server/worker_impl.h:49` | dispatcher + conn handler + thread | worker thread (object made on main) |
| `LoaderImpl` | `common/runtime/runtime_impl.h:215` | runtime layers, RTDS | main (+ TLS snapshots) |
| `AdminImpl` | `server/admin/admin.h:65` | admin HTTP; listener on main dispatcher | main |
| `SecretManagerImpl`, `ContextManagerImpl` (TLS), `XdsManagerImpl`, `DrainManagerImpl`, `OverloadManagerImpl`, `GuardDogImpl` | `common/secret/secret_manager_impl.h:19`, `common/tls/context_manager_impl.h:26`, `common/config/xds_manager_impl.h:12`, `server/drain_manager_impl.h:26`, `server/overload_manager_impl.h:147`, `server/guarddog_impl.h:35` | services built by `initializeOrThrow` | main (guard dog has its own thread) |

## Repo map (verified to exist)
`exe/` entry + `StrippedMainBase` · `server/` instance, options, config impl, workers, admin, hot restart, `config_validation/` · `common/init/` · `common/upstream/cluster_manager_impl.*` · `common/listener_manager/` (listener mgr, LDS) · `common/runtime/` · `common/secret/` · `extensions/listener_managers/validation_listener_manager/` · `envoy/init/` (public init interfaces, top-level dir not under `source/`).

## What changed recently / pitfalls for readers of older material
- `InstanceImpl` was split: logic is in `InstanceBase` (`server.h:240`); `instance_impl.cc` only has the factory hooks (above) [read].
- Listener manager is now chosen through a factory extension (`envoy.listener_manager_impl.default`, `well_known_names.h:221`; registered `listener_manager_impl.cc:1465`) with a separate validation one (`:223`) [read at server.cc:737-757; grep-only elsewhere]
- `--cpuset-threads` is effectively obsolete: default concurrency already uses cgroup limit / affinity / hardware threads whenever `--concurrency` is unset (`options_impl.cc:283-295`; `changelogs/1.40.0.yaml:1581-1589`); it just logs a warning [read]
- `--allow-unknown-fields` is marked DEPRECATED in help text (`options_impl.cc:101-103`); `--mode` help text omits `init_only` though the parser accepts it (`:171`, `:255`) [read]
- Runtime guards on startup path: `envoy.restart_features.worker_threads_watchdog_fix` (default true, `common/runtime/runtime_features.cc:213`, used `server.cc:905`); `envoy.reloadable_features.enable_stats_explicit_tags` (default **false**, `runtime_features.cc:221`, used `server.cc:492`); `envoy.restart_features.use_cached_grpc_client_for_xds` default false (`:318`) [read/grep]
- Older articles say "listeners start only after clusters"; true for worker listeners, but the **admin listener is bound and listening much earlier** (`server.cc:814`, before the cluster manager exists) [read]
- `server.cc:1067-1079` pauses RDS while the server init manager runs so RDS requests wait until all static RDS subscriptions exist [read]

## Mind-map links
- Post 1 (big picture) handed over: `InstanceBase::run`, `startWorkers`, "main thread owns xDS/cluster manager/listener manager/admin" -> this post explains how those objects are created and in what order.
- Post 3 (dispatcher/event loop): `api_->allocateDispatcher("main_thread")`, `dispatcher_->run(Block)` in `run()`, `Stage::Startup` posted callbacks -> hand over "startup finishes inside the main event loop".
- Post 4 (threading): `registerThread(main, true)` first, workers registered in the `ListenerManagerImpl` ctor, thread spawned in `WorkerImpl::start` -> hand over TLS registration and slot concept.
- Post 5 (listeners/LDS): static listeners add `listener_init_target_`; LDS target; `doFinalPreWorkerListenerInit` -> hand over listener warming and socket creation.
- Post 18 (xDS): `XdsManagerImpl`, ADS mux start, CDS/RTDS ordering, `initial_fetch_timeout` -> hand over "init targets wait for first xDS response".
- Post 19 (hot restart/draining): `restarter_.initialize/sendParentAdminShutdownRequest/drainParentListeners`, `startParentShutdownSequence`.
- Post 20 (stats), 28 (overload/watchdog/admin): stats store threading init `:767`, overload manager start in `RunHelper`, `GuardDogImpl`, `/ready` / `/init_dump`.

## To verify before writing prose
- Where static listener sockets are actually created/bound (suspect `doFinalPreWorkerListenerInit`, `listener_manager_impl.cc:867`) — not read.
- Exact `initial_fetch_timeout` handling per xDS subscription (what makes init targets become ready on timeout) — not read.
- Whether `ClusterImplBase`'s per-cluster `Init::ManagerImpl` (`upstream_impl.cc:1798`) feeds the cluster manager's `initialize_cb` and how health-check "first round" gates it — only grepped.
- RDS/SDS/ECDS targets into listener-local init manager: only grepped (`config_discovery_impl.h:610`, `route_config_provider_manager.cc:92`, `secret_manager_impl.h:119`, `vhds.cc:114`).
- `ProdClusterManagerFactory::clusterManagerFromProto` (`cluster_manager_impl.cc:2377`) body — not read.
- Envoy Mobile (`mobile/`) reusing `StrippedMainBase` — not checked.
- `hooks_.onWorkersStarted` semantics (`server/listener_hooks.h`) — test hook? not read.
