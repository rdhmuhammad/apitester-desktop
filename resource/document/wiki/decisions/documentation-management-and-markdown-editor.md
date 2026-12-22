# Documentation Management and Markdown Editor

**Summary**: Pure filesystem-backed `.md` and `.html` documentation tree discovery, file-only drag-and-drop relocation, and live Markdown editor with 500ms debounced UTF-16 slice synchronization over gRPC (`DocumentationService.EditDocumentContent`).
**Sources**: `resource/document/raw/tasks/Initiate Mechanism for Document Management.md`, `resource/document/raw/tasks/Initiate Page type Document.md`, `resource/document/raw/tasks/Fixing Behavior of DocumentEditor.md`, `resource/document/raw/decisions/Markdown Basic Syntax.md`, `resource/document/raw/decisions/Markdown advance syntax.md`, `frontend/src/pages/editor/components/obsidian/LivePreviewEditor.tsx`, `frontend/src/pages/editor/services/documentation.ts`, `internal/adapter/grpc/documentation.go`
**Last updated**: 2026-12-22

---

## Context

Projects in API Tester contain Markdown (`.md`) and HTML (`.html`) documentation files alongside API collections and source code. Users need a dedicated **Documentations** section in the sidebar to browse, create, rename, move, and delete documentation files, open `.html` files in their OS default browser, and edit `.md` files directly inside an interactive editor tab with live Markdown rendering and a fixed header formatting toolbar.

## Key Decisions

### 1. Pure Filesystem Discovery and Relative Path Identifiers
Instead of maintaining a separate BoltDB bucket that could drift out of sync with external git operations or IDE edits, the backend `documentation` service (`internal/service/documentation`, `package doc`) resolves the documentation tree directly from the active `Project.Path`:
- Recursively scans the project directory while skipping noise directories (`.git`, `node_modules`, `dist`, `build`, `vendor`, `.idea`, `.vscode`, `.next`, `coverage`) and non-relevant folders that do not contain `.md` or `.html` files.
- Uses normalized forward-slash paths relative to `Project.Path` (e.g., `docs/guide.md`) as deterministic node `id` values, validated against path traversal via `resolveSafePath`.
- Categorizes nodes as `FOLD` (folders), `DOC_MD` (`.md` files), or `DOC_HTML` (`.html` files).
- Switching active collections via `CollectionManage` invalidates `documentTreeQueryKey` (`["documentation", "tree"]`), instantly reloading the documentation tree for the newly selected collection.

### 2. File-Only Drag-and-Drop (`MoveDocument`)
To prevent accidental relocation of source-code folders inside a user's repository, drag-and-drop in `DocumentationSidebar` and the `DocumentationService.MoveDocument` RPC only permit moving `DOC_MD` and `DOC_HTML` files into target folders (`FOLD`) or the project root. Folder nodes (`FOLD`) are drop targets only and cannot be dragged.

