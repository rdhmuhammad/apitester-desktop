# Go Request Runtime, Electron Child-Process IPC, and gRPC Migration

**Summary**: Proposed architecture, blockers, priority ranking, per-phase goals, and development timeline for spawning the Go backend as an Electron-managed child process, replacing REST/Socket.IO with gRPC, executing pre/post-request scripts in Go via Extism (QuickJS WASM), and moving HTTP request execution out of `useSendRequest.ts`.
**Sources**: `frontend/src/layout/hooks/useSendRequest.ts`, `frontend/src/layout/components/collectionManager/ScriptManage.tsx`, `frontend/electron/main.ts`, `frontend/electron/preload.cjs`, `frontend/vite.config.ts`, `shared/api/api.go`, `shared/api/default.go`, `cmd/api/main.go`, `deployment/desktop/setup.iss`, `frontend/playwright.config.ts`, `frontend/testing/fixtures/launchApp.ts`
**Last updated**: 2026-12-06

---

> [!IMPORTANT]
> **Status: Phase 5 Complete — Full gRPC, Hardened Electron & Electron E2E Migration Complete.**
> Phase 0 Gate passed (**GO**; see [[decisions/runtime-phase0-spike-results]]), Phase 1 child-process lifecycle + loopback token auth is complete (see [[decisions/electron-managed-backend-process]]), Phase 2 `scriptruntime` Extism WASM engine is complete (see [[decisions/extism-wasm-script-runtime]]), Phase 3 Go `requestruntime` execution pipeline is complete (see [[decisions/go-request-runtime]]), Phase 4 full typed gRPC migration + legacy HTTP/Socket removal is complete (see [[decisions/grpc-ipc-contract]]), and Phase 5 security hardening & cleanup (`webSecurity: true`, CORS/cert/Vite proxy/`useScriptRunner.ts`/`cmd/windows` removed, `RuntimeService.RunPreScript`, and isolated 11-spec Electron Playwright E2E) is complete.

## 1. Context & Architectural Pushback

The original motivation was moving request execution out of `frontend/src/layout/hooks/useSendRequest.ts` to bypass browser CORS restrictions (similar to Postman Runtime), expanded with three architectural changes:
1. **Deployment & IPC**: Spawn Go as an Electron child process (retiring the Windows service `Apitester-backend`) and replace REST + Socket.IO with gRPC (inspired by `electron-with-server-example`).
2. **Script Sandbox**: Move pre-request and post-request JavaScript execution from the browser Web Worker (`frontend/src/layout/hooks/useScriptRunner.ts`) into Go using **Extism** (QuickJS compiled to WebAssembly).
3. **Request Runtime**: Move the full request execution pipeline (`resolve vars` -> `pre-script` -> `HTTP send` -> `post-script` -> `persist variables`) into Go.

### Why Migrate (and What Is Not a Driver)

- **CORS is already bypassed** in both current targets:
  - Packaged/dev Electron disables `webSecurity`, disables `OutOfBlinkCors`, ignores certificate errors, strips `Origin` headers, and overwrites `Access-Control-*` response headers in `frontend/electron/main.ts`.
  - Browser dev mode routes external HTTP(S) targets through Vite's `/__cors_proxy__` middleware in `frontend/vite.config.ts`.
- **Valid technical drivers**:
  1. **Forbidden headers & transport fidelity**: Chromium XHR/Fetch drops `Host`, `Cookie`, `User-Agent`, `Origin`, `Accept-Encoding`, and `Content-Length` even with `webSecurity: false`, and hides real protocol (`HTTP/1.1` vs `HTTP/2`), redirect control, TLS options, and proxy configuration.
  2. **Security hardening**: Enables turning `webSecurity: true` back on in the Electron renderer (which displays untrusted HTTP responses) and eliminating the unauthenticated `0.0.0.0:APP_PORT` + `Access-Control-Allow-Origin: *` surface.
  3. **Process ownership**: A child process runs under the logged-in user rather than the Windows service account (`LocalSystem` by default under `sc create`), eliminating service-era credential/network mismatch and installer `sc.exe` failures.
  4. **Headless reuse**: Decouples execution from React so CLI runners and `internal/service/testsuits` (`.http` files) can reuse the same Go runtime.

### Deviations from `electron-with-server-example`

`jlongster/electron-with-server-example` runs a **Node** backend (visible `BrowserWindow` in dev, `child_process.fork` in prod) with direct `Renderer <-> Server` communication via `node-ipc` to avoid blocking Electron's main process.

