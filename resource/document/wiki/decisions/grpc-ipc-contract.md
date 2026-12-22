# gRPC IPC Contract and Electron Main Bridge (`internal/adapter/grpc`)

**Summary**: Strongly typed Protobuf v1 contracts (`proto/apitester/v1/*.proto`), `buf` codegen for Go (`protoc-gen-go`, `protoc-gen-go-grpc`) and TypeScript (`ts-proto`), Electron Main `@grpc/grpc-js` channel management, bidirectional mappers, and server-streaming `RefreshHub` fan-out.
**Sources**: `buf.yaml`, `buf.gen.yaml`, `proto/apitester/v1/*.proto`, `internal/adapter/grpc/*.go`, `frontend/electron/rpcClient.ts`, `frontend/electron/backend.ts`, `frontend/electron/preload.cjs`, `frontend/src/rpc/client.ts`, `frontend/src/rpc/contracts.ts`, `frontend/src/rpc/mappers.ts`, `cmd/bootstrap/register.go`
**Last updated**: 2026-12-22

---

## Contract & Codegen Architecture

1. **Protobuf Sources (`proto/apitester/v1/`)**:
   - `types.proto`: Shared domain and Postman schema messages (`Project`, `Collection`, `ActiveCollection`, `CollectionVar`, `CollectionItem`, `Request`, `RequestURL`, `RequestBody`, `ReqAuth`, `CollectionResponse`, `RequestResponse`, `VariableMutation`, `ScriptResponseInput`, `ScriptLog`, `ScriptTestResult`, `ScriptResultEntry`).
   - Freeform JSON fields (`RequestBody.file`, `RequestBody.graphql`, `RequestBody.options`, `EventScript.src`, `SocketMessage.args`, `ScriptResponseInput.data`, `ScriptResultEntry.data`) use `google.protobuf.Value` / `google.protobuf.Struct`. Variable delete-vs-empty distinction uses `VariableMutation { string key; optional string value; }`.
   - 8 service files (`project.proto`, `environment.proto`, `testsuits.proto`, `tree.proto`, `runtime.proto`, `collection.proto`, `restrequest.proto`, `documentation.proto`) cover all 54 former REST routes, all 19 Socket.IO operations/events, and the `RuntimeService.RunPreScript` dry-run RPC added in Phase 5, with strict `buf lint` (`STANDARD`) compliance.
2. **Codegen (`buf generate`, no standalone `protoc` required)**:
   - Go: `protoc-gen-go` v1.36.12 + `protoc-gen-go-grpc` v1.6.2 → `internal/adapter/grpc/gen/apitester/v1/` (`CGO_ENABLED=0`). Generated code is committed. Re-running `buf generate` with these plugin versions should give no diff (checked 2026-12-22).
   - TypeScript: `ts-proto` (`outputServices=grpc-js`, `env=node`, `useOptionals=messages`, `forceLong=number`, `enumsAsLiterals=true`, `importSuffix=.js`) → `frontend/electron/rpc/gen/`.
3. **Renderer ↔ Preload ↔ Main Isolation**:
   - Electron Main (`frontend/electron/rpcClient.ts`) keeps an explicit `RPC_METHODS` registry (`methodSpec(<Service>Service.<method>, <Method>Request)`). Calls to unlisted methods fail with `Unknown gRPC method`, so the renderer can only reach methods that are listed. Main owns one shared `@grpc/grpc-js` channel over `127.0.0.1:<grpcPort>` (`32 MiB` message limit, `authorization: Bearer <APITESTER_LAUNCH_TOKEN>` metadata per call) and exposes `rpc-invoke`, `rpc-cancel`, `rpc-get-state`, `rpc-state`, and `rpc-stream-open`/`close` handlers.
   - `preload.cjs` exposes `window.electronAPI.rpc = { invoke, cancel, getState, onStateChange, stream }`.
   - `frontend/src/rpc/contracts.ts` & `client.ts` import generated interfaces via `import type` only so Vite (`verbatimModuleSyntax` + `erasableSyntaxOnly`) never bundles `@grpc/grpc-js`.
   - `frontend/src/rpc/mappers.ts` and `internal/adapter/grpc/*_mapper.go` preserve legacy UI DTO conventions (`snake_case` on `Collection`/`Project`, `_postman_previewlanguage`, ISO date strings) and Go service structs without churning usecases or UI components.
4. **Error Mapping, Cancellation & Streaming**:
   - `internal/adapter/grpc/errors.go`: `localerror.InvalidDataError` → `InvalidArgument`, `context.Canceled` → `Canceled`, `DeadlineExceeded` → `DeadlineExceeded`, unexpected errors → `Internal` (logged server-side). `RuntimeService.Execute` preserves target network/script failures inside HTTP-200-equivalent `ExecuteResponse` replies.
   - `RefreshHub[T]` fans out `CollectionService.WatchCollectionRefresh` and `DocumentationService.WatchDocumentationRefresh` events non-blockingly across concurrent streams and cleans up on `ctx.Done()` or Electron `webContents` `did-start-navigation`/`destroyed`.
   - gRPC is the only transport between Electron and Go. Phase 4 deleted the old Gin controllers, Socket.IO adapters, their middleware and payload packages, and the renderer's `axios` / app Socket.IO clients. Electron Main's `socketSessions.ts`, the user-facing WebSocket/Socket.IO *request* feature, is separate and still exists.

See [[patterns/grpc/example-of-grpc-service-module]] for the step-by-step workflow to add an RPC, and [[patterns/frontend/rpc-service-and-query-hook-wiring]] for renderer usage.

---

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[patterns/grpc/example-of-grpc-service-module]]
- [[patterns/backend/grpc-server-composition]]
- [[patterns/frontend/rpc-service-and-query-hook-wiring]]
- [[decisions/electron-managed-backend-process]]
- [[decisions/go-request-runtime]]
- [[decisions/desktop-production-build]]
- [[decisions/index]]
- [[tasks/backlog]]
