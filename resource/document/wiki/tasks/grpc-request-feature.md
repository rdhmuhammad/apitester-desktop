# Feature Spec: gRPC Requests

**Summary**: Specification and task breakdown (GRPC-00 to GRPC-08) for a new **gRPC** request type: load the schema via server reflection or `.proto` files, pick a service method, edit the message as JSON, and send unary and streaming calls from the Go engine with metadata, TLS, deadlines, and scripts.
**Sources**: User request on 2026-12-25 (voice call: add GraphQL and gRPC request features in staging, write a backlog with specs and tasks in the wiki before coding); code read on `feat/migration-wassm` at `35640bf`: `internal/service/collection/dto.go`, `internal/service/restrequest/usecase.go`, `internal/service/requestruntime/*`, `frontend/electron/socketSessions.ts`, `frontend/src/pages/editor/components/SocketRequestEditor.tsx`, `frontend/src/layout/view/SidebarLayout.tsx`, `proto/apitester/v1/*.proto`, `go.mod`
**Last updated**: 2026-12-25 (all open questions decided)

---

## Goal

A user can add a gRPC request to a collection and point it at `host:port`. They load the services (server reflection or local `.proto` files), choose a method, fill the request message as JSON (with a generated template), and invoke it. Unary calls show the response message, status, and metadata. Streaming calls show a live transcript, like WebSocket. Variables, saved collections, and scripts work as they do for HTTP.

## Starting point (2026-12-25)