- **Adopt**: Main process owns process lifecycle only; dedicated debug ergonomics in dev; server decoupled from Electron UI.
- **Reject direct `Renderer <-> Go` channel**:
  - The renderer uses `contextIsolation: true` and `nodeIntegration: false` (`frontend/electron/main.ts`), and cannot speak native gRPC (HTTP/2 trailers).
  - Preload sandbox constraints in Electron 35 must be verified before assuming `@grpc/grpc-js` can live in preload.
  - **Target topology**: Electron **Main** owns the spawned Go child process and `@grpc/grpc-js` client; **Renderer** calls a narrow `contextBridge` API (`invoke` + `stream`) in `frontend/electron/preload.cjs`.

---

## 2. Target Architecture & Standards Applied

```mermaid
flowchart LR
  R["Renderer (React + Redux + RQ)"] -- "contextBridge: invoke / stream" --> M["Electron Main (Lifecycle + grpc-js Client)"]
  M -- "spawn, READY{port,token}, stdin-EOF" --> G["Go Child Process (cmd/api)"]
  M -- "gRPC + launch token metadata" --> G
  G --> A["internal/adapter/grpc (thin adapters)"]
  A --> U["Existing Usecases (collection, restrequest, documentation, ...)"]
  A --> RT["internal/service/requestruntime (pipeline + net/http)"]
  RT --> SR["internal/service/scriptruntime (Extism + scripthost.wasm)"]
```

### Target Request Execution Pipeline

```mermaid
sequenceDiagram
  participant UI as Renderer (useSendRequest)
  participant Main as Electron Main
  participant Go as Go requestruntime
  UI->>Main: RunRequest(collectionId, requestSnapshot, filePaths)
  Main->>Go: gRPC RunRequest (cancellable context)
  Go->>Go: Resolve collection vars + mock.* + path params
  Go->>Go: Run pre-request script (Extism scripthost.wasm)
  Go->>Go: Execute HTTP request (net/http, ctx = gRPC ctx)
  Go->>Go: Run post-request script (Extism scripthost.wasm)
  Go->>Go: Persist mutated collection variables (bbolt + file)
  Go-->>Main: ExecutionResult (response, logs, tests, mutations)
  Main-->>UI: Map to SendResponse + dispatch Redux state
```

### Architectural & Coding Constraints

All implementation must follow project wiki rules and Brain conventions:
- **Layer boundaries**: `cmd/` (composition root) -> `internal/adapter/grpc/` (thin gRPC binding, input validation, `context.Context` propagation, error mapping) -> `internal/service/` (usecases owning business logic) -> `internal/domain/` & `pkg/db` (`*bbolt.DB`). Existing business usecases remain unchanged during the adapter swap.
- **Usecase rules** ([[patterns/usecase/usecase-rules-of-engagement]], [[patterns/usecase/new-usecase-workflow]]):
  - Max 3 parameters besides `context.Context`; max 2 return values besides `error`.
  - Max 4 lines per logical context block (extract non-trivial steps into private helpers; keep simple branching inline; use `switch`/`select` for >2 branches).
  - Struct field assignments/presentations >2 lines move to struct setters/getters.
  - Expected business validation errors return `localerror.InvalidData(...)` without `ErrorReturn`; unexpected errors wrap with `u.errHandler.ErrorReturn(err)`.
- **Error isolation in `requestruntime`**: Target network failures (connection refused, DNS error, TLS failure, timeout) are **successful runtime outcomes** returned with HTTP-200-equivalent gRPC status (`StatusCode: 0`, populated `Error` field), never surfaced as gRPC/backend internal errors.
- **Script sandbox design**: User scripts arrive dynamically at runtime, so compiling each script via `extism-js` + Binaryen + Rust on user machines is non-viable. Instead, compile **one** generic `scripthost.wasm` at build time (QuickJS + `crypto-js` + Postman Collection SDK shim moved from `useScriptRunner.ts`), embed it via `go:embed`, and evaluate incoming script strings at runtime (gated by Spike S2).
- **Frontend boundaries** ([[patterns/frontend/api-service-and-query-hook-wiring]]): Keep strict `strict: true` TypeScript (no `any`, `tsc --noEmit` clean), isolate bridge calls in `frontend/src/pages/editor/services/`, keep UI components presentational, and preserve Redux (`restApiSlice.ts`) and TanStack Query shapes during transition.

---

## 3. Existing Blockers & Constraints

