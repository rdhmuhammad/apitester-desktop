# Task Backlog

**Summary**: Living checklist of all pending, in-progress, and done tasks for the project. Updated by the agent when the user asks.
**Sources**: User requests and session work.
**Last updated**: 2026-12-25

---

## In Progress

- [~] GQL-05 · GraphQL-aware response (errors badge), script tests, decision page ([[tasks/graphql-request-feature]])

## Todo

Feature specs with full task details (acceptance criteria, flow, files) live in the linked wiki pages. They were written by the agent at the user's request on 2026-12-25, because `raw/tasks/` is user-authored. To run one, say "execute task <code>" and the agent reads the task section of the linked spec.

GraphQL requests: [[tasks/graphql-request-feature]]

gRPC requests: [[tasks/grpc-request-feature]]
- [ ] GRPC-00 · [Gate] Spike + decision: Go dynamic gRPC client (reflection, protocompile, dynamicpb), streaming bridge, and streaming go/no-go
- [ ] GRPC-01 · Collection model (`request.type = "grpc"`), create flow and editor shell (needs GRPC-00)
- [ ] GRPC-02 · Schema loading: server reflection and .proto files (needs GRPC-01)
- [ ] GRPC-03 · Unary invocation in the Go engine (needs GRPC-02)
- [ ] GRPC-04 · Streaming calls: server, client, bidi sessions (needs GRPC-03; in the first release only if GRPC-00 finds it quick)
- [ ] GRPC-05 · Scripts for gRPC requests (needs GRPC-03)
- [ ] GRPC-06 · Auth, grpc(s):// base URL and polish (needs GRPC-03)
- [ ] GRPC-08 · Save unary responses as examples (needs GRPC-03)
- [ ] GRPC-07 · E2E suite, docs and wiki (needs GRPC-05, GRPC-06, GRPC-08, and GRPC-04 if streaming ships)

## Done

- [x] GQL-04 · Schema-aware editor: automatic fetch, autocomplete, validation, hover docs, Docs panel, import UI, operation selector ([[decisions/graphql-requests]])
- [x] GQL-03 · Schema introspection, schema file import, and BoltDB cache (IntrospectGraphQL, Get/Import/ClearGraphQLSchema RPCs)
- [x] GQL-02 · New GraphQL Request shortcut and GQL label
- [x] GQL-06 · GraphQL subscriptions over WebSocket ([[decisions/graphql-subscriptions-over-websocket]])
- [x] GQL-01 · GraphQL body editor and persistence (UpdateGraphQLBody RPC; GraphQL bodies no longer turn into raw JSON)

- [x] runtime-p5-cleanup-e2e · [Low] Phase 5: Remove CORS/Proxy Workarounds, Enable webSecurity, Update E2E & Retire cmd/windows
- [x] runtime-p4-grpc-migration · [Medium] Phase 4: Migrate Remaining 53 REST Endpoints & 3 Socket.IO Modules to gRPC
- [x] runtime-p3-request-runtime · [High] Phase 3: Migrate Request Execution Pipeline & Transport to Go (requestruntime)
- [x] runtime-p2-extism-scripts · [High] Phase 2: Migrate Pre/Post-Request Script Engine to Go via Extism WASM
- [x] runtime-p1-child-process · [High] Phase 1: Electron-Spawned Go Child Process, Loopback Token Auth & Installer Migration
- [x] runtime-p0-spikes · [Critical / Gate] Phase 0 Spikes: Electron-Go gRPC IPC & Extism QuickJS eval Sandbox

- [x] fixing-behavior-of-documenteditor · Fixing Behavior of DocumentEditor
- [x] adjustment-behavior-document · Adjustment Behavior of Document
- [x] initiate-document-management · Initiate Mechanism for Document Management
- [x] initiate-page-type-document · Initiate Page type Document
- [x] Setup Playwright testing

- [x] Mock data mechanism

- [x] enhance-variable-display · Enhance Variable Display in Editor
- [x] integrate-path-variable · integrate path variable to tab Params
- [x] wiring-endpoint-update-tree · Wire the endpoint update tree with SidebarLayout Drag and Drop request
- [x] enhance-save-example · Enhancing current save example feature

---

## Related pages

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]]
- [[tasks/graphql-request-feature]]
- [[tasks/grpc-request-feature]]
- [[index]]
- [[log]]
