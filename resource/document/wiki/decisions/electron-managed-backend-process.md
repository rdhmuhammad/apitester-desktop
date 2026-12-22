# Electron-Managed Go Backend Child Process

**Summary**: Architecture, launch-token authentication, lifecycle and restart policy, installer upgrade migration, and multi-user limitations for spawning `cmd/api` as an Electron-managed child process.
**Sources**: `cmd/api/main.go`, `shared/api/api.go`, `shared/api/default.go`, `pkg/middleware/token.go`, `pkg/db/bbolt.go`, `frontend/electron/backend.ts`, `frontend/electron/main.ts`, `deployment/desktop/setup.iss`
**Last updated**: 2026-12-06

---

## Context and Decision

Starting in Phase 1 (`runtime-p1-child-process`), Electron Main spawns and owns the Go backend (`cmd/api`) directly under the logged-in user instead of registering the `Apitester-backend` Windows service (`cmd/windows`) on `0.0.0.0:APP_PORT`.

- **Loopback + launch token**: Go binds `127.0.0.1:0` and requires `Authorization: Bearer <token>` via `middleware.RequireToken` (sourced from `APITESTER_LAUNCH_TOKEN` in the child environment, never CLI argv).
- **Main-only token injection**: Electron Main registers `session.defaultSession.webRequest.onBeforeSendHeaders` and attaches the Bearer token only when `isBackendRequest(details.url, backend.baseUrl)` matches the backend HTTP/WS origin. The renderer (`preload.cjs` and React) never reads or holds the launch token.
- **Orphan-proof lifecycle**: Go reads stdin under `--exit-on-stdin-eof` and routes EOF into the same 5 s graceful `Shutdown` context used for `SIGINT`/`SIGTERM`, closing `bbolt`, Socket.IO, and watchers cleanly even if Electron terminates abruptly. Electron `app.requestSingleInstanceLock()` prevents concurrent instances from racing on `collection.db`.
- **Same-port restart**: On unexpected Go exit while Electron is not quitting, `backend.ts` restarts the child on the **same locked port** with the **same token** up to 3 attempts (`500 ms` / `1000 ms` / `2000 ms` backoff) so existing renderer URLs stay valid. After 3 failed restarts, Main shows an error dialog and quits.
- **Dev & GoLand debugging**: `APITESTER_EXTERNAL_BACKEND_URL` (with optional `APITESTER_LAUNCH_TOKEN`) bypasses child spawning in Electron so GoLand can launch `cmd/api` on a fixed port (e.g., `--listen 127.0.0.1:50051`) for breakpoint debugging.

```mermaid
sequenceDiagram
  participant M as Electron Main (backend.ts)
  participant G as Go cmd/api
  participant R as Renderer
  M->>M: requestSingleInstanceLock(), generate 32-byte hex token
  M->>G: spawn --env ... --listen 127.0.0.1:0 --handshake-stdout --exit-on-stdin-eof
  G->>G: open BoltDB (3s lock timeout), bind 127.0.0.1:0
  G-->>M: stdout READY {"port":N}
  M->>M: inject Authorization on HTTP/WS via webRequest.onBeforeSendHeaders
  M->>R: createWindow (--apitester-backend-url=http://127.0.0.1:N)
  Note over M,G: before-quit closes stdin -> Go runs graceful Shutdown
```

---

## Installer Migration and Multi-User Limitation

- `deployment/desktop/setup.iss` no longer prompts for `APP_PORT` or installs `Apitester-backend` via `sc.exe`.
- On upgrade from `v0.2.x`–`v0.5.0`, the installer still stops and deletes any pre-existing `Apitester-backend` service, kills any lingering `apitester-backend.exe` process, and keeps `{commonappdata}\Apitester` data intact for backward compatibility.
- Because service-era files under `ProgramData\Apitester` were created by `LocalSystem`, the installer grants `Users:Modify` (`*S-1-5-32-545:(OI)(CI)M`) recursively via `[Dirs]` and `icacls` so user-owned Go processes can write to `collection.db` and `debug.log`.
- **Known limitation**: Multiple Windows users on the same machine share `{commonappdata}\Apitester\data\collection.db`. `pkg/db/bbolt.go` enforces a `3 s` `bbolt.Open` lock timeout so a second concurrent user receives an explicit startup error rather than hanging indefinitely.

---

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[decisions/desktop-production-build]]
- [[decisions/runtime-phase0-spike-results]]
- [[decisions/index]]
- [[tasks/backlog]]
