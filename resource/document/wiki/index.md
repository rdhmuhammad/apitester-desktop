# Wiki Index

This index lists the maintained knowledge pages for the API Tester codebase. Repository-backed usecases receive `*bbolt.DB` and create typed repositories locally with `db.NewRepository`; `shared/api/default.go` does not centralize repository construction. 

## Patterns

### Backend

- [[patterns/backend/index]] - Backend composition and registration pattern pages.
- [[patterns/backend/example-of-api-and-socket-registration]] - Shared dependency initialization and HTTP/socket module registration.

### Controller

- [[patterns/controller/index]] - Controller pattern pages.
- [[patterns/controller/example-of-module-controller]] - Source summary and workflow for creating an HTTP controller module.
- [[patterns/controller/controller-base-structure]] - Shared controller embedding and narrow usecase interfaces.
- [[patterns/controller/controller-request-handling]] - Request binding, validation, context propagation, and responses.
- [[patterns/controller/controller-routing-and-middleware]] - Route grouping, authentication, authorization, and idempotency.

### Socket

- [[patterns/socket/index]] - Socket pattern pages.
- [[patterns/socket/example-of-module-socket]] - Source summary and workflow for creating a socket module.
- [[patterns/socket/socket-base-composition]] - Embedding shared socket dependencies in a feature module.
- [[patterns/socket/socket-room-lifecycle]] - Joining, leaving, caching, and notifying room members.
- [[patterns/socket/socket-event-broadcasting]] - Broadcasting messages and tracking acknowledgements.
- [[patterns/socket/socket-error-handling]] - Validating socket input and mapping errors to clients.

### Usecase

- [[patterns/usecase/index]] - Usecase pattern pages.
- [[patterns/usecase/new-usecase-workflow]] - Workflow and checklist for creating a new Go usecase, based on the collection service.
- [[patterns/usecase/usecase-rules-of-engagement]] - (Must-follow rule for usecase logic) Coding constraints for error wrapping (with localerror exceptions), context spacing, 4-line helper extraction (except simple branching), parameter bounds, struct encapsulation (setters/getters), and context propagation.

### Frontend

- [[patterns/frontend/index]] - Frontend pattern pages.
- [[patterns/frontend/api-service-and-query-hook-wiring]] - Typed Axios services and TanStack Query hooks for feature API wiring.
- [[patterns/frontend/socket-io-service-and-hook-wiring]] - Socket.IO connection, event, response, cleanup, and cache wiring.
- [[patterns/frontend/create-new-tabs-kind]] - Workflow for adding editor tab kinds and shared close, pin, and rename actions.
- [[patterns/frontend/script-editor-and-code-completion]] - Layered architecture for Sandpack script editor, static completion schemas, diagnostic hooks, and extendable autocomplete sources.

## Decisions