| ID | Blocker / Constraint | Evidence | Mitigation Strategy |
|---|---|---|---|
| **B1** | **Service-era data path & ACLs** | `deployment/desktop/setup.iss` writes `.env.prod` with `{commonappdata}\Apitester\data\collection.db` and logs under ProgramData. | Decide whether to migrate existing DB/logs to `%APPDATA%\apitester` on first user-level launch or grant Users modify ACLs during upgrade. |
| **B2** | **Installer & auto-updater service coupling** | `setup.iss` executes `sc.exe create/start/stop/delete Apitester-backend`; `cmd/windows/main.go` hosts Windows SCM service. | Remove `sc.exe` registration for new installs; keep stop+delete cleanup for upgrades from `v0.2.x` without purging data; verify `updater.ts` compatibility. |
| **B3** | **Exclusive `bbolt` file lock** | `pkg/db/bbolt.go` opens a single-writer lock on `collection.db`. | Enforce `app.requestSingleInstanceLock()` in Electron so two instances never spawn competing Go processes. |
| **B4** | **Orphaned Go child process on crash** | Windows `child_process.spawn` does not terminate children if Electron crashes hard. | Add `--exit-on-stdin-eof` watcher in Go + process-tree termination on `will-quit` + health/restart monitor in Electron. |
| **B5** | **Large existing API surface** | **53 REST routes** across 7 controllers (`collection`: 18, `restrequest`: 14, `documentation`: 7, `project`: 5, `testsuits`: 4, `tree`: 3, `environment`: 2) and **3 Socket.IO adapters** (`collection`, `documentation`, `restrequest`). | Keep REST/Socket.IO running on loopback with launch-token auth until modules migrate incrementally in Phase 4. |
| **B6** | **Debounced frontend request state** | `useSendRequest.ts` reads `queryClient.getQueryData` because edits are debounced before disk persistence ([[decisions/debounced-request-config-mutations]]). | Pass the in-memory **request snapshot** (`RestRequestResponse`) + `collectionId` to Go instead of reading stale disk state. |
| **B7** | **Browser-only Playwright E2E suite** | `frontend/playwright.config.ts` and 11 specs in `frontend/testing/scenario/` target Vite + REST + Socket.IO in Chromium. | Keep REST/Socket.IO gateway flag/mode active for browser dev & Playwright until specs migrate to Playwright Electron launch. |
| **B8** | **File uploads (`fileStore.ts`)** | Multipart files currently sit in a renderer `Map<string, File>`. | Pass local file paths via Electron (`webUtils.getPathForFile`) since Go runs as the same user (with fallback byte transfer only if needed). |
| **B9** | **Extism & Windows Named Pipe unknowns** | Unverified: `eval`/`new Function` inside `extism-js` QuickJS guest, pure-Go (no CGO) Extism Go SDK build, and `@grpc/grpc-js` Windows named pipe URI reliability (`winio`). | Gate behind Phase 0 spikes before committing Phase 2–4; default transport to `127.0.0.1:0` + per-launch metadata token. |
| **B10** | **Postman pipeline port parity** | `applyMutatedRequestToSendConfig` (~215 lines), `resolveVars`, `resolvePathVariables`, `buildEnvVarsRecord`, auth builders, and Postman SDK edge cases currently live in TS (`useSendRequest.ts`, `useEnvResolve.ts`). | Port with table-driven parity tests verified against existing TS outputs. |

---

## 4. Priorities, Per-Phase Goals & Development Timeline

### Priority Framework

- **Critical (Blocker / Gate)**: Eliminates architectural unknowns (`eval`, CGO, gRPC IPC) before multi-week investment.
- **High (Core Value)**: Delivers the user-owned Go process, Extism script sandbox, and Go HTTP execution runtime.
- **Medium (Adapter Modernization)**: Full gRPC replacement of legacy REST and Socket.IO adapters.
- **Low (Hardening & Cleanup)**: Deletes legacy browser/CORS hacks, flips `webSecurity: true`, retires `cmd/windows`, and updates E2E/docs.

> [!NOTE]
> **Ultra-Max Cost Optimization**: Phases 0–3 (~22–32 engineering days / ~5–7 weeks) already deliver **100% of the runtime, security, forbidden-header, and WASM scripting benefits**. Phase 4 (~18–24 days) can be deferred or scoped only to streaming + runtime RPCs if full 53-endpoint gRPC conversion does not justify the adapter cost.

### Timeline Overview (1 Engineer, ~±30% Uncertainty)

