# Wiki Index

This index lists the maintained knowledge pages for the API Tester codebase. Repository-backed usecases receive `*bbolt.DB` and create typed repositories locally with `db.NewRepository`; `shared/api/default.go` does not centralize repository construction. 

## Patterns

### Backend

- [[patterns/backend/index]] - Backend composition pattern pages.
- [[patterns/backend/grpc-server-composition]] - Composition root (`cmd/bootstrap`), token-protected gRPC server, service registration, and `cmd/api` process flags.

### gRPC

- [[patterns/grpc/index]] - gRPC transport pattern pages (replaced the removed Gin controller and Socket.IO module patterns).
- [[patterns/grpc/example-of-grpc-service-module]] - End-to-end workflow: `.proto` contract, `buf generate`, thin handler with `mapError`, `RefreshHub` streams, registration, Main `RPC_METHODS`, and renderer contract.

### Usecase

- [[patterns/usecase/index]] - Usecase pattern pages.
- [[patterns/usecase/new-usecase-workflow]] - Workflow and checklist for creating a new Go usecase, based on the collection service.
- [[patterns/usecase/usecase-rules-of-engagement]] - (Must-follow rule for usecase logic) Coding constraints for error wrapping (with localerror exceptions), context spacing, 4-line helper extraction (except simple branching), parameter bounds, struct encapsulation (setters/getters), and caller-context propagation through gRPC handlers.

### Frontend

- [[patterns/frontend/index]] - Frontend pattern pages.
- [[patterns/frontend/rpc-service-and-query-hook-wiring]] - Typed `rpcInvoke` / `rpcStream` services, DTO mappers, cancellation, reconnecting streams, and TanStack Query hooks.
- [[patterns/frontend/create-new-tabs-kind]] - Workflow for adding editor tab kinds and shared close, pin, and rename actions.
- [[patterns/frontend/script-editor-and-code-completion]] - Layered architecture for Sandpack script editor, static completion schemas, diagnostic hooks, and extendable autocomplete sources.

## Decisions

- [[decisions/index]] - Technical decisions recorded for the codebase.
- [[decisions/go-runtime-electron-ipc-and-grpc-migration]] - Record of the completed six-phase migration (child process, gRPC IPC, Extism scripts, Go request runtime): motivation, resulting architecture, phase outcomes, and constraints that still apply.
- [[decisions/runtime-phase0-spike-results]] - Historical Phase 0 gate measurements (S1 Electron-Go gRPC IPC, S2 Extism QuickJS WASM sandbox) and GO verdict.
- [[decisions/electron-managed-backend-process]] - Electron-spawned `cmd/api` lifecycle: `READY {grpcPort}` handshake, gRPC metadata token auth, bounded same-port restart, stdin-EOF shutdown, installer service cleanup, and ProgramData ACLs.
- [[decisions/extism-wasm-script-runtime]] - Pure-Go Extism/QuickJS WASM script runtime (`internal/service/scriptruntime`), embedded `scripthost.wasm`, `wazero` walltime/CSPRNG config, bounds, and frozen golden parity suite.
- [[decisions/go-request-runtime]] - Native Go HTTP request execution (`internal/service/requestruntime`) via `RuntimeService.Execute`: resolution, scripts, restricted headers, gzip/deflate/br decoding, truncation flag, error isolation, `ResolveRequest`, the GraphQL schema introspection/import cache, and known gaps.
- [[decisions/grpc-ipc-contract]] - Full typed `.proto` contracts (`proto/apitester/v1/*.proto`), `buf` Go + `ts-proto` codegen, Main-process `@grpc/grpc-js` bridge, bidirectional mappers, `RefreshHub` streaming, and legacy HTTP/Socket removal.
- [[decisions/desktop-production-build]] - Windows packaging, in-place upgrades, optional data purge, and environment-based backend port selection for development and production.
- [[decisions/github-release-updates]] - Version-tag releases with maintained notes, channel-aware GitHub update checks, verified installer download, and Windows upgrade flow.
- [[decisions/staging-release-channel]] - "Apitester Staging": a separate app identity (AppId, folders, executables, userData, prerelease update feed) that installs side by side with production.
- [[decisions/self-signed-windows-release-signing]] - Temporary self-signed PFX preparation, configured GitHub secrets, draft-safe release verification, and remaining owner checklist.
- [[decisions/file-backed-restrequest-editing]] - Filesystem-backed request editing with serialized direct writes and no current version check.
- [[decisions/collection-history-for-restrequest-mutations]] - `collection_history` audit records preserving old and new content hashes for successful mutations.
- [[decisions/debounced-request-config-mutations]] - Historical frontend debounce and version coordinator (superseded; writes are now unary `RestRequestService` RPCs).
- [[decisions/usecase-rules-of-engagement]] - Standardized usecase method complexity, error reporting, struct encapsulation, and caller-context propagation.
- [[decisions/google-drive-service-account-sync]] - Architecture, security permissions, and step-by-step setup for syncing Playwright test reports to Google Drive.
- [[decisions/playwright-cumulative-test-caching]] - Cumulative test scenario caching pipeline to prevent RAM exhaustion during testing and retain comprehensive reports.
- [[decisions/project-folder-discovery-and-collection-hierarchy]] - GoLand-style project switcher, folder discovery, standalone project selection, scoped collection manager, and disk file deletion.
- [[decisions/documentation-management-and-markdown-editor]] - Filesystem documentation discovery and a cursor-stable live Markdown editor with debounced UTF-16 synchronization over gRPC.
- [[decisions/websocket-and-socketio-collection-requests]] - Mixed HTTP and socket collections, shared request header controls, tabular socket headers and listeners, and live transcripts.
- [[decisions/graphql-requests]] - GraphQL as a body mode of HTTP requests: UpdateGraphQLBody, New GraphQL Request, schema introspection/import cache, schema-aware editor (masked `{{var}}` lint, hover, completion, Docs panel, operation selector), GraphQL errors badge, scripts.
- [[decisions/graphql-subscriptions-over-websocket]] - GraphQL subscriptions on the GraphQL HTTP request: Go `ResolveRequest`, Electron `graphql-transport-ws` adapter, optional subscription URL, tab-scoped transcript.
- [[decisions/collection-discovery-watcher]] - Incremental `fsnotify` `TreeWatcher`, standalone `TreeSync` DB sync, DB-backed `ListCollections` with opt-in `rescan`, backend-chained project watch lifecycle, self-write suppression, and `WatchCollectionRefresh` list events.