- Nothing gRPC-as-a-user-feature exists yet. (The app's *internal* Electron ↔ Go link is gRPC, which is unrelated but means `google.golang.org/grpc` v1.85.0 and `google.golang.org/protobuf` v1.36.12 are already dependencies.)
- Typed requests have a precedent: `request.type = "websocket" | "socketio"` with their own editor, sidebar label, create menu entry, and session lifecycle ([[decisions/websocket-and-socketio-collection-requests]]). gRPC follows the same pattern as `request.type = "grpc"`.

## Design decisions (proposed; GRPC-00 confirms them)

- **Execution in the Go backend**, not in Electron Main. This matches the migration goal (request execution lives in Go, [[decisions/go-request-runtime]]) and uses Go's mature dynamic-protobuf stack:
  - `github.com/bufbuild/protocompile` parses `.proto` files at runtime (with import paths).
  - `google.golang.org/grpc/reflection/grpc_reflection_v1` (falling back to `v1alpha`) loads descriptors from the server.
  - `google.golang.org/protobuf/types/dynamicpb` + `protojson` convert JSON ↔ messages.
  - Calls go through `grpc.ClientConn.Invoke`/`NewStream` with a raw codec.
- **Streaming bridge**: a new bidi RPC `RuntimeService.GrpcSession` between Electron and Go carries client messages, half-close, and cancel one way, and response messages, headers, trailers, and status the other way. One session per open tab, owned like socket sessions: closing the tab cancels it, and the transcript stays in memory only.
- **Collection shape** (extends Postman v2.1; Postman ignores the extra fields):
  ```json
  {"request": {
    "type": "grpc",
    "url": {"raw": "{{grpc_host}}:443"},
    "header": [ /* metadata rows: key, value, disabled */ ],
    "grpc": {
      "service": "helloworld.Greeter", "method": "SayHello",
      "schemaSource": {"kind": "reflection" | "files", "files": ["protos/greeter.proto"], "importPaths": ["protos"]},
      "tls": "plaintext" | "tls" | "tls-insecure",
      "deadlineMs": 10000,
      "message": "{\n  \"name\": \"{{user}}\"\n}"
    },
    "messages": [ /* saved stream messages, reuse SocketMessage {name, payload} */ ]
  }}
  ```
  `.proto` paths are stored **relative to the project folder** so a collection can be shared. Absolute paths are allowed but flagged.
- **Descriptor cache**: resolved descriptor sets are cached in memory per (source + host) and invalidated by **Reload schema**, or by a file change when loading from files.
- **Variables**: `{{var}}` is resolved in the URL, metadata, and message JSON before encoding, using the same resolver as HTTP.

## Functional spec

1. **Create**: the sidebar create menu adds **New gRPC Request**, which gets a `gRPC` badge (teal) in the sidebar and tabs.
2. **Header bar**: a `gRPC` badge, the server address (`host:port`, base URL selector reused when it holds `grpc://` or `grpcs://`), a TLS selector (Plaintext / TLS / TLS, skip verify), a **Service ▸ Method** picker, and an **Invoke** button (unary) or **Start stream** button (streaming).
3. **Schema tab**: choose Server reflection or `.proto` files (file picker scoped to the project folder, plus import paths). **Load** lists services and methods, marking the streaming kind (unary, server, client, bidi). Errors are shown inline (e.g. "reflection not enabled on server").
4. **Message tab**: a JSON editor with the `{{var}}` overlay and **Generate example**, which fills all fields from the descriptor with defaults. Validation errors from encoding (unknown field, wrong type) are shown before sending.
5. **Metadata tab**: key, value, description, and enabled rows, like HTTP headers. Binary `-bin` keys accept base64. The collection's auth can add `authorization: Bearer …`.
6. **Settings**: the deadline (default 30 s, configurable), and a max receive message size (default 50 MiB, matching the HTTP cap).
7. **Unary response panel**: the status code name and number (`OK`, `NOT_FOUND`…), status message and error details (`google.rpc.Status` details decoded when known), the response message as JSON, response headers and trailers, time, and size. Non-OK status is a normal result, not an app error ([[decisions/usecase-rules-of-engagement]]).
8. **Streaming**: server streaming shows each message in a transcript with timestamps. Client and bidi streaming let the user send saved or ad-hoc messages, then **End stream** (half-close) or **Cancel**. Status and trailers show when the call ends. Transcripts are not saved to the collection.
9. **Scripts**:
   - Pre-request scripts can read and set variables, edit metadata (`pm.request.headers`), and replace the message (`pm.request.body` exposed as `{mode:"grpc", raw: json}`).
   - Post-response scripts (unary only in the first release, decided 2026-12-25) can use `pm.response.json()` (the response message), `pm.response.code` (the numeric gRPC status), `pm.response.headers` (metadata + trailers), and `pm.test`.
   - Same sandbox and limits as HTTP ([[decisions/extism-wasm-script-runtime]]).
10. **Examples** (decided 2026-12-25: included): a unary response can be saved as an example, like HTTP responses. It is stored in the item's Postman `response[]` with the gRPC status name in `status`, the numeric code in `code`, the response message JSON as `body`, metadata and trailers as headers, and the request snapshot (address, method, metadata, message) as `originalRequest`. Examples open read-only and can be loaded back into the editor. Task GRPC-08.

## Out of scope (first release)

- gRPC-Web and Connect protocol.
- mTLS client certificates (decided 2026-12-25: skip for now).
- Importing Postman gRPC collections (Postman stores them outside v2.1 collections).
- Load and benchmark runs.

## Task breakdown

Tasks follow the template in `AGENTS.md` (Task Management). GRPC-00 is a gate. Then GRPC-01, then GRPC-02, then GRPC-03, then GRPC-04 and GRPC-05 (either order), then GRPC-06 and GRPC-08 (either order), then GRPC-07. **Streaming rule (decided 2026-12-25):** GRPC-00 estimates the streaming effort. If streaming turns out quick, GRPC-04 ships in the first release. If it needs a lot of research, the first release is unary only (GRPC-00 to GRPC-03, GRPC-05, GRPC-06, GRPC-08, and GRPC-07 without its streaming scenarios), and GRPC-04 follows in a later release.

### GRPC-00 · Spike and decision: Go dynamic gRPC client and streaming bridge
- **dependency**: none
- **files**: throwaway `spike/grpc-client/` (deleted after), new wiki `decisions/grpc-requests.md`

**Acceptance Criteria**
- A Go spike loads descriptors via reflection **and** via `protocompile` from a `.proto` with imports. It invokes unary, server-, client-, and bidi-streaming methods against a local test server, with JSON ↔ `dynamicpb` conversion, metadata, a deadline, and TLS skip-verify.
- It proves the Electron ↔ Go bidi bridge shape (`GrpcSession`) carries messages both ways and cancels cleanly when the tab closes.
- A decision page records the libraries, the bridge, and anything that changes this spec. Windows builds still cross-compile (`GOOS=windows go build ./cmd/api`).
- The decision page gives a **streaming go/no-go**: the estimated effort for GRPC-04 and whether it fits the first release (see the streaming rule above). Update [[tasks/backlog]] to match.

**Flow**
- Write a small Go test server (`helloworld` + a streaming service) to reuse as a test fixture later.
- Try reflection v1 and v1alpha, and protocompile with import paths.
- Write up the results, then delete the spike folder.

### GRPC-01 · Collection model, create flow and editor shell
- **dependency**: GRPC-00
- **files**: `internal/service/collection/dto.go`, `internal/service/restrequest/usecase.go` (`appendNewRequestToDocs`, a new `UpdateGrpcRequest`), `proto/apitester/v1/restrequest.proto` + `types.proto`, `internal/adapter/grpc/restrequest.go`, `mapper_common.go`, `frontend/electron/rpcClient.ts`, `frontend/src/rpc/*`, `frontend/src/layout/view/SidebarLayout.tsx`, `DragNode.tsx`, `RequestHeader.tsx`, a new `frontend/src/pages/editor/components/GrpcRequestEditor.tsx`

**Acceptance Criteria**
- `CreateRestRequest` accepts `type: "grpc"`. The item saves `request.grpc` and metadata rows, and whole-file writes, reorder, and rename keep the fields. HTTP-only handlers reject gRPC items, as they do for sockets.
- The sidebar create menu has **New gRPC Request**. The sidebar, tabs, and drag preview show a `gRPC` badge, and opening one routes to `GrpcRequestEditor` (header + Schema, Message, and Metadata tabs; Invoke disabled until GRPC-03).
- `UpdateGrpcRequest` saves the address, TLS, service and method, schema source, message, metadata, and deadline with debounce. A reload restores them.
- Go tests for persistence. The E2E creates, edits, and reloads a gRPC request.

**Flow**
- Mirror the WebSocket/Socket.IO path end to end (model → usecase → proto → Main registry → renderer → editor), following [[patterns/frontend/create-new-tabs-kind]] and [[patterns/grpc/example-of-grpc-service-module]].

### GRPC-02 · Schema loading: reflection and .proto files
- **dependency**: GRPC-01
- **files**: a new `internal/service/grpcruntime/` (`schema.go`, `schema_test.go`), `proto/apitester/v1/runtime.proto` (`LoadGrpcSchema`), `internal/adapter/grpc/runtime.go`, `go.mod` (`protocompile`), `GrpcRequestEditor.tsx`

**Acceptance Criteria**
- `LoadGrpcSchema(collectionId, requestId | inline config)` returns services → methods (with streaming kind and input and output type names) and a JSON example for each input type. Sources: reflection (v1, then v1alpha) or `.proto` files resolved relative to the project folder with import paths.
- Errors are returned as data: no reflection, file not found, parse error with file:line, unreachable host.
- The descriptor cache is invalidated by Reload, or when a source file changes.
- Go tests against the GRPC-00 fixture server and fixture `.proto` files.

**Flow**
- Implement the loaders and the cache. Add the RPC and the Schema tab UI with a Service ▸ Method picker and Generate example.

### GRPC-03 · Unary invocation in the Go engine
- **dependency**: GRPC-02
- **files**: `internal/service/grpcruntime/invoke.go` (+ tests), `runtime.proto` (`InvokeGrpc`), `internal/adapter/grpc/runtime.go`, `GrpcRequestEditor.tsx` (response panel)

**Acceptance Criteria**
- `InvokeGrpc` resolves `{{vars}}` (URL, metadata, message), encodes JSON → `dynamicpb`, dials with the chosen TLS mode, and applies metadata, deadline, and max message size. It returns the status code and message, decoded error details, response JSON, headers, trailers, time, and size.
- Non-OK status, encoding errors, and connection errors come back as a result, not a gRPC error to the renderer. Cancel from the UI aborts the call.
- Go tests: OK, NOT_FOUND with details, deadline exceeded, bad JSON field, TLS skip-verify against a self-signed fixture, and metadata round trip. E2E: invoke against the fixture server and see the response.

**Flow**
- Reuse the variable resolution from `requestruntime` (extract a shared helper if needed). Keep connections per call for the first release; pool by address later if needed.

### GRPC-04 · Streaming calls (server, client, bidi)
- **dependency**: GRPC-03
- **files**: `runtime.proto` (`GrpcSession` bidi), `internal/service/grpcruntime/stream.go`, `internal/adapter/grpc/runtime.go`, `frontend/electron/rpcClient.ts` (stream bridge), `frontend/electron/preload.cjs` (if a new bridge channel is needed), `frontend/src/pages/editor/services/` (session store), `GrpcRequestEditor.tsx` (transcript + send box)

**Acceptance Criteria**
- Server streaming shows each response message live with timestamps. Client and bidi streaming allow sending ad-hoc or saved messages, End stream (half-close), and Cancel. The final status and trailers appear in the transcript.
- One session per tab. Switching tabs keeps it running, and closing the tab cancels it (no leaked goroutines: tested with a goroutine-count check in Go tests).
- Saved stream messages persist in `request.messages`. Transcripts don't persist.

**Flow**
- Model the session store on `socketSessionStore.ts`. Bridge with the existing `rpcStream` pattern, extended for client-to-server sends.

### GRPC-05 · Scripts for gRPC requests
- **dependency**: GRPC-03
- **files**: `internal/service/scriptruntime/dto.go`, `scripthost/index.js` (+ rebuild `scripthost.wasm`, update `scripthost.sha256` and the golden oracle if needed), `internal/service/grpcruntime/invoke.go`, `frontend/src/types/scriptCompletionSchemas.ts`

**Acceptance Criteria**
- Pre-request: variables, metadata edits (`pm.request.headers.upsert`), and message replacement take effect on the call.
- Post-response (unary): `pm.response.json()`, `pm.response.code` (the gRPC status number), `pm.response.headers` (headers + trailers), and `pm.test` results appear in Tests. Variable mutations persist atomically, as for HTTP.
- Script errors and timeouts never break the call result. Tests cover each case.

**Flow**
- Add a gRPC variant of the script request and response DTOs. Reuse `scriptruntime.Usecase`. Add completions.

### GRPC-06 · Auth, collection base URL and polish
- **dependency**: GRPC-03
- **files**: `internal/service/grpcruntime/invoke.go`, `frontend/src/layout/components/header/BaseUrlSelector.tsx`, `GrpcRequestEditor.tsx`

**Acceptance Criteria**
- Collection and request **Bearer** auth adds `authorization` metadata. Basic auth adds base64 credentials. Other auth types are disabled for gRPC with a hint.
- A base URL of the form `grpc://host:port` or `grpcs://host:port` works with a relative or empty address, and `grpcs` preselects TLS.
- Keyboard shortcut (Ctrl+Enter) invokes. The response panel matches the HTTP response layout.

**Flow**
- Map auth to metadata in Go. Reuse the base URL selector the way socket requests do.

### GRPC-08 · Save unary responses as examples
- **dependency**: GRPC-03
- **files**: `internal/service/restrequest/usecase.go` (`SaveResponse` path or a gRPC variant), `internal/service/collection/dto.go` (example shape), `proto/apitester/v1/restrequest.proto`, `internal/adapter/grpc/restrequest.go`, `GrpcRequestEditor.tsx` (Save as example button, example list and viewer)

**Acceptance Criteria**
- After a unary call, **Save as example** stores it in the item's `response[]`: `status` (gRPC status name), `code` (number), `body` (response JSON), headers (metadata + trailers), and `originalRequest` (address, service and method, metadata, message).
- Saved examples appear under the request in the sidebar like HTTP examples, open read-only, and can be renamed and deleted. **Load into editor** restores the message and metadata.
- Whole-file writes keep examples. Go tests cover save, rename, and delete. The E2E saves and reopens one.

**Flow**
- Reuse the HTTP example flow ([[decisions/collection-history-for-restrequest-mutations]], `SaveResponse`). Map gRPC fields onto the Postman response shape so older readers still see a valid example.

### GRPC-07 · E2E suite, docs and wiki
- **dependency**: GRPC-04 (only if streaming ships in the first release), GRPC-05, GRPC-06, GRPC-08
- **files**: `frontend/testing/fixtures/` (gRPC fixture server launcher), `frontend/testing/scenario/grpc.spec.ts`, wiki `decisions/grpc-requests.md`, `index.md`, `log.md`

**Acceptance Criteria**
- The Playwright suite covers: create → load schema (reflection and file) → unary invoke → save as example → server stream → bidi send/end (when streaming ships) → pre/post script, against a local fixture server started by the test.
- The wiki decision page describes the final behavior, and the backlog and log are updated.

**Flow**
- Package the GRPC-00 fixture server as a small Go binary built by the test setup, or as a Node `@grpc/grpc-js` server (already a dependency).

## Open questions for the user

1. ~~Schema source priority?~~ **Decided 2026-12-25: support both server reflection and `.proto` files** (GRPC-02). Still useful to know: where your `.proto` files usually live (inside the project folder or elsewhere).
2. ~~Streaming in the first release?~~ **Decided 2026-12-25: include it if quick; otherwise unary first.** GRPC-00 makes the call (see the streaming rule).
3. ~~mTLS?~~ **Decided 2026-12-25: skip for now.**
4. ~~Save unary responses as examples?~~ **Decided 2026-12-25: yes** (GRPC-08).
5. ~~Scripts on streams?~~ **Decided 2026-12-25: unary first.** Post-response scripts run for unary calls only in the first release (GRPC-05). Stream scripting can be specified later.
6. ~~Compatibility with older builds?~~ **Decided 2026-12-25: acceptable.** The target is the latest Apitester version. Older builds are beta, and major changes are still expected, so it's fine if they or Postman drop gRPC items when rewriting a collection file.

## Related pages

- [[tasks/backlog]]
- [[tasks/graphql-request-feature]]
- [[decisions/websocket-and-socketio-collection-requests]]
- [[decisions/go-request-runtime]]
- [[decisions/grpc-ipc-contract]]
- [[decisions/extism-wasm-script-runtime]]
- [[patterns/frontend/create-new-tabs-kind]]
- [[patterns/grpc/example-of-grpc-service-module]]