```mermaid
flowchart LR
  P0["Phase 0: Gate Spikes (2-3d) [Critical]"] --> P1["Phase 1: Child Process + Installer (6-9d) [High]"]
  P1 --> P2["Phase 2: Extism Script Engine (6-9d) [High]"]
  P2 --> P3["Phase 3: Go Request Runtime (6-8d) [High]"]
  P3 --> P4["Phase 4: Full gRPC Migration (18-24d) [Medium]"]
  P4 --> P5["Phase 5: Hardening, E2E & Cleanup (4-6d) [Low]"]
```

| Phase | Priority | Est. Effort | Cumulative Timeline (1 Eng) | Primary Goal | Depends On |
|---|---|---|---|---|---|
| **Phase 0: Gate Spikes** | **Critical** | 2–3 days | Week 1 | Prove technical viability of Electron-Go gRPC IPC and Extism QuickJS `eval` before committing production code. | Open Decisions |
| **Phase 1: Process Lifecycle & Installer** | **High** | 6–9 days | Weeks 1–3 | Replace Windows service deployment with Electron-managed Go child process on loopback + launch token, with safe `v0.2.x` upgrade & data migration. | Phase 0 (S1) |
| **Phase 2: Extism Script Engine** | **High** | 6–9 days | Weeks 3–4 | Execute pre/post-request JS scripts in Go inside a bounded WASM sandbox (`scripthost.wasm`) with full parity against `useScriptRunner.ts`. | Phase 0 (S2) |
| **Phase 3: Go Request Runtime** | **High** | 6–8 days | Weeks 5–6.5 | Move HTTP execution, variable/mock resolution, auth/body serialization, and file-path uploads into `internal/service/requestruntime`; thin out `useSendRequest.ts`. | Phase 1, Phase 2 |
| **Phase 4: Full gRPC Migration** | **Medium** | 18–24 days | Weeks 6.5–11 | Migrate all 53 REST endpoints and 3 Socket.IO adapters to gRPC unary + server-streaming RPCs behind a typed Electron main-process bridge. | Phase 1 (and Phase 3 if runtime starts on REST) |
| **Phase 5: Cleanup, Hardening & E2E** | **Low** | 4–6 days | Weeks 11–12.5 | Remove Axios API layer, Socket.IO, Vite proxy, Electron CORS bypasses, and `cmd/windows`; re-enable `webSecurity: true`; finalize Playwright Electron E2E & wiki/graphify sync. | Phase 3 + Phase 4 |
| **Total (Phases 0–3 Core)** | — | **20–29 days** *(~22–32 w/ buffer)* | **~5–7 weeks** | Shippable Go runtime + WASM scripts + child process (legacy REST on loopback token). | — |
| **Total (Full Phases 0–5)** | — | **42–59 days** *(~45–62 w/ buffer)* | **~9–12.5 weeks** | Complete gRPC IPC architecture with zero legacy HTTP/CORS workarounds. | — |

---

### Detailed Per-Phase Goals & Exit Criteria

#### Phase 0 — Gate Spikes (`runtime-p0-spikes`) | Priority: Critical | 2–3 Days
- **Goal**: De-risk the two unproven technology bets before writing production modules.
- **Scope**:
  - **Spike S1 (gRPC IPC)**: Electron Main spawns Go `cmd/api` child -> stdout `READY {port,token}` handshake -> `@grpc/grpc-js` unary + server-streaming call over `127.0.0.1:0` + token metadata -> test Windows named pipes (`winio`) vs loopback -> confirm preload sandbox behavior -> kill child on quit & stdin EOF.
  - **Spike S2 (Extism Sandbox)**: Compile minimal `scripthost.wasm` using `extism-js` (QuickJS + `crypto-js` + SDK snippet) -> invoke from Go (`wazero`, verify zero-CGO Windows cross/local build) -> test runtime `eval`/`new Function` of user script strings, cold/warm latency, 5 s timeout cancel, and WASM linear memory page cap.
- **Exit Criteria (Go / No-Go Gate)**:
  - S1 proves reliable handshake, cancellation, and clean termination on Windows.
  - S2 passes pure-Go build, `eval`/SDK execution, timeout, and memory limit; otherwise trigger fallback decision (raw QuickJS on `wazero` vs `goja`).

