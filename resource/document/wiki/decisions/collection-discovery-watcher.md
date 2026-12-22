# Collection Discovery Watcher

**Summary**: Replaces per-open filesystem scanning in `CollectionService.ListCollections` with an incremental `fsnotify` `TreeWatcher` and a standalone `TreeSync` coordinator. Together they keep the `Collection` bucket in sync, drive watching from project lifecycle changes in the backend, suppress self-writes, and push list updates over the `WatchCollectionRefresh` gRPC stream.
**Sources**: `pkg/watcher/tree.go`, `pkg/watcher/watcher.go`, `internal/service/collection/watch.go`, `internal/service/collection/usecase.go`, `internal/service/project/usecase.go`, `internal/adapter/grpc/collection.go`, `internal/adapter/grpc/refresh_hub.go`, `frontend/src/layout/services/collection.ts`, `frontend/src/layout/hooks/useCollectionWatch.ts`, `frontend/src/layout/components/collectionManager/CollectionManage.tsx`
**Last updated**: 2026-12-22

---

## Context and Problem Statement

Previously, listing collections ran `rescanProjectCollections`, recursively walking the selected project directory and parsing every `.json` file on every request. Because `CollectionManage` refetches on dialog open, large workspace trees made opening the Collection Manager slow.

## Decision

Keep the BoltDB `Collection` bucket synchronized incrementally through a recursive project-folder watcher so `ListCollections` becomes a plain database read by default. An explicit rescan is still available as the opt-in `rescan` field.

### 1. Recursive `TreeWatcher` (`pkg/watcher/tree.go`)

`TreeWatcher` is kept separate from the single-file `FileWatcher` in `pkg/watcher/watcher.go` and exposed as a package-level singleton via `DefaultTree(lg)`, which `CloseDefault()` stops on shutdown:

- **Recursive watch setup**: `Start(root, opts, handler)` returns immediately if the same `root` is already watched; otherwise it stops any previous watcher, creates a new `fsnotify.Watcher`, and walks `root` in a background goroutine so large trees never block RPC handlers.
- **Filtering**: `shouldSkipDir` excludes `.git`, `node_modules`, and any dot-prefixed (`.*`) directory (`.gitignore` rules are not applied). File matching (`Match`) restricts events to non-dot `.json` files.
- **Debouncing and rename pairing**: A single consumer goroutine debounces events per path (250 ms default) so editors finish writing before parsing, and pairs `Rename(old)` + `Create(new)` within a 500 ms window into `OpRename` (unpaired `Rename` falls back to `OpRemove`). Directory create/remove/rename events register new subdirectories and emit `OpDirChanged`.
- **Self-write suppression**: `Ignore(path)` stores normalized paths with a 2 s TTL and drops matching filesystem events before debouncing.

### 2. Standalone `TreeSync` Coordinator (`internal/service/collection/watch.go`)

Because the collection gRPC handler and the project service each construct their own usecase instances, watcher coordination lives in a standalone `TreeSync` (`NewTreeSync(lg, db)`) holding only the collection, project, and test-suite repositories plus logger—without embedding `base.Port`. This avoids registering duplicate `OnChanges` callbacks on the single-file `FileWatcher`.

- **Shared listener**: Uses a package-level, mutex-guarded `listChangeListener` (`SetOnListChange`) wired once by the collection gRPC handler (`NewCollectionHandler`).
- **Initial background reconcile**: `Start(ctx)` returns `{Watching: false}` and stops the watcher if no project is selected, no-ops when the same root is already watched, or starts `DefaultTree` and runs a background `rescanProjectCollections` pass to catch changes made while the app was closed.
- **Incremental bucket sync (`applyTreeEvent`)**: Guards all paths under the currently selected project and updates the `Collection` bucket incrementally:
  - **Add**: Un-tracked `.json` files that parse and pass `IsValidCollection` create a new `Collection` (and linked `TestSuite`) with name derived via `CollectionName`. Writes to already-tracked paths are ignored.
  - **Remove**: Tracked removals delete the `Collection` and its `TestSuite` (`deleteModules`) without touching disk.
  - **Rename**: Paired renames update `Path` and re-derive `CollectionName` (preserving `ID`, `IsSelected`, and `TestSuiteID`), update module paths, and re-point the single-file `FileWatcher` if the renamed collection is selected.
  - **Directory changes**: Trigger a debounced reconcile pass.

### 3. DB-Backed Listing, Watch Endpoints, and Chained Project Lifecycle

- **`CollectionService.ListCollections`**: Reads directly from the `Collection` bucket by default. `rescan: true` runs `rescanProjectCollections`, used by the `CollectionManage` Refresh button.
- **`CollectionService.StartWatching` / `StopWatching`**: Explicit start (returns `WatchStatus{watching, projectId}`) and stop.
- **Frontend lifecycle (`frontend/src/layout/hooks/useCollectionWatch.ts`)**: Calls `startWatch()` once on app open, when an active project first exists. On `pagehide` it makes a fire-and-forget `StopWatching` RPC (`stopWatchKeepalive`). If the window closes first, the backend's own shutdown (`watcher.CloseDefault()` in `Api.Shutdown`) still stops the watcher.
- **Backend-chained project lifecycle (`internal/service/project/usecase.go`)**: Project operations drive `TreeSync` directly (logging watcher errors via `errHandler.ErrorPrint` without failing the project request):
  - `SelectProject` (also used by `OpenProject`) and `UpdateProjectByID` (when a selected project's path changes) call `TreeSync.Start(ctx)`.
  - `DeleteProject` on the currently selected project calls `TreeSync.Stop()`.

### 4. Self-Write `Ignore` Suppression for `CollectionManage`

`CreateCollection`, `DeleteCollection`, and normalizing `os.WriteFile` writes during discovery/rescan call `DefaultTree(...).Ignore(path)` before modifying disk. Handlers also treat already-tracked adds and untracked deletes as idempotent no-ops.

### 5. Reusing the collection refresh stream (`WatchCollectionRefresh`)

Instead of adding a new stream, `NewCollectionHandler` publishes list changes to the same `RefreshHub` that backs `CollectionService.WatchCollectionRefresh` (`SetOnListChange`). The event carries optional `scope: "list"` and `selectedChanged`. When `scope` is absent, the event means a single-file content refresh, as before. The frontend maps it to `{refresh, scope, selected_changed}` in `CollectionServices.onNotifyChanges`. `useCollectionWatch` subscribes via `onCollectionRefresh` and, when `scope === "list"`, invalidates the collection list and project list queries, and resets editor tabs (`resetEditorTabs()`) and active collection state if `selected_changed` is true.

## Consequences

- Opening `CollectionManage` is an immediate database read instead of a full directory walk.
- External file adds, valid collection edits, renames, and deletions reflect automatically in the UI without manual refreshes.
- Renames spanning longer than the 500 ms pairing window degrade to a delete plus add (assigning a new collection ID and clearing selection), and `.gitignore` patterns are not evaluated.

## Related pages

- [[decisions/project-folder-discovery-and-collection-hierarchy]]
- [[decisions/file-backed-restrequest-editing]]
- [[patterns/frontend/rpc-service-and-query-hook-wiring]]