### 3. External Browser Launch for `.html` Files
Clicking a `.html` node (`DOC_HTML`) in `DocumentationSidebar` invokes `window.electronAPI.openExternal(node.path)` (backed by Electron's `shell.openPath` / `shell.openExternal` IPC handler `shell:open-external`) so static HTML reports and docs open in the user's default system browser without creating an editor tab.

### 4. Live Markdown Editor and Typing Behaviors
Opening a `.md` file opens a `DOC` (`type: 'document'`) tab rendered by `DocumentEditor.tsx` paired with `DocumentEditorHeader.tsx` in the fixed top header:
- **Strict Formatting & Toggling**: `**bold**` / `__bold__` maps to `<strong>`, while `*italic*` / `_italic_` maps to `<em>`. Applying bold to already bold text unbolds to normal text, and applying italic to already italic text unitalicizes without style conflicts.
- **Dynamic Syntax Reveal**: Formatted nodes (`strong`, `em`, `code`, `del`, `h1`..`h6`) render with `.md-syntax` markers. When the cursor focuses on a formatted node, `.syntax-active` reveals the raw markdown delimiters (`**`, `*`, `~`, `` ` ``, `#`), and collapses them back to rendered styling when navigating away. Editing `#` markers inside `h1`..`h6` updates the heading level live or unwraps the heading back into a `<p>` paragraph when all `#` markers are deleted, while stripping browser-injected `<font>`/`<span style>` nodes and resetting the selection range so Chromium's `TypingStyle` never leaks monospace or `oklab` (`rgb(0, 85, 0)` green) styles onto new lines.
- **Tab Key Handling**: Prevents focus blur. Indents normal lines by 2 spaces (Shift+Tab outdents). On list items (`<li>`), Tab nests the item under the previous sibling item, and Shift+Tab outdents to parent list or paragraph.
- **Bracket & Quote Auto-wrapping**: Typing any opening bracket or quote (`` ` ``, `[`, `{`, `(`, `'`, `"`, `<`) around selected text wraps the selection instead of replacing it.
- **Escape Syntax with `\`**: Prefixing block or inline formatting symbols with a backslash `\` disables styling transformations.
- **Code Block Snippet**: Typing ```` ```<lang> ```` followed by Enter generates an embedded code block container featuring an editable language definition input (`data-lang-input`), dedicated multiline code editing, Tab indenting, and Shift+Enter breakout.
- **Interactive Table Grid Picker & Hover Row/Column Controls**: Clicking the Table button in `DocumentEditorHeader.tsx` opens a Google Docs-style dynamic grid picker (starting at 11×5 and expanding up to 20×20 as the cursor hovers near the edges) to insert a table with custom `cols × rows`. In Live Mode, hovering a table cell in `DocumentEditor.tsx` renders floating row and column action pills outside the `contentEditable` DOM (`Insert 1 row below` / `Delete row` on the left of the hovered row and `Insert 1 column to the right` / `Delete column` on top of the hovered column) that mutate the table in place and sync back to Markdown.
- **Interactive Image Placeholder, Replacement & Manual Drag Resize**: Clicking the Insert Image toolbar button (`{type: "image"}`) inserts an interactive placeholder block (`![image]()`) with **Use URL** and **Select File** buttons. Entering a valid image URL (verified via `new Image()` `onload`) or choosing a local file immediately renders the `<img>`. Hovering any rendered `<img>` in Live Mode overlays a replacement bar (**Use URL** / **Select File**) plus corner and edge resize handles that update image dimensions live and persist as `![alt|WxH](src)` in Markdown.
- **Dedicated Raw Source Mode**: Clicking the `Source` button in `DocumentEditorHeader.tsx` serializes the live DOM into raw Markdown and displays a dedicated full-width raw document editor without redundant split-screen rendered syntax previews.
- **Stable Same-File Selection State**: `LivePreviewEditor.tsx` clears its selected-line state and activates the first line of an empty document only when `file.id` changes. Content refreshes for the currently open file no longer trigger that file-switch initialization path.

### 5. Bold / Italic Toggling Without Re-render (`inlineFormat.ts`)
Ctrl+B, Ctrl+I and the header Bold/Italic buttons call `toggleInlineFormat` in `frontend/src/pages/editor/utils/inlineFormat.ts` (live mode) or `toggleMarkdownFormat` (source mode). Rules:
- Only `*` / `**` delimiters are generated; manually typed `_` / `__` still parse as bold/italic. Bold plus italic is `***text***` (nested `strong` > `em`).
- Leading/trailing whitespace of the selection stays **outside** the delimiters (`**word** `, never `**word **`), because CommonMark emphasis with inner edge whitespace is not emphasis and rendered as a stray italic. `htmlToMarkdown` (`wrapDelimited`) enforces the same rule for typed content.
- The live DOM is edited in place (text nodes are split and wrapped, never re-rendered), so the selection and caret survive and the cursor no longer jumps to the document start. Applying the format to text that is already fully bold/italic removes it (splitting the wrapper so only the selection loses it); mixed selections become fully formatted and adjacent wrappers merge.
- `parseInline` in `markdown.ts` shares one placeholder store between nested calls and stashes generated `strong`/`em`/`del`/`mark` HTML. Before, `**x**` re-parsed its own `md-syntax` stars as italic, which swallowed text up to the next `*`.
- `useLiveTransform` ignores text typed inside `.md-syntax` markers, so typing a space after a revealed `*` can no longer turn the block into an empty list. All formatted ancestors get `.syntax-active`, so `***` shows when the cursor is in bold italic text.

### 6. 500ms Debounced UTF-16 Slice Sync and File Watcher Suppression
When editing a Markdown document:
- Frontend computes the changed UTF-16 slice (`{ id, content, startPos, lenght }`) via `computeDocumentDiff(prev, next)` and sends it as a unary `DocumentationService.EditDocumentContent` RPC after a 500ms debounce. Before Phase 4 this was the `document:content:edit` Socket.IO event.
- Backend `EditDocumentContentRequest.ApplyTo` splices the replacement into the file's UTF-16 code-unit representation and writes atomically while calling `docWatcher.SuppressPath(absPath, 600*time.Millisecond)`.
- The frontend does not re-fetch after its own `EditDocumentContent` calls. It only re-fetches when an external file change pushes `refresh: true` on the `DocumentationService.WatchDocumentationRefresh` stream.

### 7. Project-Wide Workspace File Discovery, Gitignore Filtering & Antigravity-Style File Tagging
To allow users to reference any workspace file while writing documentation (similar to `@` file tagging in Antigravity chat):
- **Gitignore Engine**: Backend `GitIgnoreMatcher` (`internal/service/documentation/gitignore.go`) automatically ignores `.git/`, loads root `.gitignore`, and handles nested `.gitignore` files (e.g. `frontend/.gitignore`) with support for directory-only rules, wildcards (`*`, `**`), and negation (`!`).
- **Workspace Tree with Visibility Flag (`show`)**: `DocumentationService.GetDocumentTree` scans all non-ignored files and folders across the workspace. A backend extension map (`.md`, `.html`, `.htm`) marks documentation items with `show: true` and code/config files with `show: false`. All non-gitignored folders receive `show: true` (even when empty or containing only non-documentation files) so users can browse and create folders/files anywhere in the project.
- **Sidebar Filtering & Delete File-Count Warning**: `DocumentationSidebar.tsx` renders only nodes where `node.show === true`. However, because `node.item` retains all non-ignored files (`Category: "FILE", Show: false`) inside each folder, deleting a folder recursively counts all contained files and subfolders (`countAllFolderFiles`) and warns the user in the confirmation dialog if `N > 0` items will be permanently deleted from disk.
- **Right-Click & Double-Click Context Menu with Inline Creation/Rename**: Right-clicking (`onContextMenu`) or double-clicking (`onDoubleClick`) any item in `DocumentationSidebar.tsx` opens a floating context menu (`New folder` and `New file` when the target is a `FOLD` node, plus `Copy absolute path`, `Show in file system` via Electron `shell.showItemInFolder`, and `Rename` for both folders and files). Folder/file creation and renaming use inline `<input>` rows directly inside the sidebar tree.
- **File Tagging Dropdown**: In `DocumentEditor.tsx`, typing `@` at a word boundary (in either Live Mode or Source Mode) triggers `FileTagDropdown.tsx` positioned near the caret. Filtering matches both file name and relative workspace path. Selecting a file (via Enter, Tab, or click) inserts a clean Markdown link `[filename.ext](relative/path/to/filename.ext)`.

### 8. Obsidian Live Preview Editor Fixes (Autocomplete, Hotkeys, Frontmatter, Code Indentation)
- **Autocomplete Enter/Tab Selection**: `LivePreviewEditor` binds Enter and Tab when `autocomplete.isOpen` to commit the selected `AutocompleteOption` into the active line input, preserving any prefix and suffix text around the cursor. Unmatched queries close the popover and fall through to standard Enter continuation and Tab indentation.
- **Toggle Hotkeys (Ctrl+B, Ctrl+I, Ctrl+T)**: Handled across single-line editing, multi-line selection ranges, and raw Source mode. `toggleInlineFormat` checks whether formatting delimiters (`**`, `*`, `~~`, `` ` ``) are already present inside or outside the selection (accounting for odd `*` counts for italic vs bold) and unwraps them; unformatted text is wrapped with leading/trailing whitespace kept outside delimiters.
- **Frontmatter Value Whitespace Quoting**: `updateFrontmatter` detects string values with edge whitespace (`v !== v.trim()`) and surrounds them in double quotes (`" "`, `"hello "`), preventing the YAML parser from stripping leading/trailing whitespace on every keystroke in `FrontmatterWidget`.
- **Code Block Indentation Rendering**: `CodeBlockWidget` adds `whitespace-pre` and `[tab-size:2]` styling to code row table cells, preventing the browser from collapsing leading whitespace and tab indentation in rendered fenced code blocks.

## Related pages

- [[decisions/project-folder-discovery-and-collection-hierarchy]]
- [[patterns/frontend/create-new-tabs-kind]]
- [[patterns/frontend/rpc-service-and-query-hook-wiring]]
- [[patterns/usecase/usecase-rules-of-engagement]]
