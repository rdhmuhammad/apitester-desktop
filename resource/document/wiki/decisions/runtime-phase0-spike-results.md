# Phase 0 Spike Results (`runtime-p0-spikes`)

**Summary**: Empirical validation results and Go/No-Go verdict for the Phase 0 spikes covering Electron-spawned Go gRPC IPC (S1) and Extism/QuickJS WASM script execution in pure Go (S2).
**Sources**: `spike/s1-grpc-ipc/` and `spike/s2-extism/` (throwaway spike code, no longer in the repository), `decisions/go-runtime-electron-ipc-and-grpc-migration`
**Last updated**: 2026-12-22

---

> [!NOTE]
> **Verdict: GO for Phases 1–5.** Both S1 (Electron–Go gRPC IPC) and S2 (`extism-js` + `extism/go-sdk` on `wazero`) passed all gate criteria without requiring fallback engines.
>
> This page is a historical record of the gate measurements, all taken on Windows. The spike code was deleted after the gate. The production designs are in [[decisions/electron-managed-backend-process]] and [[decisions/extism-wasm-script-runtime]]. The production handshake is `READY {"grpcPort":N}` (the token stays in Main and is never echoed back), and the `READY` flush must tolerate `fsync` failing on a pipe on Linux/macOS, which the Windows-only S1 run didn't exercise.

## 1. Spike S1 — Electron–Go gRPC IPC (`spike/s1-grpc-ipc`)

Tested with Electron `35.7.5`, `@grpc/grpc-js` `1.14.7`, Go `1.26.0` (`CGO_ENABLED=0`), and `buf` `1.76.0` over `127.0.0.1:0` with a per-launch 32-byte hex metadata token.

| # | Check | Criterion | Measured Result | Status |
|---|---|---|---|---|
| 1 | Handshake | `READY {port,token}` parsed `< 2 s` | `164.73 ms` (`port: 58634`) | **PASS** |
| 2 | Unauthenticated call | Rejected with `UNAUTHENTICATED` | Status code `16` (`UNAUTHENTICATED`) | **PASS** |
| 3 | Unary throughput (1000 calls) | Stable loopback round-trip | `p50: 0.822 ms`, `p95: 2.478 ms`, `p99: 4.751 ms` | **PASS** |
| 4 | Server stream & cancel | 100 ordered events; cancel stops server `ctx` | `100` ordered, `watchCanceled: true` (`19 ms`) | **PASS** |
| 5 | Cancel unary (`Slow`) | Server `ctx.Done()` fires `< 200 ms` | `2.57 ms` | **PASS** |
| 6 | Renderer / Preload path | `contextIsolation: true`, `nodeIntegration: false` | `contextBridge` `invoke`/`stream` passed (`5` events); `require('@grpc/grpc-js')` inside Electron 35 preload failed (`module not found: @grpc/grpc-js`) | **PASS** |
| 7 | Normal quit | Go child exits after `app.quit()` | Exited cleanly (`goPid: 23216`) | **PASS** |
| 8 | Hard kill (`taskkill /F`) | Go exits via `--exit-on-stdin-eof` `< 2 s` | Exited in `687 ms` | **PASS** |
| 9 | Large payload (20 MB) | Unary response with `32 MB` msg cap | `20,971,520 bytes` in `235.14 ms` | **PASS** |
| 10 | macOS cross-compile | `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64` | Compiled cleanly | **PASS** |

### S1 Key Findings for Phase 1 & Phase 4
1. **Main-only gRPC confirmed:** Electron 35's default sandbox blocks `require("@grpc/grpc-js")` inside `preload.cjs`. Keeping `@grpc/grpc-js` exclusively in Electron Main behind a narrow `contextBridge` (`invoke` / `stream`) is mandatory.
2. **Electron `window-all-closed` lifecycle trap:** If all `BrowserWindow`s close/destroy without a `window-all-closed` guard, Electron triggers `will-quit` and kills the Go child mid-RPC. Production lifecycle must only terminate Go on actual app shutdown.
3. **Orphan guard verified:** Draining `os.Stdin` via `--exit-on-stdin-eof` reliably terminates the Go process within ~`687 ms` even after `taskkill /F` on Electron.

---

## 2. Spike S2 — Extism QuickJS Script Sandbox (`spike/s2-extism`)

Tested with `extism-js` `1.6.1`, `esbuild` `0.25.12` (`--format=cjs --target=es2020`), `wasm-opt` `version 134`, `github.com/extism/go-sdk` `v1.7.1`, and `wazero` `v1.9.0`.

