### What's Fixed
- Fixed `multipart/form-data` file uploads dropping file payloads (sending field key with empty/text fallback so target services received `null` file): persisted picked files in IndexedDB across restarts, added Electron local disk path resolution (`webUtils.getPathForFile` and `read-local-file` IPC) for saved/imported `src` paths, skipped disabled rows, and aborted with a clear toast error when a file is missing
- Fixed `BodyEditor` debounced `src` overwrite race, missing row `id` handling, re-selecting the same file, and `RequestConfig` `Content-Type` header / `body.mode` update sequencing
- Fixed `Content-Type` detection for `formdata` requests when no explicit `Content-Type` header is set and formatted file names in `buildRawRequest`
