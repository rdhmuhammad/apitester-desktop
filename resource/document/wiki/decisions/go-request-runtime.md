# Go Request Runtime (`requestruntime`)

**Summary**: Go-native HTTP/GraphQL request execution, called through `RuntimeService.Execute`. It combines the frontend's debounced request snapshot, collection variable / `BASE_URL` / `mock.*` / path-variable resolution, Extism WASM pre/post-request scripts, `net/http` execution that keeps restricted headers, transparent response decoding, and atomic variable persistence.
**Sources**: `internal/service/requestruntime/dto.go`, `internal/service/requestruntime/resolver.go`, `internal/service/requestruntime/http_client.go`, `internal/service/requestruntime/response_decode.go`, `internal/service/requestruntime/usecase.go`, `internal/service/requestruntime/usecase_test.go`, `internal/service/requestruntime/resolve.go`, `internal/service/requestruntime/graphql_schema.go`, `internal/service/requestruntime/graphql_schema_test.go`, `internal/service/requestruntime/response_decode_test.go`, `internal/service/requestruntime/truncation_test.go`, `internal/service/requestruntime/query_string_test.go`, `internal/adapter/grpc/runtime.go`, `internal/service/collection/usecase.go`, `frontend/src/layout/hooks/useSendRequest.ts`, `frontend/src/pages/editor/services/requestConfig.ts`, `frontend/src/pages/editor/components/RequestConfig/BodyEditor.tsx`
**Last updated**: 2026-12-25

---

## Why

Chromium's network stack drops or rewrites `Host`, `Cookie`, `User-Agent`, `Origin`, `Accept-Encoding`, and `Content-Length`. It also hides the negotiated protocol and TLS options. Running the request in Go removes those limits and lets the Electron renderer run with `webSecurity: true` (see [[decisions/go-runtime-electron-ipc-and-grpc-migration]]).

## Pipeline

```mermaid
sequenceDiagram
  participant UI as useRequestSender
  participant RT as requestruntime.Usecase
  participant Col as collection.Usecase
  participant SR as scriptruntime
  UI->>RT: RuntimeService.Execute {collectionId, request snapshot, insecureSkipVerify?}
  RT->>Col: LoadExecutionContext (vars, selected BASE_URL, collection prerequest + auth)
  RT->>RT: resolve {{mock.*}}, vars, path vars, inherited auth
  RT->>SR: RunPreRequest (collection pre-script + request pre-script)
  RT->>Col: ApplyVariableMutations (atomic)
  RT->>RT: net/http execute (ctx = gRPC ctx)
  RT->>SR: RunPostRequest
  RT->>Col: ApplyVariableMutations (atomic)
  RT-->>UI: ExecuteResponse {response, results, mutations, logs, tests, skipped, canceled, errors}
```

1. **Snapshot delivery**: `useRequestSender` (`useSendRequest.ts`) reads the live debounced snapshot from React Query (`requestConfigQueryKey`). Edits are debounced, so disk may be stale. It calls `RequestConfigServices.executeRequest`, which does `rpcInvoke("RuntimeService", "execute", …)` with an `AbortSignal`. The hook only dispatches `setResponse` / `setScriptResult`, shows toasts, and invalidates the collection variable queries when there were mutations.
2. **Execution context**: `collection.Usecase.LoadExecutionContext` returns the active variables, selected `BASE_URL`, collection-level pre-request script, and collection `Auth` (for `authSource: "inherit"`). `resolveMockTokens` fills `{{mock.*}}` tokens through `mockdata.GenerateMockData`.
3. **Pre-request script**: the collection and request pre-scripts are joined (collection first) and run once in `scriptruntime.RunPreRequest`. Mutations are persisted in one atomic `ApplyVariableMutations` write, which serializes with other writes, records history, and notifies the watcher.
   - A script error (`OK: false`) sets `preScriptError` and stops the pipeline.
   - `pm.execution.skipRequest()` returns `skipped: true` without sending.
   - If the script changed `BASE_URL`, the URL is rebuilt against the new host.
4. **HTTP execution** (`http_client.go`):
   - Body modes: `raw`, `urlencoded`, `graphql`, `formdata`, and `file`. Multipart files and `file` bodies are read from disk paths. The renderer sends `webUtils.getPathForFile(file)` through `window.electronAPI.getPathForFile`.
   - `Host` goes to `httpReq.Host`. `User-Agent`, `Cookie`, `Origin`, and `Accept-Encoding` are sent as written. A numeric `Content-Length` sets `ContentLength`.
   - TLS: `InsecureSkipVerify` defaults to `true`, matching desktop API-testing expectations for self-signed hosts. `insecureSkipVerify` overrides it. Transports are cloned from `http.DefaultTransport`, so system proxy variables are honoured.
   - Response: the real `resp.Proto` (`HTTP/1.1` / `HTTP/2.0`), timing, size, lowercased headers, and JSON or text body. Non-text content types come back as a base64 data URL with `isBinary: true`. Bodies are capped at 50 MiB. A cut body sets `bodyTruncated` (proto `ScriptResponseInput.body_truncated`), and the request sender shows a toast. The cap also applies after decoding, so a small compressed body that expands past 50 MiB is flagged too. *(Added 2026-12-23.)*
   - **Transparent decoding**: `net/http` only decompresses when it added `Accept-Encoding` itself. When the user sets that header (common in imported Postman collections), `decodeContentEncoding` undoes `gzip`/`x-gzip`, `deflate` (zlib-wrapped or raw), and `br` (via `github.com/andybalholm/brotli`), including stacked encodings in reverse order. Unknown encodings (e.g. `zstd`) and corrupt data leave the body unchanged. The `content-encoding` response header is still reported. *(Added 2026-12-22. Before this, those bodies showed as compressed garbage.)*
