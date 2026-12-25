# WebSocket and Socket.IO Collection Requests

**Summary**: Collection items for WebSocket and Socket.IO save one connection with reusable outbound messages. Live connections and transcripts belong to desktop tab sessions, while the collection file stores only reusable configuration.
**Sources**: User-approved protocol plan in this chat; `internal/service/collection/dto.go`, `internal/service/restrequest/usecase.go`, `frontend/electron/socketSessions.ts`, `frontend/src/pages/editor/components/SocketRequestEditor.tsx`, `frontend/src/layout/components/header/SocketRequestHeader.tsx`, `frontend/src/layout/components/header/BaseUrlSelector.tsx`.
**Last updated**: 2026-12-03

---

## Collection format

An absent `request.type` means legacy HTTP. New HTTP requests remain untyped. `request.type` is `websocket` or `socketio` for the new protocols. Both save a URL and handshake header rows on one collection item.

WebSocket `messages` save a name, `text` or `json` format, and payload. Socket.IO `messages` save an event name, ordered JSON arguments, and optional `ack`. Socket.IO `listeners` save event names and enabled switches. Only enabled saved listeners appear in the transcript. The collection tree and request response expose the protocol so the frontend can route to the appropriate editor.

The Go collection model carries these fields through whole-file writes, including edits and sibling reorder operations. HTTP update handlers reject socket requests. Collection import does not apply HTTP base URL rewriting or Authorization inference to typed socket requests. Older Apitester builds can still remove new fields if they rewrite a mixed collection.

## Desktop session lifecycle

Electron's main process owns WebSocket and Socket.IO clients so both protocols can apply custom handshake headers. Each open request tab has an independent session. Switching tabs keeps connections and enabled event recording active; closing a tab disconnects its session. Connection status and transcripts remain in memory and are not written to the collection file.

GraphQL subscriptions reuse this session manager through a third protocol, `graphql-ws`, with keys in a separate `gql:` namespace. See [[decisions/graphql-subscriptions-over-websocket]].

The editor follows the existing request editor's theme and controls. It saves connection configuration, reusable messages, and listeners to the collection file. A Socket.IO acknowledgement is displayed beside the send that requested it.

The socket editor renders its protocol badge, shared collection base URL selector, endpoint input, connection button, and request deletion dialog in the same fixed header used by HTTP requests. The selected base URL combines with a relative socket endpoint when connecting. An absolute socket URL entered as the endpoint is used directly. WebSocket connections convert an HTTP or HTTPS base URL to the matching WS or WSS scheme.

The editor body uses a Socket Configuration panel with Messages, Headers, and Socket.IO Listeners tabs. Its transcript appears in a separate response-style panel below the configuration, with its own heading, entry count, and Clear action.
The configuration heading shows save feedback only while changes are unsaved, saving, or have failed.
The configuration tabs use plain labels without item counts. Handshake headers use Key, Value, and Description columns with enable and delete actions plus a blank add row. Socket.IO listeners use one Event field per row with the same actions and add-row pattern.

## Related pages

- [[decisions/file-backed-restrequest-editing]]
- [[patterns/frontend/create-new-tabs-kind]]
