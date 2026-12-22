# Extism WASM Script Runtime (`scriptruntime`)

**Summary**: Pure-Go QuickJS WebAssembly script execution engine (`internal/service/scriptruntime`) powered by `extism-js` and `wazero`, providing bounded `5 s` / `64 MiB` sandboxed execution for pre-request and post-request Postman scripts.
**Sources**: `internal/service/scriptruntime/dto.go`, `internal/service/scriptruntime/engine.go`, `internal/service/scriptruntime/usecase.go`, `internal/service/scriptruntime/scripthost/index.js`, `internal/service/scriptruntime/scripthost/build.mjs`, `internal/service/scriptruntime/parity_test.go`, `frontend/src/layout/hooks/useScriptRunner.ts`
**Last updated**: 2026-12-06

---

## Architecture & Build Pipeline

- **Embedded WASM guest (`scripthost.wasm`)**: `internal/service/scriptruntime/scripthost/index.js` extracts the Postman Collection SDK v2.1 classes (`Url`, `HeaderList`, `PropertyList`, `RequestAuth`, `RequestBody`), Chai BDD `pm.expect` / `pm.response.to` assertions, `pm.test`, `pm.info`, `pm.execution`, variable scopes, `CryptoJS` (`crypto-js`), and `btoa`/`atob` helpers from `useScriptRunner.ts`.
- **Build command**: `node build.mjs` inside `internal/service/scriptruntime/scripthost/` bundles `index.js` via `esbuild` (`--format=cjs --target=es2020`) and compiles `scripthost.wasm` (~`3.58 MB`) via `extism-js` + `wasm-opt`, recording normalized LF source hashes in `scripthost.sha256`. Committing `scripthost.wasm` allows `go build`, `go test`, GoLand, and GitHub Actions CI to remain zero-setup; `TestScriptHostWasmFreshness` fails if `index.js` or `index.d.ts` changes without rebuilding.
- **Single guest entrypoint (`run`)**: Accepts `"mode": "prerequest" | "postrequest"` and reuses `restrequest.RequestResponse` directly so Phase 3 (`requestruntime`) avoids duplicate DTO mappers.

## Runtime Guarantees & QuickJS Fixes

1. **Pure-Go execution**: Uses `github.com/extism/go-sdk` v1.7.1 + `github.com/tetratelabs/wazero` v1.9.0 (`CGO_ENABLED=0`), cross-compiling cleanly for Windows and `darwin/arm64`.
2. **Real wall clock & CSPRNG**: Every fresh `CompiledPlugin.Instance` passes `wazero.NewModuleConfig().WithSysWalltime().WithSysNanotime().WithRandSource(rand.Reader)` (Extism's default config leaves walltime at epoch `0` and RNG zero-seeded). Additionally, `run()` overrides `Math.random` with `crypto.getRandomValues` because `extism-js`'s `wizer` snapshot otherwise freezes QuickJS's initial build-time PRNG seed across fresh instances.
3. **Isolation**: Compiled with `EnableWasi: true` (required by `extism-js`'s `wasi_snapshot_preview1` import) and `AllowedPaths: nil` / `AllowedHosts: nil`. `fetch`, `XMLHttpRequest`, `WebSocket`, `importScripts`, `require('fs')`, `process`, and host `Http.request` calls are blocked or trapped (`"not allowed"`).
4. **Bounded execution & fresh instances**: `sync.Once` compiles the module once using `context.Background()` (preventing one canceled caller from poisoning `compileOnce`), while each script runs in a fresh `CompiledPlugin.Instance` capped at `1024` WASM pages (`64 MiB`) and `5 s` via `WithCloseOnContextDone(true)`.
5. **Error isolation**: JS runtime errors, timeouts, and guest `"out of memory"` traps return `OK: false`, `Error`, and partial `Logs`/`Tests` with `err == nil`; caller cancellations and host failures wrap through `u.errHandler.ErrorReturn(err)`.

## Parity Verification

`parity_test.go` (`TestUsecase_GoldenParityWithWebWorker`) executes `testdata/run_webworker_oracle.mjs` directly against `frontend/src/layout/hooks/useScriptRunner.ts` inside Node `vm` and asserts identical `OK`, `Error`, `Result`, normalized `Mutations`, `SkipRequest`, `NextRequest`, `Logs`, `Tests`, and mutated `Request` DTOs across 8 pre-request and post-request scenarios.

---

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[decisions/runtime-phase0-spike-results]]
- [[concepts/backend/postman-prerequest-script-dto]]
- [[patterns/usecase/usecase-rules-of-engagement]]
- [[decisions/index]]
- [[tasks/backlog]]
