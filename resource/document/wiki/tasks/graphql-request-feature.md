# Feature Spec: GraphQL Requests

**Summary**: Specification and task breakdown (GQL-01 to GQL-06) for first-class GraphQL requests: a GraphQL body editor, schema introspection with autocomplete, GraphQL-aware responses, script support, and subscriptions (required in the first release). The Go engine already sends GraphQL bodies; what's missing is mainly the editor.
**Sources**: User request on 2026-12-25 (voice call: add GraphQL and gRPC request features in staging, write a backlog with specs and tasks in the wiki before coding); code read on `feat/migration-wassm` at `35640bf`: `internal/service/collection/dto.go`, `internal/service/requestruntime/resolver.go`, `internal/service/scriptruntime/scripthost/index.js`, `frontend/src/pages/editor/components/RequestConfig/index.tsx`, `frontend/src/pages/editor/components/RequestConfig/BodyEditor.tsx`, `frontend/src/pages/editor/types/api.ts`, `proto/apitester/v1/restrequest.proto`
**Last updated**: 2026-12-25 (GQL-01 to GQL-06 done; the result is described in [[decisions/graphql-requests]])

---

## Goal

A user can create, edit, and send a GraphQL query or mutation with variables. They get autocomplete from the server's schema, see GraphQL errors clearly, and script against GraphQL requests. Collections stay Postman v2.1 compatible.

## Starting point (before GQL-01, 2026-12-25)

| Layer | State |
|---|---|
| Collection model | `request.body.mode = "graphql"`, `body.graphql = {query, variables}` (Postman v2.1 shape; `variables` is a JSON string). Imported Postman GraphQL requests keep it. |
| Go engine (`requestruntime`) | Supported. `applyBodyToConfig` (`resolver.go`) resolves `{{vars}}` in `query` and `variables`, sends `{"query":…, "variables":…}` with `Content-Type: application/json`. Covered by `usecase_test.go` ("GraphQL body"). |
| Scripts (`scripthost`) | `pm.request.body.mode === "graphql"` and `pm.request.body.graphql` exist; `toString()` serializes it. Completions list `graphql`. |
| Editor UI | **Missing.** The body editor offers only JSON (`raw`) and form-data. An imported GraphQL request shows an empty JSON body. Editing it calls `UpdateJSONBody`, which switches the mode to `raw` and silently loses the GraphQL query on the wire. |
| Persistence RPC | **Missing.** There is `UpdateJSONBody` and `UpdateFormDataBody`, but no GraphQL body update. |

## Design decisions

- **GraphQL is an HTTP body mode, not a new request type.** *Decided by the user on 2026-12-25 ("kita bikin kayak postman aja biar lebih cepat").* This matches Postman (`body.mode = "graphql"`), keeps import and export compatible, and reuses URL, auth, headers, scripts, examples, and history. A "New GraphQL Request" shortcut creates a `POST` request already in GraphQL mode.
- **Same storage shape as Postman**: `{query: string, variables: string}`. `variables` stays a string so `{{var}}` placeholders and half-typed JSON survive saving.
- **Introspection runs in Go** through the same `requestruntime` path as Send. It uses the request's URL, base URL, auth, headers, and TLS settings, so it works behind auth exactly like the real request.
- **The schema cache lives in BoltDB**, keyed by collection + request ID (with fetch time and endpoint), never in the collection file. It is refreshed on demand.
- **Editor**: CodeMirror 6 with the `cm6-graphql` extension (syntax highlighting, schema-aware autocomplete, validation, hover info), matching the existing CodeMirror editors. Variables use the existing JSON editor with the `{{var}}` overlay.

## Functional spec

