# Decisions

**Summary**: Index of explicit technical decisions recorded for the API Tester codebase.
**Sources**: `resource/document/raw/concepts/backend/IDE Like File Editor Design.md`, `resource/document/raw/patterns/backend/Usecase Rule of engagement.md`
**Last updated**: 2026-12-25

---

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]] - Record of the completed six-phase migration: motivation, resulting architecture, phase outcomes, resolved decisions, and constraints that still apply.
- [[decisions/runtime-phase0-spike-results]] - Historical Phase 0 gate measurements (S1 Electron-Go gRPC IPC, S2 Extism QuickJS WASM sandbox) and GO verdict.
- [[decisions/electron-managed-backend-process]] - Electron-spawned `cmd/api` lifecycle: `READY {grpcPort}` handshake, gRPC metadata token auth, bounded same-port restart (crash-after-READY counted), stdin-EOF shutdown, installer service cleanup, and ProgramData ACLs.
- [[decisions/extism-wasm-script-runtime]] - Pure-Go Extism/QuickJS WASM script runtime (`internal/service/scriptruntime`), embedded `scripthost.wasm`, `wazero` walltime/CSPRNG config, bounds, and frozen golden parity suite.
- [[decisions/go-request-runtime]] - Native Go HTTP request execution (`internal/service/requestruntime`) via gRPC `RuntimeService.Execute`: resolution, scripts, restricted headers, gzip/deflate/br decoding, truncation flag, error isolation, `ResolveRequest`, the GraphQL schema introspection/import cache, and known gaps.
- [[decisions/grpc-ipc-contract]] - Full typed `.proto` contracts (`proto/apitester/v1/*.proto`), `buf` Go + `ts-proto` codegen, Main-process `@grpc/grpc-js` bridge, bidirectional mappers, `RefreshHub` streaming, and legacy HTTP/Socket removal.
- [[decisions/desktop-production-build]] - Production packaging pipeline for Electron-managed Go child-process backend (`cmd/api`), portable Electron frontend, and Inno Setup installer.
- [[decisions/github-release-updates]] - Channel-aware GitHub release checks, verified installer download, and Windows upgrade flow.
- [[decisions/staging-release-channel]] - Separate "Apitester Staging" app identity and prerelease channel that installs side by side with production.
- [[decisions/self-signed-windows-release-signing]] - Temporary self-signed PFX preparation, configured GitHub secrets, draft-safe release verification, and remaining owner checklist.
- [[decisions/file-backed-restrequest-editing]] - Filesystem-backed request editing with serialized direct writes and no current version check.
- [[decisions/collection-history-for-restrequest-mutations]] - Append-only audit records with old and new content hashes for successful mutations.
- [[decisions/debounced-request-config-mutations]] - Historical frontend debounce and version coordinator (superseded; writes are now unary `RestRequestService` RPCs).
- [[decisions/usecase-rules-of-engagement]] - Standardized usecase method complexity, error reporting, struct encapsulation, and caller-context propagation.
- [[decisions/google-drive-service-account-sync]] - Architecture, security permissions, and step-by-step setup for syncing Playwright test reports to Google Drive.
- [[decisions/playwright-cumulative-test-caching]] - Incremental test scenario caching pipeline to prevent RAM exhaustion and preserve cumulative reports.
- [[decisions/project-folder-discovery-and-collection-hierarchy]] - Project-based folder discovery, parent-child collection hierarchy, inline creation, and disk file deletion.
- [[decisions/documentation-management-and-markdown-editor]] - Pure filesystem `.md`/`.html` documentation tree discovery, file-only drag-and-drop relocation, and live Markdown editor with 500ms debounced UTF-16 slice synchronization over gRPC.
- [[decisions/websocket-and-socketio-collection-requests]] - Mixed HTTP and socket collection format, reusable messages and listeners, and independent desktop tab sessions.
- [[decisions/graphql-requests]] - GraphQL as a body mode of HTTP requests: UpdateGraphQLBody, New GraphQL Request, schema introspection/import cache, schema-aware editor (masked `{{var}}` lint, hover, completion, Docs panel, operation selector), GraphQL errors badge, scripts.
- [[decisions/graphql-subscriptions-over-websocket]] - GraphQL subscriptions as a mode of the GraphQL HTTP request: Go `ResolveRequest` (same resolution as Send, no scripts), Electron `graphql-transport-ws`/legacy adapter, optional subscription URL, tab-scoped transcript.
- [[decisions/collection-discovery-watcher]] - Incremental `fsnotify` `TreeWatcher`, standalone `TreeSync` DB sync, DB-backed `ListCollections` with opt-in `rescan`, backend-chained project watch lifecycle, self-write suppression, and `WatchCollectionRefresh` list events.


## Related pages

- [[index]]