#### Phase 1 — Electron Child Process, Token Auth & Installer Migration (`runtime-p1-child-process`) | Priority: High | 6–9 Days
- **Goal**: Ship the user-owned Go child-process lifecycle safely while keeping existing REST/Socket.IO features working during migration.
- **Scope**:
  - Add `--listen 127.0.0.1:0`, `--handshake-stdout`, `--exit-on-stdin-eof`, and `--env` support to `cmd/api/main.go`.
  - Add `frontend/electron/backend.ts` (spawn, stdout JSON handshake, health check, restart backoff, tree-kill on `will-quit`, `requestSingleInstanceLock()`).
  - Add per-launch token middleware on Go loopback HTTP/Socket/gRPC endpoints (token stays in Main/authenticated IPC, never exposed to untrusted origins).
  - Update `deployment/desktop/setup.iss` and `electron-builder` `extraResources`: stop/delete legacy `Apitester-backend` Windows service on upgrade without deleting user data; handle `{commonappdata}` -> `%APPDATA%` migration or ACLs.
  - Provide dev mode escape hatch (`APITESTER_EXTERNAL_BACKEND_URL`) so `go run ./cmd/api` can be debugged independently.
- **Exit Criteria**:
  - App installs cleanly on fresh Windows and upgrades cleanly over `v0.2.7` with collection data intact and `Apitester-backend` service removed.
  - Unauthenticated requests to Go's loopback port are rejected; closing/killing Electron terminates Go.

#### Phase 2 — Extism Script Engine (`runtime-p2-extism-scripts`) | Priority: High | 6–9 Days
- **Goal**: Move pre-request and post-request script execution into a deterministic, memory- and time-bounded Go WASM runtime with zero behavior regression.
- **Scope**:
  - Extract the Postman Collection SDK shim (`Url`, `HeaderList`, `PropertyList`, `RequestAuth`, `RequestBody`, `pm.expect`, `pm.test`, `pm.info`, `pm.execution`, hydrators) out of `useScriptRunner.ts` into `scripthost/` bundled (`esbuild` -> ES2020) and compiled into `scripthost.wasm` embedded in Go (`go:embed`).
  - Create `internal/service/scriptruntime` (`dto.go`, `usecase.go`, `usecase_test.go`) adhering strictly to [[patterns/usecase/usecase-rules-of-engagement]].
  - Enforce 5 s execution timeout (bound to `ctx`), WASM memory page cap (e.g., 64 MB), and VM pool/reuse hygiene on timeout/abort.
- **Exit Criteria**:
  - Golden parity corpus comparing current Web Worker output vs `scriptruntime` output passes (`result`, `request` mutations, `mutations`, `logs`, `tests`, `skipRequest`, `nextRequest`).
  - Infinite loop test aborts within timeout; memory bomb test traps without crashing the Go process.

#### Phase 3 — Go Request Runtime (`runtime-p3-request-runtime`) | Priority: High | 6–8 Days
- **Goal**: Execute the complete HTTP/GraphQL request lifecycle inside Go, removing direct `axios` external network dispatch from `useSendRequest.ts`.
- **Scope**:
  - Create `internal/service/requestruntime` (`dto.go`, `usecase.go`, `usecase_test.go`) + initial transport adapter (single gRPC `RequestRuntimeService` or token-protected loopback endpoint, depending on Phase 4 timing).
  - Port `resolveVars`, `resolvePathVariables`, `buildEnvVarsRecord`, `applyMutatedRequestToSendConfig`, bearer/basic/apikey auth normalization, `mock.*` resolution (`internal/mockdata`), `rawRequest` builder, and variable mutation persistence (`collection` DB + JSON sync).
  - Execute outbound HTTP via `net/http` honoring `ctx` cancellation, forbidden headers (`Host`, `User-Agent`, `Cookie`, `Origin`), TLS config, redirects, body modes (`raw`, `urlencoded`, `graphql`, `formdata` via user file paths), binary encoding (`bodyBase64`), and duration measurement.
  - Reduce `frontend/src/layout/hooks/useSendRequest.ts` to reading the debounced React Query snapshot + active file paths, calling the backend runtime, and dispatching `setResponse` / `setScriptResult`.
- **Exit Criteria**:
  - Full request matrix (GET/POST/JSON/urlencoded/multipart file/binary/non-2xx/connection refused/cancel/forbidden headers/pre+post scripts/`BASE_URL` mutation/`mock.*`) passes with zero regressions.