## Concepts


- [[concepts/index]] - Reusable domain and codebase concepts.
- [[concepts/base-url-lifecycle]] - End-to-end lifecycle, variable categorization, template resolution, and dispatch mechanism of baseUrl.
- [[concepts/path-variable-lifecycle]] - How `:word` endpoint segments become path variables, are synced, edited, and resolved at send time.
- [[concepts/query-params-lifecycle]] - Endpoint and Params table synchronization, plus Go-side query serialization (keeps existing percent escapes and Params table order).
- [[concepts/backend/file-backed-editor-sync]] - Target design for filesystem-backed editor coordination, versioning, hashing, and conflict handling.
- [[concepts/backend/postman-prerequest-script-dto]] - Postman pre-request and post-request script DTO specifications across collection schema, Go/TS models, and Go Extism/QuickJS WASM sandbox runtime.
- [[concepts/backend/postman-script-documentation/index]] - Comprehensive reference for Postman scripting, runtime sandbox APIs (pm.request, pm.response), and Collection SDK classes (Url, RequestAuth, HeaderList, RequestBody).
- [[concepts/backend/usecase-design-rules]] - Reusable structural standards for usecase orchestration, error boundaries, parameter encapsulation, and execution lifecycles.
- [[concepts/frontend/redux-toolkit]] - Modern Redux Toolkit structure, state boundaries, and data flow.
- [[concepts/frontend/playwright-component-coverage]] - Black-box E2E limitations, static test-to-component mapping, and automated resolution alternatives.

## Tasks

- [[tasks/backlog]] - Living checklist of pending, in-progress, and done tasks for the project.
- [[tasks/graphql-request-feature]] - Feature spec and tasks GQL-01 to GQL-06: GraphQL body editor, subscriptions, schema introspection and autocomplete, errors badge, scripts.
- [[tasks/grpc-request-feature]] - Feature spec and tasks GRPC-00 to GRPC-08: new gRPC request type with reflection and .proto schemas, unary and streaming calls in Go, metadata, TLS, scripts, saved examples.

