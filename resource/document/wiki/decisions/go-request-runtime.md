# Go Request Runtime (`requestruntime`)

**Summary**: Go-native HTTP/GraphQL request execution pipeline (`internal/service/requestruntime`) combining debounced frontend snapshots, collection variable/`BASE_URL`/`mock.*`/path-variable resolution, Extism WASM pre/post-request scripts (`scriptruntime`), `net/http` execution with forbidden-header fidelity, and atomic variable mutation persistence.
**Sources**: `internal/service/requestruntime/dto.go`, `internal/service/requestruntime/resolver.go`, `internal/service/requestruntime/http_client.go`, `internal/service/requestruntime/usecase.go`, `internal/adapter/controller/runtime/controller.go`, `internal/service/collection/usecase.go`, `frontend/src/layout/hooks/useSendRequest.ts`, `frontend/src/pages/editor/services/requestConfig.ts`
**Last updated**: 2026-12-06

---

## Pipeline & Architecture

1. **Snapshot delivery**: `useSendRequest.ts` reads the live debounced request snapshot from React Query (`requestConfigQueryKey`) and sends `{ collectionId, request }` to `POST /api/v1/runtime/execute` (token-protected on loopback in Phase 3; migrates to gRPC in Phase 4).
2. **Collection context & mock resolution**: `collection.Usecase.LoadExecutionContext` loads active variables, selected `BASE_URL`, collection-level `prerequest`, and collection-level `Auth` (for `authSource: "inherit"`). `resolveMockTokens` scans the snapshot for `{{mock.*}}` tokens and populates fresh values via `mockdata.GenerateMockData`.
3. **Pre-request script & atomic persistence**: If collection or request `preScript` is present, `scriptruntime.Usecase.RunPreRequest` executes inside QuickJS WASM. Variable mutations persist back to BoltDB and `collection.json` in a single atomic `collection.Usecase.ApplyVariableMutations` write (preserving `WriteMu`, `RecordHistory`, and `NotifyWatcher`). If `BASE_URL` mutated, subsequent URL normalization routes to the new host.
4. **`net/http` execution with forbidden headers**:
   - Supports `raw`, `urlencoded`, `graphql`, `formdata` (reading multipart files directly from disk via `item.Src`), and `file` body modes.
   - Applies `Host` (`httpReq.Host`), `User-Agent`, `Cookie`, `Origin`, and `Content-Length` directly on the wire without Chromium header restrictions.
   - Defaults `http.Transport` to `InsecureSkipVerify: true` (matching the existing desktop self-signed API testing behavior, overridable via `insecureSkipVerify`), captures real negotiated `resp.Proto` (`HTTP/1.1` / `HTTP/2.0`), response timing, and base64 data-URLs for binary content types.
   - **Error isolation**: Invalid headers, missing multipart files, DNS/TLS/connection failures, and script errors return HTTP `200` runtime outcomes (`ExecuteResponse`), never backend HTTP `500`. Caller `AbortSignal` disconnection cancels Go's `c.Request.Context()`, aborting in-flight `net/http` calls cleanly.
5. **Post-request script**: Runs `scriptruntime.Usecase.RunPostRequest` on the captured response and persists any post-script variable mutations atomically.

---

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[decisions/extism-wasm-script-runtime]]
- [[concepts/base-url-lifecycle]]
- [[patterns/usecase/usecase-rules-of-engagement]]
- [[decisions/index]]
- [[tasks/backlog]]
