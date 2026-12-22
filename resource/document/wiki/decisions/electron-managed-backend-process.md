# Electron-Managed Go Backend Child Process

**Summary**: Electron Main spawns `cmd/api` as a child process under the logged-in user. This page covers the stdout `READY` handshake, launch-token authentication over gRPC metadata, the bounded same-port restart policy, the shutdown guarantees, and the installer upgrade migration.
**Sources**: `cmd/api/main.go`, `cmd/api/main_test.go`, `shared/api/api.go`, `internal/adapter/grpc/server.go`, `internal/adapter/grpc/interceptor.go`, `pkg/db/bbolt.go`, `frontend/electron/backend.ts`, `frontend/electron/backend.test.mjs`, `frontend/electron/main.ts`, `frontend/electron/rpcClient.ts`, `deployment/desktop/setup.iss`
**Last updated**: 2026-12-22

---

## Context and Decision

Electron Main owns the Go backend (`cmd/api`) and runs it as the logged-in user. This replaced the `Apitester-backend` Windows service (`cmd/windows`, removed), which ran as `LocalSystem` on `0.0.0.0:APP_PORT`.

```mermaid
sequenceDiagram
  participant M as Electron Main (backend.ts)
  participant G as Go cmd/api
  participant R as Renderer
  M->>M: requestSingleInstanceLock(), token = randomBytes(32) hex
  M->>G: spawn --env <file> --grpc-listen 127.0.0.1:0 --handshake-stdout --exit-on-stdin-eof (env APITESTER_LAUNCH_TOKEN)
  G->>G: open BoltDB (3 s lock timeout), bind 127.0.0.1:0
  G-->>M: stdout READY {"grpcPort":N}
  M->>M: createGrpcRpcClient(127.0.0.1:N, token), registerRpcIPC
  M->>R: createWindow (renderer only sees window.electronAPI.rpc)
  R->>M: rpc-invoke / rpc-stream-open
  M->>G: gRPC + metadata authorization: Bearer <token>
  Note over M,G: before-quit ends stdin, Go shuts down gracefully (5 s), force-kill after 3 s
```

## Handshake

- With `--handshake-stdout`, `os.Stdout` is redirected to stderr before loggers start. The only stdout line is `READY {"grpcPort":N}`. `parseReadyLine` rejects anything else, including a port outside `1..65535`.
- The handshake times out after 10 s (`handshakeTimeoutMs`). The last 4 KiB of stderr goes into the startup error dialog.
- **The `READY` flush is best-effort.** `writeReadyLine` ignores the error from `os.File.Sync()`. `os.File` writes are unbuffered, so the line has already reached the pipe, and `fsync` on a pipe returns `EINVAL` on Linux/macOS. Before this fix (2026-12-22), the backend panicked right after `READY` on those platforms, so the app never connected and the E2E suite failed.

## Launch-token authentication

- The token reaches Go only through the child's environment (`APITESTER_LAUNCH_TOKEN`), never through argv.
- `grpcadapter.NewServer` adds unary and stream interceptors (and an unknown-service handler) that require `authorization: Bearer <token>` metadata, compared in constant time. Missing or wrong tokens get `Unauthenticated`.
- Only Electron Main holds the token. It attaches it as metadata on every call in `rpcClient.ts`. The renderer and `preload.cjs` never see it, and there is no HTTP origin to protect any more.

## Restart policy

`frontend/electron/backend.ts`, constants `BACKOFF_MS = [500, 1000, 2000]`, `MAX_RESTART_ATTEMPTS = 3`, `STABLE_UPTIME_MS = 10 s`:

- When Go exits unexpectedly (not during `stop()`), Main respawns it on the **same locked port** with the **same token**. The existing gRPC channel then reconnects without any renderer change.
- A restart attempt fails if either:
  - the respawn never reaches `READY`, or
  - **the respawned child reaches `READY` but exits before 10 s of stable uptime.** The second case was added on 2026-12-22. Before that, a crash-after-`READY` loop restarted every 500 ms forever and never showed the error.
- After 10 s of stable uptime the failure count resets to 0.
- After 3 failed attempts, `onFatalError` runs. Main shows "Apitester Backend Error" and quits.
- `stableUptimeMs` can be overridden in `StartBackendOptions` (used by tests).

## Shutdown and orphan protection

- `app.requestSingleInstanceLock()` stops a second instance from racing on `collection.db`.
- On `before-quit`, Main unregisters the RPC IPC handlers, closes the gRPC client, and calls `backend.stop()`. That ends Go's stdin and waits for exit, then force-kills after 3 s (`taskkill /T /F` on Windows, `SIGKILL` elsewhere).
- Go's `--exit-on-stdin-eof` treats stdin EOF like `SIGINT`/`SIGTERM`. It runs the same 5 s graceful `Shutdown` (`GracefulStop`, then close the watcher, BoltDB, and logger), so Go exits even when Electron is killed hard.
- `pkg/db/bbolt.go` opens BoltDB with a 3 s lock timeout. A second process gets a clear startup error instead of hanging.

## Development and debugging

- **External backend**: set `APITESTER_EXTERNAL_GRPC_ADDR` (e.g. `127.0.0.1:50051`) and, optionally, `APITESTER_LAUNCH_TOKEN`, then start `go run ./cmd/api --grpc-listen 127.0.0.1:50051` from GoLand. Main skips spawning and connects to that address.
- `resolveBackendPaths` picks the binary and env file. In dev that's `frontend/dist-backend/apitester-backend[.exe]` + `.env.stag`. Packaged, it's the binary next to the app executable (or `PORTABLE_EXECUTABLE_DIR`) + `.env.prod`. When a different target `platform` is given, it uses that platform's path rules, so Windows layouts resolve correctly on Linux/macOS hosts.

## Installer migration and multi-user limitation

- `deployment/desktop/setup.iss` no longer asks for `APP_PORT` or installs a service.
- On upgrade from `v0.2.x`–`v0.5.0`, it stops and deletes any existing `Apitester-backend` service, kills a leftover `apitester-backend.exe`, and keeps `{commonappdata}\Apitester` data.
- Service-era files under `ProgramData\Apitester` were created by `LocalSystem`. The installer grants `Users:Modify` (`*S-1-5-32-545:(OI)(CI)M`) recursively through `[Dirs]` and `icacls`, so the user-owned Go process can write `collection.db` and logs.
- **Known limitation**: multiple Windows users on one machine share `{commonappdata}\Apitester\data\collection.db`. With the 3 s lock timeout, a second concurrent user gets an explicit startup error.

## Verification

- `cmd/api/main_test.go`: builds the real binary and checks the `READY` handshake, `Unauthenticated` for missing or wrong tokens, an authenticated call, and clean exit on stdin EOF.
- `frontend/electron/backend.test.mjs`: `READY` parsing, cross-platform path resolution, the crash-after-`READY` cap (initial spawn + 3 restarts, then a fatal error), and a real spawn with token auth, cancellation, streaming, and stop.

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[decisions/grpc-ipc-contract]]
- [[decisions/desktop-production-build]]
- [[patterns/backend/grpc-server-composition]]
- [[decisions/index]]
- [[tasks/backlog]]