| # | Check | Criterion | Measured Result | Status |
|---|---|---|---|---|
| 1 | Pure-Go build | `CGO_ENABLED=0` Windows + `darwin/arm64` | Both `go vet` and `go build` passed | **PASS** |
| 2 | Dynamic `eval` | Execute arbitrary JS string via `new Function` | `pm.variables.set('a', 1+1)` returned mutation `"2"` | **PASS** |
| 3 | Bundled `crypto-js` | HMAC-SHA256 matches Go `crypto/hmac` | Passed via both `require('crypto-js')` and global `CryptoJS` | **PASS** |
| 4 | Postman SDK shim | Load slice (`Url`, `HeaderList`) + measure `.wasm` | Passed; `scripthost.wasm = 3,301,192 bytes` (~`3.15 MiB`, `dist/index.js = 218.0 kb`) | **PASS** |
| 5 | JSON & Unicode round-trip | Multi-byte UTF-8 and emojis intact | `"Halo 🚀 世界 — café ✓"` matched | **PASS** |
| 6 | Timeout (`5 s`) | Abort `while(true){}` via `WithCloseOnContextDone(true)` | Aborted at `5.0006357 s` (`module closed with context deadline exceeded`) | **PASS** |
| 7 | Memory cap (`64 MB`) | `MaxPages: 1024` contains allocation bomb | Returned guest error `"out of memory"`, host intact | **PASS** |
| 8 | Latency profile | Warm call `< 20 ms` | `compile: 1.332 s` (once), `coldInst: 2.05 ms`, `firstCall: 2.28 ms`, `warmReusedAvg: 682.3 µs`, `freshInstAvg: 3.81 ms` | **PASS** |
| 9 | Sandbox isolation | No host FS, env, or outbound HTTP | `process`/`Deno`/`fs`/`Config.get('PATH')` blocked/nil; `fetch`/`Http.request` trapped at host (`"not allowed"`) | **PASS** |
| 10 | Pool hygiene | Clean execution after timeout & OOM | Fresh `CompiledPlugin.Instance` succeeded after both traps | **PASS** |

### S2 Key Findings for Phase 2
1. **Fresh instance per script run is viable and safer:** Instantiating a fresh `CompiledPlugin.Instance` takes only ~`3.8 ms`, completely avoiding cross-request global state leaks or post-trap VM corruption.
2. **Do not pass `CryptoJS` as a `new Function` parameter name:** QuickJS rejects `const CryptoJS = require('crypto-js')` with `SyntaxError: invalid redefinition of parameter name` if `CryptoJS` is in the `new Function` arg list. Attach `CryptoJS` to `globalThis` instead and only pass `("pm", "require", "console")`.
3. **CJS bundle format required for `extism-js`:** `esbuild` must emit `--format=cjs` (`module.exports = { run }`), as `extism-js` rejects top-level `export` statements (`unsupported keyword: export`).
4. **`EnableWasi: true` is required, and safe when empty:** `extism-js` imports `wasi_snapshot_preview1`; keeping `AllowedPaths: nil` and `AllowedHosts: nil` enforces empty FS and traps any `fetch`/`Http.request` call at the Extism host boundary.

---

## 3. Open Decisions Resolved

1. **gRPC Scope:** Migrate all 53 endpoints + 3 Socket.IO modules (Phases 0–5).
2. **IPC Wire Transport:** `127.0.0.1:0` + per-launch metadata token (Windows named pipes skipped).
3. **E2E & Dev Gateway:** Shut down browser-only Vite dev; focus on Electron app and migrate Playwright specs to `_electron.launch`.
4. **Data Directory on Upgrade:** Keep existing `{commonappdata}\Apitester` path for backward compatibility (grant user ACLs on upgrade).
5. **Script Sandbox Fallback & Limits:** Extism QuickJS WASM selected (`5 s` timeout, `64 MB` / `1024` WASM pages, sync-only parity first; fallback ladder `wazero` raw QuickJS -> `goja` not needed).
6. **Target Platforms:** Windows first, macOS planned soon (verified pure-Go `darwin/arm64` builds for both S1 and S2).
7. **Phase Ordering:** Confirmed `Phase 0 -> 1 -> 2 -> 3 -> 4 -> 5`, with Phase 0 Gate passed (**GO**).

---

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[decisions/index]]
- [[tasks/backlog]]