5. **Post-request script**: if the request has a `script` and a response, `RunPostRequest` runs against it. Its mutations are persisted atomically the same way, and errors go to `postScriptError`.

## Error isolation

Expected failures are **successful RPC outcomes**, never gRPC errors:

- Invalid header names, missing multipart files, and unreadable body files.
- DNS, TLS, and connection failures, and response read errors (`error` set, plus a synthetic response with `statusCode: 0`).
- Script errors and timeouts (`preScriptError` / `postScriptError`).
- Cancellation: an aborted `AbortSignal` makes Main cancel the call, the Go `ctx` is cancelled, and `net/http` stops. The reply is `canceled: true` with a "Canceled" response, or the renderer gets an `AbortError` that `isRpcAbortError` recognizes.

Only infrastructure failures, such as a missing collection or a failed persistence write, become gRPC errors through `mapError`.

## ResolveRequest

`RuntimeService.ResolveRequest` runs the same preparation as Execute (`prepareInitialState`: variables, `mock.*`, base URL, path variables, query parameters, inherited auth, headers, body) and returns the result without sending anything or running scripts. It returns the URL, headers with auth applied, `Content-Type`, the body (for GraphQL, the same payload as Send), a WebSocket URL for GraphQL bodies, the TLS setting, and an isolated `error`. GraphQL subscriptions use it ([[decisions/graphql-subscriptions-over-websocket]]).

## GraphQL schema introspection and cache

Four RPCs give the GraphQL editor its schema. They live in `graphql_schema.go`.

- **`IntrospectGraphQL`** runs the same preparation as Execute, then replaces the method, body and `Content-Type` with graphql-js's classic introspection query (`POST`, `application/json`, `operationName: "IntrospectionQuery"`). It keeps the URL, query parameters, auth, headers and TLS setting. It runs no scripts and saves no variables. It stops after 30 seconds.
- Failures are isolated in `error`, with the HTTP `status_code` when there was a reply: an unreachable server, a timeout, an HTTP error, a GraphQL `errors` reply (usually introspection turned off, so the message suggests importing a file), a reply that isn't JSON (with a snippet), or a `__schema` without types or `queryType`. A cancelled call returns the cancellation, as Execute does.
- **The cache** is the BoltDB bucket `GraphQLSchema`, keyed `collectionId/requestId`, never the collection file. Each entry records `source` (`introspection` or `file`), `origin` (the resolved URL or the file path), `fetched_at` (Unix ms), and either `introspection_json` (`{"__schema": …}`, for graphql-js `buildClientSchema`) or `sdl` (for `buildSchema`). `GetGraphQLSchema` returns it, or no schema. `ClearGraphQLSchema` deletes it.
- **An imported file wins.** While a `file` schema is cached, `IntrospectGraphQL` returns it with an explanation and fetches nothing, until the user clears it.
- **`ImportGraphQLSchema`** reads one file of up to 50 MiB. Text starting with `{` is introspection JSON (`{"data": {"__schema"}}` or `{"__schema"}`); anything else is SDL, syntax-checked with `github.com/vektah/gqlparser/v2`. Syntax errors are `InvalidData` (gRPC InvalidArgument) with line and column. Semantic problems, such as an unknown type, still import, with a `warning`. A failed import keeps the previous schema.
- The editor side (when it fetches, the status bar, the Docs panel) is in [[decisions/graphql-requests]].

## Known gaps

- Redirects always follow Go's default policy (up to 10). There is no per-request "don't follow redirects" toggle yet.
- No client-side timeout. A hung target waits until the user cancels.
- If the renderer can't resolve a dropped file to a disk path, the file name alone is sent and read relative to the backend's working directory.

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[decisions/extism-wasm-script-runtime]]
- [[decisions/grpc-ipc-contract]]
- [[decisions/graphql-subscriptions-over-websocket]]
- [[decisions/graphql-requests]]
- [[concepts/base-url-lifecycle]]
- [[concepts/backend/postman-prerequest-script-dto]]
- [[patterns/usecase/usecase-rules-of-engagement]]
- [[decisions/index]]
- [[tasks/backlog]]