1. **Body mode**: the Content-Type selector gains **GraphQL**. Choosing it sets `Content-Type: application/json`, switches `body.mode` to `graphql`, and shows a two-pane editor: **Query** (left or top) and **Variables (JSON)** (right or bottom). Switching back to JSON or form-data keeps the GraphQL fields in the file (as Postman does) but sends the selected mode.
2. **Saving**: debounced like the other editors ([[decisions/debounced-request-config-mutations]]) through a new `UpdateGraphQLBody` RPC (`query`, `variables`). History entries work as for other body edits ([[decisions/collection-history-for-restrequest-mutations]]).
3. **Variables**: `{{var}}` works in the query, variables JSON, URL, and headers (already resolved by the engine). Invalid variables JSON shows an inline warning but can still be sent: the engine falls back to sending the string, as it does today.
4. **Schema** (decided 2026-12-25: automatic fetch + schema file import): when a GraphQL request is opened with a URL and no cached schema, or its endpoint changes, the app automatically sends the standard introspection query once (debounced; never on every keystroke). A **Refresh** button and a "schema fetched 5 min ago" status allow manual refetch. **Import schema…** loads an SDL (`.graphql`/`.graphqls`) or introspection JSON file for servers with introspection turned off. An imported schema takes priority over introspection until it is cleared. On success the schema is cached and powers autocomplete, validation squiggles, hover docs, and an optional **Docs** side panel (types, fields, arguments). On failure the error shows inline and editing still works without a schema.
5. **Operation name**: when the query has several operations, a dropdown selects one and sends `operationName`. This needs a new optional `operationName` field in `body.graphql`; Postman ignores unknown fields.
6. **Response**: if the JSON response has a non-empty top-level `errors` array, the response header shows a **GraphQL errors (n)** badge even on HTTP 200, and the errors are listed with `message`, `path`, and `locations`.
7. **Sidebar and tabs**: GraphQL requests show a **GQL** method label (still `POST` on the wire). The create menu has **New GraphQL Request**.
8. **Scripts**: `pm.request.body.graphql` is readable and writable in pre-request scripts and is sent; `pm.response.json().data` and `.errors` work in tests. Completions document `graphql.query` and `graphql.variables`.
9. **Import and export**: Postman GraphQL requests import with query and variables visible. Saving keeps the Postman shape.

## Out of scope (first release)

- **GraphQL over `GET`** (persisted queries, APQ).
- **File uploads** (the multipart request spec).

## Task breakdown

Tasks follow the template in `AGENTS.md` (Task Management). Order: GQL-01, then GQL-06 (subscriptions, required; decided 2026-12-25), then GQL-02 and GQL-03 (either order), then GQL-04, then GQL-05.

### GQL-01 · GraphQL body editor and persistence
- **dependency**: none
- **files**: `proto/apitester/v1/restrequest.proto`, `internal/service/restrequest/usecase.go`, `internal/adapter/grpc/restrequest.go`, `frontend/electron/rpcClient.ts`, `frontend/src/rpc/*`, `frontend/src/pages/editor/components/RequestConfig/index.tsx`, `BodyEditor.tsx` (or new `GraphQLBodyEditor.tsx`), `frontend/src/pages/editor/hooks/useRequestConfig.ts`, `frontend/src/pages/editor/services/requestConfig.ts`

**Acceptance Criteria**
- The Content-Type selector offers GraphQL. Choosing it shows Query and Variables editors and persists `body.mode = "graphql"`.
- An imported Postman GraphQL request opens with its query and variables visible. Editing them never switches the mode to `raw`.
- `UpdateGraphQLBody` saves `{query, variables}` with debounce and history. Reload shows the same content.
- Send delivers `{"query","variables"}` with `{{vars}}` resolved (existing engine path), verified by a Go usecase test and an E2E test against a local HTTP server.

**Flow**
- Add the `UpdateGraphQLBody` RPC (proto, `buf generate`, Go handler + usecase, `RPC_METHODS`, renderer mapper and service).
- Fix the Content-Type switch logic in `RequestConfig/index.tsx` so it never rewrites a GraphQL body as raw unless the user chooses JSON.
- Build the two-pane editor (CodeMirror; plain GraphQL syntax highlighting is enough here) with the `{{var}}` overlay.
- Add the E2E scenario.

### GQL-02 · New GraphQL Request shortcut and GQL label
- **dependency**: GQL-01
- **files**: `frontend/src/layout/view/SidebarLayout.tsx`, `frontend/src/layout/components/sidebar/DragNode.tsx`, `frontend/src/layout/components/header/RequestHeader.tsx`, `internal/service/restrequest/usecase.go` (`appendNewRequestToDocs`)

**Acceptance Criteria**
- The create menu has **New GraphQL Request**. It creates a `POST` request with `body.mode = "graphql"` and an empty query, and opens it.
- The sidebar, drag preview, and tab show **GQL** for requests whose body mode is `graphql`.

**Flow**
- Extend `CreateRestRequest` with an optional body-mode hint (or create as HTTP, then call `UpdateGraphQLBody`).
- Add the label mapping next to WS/IO.

