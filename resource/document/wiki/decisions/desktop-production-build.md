# Desktop Production Build and Packaging Pipeline

**Summary**: Production build and packaging workflow for Apitester Desktop, including Electron-managed child-process backend compilation, in-place upgrades with legacy service cleanup, ProgramData ACLs, and optional user-data removal.
**Sources**: `cmd/api/main.go`, `frontend/package.json`, `frontend/electron/backend.ts`, `frontend/electron/rpcClient.ts`, `frontend/electron/main.ts`, `frontend/electron/preload.cjs`, `deployment/desktop/setup.iss`, `.github/workflows/release.yml`
**Last updated**: 2026-12-23

---

## Context and Decision

Apitester Desktop consists of two primary runtime binaries and an installer:
1. **Backend Child Process (`apitester-backend.exe`)**: A Go gRPC server built from `cmd/api/main.go`, spawned directly by Electron Main (`frontend/electron/backend.ts`) on `127.0.0.1:0` with `--grpc-listen`, `--handshake-stdout`, `--exit-on-stdin-eof`, `--env <path-to-.env.prod>`, and an environment-injected per-launch token (`APITESTER_LAUNCH_TOKEN`). See [[decisions/electron-managed-backend-process]] and [[decisions/grpc-ipc-contract]].
2. **Frontend UI (`apitester.exe`)**: An Electron application wrapping the React + Vite single-page application, packaged as a portable Win32 executable.
3. **Inno Setup Installer (`Apitester-Setup-vX.Y.Z.exe`)**: A Windows installer script (`deployment/desktop/setup.iss`) that copies the application binaries and configuration to `C:\Program Files\Apitester`, removes any legacy `Apitester-backend` service on upgrade, grants `Users:Modify` on `{commonappdata}\Apitester`, registers shortcuts, and launches the UI.

The packaging pipeline compiles both targets into `deployment/desktop/build/` and executes the Inno Setup compiler (`ISCC.exe`) to produce the standalone distribution installer in `deployment/desktop/installer/`.

---

## Build Steps

### 1. Build Backend (`apitester-backend.exe`)

Compile the cross-platform `cmd/api` entry point with stripped debug symbols:

```powershell
go build -ldflags="-s -w" -o deployment/desktop/build/apitester-backend.exe ./cmd/api
```

- **Entry point**: `cmd/api/main.go` accepts `--env`, `--grpc-listen`, `--handshake-stdout`, and `--exit-on-stdin-eof`. (`cmd/windows` was retired in Phase 5.)
- **Target path**: `deployment/desktop/build/apitester-backend.exe`.

### 2. Build Frontend (`apitester.exe`)

Compile the React frontend, compile Electron TypeScript sources, and run `electron-builder` to package the executable:

```powershell
cd frontend
pnpm build:electron:dist
cd ..
```

- **Underlying scripts** (from `frontend/package.json`):
  - `pnpm build`: Runs `vite build` to output `frontend/dist/`.
  - `tsc -p electron/tsconfig.json`: Compiles Electron main and worker processes.
  - `copy-preload`: Copies preload scripts into the dist directory.
  - `electron-builder --win`: Packages the application with `target: "portable"` and runs `afterPack.cjs` to apply version and icon metadata.
- **Output artifact**: `frontend/release/Apitester 0.2.0.exe`.

Copy the generated executable to the deployment staging directory:

```powershell
$version = (Get-Content frontend/package.json -Raw | ConvertFrom-Json).version
Copy-Item "frontend/release/Apitester $version.exe" -Destination "deployment/desktop/build/apitester.exe" -Force
```

### 3. Build Installer (`Apitester-Setup-vX.Y.Z.exe`)

Run the Inno Setup 6 compiler against `deployment/desktop/setup.iss`:

```powershell
$version = (Get-Content frontend/package.json -Raw | ConvertFrom-Json).version
& "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" "/DMyAppVersion=$version" deployment/desktop/setup.iss
```

