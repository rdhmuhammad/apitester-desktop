# File-Backed Rest Request Editing

**Summary**: Request definitions remain canonical in the collection file on the filesystem. Backend mutations are currently serialized and written directly without optimistic version checks, while SHA-256 hashes remain available for responses and history.
**Sources**: `resource/document/raw/concepts/backend/IDE Like File Editor Design.md`, `shared/base/port.go`, `internal/service/restrequest/usecase.go`, `internal/service/collection/usecase.go`, `proto/apitester/v1/restrequest.proto`, `internal/adapter/grpc/restrequest.go`
**Last updated**: 2026-12-22

---

## Decision

Implement request editing as a dedicated `internal/service/restrequest` usecase over the existing collection JSON format. The service exposes request retrieval and updates for method, URL, headers, query parameters, JSON and multipart form-data bodies, post-request scripts, and folder/item lifecycle operations.

The service is exposed as `RestRequestService` over gRPC (`proto/apitester/v1/restrequest.proto`, handler `internal/adapter/grpc/restrequest.go`). The REST routes and `request:*` socket events from before Phase 4 map to these RPCs:

- `GetRestRequest`: read one request.
- `CreateRestRequest`: optional `name` and `parentId`, to create inside a target folder.
- `CreateRestFolder`: `name` and `parentId`, to create empty or nested `FOLD` folders.
- `RenameTreeItem`: rename a `FOLD` or `REQ` item.
- `UpdateURL`, `EditPathVariable`, `UpdateHeaders`, `UpdateMethod`, `UpdateName`, `UpdateQuery`, and `UpdateRequestAuth`.
- `UpdateJSONBody` and `UpdateFormDataBody`.
- `UpdatePostRequestScript` and `SavePostRequestScript`.
- `UpdateSocketRequest`, for WebSocket and Socket.IO collection items.
- `SaveResponse`, which saves an example.
- `DeleteRestRequest` and `UpdateRequestTree` (drag-and-drop reordering).

The initial implementation required `baseVersion` and rejected stale updates. This check was temporarily removed on 2026-09-12: backend mutation DTOs no longer accept a version token, and stale clients are not rejected. SHA-256 versions remain in read and mutation responses and in [[decisions/collection-history-for-restrequest-mutations]].

## Storage And Writes

- The filesystem remains the source of truth for collection and request content.
- bbolt continues to store collection metadata, including `UpdatedAt`, but not request bodies.
- Collection mutations write serialized JSON directly with `os.WriteFile`.
- Service writes are serialized with a usecase mutex during this initial implementation.
- New headers receive stable IDs when the client does not provide one.

## Scope Boundaries

The first implementation deliberately does not add per-file actors, persistent revision history, patch operations, three-way merge, or watcher event journaling. Those remain the next synchronization stages described in [[concepts/backend/file-backed-editor-sync]].

## Consequences

Clients do not need to send a version when updating. The mutex still orders mutations handled by one usecase instance, but without a compare step the latest backend write can overwrite an external edit or a write based on older state. Direct writes also expose the destination file to partial-write risk if persistence is interrupted. Returned versions and history hashes are informational content identities, not concurrency guards.

## Related Pages

- [[concepts/backend/file-backed-editor-sync]]
- [[patterns/usecase/new-usecase-workflow]]
