# Extism WASM Script Runtime (`scriptruntime`)

**Summary**: Pure-Go QuickJS WebAssembly engine (`internal/service/scriptruntime`) built on `extism-js` and `wazero`. It runs pre-request and post-request Postman scripts in a sandbox limited to 5 s and 64 MiB, and it's the only place user scripts execute.
**Sources**: `internal/service/scriptruntime/dto.go`, `internal/service/scriptruntime/engine.go`, `internal/service/scriptruntime/usecase.go`, `internal/service/scriptruntime/usecase_test.go`, `internal/service/scriptruntime/parity_test.go`, `internal/service/scriptruntime/testdata/golden_oracle.json`, `internal/service/scriptruntime/scripthost/index.js`, `internal/service/scriptruntime/scripthost/build.mjs`, `internal/adapter/grpc/runtime.go`
**Last updated**: 2026-12-22

---

## Architecture and build

- **One generic guest, `scripthost.wasm`**: user scripts arrive at runtime, so compiling each one on the user's machine isn't possible. Instead, `scripthost/index.js` is compiled once and evaluates the incoming script string with `new Function`. It bundles:
  - the Postman Collection SDK v2.1 classes (`Url`, `HeaderList`, `PropertyList`, `RequestAuth`, `RequestBody`),
  - Chai-style `pm.expect` / `pm.response.to` assertions, `pm.test`, `pm.info`, `pm.execution`, and variable scopes,
  - `CryptoJS` (also via `require('crypto-js')`), `require('postman-collection')`, and `btoa`/`atob`.
- **Build**: run `node build.mjs` in `scripthost/`. It bundles with `esbuild` (`--format=cjs --target=es2020`), compiles with `extism-js` (`-i index.d.ts`), and writes a normalized-LF hash of `index.js` + `index.d.ts` to `scripthost.sha256`. `scripthost.wasm` (~3.6 MB) is committed and embedded with `go:embed`, so `go build` and `go test` need no JS toolchain. `TestScriptHostWasmFreshness` fails if the sources changed without a rebuild.
- **Single entry point `run`**, with `"mode": "prerequest" | "postrequest"`. It reuses `restrequest.RequestResponse` directly, so `requestruntime` needs no extra DTO mappers.
- **Callers**:
  - `requestruntime` uses it for the full send pipeline (see [[decisions/go-request-runtime]]).
  - `RuntimeService.RunPreScript` gives the Collection Manager a dry run of a pre-request script without sending a request.
  - The browser Web Worker runner (`useScriptRunner.ts`) was deleted in Phase 5.

## Runtime guarantees

1. **Pure Go**: `github.com/extism/go-sdk` v1.7.1 + `github.com/tetratelabs/wazero` v1.9.0. Builds with `CGO_ENABLED=0` for Windows and `darwin/arm64`.
2. **Real clock and CSPRNG**: each instance gets `WithSysWalltime().WithSysNanotime().WithRandSource(crypto/rand.Reader)`. Extism's defaults freeze walltime at epoch 0 and seed the RNG with zeros. `run()` also replaces `Math.random` with `crypto.getRandomValues`, because the `wizer` snapshot otherwise freezes QuickJS's build-time PRNG seed.
3. **Isolation**: `EnableWasi: true` (required by `extism-js`'s `wasi_snapshot_preview1` import) with no allowed paths or hosts. `fetch`, `XMLHttpRequest`, `WebSocket`, and `importScripts` are deleted before the user script runs. `require` only resolves `crypto-js` and `postman-collection`, and host HTTP calls trap with "not allowed".
4. **Bounded, fresh instances**: the module compiles once (`sync.Once`, using `context.Background()` so one cancelled caller can't break the shared compile). `Warmup` triggers that compile at startup. Each run gets a **fresh** instance capped at 1024 pages (64 MiB) and a 5 s timeout derived from the caller's `ctx`, with `WithCloseOnContextDone(true)`.
5. **Error isolation**:

| Situation | Result |
|---|---|
| Script throws | `OK: false`, `Error`, and the logs, tests, and mutations recorded before the throw |
| 5 s timeout | `OK: false`, `Error: "… timed out (5s)"` (no partial logs, the instance is gone) |
| Out of memory or other guest trap | `OK: false`, `Error` = trap message (wasm stack trace stripped) |
| Caller cancelled `ctx`, or a host failure | Go error through `u.errHandler.ErrorReturn` (gRPC `Canceled` / `Internal`) |

## Parity verification

`TestUsecase_GoldenParityWithWebWorker` (`parity_test.go`) replays 8 recorded scenarios from `testdata/golden_oracle.json`. They cover variables, CryptoJS, `btoa`, URL/header/body/auth mutations, skip and next-request, response assertions, failing tests, and an uncaught error. The test asserts identical `OK`, `Error`, `Result`, normalized `Mutations`, `SkipRequest`, `NextRequest`, `Logs`, `Tests`, and mutated `Request`.

The oracle was recorded from the old Web Worker runner before it was deleted, so it's now a frozen baseline. When behaviour changes on purpose, update the expected output in `golden_oracle.json` by hand.

Other tests in `usecase_test.go`:

- the empty-script fast path,
- the real walltime and CSPRNG,
- timeout, OOM, sandbox isolation, and a clean instance after each trap,
- partial logs and tests surviving a runtime throw.

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[decisions/go-request-runtime]]
- [[decisions/runtime-phase0-spike-results]]
- [[concepts/backend/postman-prerequest-script-dto]]
- [[patterns/usecase/usecase-rules-of-engagement]]
- [[decisions/index]]
- [[tasks/backlog]]