- [[decisions/index]] - Technical decisions recorded for the codebase.
- [[decisions/go-runtime-electron-ipc-and-grpc-migration]] - Architecture, resolved decisions, blockers, priorities, per-phase goals, and timeline for Electron-spawned Go child process, gRPC IPC, Extism scripts, and Go request runtime.
- [[decisions/runtime-phase0-spike-results]] - Phase 0 Gate spike measurements (S1 Electron-Go gRPC IPC, S2 Extism QuickJS WASM sandbox) and GO verdict.
- [[decisions/electron-managed-backend-process]] - Electron-spawned `cmd/api` child-process lifecycle, launch-token auth, same-port restart, installer service cleanup, and ProgramData ACLs.
- [[decisions/extism-wasm-script-runtime]] - Pure-Go Extism/QuickJS WASM script runtime (`internal/service/scriptruntime`), embedded `scripthost.wasm`, `wazero` walltime/CSPRNG config, bounds, and golden parity suite.
- [[decisions/go-request-runtime]] - Native Go HTTP request execution runtime (`internal/service/requestruntime`), gRPC `RuntimeService.Execute`, collection execution context/mutation helpers, and thin `useRequestSender` hook.
- [[decisions/grpc-ipc-contract]] - Full typed `.proto` contracts (`proto/apitester/v1/*.proto`), `buf` Go + `ts-proto` codegen, Main-process `@grpc/grpc-js` bridge, bidirectional mappers, `RefreshHub` streaming, and legacy HTTP/Socket removal.
- [[decisions/desktop-production-build]] - Windows packaging, in-place upgrades, optional data purge, and environment-based backend port selection for development and production.
- [[decisions/github-release-updates]] - Version-tag releases with maintained notes, direct GitHub update checks, verified installer download, and Windows upgrade flow.
- [[decisions/self-signed-windows-release-signing]] - Temporary self-signed PFX preparation, configured GitHub secrets, draft-safe release verification, and remaining owner checklist.
- [[decisions/file-backed-restrequest-editing]] - Filesystem-backed request editing with serialized direct writes and no current version check.
- [[decisions/collection-history-for-restrequest-mutations]] - `collection_history` audit records preserving old and new content hashes for successful mutations.
- [[decisions/debounced-request-config-mutations]] - Frontend debounce, optimistic cache, version coordination, and serialized request configuration mutations.
- [[decisions/usecase-rules-of-engagement]] - Standardized usecase method complexity, error reporting, struct encapsulation, and execution context limits.
- [[decisions/google-drive-service-account-sync]] - Architecture, security permissions, and step-by-step setup for syncing Playwright test reports to Google Drive.
- [[decisions/playwright-cumulative-test-caching]] - Cumulative test scenario caching pipeline to prevent RAM exhaustion during testing and retain comprehensive reports.
- [[decisions/project-folder-discovery-and-collection-hierarchy]] - GoLand-style project switcher, folder discovery, standalone project selection, scoped collection manager, and disk file deletion.
- [[decisions/documentation-management-and-markdown-editor]] - Filesystem documentation discovery and a cursor-stable live Markdown editor with debounced UTF-16 socket synchronization.
- [[decisions/websocket-and-socketio-collection-requests]] - Mixed HTTP and socket collections, shared request header controls, tabular socket headers and listeners, and live transcripts.
- [[decisions/collection-discovery-watcher]] - Incremental `fsnotify` `TreeWatcher`, standalone `TreeSync` DB sync, DB-backed collection listing with `?rescan=true`, backend-chained project watch lifecycle, self-write suppression, and `collection:refresh` list broadcasts.

## Concepts


- [[concepts/index]] - Reusable domain and codebase concepts.
- [[concepts/base-url-lifecycle]] - End-to-end lifecycle, variable categorization, template resolution, and dispatch mechanism of baseUrl.
- [[concepts/path-variable-lifecycle]] - How `:word` endpoint segments become path variables, are synced, edited, and resolved at send time.
- [[concepts/query-params-lifecycle]] - Endpoint and Params table synchronization, plus query serialization that preserves existing percent escapes.
- [[concepts/backend/file-backed-editor-sync]] - Target design for filesystem-backed editor coordination, versioning, hashing, and conflict handling.
- [[concepts/backend/postman-prerequest-script-dto]] - Postman pre-request and post-request script DTO specifications across collection schema, Go/TS models, and Go Extism/QuickJS WASM sandbox runtime.
- [[concepts/backend/postman-script-documentation/index]] - Comprehensive reference for Postman scripting, runtime sandbox APIs (pm.request, pm.response), and Collection SDK classes (Url, RequestAuth, HeaderList, RequestBody).
- [[concepts/backend/usecase-design-rules]] - Reusable structural standards for usecase orchestration, error boundaries, parameter encapsulation, and execution lifecycles.
- [[concepts/frontend/redux-toolkit]] - Modern Redux Toolkit structure, state boundaries, and data flow.
- [[concepts/frontend/playwright-component-coverage]] - Black-box E2E limitations, static test-to-component mapping, and automated resolution alternatives.

## Tasks

- [[tasks/backlog]] - Living checklist of pending, in-progress, and done tasks for the project.