**Status**: Done on 2026-12-25. `CreateRestRequest` accepts `type = "graphql"`. That creates an untyped HTTP `POST` with `Content-Type: application/json` and `body.graphql = {query: "", variables: ""}`. Tree nodes carry a new `body_mode` field, and one helper (`requestLabel` in `layout/components/sidebar/constants.ts`) gives WS / IO / GQL / the HTTP method for the sidebar, drag preview and tabs. The New Tab menu and the folder context menu offer New GraphQL Request. Switching the body to or from GraphQL updates the labels, and changing the HTTP method keeps GQL. The New Tab menu now also saves the default name ("New Request", "New WebSocket", …): unnamed requests used to show a blank label.

### GQL-03 · Schema introspection RPC and cache
- **dependency**: GQL-01
- **files**: `proto/apitester/v1/runtime.proto`, `internal/service/requestruntime/` (new `graphql_introspect.go`), `pkg/db/repository.go` (new BoltDB bucket), `internal/adapter/grpc/runtime.go`, `frontend/electron/rpcClient.ts`, `frontend/src/rpc/*`

**Acceptance Criteria**
- `RuntimeService.IntrospectGraphQL(collectionId, request)` sends the standard introspection query with the request's resolved URL, auth, headers, and TLS. It returns the schema (introspection JSON) or an isolated error, following the [[decisions/usecase-rules-of-engagement]].
- The result is cached per collection + request with the fetch time, endpoint, and source (`introspection` | `file`). `GetGraphQLSchema` returns the cached copy. Scripts do not run for introspection.
- `ImportGraphQLSchema(collectionId, requestId, filePath)` reads an SDL or introspection JSON file, validates it (`gqlparser` or `graphql-go`; parse errors with line numbers), and stores it with source `file`. `ClearGraphQLSchema` removes it.
- Go tests cover success, introspection disabled (a GraphQL `errors` reply), a non-JSON reply, and a timeout or cancel.

**Flow**
- Reuse `prepareInitialState`, `buildPreparedConfig`, `buildTargetURL` and `applyWireHeaders` from `requestruntime`. Swap the body for the introspection query and skip scripts and variable persistence.
- Add a BoltDB bucket for schemas. Add both RPCs and the renderer plumbing.

**Status**: Done on 2026-12-25. The code is in `internal/service/requestruntime/graphql_schema.go` (not `graphql_introspect.go`, because it also holds import, get and clear). Four `RuntimeService` RPCs: `IntrospectGraphQL`, `GetGraphQLSchema`, `ImportGraphQLSchema`, `ClearGraphQLSchema`, all sharing a `GraphQLSchema` message (`source`, `origin`, `fetched_at`, and either `introspection_json` or `sdl`). Introspection sends graphql-js's classic introspection query as a `POST` with the request's resolved URL, query parameters, auth, headers and TLS setting, runs no scripts, and stops after 30 seconds. Failures come back in `error`, not as gRPC errors. An imported file takes priority: Introspect returns it with an explanation and doesn't fetch until it is cleared. The cache is the BoltDB bucket `GraphQLSchema`, keyed `collectionId/requestId`. Import accepts SDL (gqlparser syntax check, errors with line and column; semantic problems become a `warning`) or introspection JSON (`{"data": {"__schema"}}` or `{"__schema"}`), up to 50 MiB. The renderer service is `pages/editor/services/graphqlSchema.ts`. Details are in [[decisions/go-request-runtime]].

### GQL-04 · Schema-aware editor: autocomplete, validation, docs
- **dependency**: GQL-03
- **files**: `frontend/package.json` (`graphql`, `cm6-graphql`), the GraphQL editor component, a new `GraphQLDocsPanel.tsx`

**Acceptance Criteria**
- With a fetched schema, the query editor autocompletes fields, arguments, and types, underlines invalid fields, and shows hover docs.
- The schema is fetched automatically on first open (or on an endpoint change, debounced) when nothing is cached. A **Refresh** button shows the last-fetched status. A failed automatic fetch shows a quiet inline notice, not a toast.
- **Import schema…** (file picker) and **Clear imported schema** work, and the status shows whether the schema came from introspection or a file.
- Without a schema the editor still works and shows no false errors.
- The operation selector appears when the query has more than one operation and sends `operationName` (engine and storage updated, with a Go test).
- The Docs panel browses the query, mutation, and subscription root types.

**Flow**
- Build a `GraphQLSchema` from the cached introspection JSON (`buildClientSchema`) and pass it to `cm6-graphql`.
- Add `operationName` to `body.graphql` handling in `resolver.go` (optional field).

