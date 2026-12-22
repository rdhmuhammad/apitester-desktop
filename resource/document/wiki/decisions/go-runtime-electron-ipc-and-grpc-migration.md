# Go Request Runtime, Electron Child-Process IPC, and gRPC Migration

**Summary**: Record of the completed six-phase migration. The Go backend now runs as an Electron-managed child process. gRPC replaced REST and Socket.IO. Pre/post-request scripts run in Go through Extism (QuickJS WASM), and HTTP request execution moved from the renderer into Go. This page covers why it was done, the resulting architecture, the resolved decisions, and where each part is documented.
**Sources**: `cmd/api/main.go`, `cmd/bootstrap/register.go`, `frontend/electron/main.ts`, `frontend/electron/backend.ts`, `frontend/electron/rpcClient.ts`, `frontend/electron/preload.cjs`, `internal/adapter/grpc/*.go`, `internal/service/requestruntime/*.go`, `internal/service/scriptruntime/*.go`, `frontend/src/layout/hooks/useSendRequest.ts`, `deployment/desktop/setup.iss`, `frontend/testing/fixtures/launchApp.ts`
**Last updated**: 2026-12-22

---

> [!IMPORTANT]
> **Status: complete (Phases 0–5).** An audit on 2026-12-22 found two Linux/macOS lifecycle bugs (the `READY` `Sync()` panic and an unbounded crash-restart loop) and a response-decoding gap. All three are fixed. The Go tests, `buf lint`, `tsc`, the Electron unit tests, and all 22 Electron Playwright tests pass on Linux.

## 1. Why

The original idea was "bypass CORS", but CORS was never the real driver: Electron already disabled `webSecurity`, and the Vite dev server proxied requests. The reasons that held up:

1. **Transport fidelity**: Chromium drops or rewrites `Host`, `Cookie`, `User-Agent`, `Origin`, `Accept-Encoding`, and `Content-Length`, and it hides the negotiated protocol, redirects, TLS, and proxy settings.
2. **Security**: the renderer shows untrusted responses, so it should run with `webSecurity: true`. The old backend was unauthenticated on `0.0.0.0:APP_PORT` with `Access-Control-Allow-Origin: *`.
3. **Process ownership**: a child process runs as the logged-in user. The old Windows service ran as `LocalSystem` and needed `sc.exe` in the installer.
4. **Headless reuse**: execution lives in Go and no longer depends on React.

## 2. Resulting architecture

```mermaid
flowchart LR
  R["Renderer (React + Redux + React Query)"] -- "contextBridge: rpc.invoke / rpc.stream" --> M["Electron Main (backend.ts lifecycle + rpcClient.ts @grpc/grpc-js)"]
  M -- "spawn, READY {grpcPort}, stdin EOF" --> G["Go child process (cmd/api)"]
  M -- "gRPC + Bearer launch token metadata" --> G
  G --> A["internal/adapter/grpc (thin handlers, mapError, RefreshHub)"]
  A --> U["Usecases (collection, restrequest, documentation, project, ...)"]
  A --> RT["internal/service/requestruntime (pipeline + net/http)"]
  RT --> SR["internal/service/scriptruntime (Extism + scripthost.wasm)"]
```

- The renderer runs with `contextIsolation: true`, `nodeIntegration: false`, and `webSecurity: true`. It has no network access to the backend and never sees the token.
- `@grpc/grpc-js` only runs in Main. Electron 35's sandbox blocks it in the preload, as Phase 0 showed.
- Expected runtime failures (target network errors, script errors) are successful RPC replies with error fields, never gRPC errors.

## 3. Phase outcomes

| Phase | Outcome | Documented in |
|---|---|---|
| 0 · Gate spikes | GO. gRPC over `127.0.0.1:0` + token, and Extism QuickJS `eval` in pure Go, both passed. | [[decisions/runtime-phase0-spike-results]] |
| 1 · Child process | `cmd/api` spawned by Main, `READY` handshake, launch-token auth, bounded same-port restart, stdin-EOF shutdown, installer service removal + ACLs. | [[decisions/electron-managed-backend-process]] |
| 2 · Script engine | `scriptruntime` with embedded `scripthost.wasm`, 5 s / 64 MiB limits, fresh instance per run, golden parity suite. | [[decisions/extism-wasm-script-runtime]] |
| 3 · Request runtime | `requestruntime` covers vars, mocks, path vars, auth, all body modes, restricted headers, decoding, and atomic variable persistence. `useSendRequest.ts` is now a thin caller. | [[decisions/go-request-runtime]] |
| 4 · gRPC migration | 8 `.proto` services cover all former REST routes and Socket.IO events. `buf` codegen for Go + TS, typed Main bridge, `RefreshHub` streams. | [[decisions/grpc-ipc-contract]] |
| 5 · Hardening & E2E | `webSecurity: true`, CORS / cert / Vite-proxy workarounds removed, `useScriptRunner.ts` and `cmd/windows` deleted, `RuntimeService.RunPreScript` added, 11 Playwright specs launch Electron via `_electron.launch`. | [[concepts/frontend/playwright-component-coverage]], [[decisions/grpc-ipc-contract]] |

## 4. Resolved decisions

1. **gRPC scope**: migrate every endpoint and socket module. No REST fallback is left.
2. **IPC transport**: `127.0.0.1:0` + per-launch metadata token. Windows named pipes were skipped.
3. **E2E and dev**: browser-only Vite dev mode was dropped. Playwright launches the Electron app.
4. **Data directory on upgrade**: keep `{commonappdata}\Apitester` and grant users modify ACLs.
5. **Script sandbox**: Extism QuickJS WASM (5 s, 64 MiB / 1024 pages, synchronous scripts). The `goja` / raw-QuickJS fallback wasn't needed.
6. **Platforms**: Windows first, macOS next. Pure-Go `darwin/arm64` builds work, and the Linux/macOS lifecycle bugs above are fixed.

## 5. Constraints that still apply

- **Layer boundaries**: `cmd/` (composition root) → `internal/adapter/grpc/` (binding, mapping, error translation) → `internal/service/` (business logic) → `internal/domain/` and `pkg/db`. See [[patterns/backend/grpc-server-composition]] and [[patterns/grpc/example-of-grpc-service-module]].
- **Usecase rules**: [[patterns/usecase/usecase-rules-of-engagement]] (error wrapping, parameter and return limits, 4-line helper extraction, caller-context propagation).
- **Single writer**: BoltDB takes an exclusive lock. Electron's single-instance lock and the 3 s open timeout keep it safe.
- **Debounced editor state**: the runtime receives the in-memory request snapshot, not what's on disk ([[decisions/debounced-request-config-mutations]]).
- **Frontend**: strict TypeScript. Bridge calls stay in feature `services/` ([[patterns/frontend/rpc-service-and-query-hook-wiring]]).

## Related pages

- [[decisions/runtime-phase0-spike-results]]
- [[decisions/electron-managed-backend-process]]
- [[decisions/extism-wasm-script-runtime]]
- [[decisions/go-request-runtime]]
- [[decisions/grpc-ipc-contract]]
- [[decisions/desktop-production-build]]
- [[decisions/github-release-updates]]
- [[concepts/base-url-lifecycle]]
- [[concepts/backend/postman-prerequest-script-dto]]
- [[patterns/grpc/index]]
- [[decisions/index]]
- [[tasks/backlog]]