#### Phase 4 — Full gRPC Migration (`runtime-p4-grpc-migration`) | Priority: Medium | 18–24 Days
- **Goal**: Eliminate all legacy REST and Socket.IO transport between Electron and Go in favor of versioned Protobuf contracts over gRPC.
- **Scope**:
  - **Foundation (3–4d)**: `proto/*.proto`, `buf` codegen (Go + TS), Main-process `@grpc/grpc-js` channel + typed `preload.cjs` `invoke`/`stream` bridge, error mapping (`localerror` -> gRPC codes/details).
  - **Module Adapters (10–12d)**: Migrate `collection` (18 endpoints + `collection:refresh` stream), `restrequest` (14 endpoints + `request:*` stream), `documentation` (7 endpoints + `document:content:edit` / `document:refresh` stream), and `project`, `environment`, `testsuits`, `tree` (14 endpoints). Keep usecases untouched.
  - **Frontend & Tests (5–8d)**: Swap Axios services (`collection.ts`, `documentation.ts`, `requestConfig.ts`) and `config/socket.ts` / `mainSocket.ts` to bridge calls; port controller HTTP tests to gRPC adapter tests.
- **Exit Criteria**:
  - All editor, tree, collection, documentation live-edit, and file-watcher flows operate exclusively over gRPC with no REST or Socket.IO dependency.

#### Phase 5 — Cleanup, Security Hardening & E2E (`runtime-p5-cleanup-e2e`) | Priority: Low | 4–6 Days
- **Goal**: Delete legacy workarounds, enforce Electron renderer security, and align automated tests and documentation.
- **Scope**:
  - Delete `corsBypassPlugin` in `frontend/vite.config.ts`, `useScriptRunner.ts`, `socket.io-client`, Axios API client usage, `cmd/windows/`, and Electron `webRequest` CORS/cert-ignore overrides in `frontend/electron/main.ts`.
  - Enable `webSecurity: true` in `BrowserWindow` `webPreferences` and run full desktop smoke regression.
  - Migrate `frontend/testing/scenario/*.spec.ts` to Playwright Electron launch (`_electron.launch`) or finalize dev-gateway test harness.
  - Update wiki pages (`decisions/desktop-production-build`, `concepts/base-url-lifecycle`, `concepts/backend/postman-prerequest-script-dto`, `index.md`, `log.md`) and run `graphify update .`.
- **Exit Criteria**:
  - Clean `go vet ./...`, `go test ./...`, `go build ./cmd/api`, `tsc --noEmit`, `pnpm build`, Playwright suite, and signed Inno installer build.

---

## 5. Open Decisions (Resolved)

See [[decisions/runtime-phase0-spike-results]] for full Phase 0 measurements.

1. **gRPC Scope:** **Resolved** — Migrate all 53 endpoints + 3 socket modules (Phases 0–5).
2. **IPC Wire Transport:** **Resolved** — Use `127.0.0.1:0` + per-launch metadata token (Windows named pipes skipped).
3. **E2E & Dev Gateway:** **Resolved** — Drop browser-only Vite dev; focus solely on Electron app and migrate Playwright specs to `_electron.launch`.
4. **Data Directory on Upgrade:** **Resolved** — Keep `{commonappdata}\Apitester` for backward compatibility (grant permissive user ACLs in installer).
5. **Script Sandbox Fallback & Limits:** **Resolved** — Extism QuickJS WASM passed S2 (`5 s` timeout, `64 MB` / `1024` pages, sync-only parity first; fallback ladder raw QuickJS on `wazero` -> `goja` not needed).
6. **Target Platforms:** **Resolved** — Windows first, macOS planned soon (`darwin/arm64` cross-compile verified in Phase 0).
7. **Phase Ordering:** **Resolved** — Confirmed `Phase 0 -> 1 -> 2 -> 3 -> 4 -> 5`; Phase 0 Gate passed (**GO**).

---

## Related pages

- [[decisions/runtime-phase0-spike-results]]
- [[decisions/electron-managed-backend-process]]
- [[decisions/extism-wasm-script-runtime]]
- [[decisions/go-request-runtime]]
- [[decisions/grpc-ipc-contract]]
- [[decisions/index]]
- [[decisions/desktop-production-build]]
- [[decisions/github-release-updates]]
- [[decisions/debounced-request-config-mutations]]
- [[concepts/base-url-lifecycle]]
- [[concepts/backend/postman-prerequest-script-dto]]
- [[patterns/usecase/usecase-rules-of-engagement]]
- [[patterns/usecase/new-usecase-workflow]]
- [[patterns/frontend/api-service-and-query-hook-wiring]]
- [[patterns/frontend/socket-io-service-and-hook-wiring]]
- [[tasks/backlog]]
