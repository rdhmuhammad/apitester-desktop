# Decisions

**Summary**: Index of explicit technical decisions recorded for the API Tester codebase.
**Sources**: `resource/document/raw/concepts/backend/IDE Like File Editor Design.md`, `resource/document/raw/patterns/backend/Usecase Rule of engagement.md`
**Last updated**: 2026-12-06

---

- [[decisions/go-runtime-electron-ipc-and-grpc-migration]] - Proposed architecture, blockers, priorities, per-phase goals, and timeline for Electron-spawned Go, gRPC IPC, Go request runtime, and Extism WASM script execution.
- [[decisions/desktop-production-build]] - Production packaging pipeline for Windows service backend, portable Electron frontend, and Inno Setup installer.
- [[decisions/github-release-updates]] - Direct GitHub release checks, verified installer download, and Windows upgrade flow.
- [[decisions/self-signed-windows-release-signing]] - Temporary self-signed PFX preparation, configured GitHub secrets, draft-safe release verification, and remaining owner checklist.
- [[decisions/file-backed-restrequest-editing]] - Filesystem-backed request editing with serialized direct writes and no current version check.
- [[decisions/collection-history-for-restrequest-mutations]] - Append-only audit records with old and new content hashes for successful mutations.
- [[decisions/debounced-request-config-mutations]] - Frontend debounce, optimistic cache, version coordination, and serialized request configuration mutations.
- [[decisions/usecase-rules-of-engagement]] - Standardized usecase method complexity, error reporting, struct encapsulation, and execution context limits.
- [[decisions/google-drive-service-account-sync]] - Architecture, security permissions, and step-by-step setup for syncing Playwright test reports to Google Drive.
- [[decisions/playwright-cumulative-test-caching]] - Incremental test scenario caching pipeline to prevent RAM exhaustion and preserve cumulative reports.
- [[decisions/project-folder-discovery-and-collection-hierarchy]] - Project-based folder discovery, parent-child collection hierarchy, inline creation, and disk file deletion.
- [[decisions/documentation-management-and-markdown-editor]] - Pure filesystem `.md`/`.html` documentation tree discovery, file-only drag-and-drop relocation, and live Markdown editor with 500ms debounced UTF-16 slice socket synchronization.
- [[decisions/websocket-and-socketio-collection-requests]] - Mixed HTTP and socket collection format, reusable messages and listeners, and independent desktop tab sessions.
- [[decisions/collection-discovery-watcher]] - Incremental `fsnotify` `TreeWatcher`, standalone `TreeSync` DB sync, DB-backed collection listing with `?rescan=true`, backend-chained project watch lifecycle, self-write suppression, and `collection:refresh` list broadcasts.


## Related pages

- [[index]]