**Status**: Done on 2026-12-25. The query editor completes, validates and shows hover docs through `graphql-language-service`, after masking `{{var}}` placeholders, so they never show as errors. The schema bar fetches the schema automatically when nothing is cached or the resolved URL changed (never replacing an imported file). It shows "fetched N min ago" or the imported file name, with Refresh, Import schema… and Clear imported schema, and failures appear as an inline notice. The Docs panel browses root types and every type, and Ctrl/Cmd+click opens a field in it. The operation selector appears for multi-operation queries and saves `operationName` (the engine support and its Go test came with GQL-01). Design notes are in [[decisions/graphql-requests]].

### GQL-05 · GraphQL-aware response, scripts and docs
- **dependency**: GQL-01
- **files**: `frontend/src/pages/editor/components/RequestConfig/ResponseView.tsx`, `internal/service/scriptruntime/scripthost/index.js` (if gaps are found), `frontend/src/types/scriptCompletionSchemas.ts`, wiki

**Acceptance Criteria**
- A response with a non-empty top-level `errors` shows a **GraphQL errors (n)** badge and an errors list, including on HTTP 200.
- Pre-request `pm.request.body.update({mode:"graphql", graphql:{query, variables}})` changes what is sent, and tests read `pm.response.json().errors`. Both are covered by scriptruntime golden tests or `requestruntime` tests.
- A wiki decision page `decisions/graphql-requests` records the final design, and `index.md` and `log.md` are updated.

**Flow**
- Detect GraphQL responses (request mode `graphql` and a JSON body) and render the badge.
- Add script tests. Rebuild `scripthost.wasm` only if the JS changes (keep `scripthost.sha256` fresh).

**Status**: Done on 2026-12-25. A GraphQL request whose response has top-level `errors` shows a **GraphQL errors (n)** badge next to the HTTP status (also on 200). The badge opens a GraphQL errors tab with message, code, path, locations and extensions. The script host already handled GraphQL bodies, so `scripthost.wasm` was not rebuilt. `graphql_scripts_test.go` runs the real WASM engine: a pre-request `pm.request.body.update({mode: "graphql", …})` changes what is sent, and a test reads `pm.response.json().errors`. Object `variables` (as scripts set them) now get `{{vars}}` resolved too. The decision page is [[decisions/graphql-requests]].

### GQL-06 · GraphQL subscriptions over WebSocket (required, first release)
- **dependency**: GQL-01. Schema-aware completion for subscription fields comes later with GQL-04.
- **files**: `frontend/electron/socketSessions.ts`, `frontend/src/pages/editor/components/SocketRequestEditor.tsx` (or a new editor), collection model

**Acceptance Criteria**
- A subscription operation connects with the `graphql-transport-ws` protocol (with a `connection_init` payload), streams `next` messages into a transcript, and handles `complete` and errors. Stop unsubscribes.
- The WebSocket URL comes from the request URL (`http`→`ws`, `https`→`wss`), or from an explicit subscription URL field when the server uses a separate endpoint. Request headers and auth go into the handshake and the `connection_init` payload.
- Closing the tab ends the subscription. Transcripts are not saved to the collection, the same as socket sessions.
- E2E against a local `graphql-transport-ws` test server.

**Flow**
- Decide first: a new request type `graphql-ws` vs reusing WebSocket sessions with a protocol adapter. Record the choice in a decision page.

**Status**: Done on 2026-12-25. We chose a protocol adapter on the GraphQL HTTP request, not a new request type. Subscribe resolves the request in Go (`RuntimeService.ResolveRequest`, no scripts) and opens it from Electron Main. The optional subscription URL is stored as `body.graphql.subscriptionUrl`. Details are in [[decisions/graphql-subscriptions-over-websocket]].

## Open questions for the user

1. ~~GraphQL as a body mode or a separate request type?~~ **Decided 2026-12-25: body mode, like Postman.**
2. ~~Are subscriptions needed in the first release?~~ **Decided 2026-12-25: yes. GQL-06 is required, right after GQL-01.**
3. ~~Fetch the schema automatically?~~ **Decided 2026-12-25: yes, via introspection, with a Refresh button.**
4. ~~Import a schema file?~~ **Decided 2026-12-25: yes, SDL or introspection JSON, for servers with introspection turned off.**

## Related pages

- [[decisions/graphql-subscriptions-over-websocket]]
- [[tasks/backlog]]
- [[tasks/grpc-request-feature]]
- [[decisions/go-request-runtime]]
- [[decisions/extism-wasm-script-runtime]]
- [[decisions/debounced-request-config-mutations]]
- [[decisions/websocket-and-socketio-collection-requests]]