- **Output artifact**: `deployment/desktop/installer/Apitester-Setup-vX.Y.Z.exe`.
- **Installer Actions**:
  - Installs files from `deployment/desktop/build/*` into `{app}` (`C:\Program Files\Apitester`).
  - Shows an **Upgrade options** page with an unchecked checkbox to clear saved data and logs from `{commonappdata}\Apitester`.
  - Stops and deletes any legacy `Apitester-backend` service from `v0.2.x`–`v0.5.0` upgrades, terminates any running `apitester-backend.exe` via `taskkill`, then overwrites application files in place and optionally clears user data.
  - Generates `{app}\.env.prod` with database and log paths under `{commonappdata}\Apitester` (no `APP_PORT`; port is ephemeral per Electron launch).
  - Creates the database and log directories under `{commonappdata}\Apitester` with `Users:Modify` permissions and applies `icacls` `*S-1-5-32-545:(OI)(CI)M` recursively so pre-existing service-owned files remain writable.
  - Electron Main spawns `{app}\apitester-backend.exe` beside `apitester.exe` (resolved via `PORTABLE_EXECUTABLE_DIR`), waits for `READY {"grpcPort":M}`, opens a shared `@grpc/grpc-js` channel over `127.0.0.1:M` with `Authorization: Bearer <token>` metadata per call, and bridges calls/streams to the renderer via `preload.cjs` (`electronAPI.rpc`).
  - Creates desktop and start menu shortcuts for `{app}\apitester.exe`.
  - Launches `{app}\apitester.exe` upon setup completion.
  - On uninstall: terminates `apitester-backend.exe` via `taskkill`, removes the code-written `{app}\.env.prod` (`[UninstallDelete]`), and prompts to purge `{commonappdata}\Apitester`.

### Staging variant

`pnpm build:electron:dist:staging` (electron-builder with `frontend/electron-builder.staging.cjs`, output `frontend/release-staging/Apitester Staging <version>.exe`) and `ISCC /DStaging` build **Apitester Staging**. It is a separate app with its own AppId, install and data folders, executable names (`apitester-staging.exe`, `apitester-staging-backend.exe`) and updater channel, and it never touches the legacy production service. The release workflow selects the variant from the tag (`vX.Y.Z-staging.N`). See [[decisions/staging-release-channel]].

---

## Development backend workflow

`pnpm dev:electron` compiles `cmd/api` into `frontend/dist-backend/` via `pnpm build:backend` and launches Electron Main, which spawns Go with `.env.stag` on `127.0.0.1:0`. Set `APITESTER_EXTERNAL_GRPC_ADDR` (and optionally `APITESTER_LAUNCH_TOKEN`) to attach Electron to an externally launched Go gRPC process (such as a GoLand debug session).

## Unified Build Automation Script

To execute the entire build and packaging workflow end-to-end in PowerShell:

```powershell
# 1. Build Backend
Write-Host "Building Backend..." -ForegroundColor Cyan
go build -ldflags="-s -w" -o deployment/desktop/build/apitester-backend.exe ./cmd/api
if ($LASTEXITCODE -ne 0) { throw "Backend build failed" }

# 2. Build Frontend & Electron
Write-Host "Building Frontend..." -ForegroundColor Cyan
Push-Location frontend
pnpm build:electron:dist
if ($LASTEXITCODE -ne 0) { Pop-Location; throw "Frontend build failed" }
Pop-Location

# Copy to deployment/desktop/build/apitester.exe
$version = (Get-Content frontend/package.json -Raw | ConvertFrom-Json).version
Copy-Item "frontend/release/Apitester $version.exe" -Destination "deployment/desktop/build/apitester.exe" -Force

# 3. Compile Inno Setup Installer
Write-Host "Compiling Inno Setup Installer..." -ForegroundColor Cyan
$version = (Get-Content frontend/package.json -Raw | ConvertFrom-Json).version
& "C:\Program Files (x86)\Inno Setup 6\ISCC.exe" "/DMyAppVersion=$version" deployment/desktop/setup.iss
if ($LASTEXITCODE -ne 0) { throw "Inno Setup compilation failed" }

Write-Host "Build complete: deployment/desktop/installer/Apitester-Setup-v$version.exe" -ForegroundColor Green
```

---

## Related pages

- [[decisions/electron-managed-backend-process]]
- [[decisions/index]]
- [[decisions/github-release-updates]]
- [[index]]
