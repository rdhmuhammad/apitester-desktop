# GraphQL Subscriptions over WebSocket

**Summary**: A GraphQL subscription is not a separate request type. It is a GraphQL HTTP request whose selected operation is a `subscription`. Subscribe resolves the request in Go the same way Send does, then Electron Main opens it over WebSocket with the `graphql-transport-ws` protocol (legacy `graphql-ws` as a fallback). The live transcript stays in memory and is never saved.
**Sources**: User decisions on 2026-12-25 (GraphQL as a body mode like Postman; subscriptions required in the first release); GQL-06 in [[tasks/graphql-request-feature]]; code on `claude/lucid-wright-1pfvt9`: `proto/apitester/v1/runtime.proto`, `internal/service/requestruntime/resolve.go`, `frontend/electron/socketSessions.ts`, `frontend/src/pages/editor/hooks/useGraphQLSubscription.ts`, `frontend/src/pages/editor/utils/graphqlOperations.ts`, `frontend/src/pages/editor/components/RequestConfig/GraphQLSubscriptionPanel.tsx`
**Last updated**: 2026-12-25

---

## Decision

The GQL-06 flow asked for a choice between a new `graphql-ws` request type and reusing socket sessions through a protocol adapter. We chose the **protocol adapter on the GraphQL HTTP request**:

- **No new request type.** The user already decided that GraphQL is an HTTP body mode, as in Postman ([[tasks/graphql-request-feature]]). A subscription shares the query editor, variables, URL, auth, headers and collection format of every other GraphQL request. Postman export stays unchanged.
- **The operation decides.** When the selected operation is a subscription, the Send button turns into **Subscribe** and the response area shows a live transcript. The selected operation is the one named by `operationName`, or the only operation in the document. Changing the query back to a query or mutation restores Send and the HTTP response view.
- **The socket session plumbing is reused.** `frontend/electron/socketSessions.ts` gains a third protocol, `graphql-ws`, next to `websocket` and `socketio`. It uses the same IPC channels, the same renderer session store (`socketSessionStore.ts`), and the same lifecycle rules as socket requests ([[decisions/websocket-and-socketio-collection-requests]]).

## Resolution: same as Send, without scripts

`RuntimeService.ResolveRequest(collection_id, request)` (Go, `requestruntime/resolve.go`) reuses `prepareInitialState`, the same code Execute uses before it sends. It returns:

- the method and resolved URL (base URL, path variables, query parameters, API key in the query string);
- the enabled headers with variables resolved and auth applied (collection auth inherited), with `Content-Type` reported separately;
- the GraphQL payload (`{"query","variables"[,"operationName"]}`, built by the same `graphQLPayload` helper as Send);
- the WebSocket URL and the TLS setting;
- an isolated `error` for an invalid URL or header ([[decisions/usecase-rules-of-engagement]]).

Pre-request and test scripts **do not run** for subscriptions. A subscription has no single response for a test script to check. Running a pre-request script would also mean changing collection variables each time Subscribe is pressed.

## WebSocket URL

- Default: the resolved request URL, with `http` mapped to `ws` and `https` to `wss`.
- Optional **Subscription URL** field (`body.graphql.subscriptionUrl`) for servers that serve subscriptions on a separate endpoint. It can be absolute (`ws://`, `wss://`, `http://`, `https://`) or relative to the selected base URL, and it may contain `{{variables}}`. It is saved through `UpdateGraphQLBody` (`subscription_url`: unset keeps it, `""` clears it). Postman ignores the unknown field.
- The field appears in the GraphQL body editor when the query is a subscription or a value is already saved.

## Protocol adapter (Electron Main)

- Offers both subprotocols and lets the server choose: `graphql-transport-ws` (the `graphql-ws` library: Apollo Server 4, GraphQL Yoga, Hasura, and others) and the legacy `graphql-ws` (subscriptions-transport-ws).
- Handshake headers are the resolved request headers. Headers the WebSocket handshake sets itself (`Host`, `Connection`, `Upgrade`, `Content-Type`, `Sec-WebSocket-*`, and others) are dropped.
- `connection_init` payload: the resolved headers both as top-level keys (Apollo reads `connectionParams.Authorization`) and in a `headers` object (Hasura reads `connectionParams.headers`).
- After `connection_ack` (10-second timeout), it sends `subscribe` (legacy: `start`) with operation id `1`. `next`/`data` payloads go to the transcript. `error` and `complete` end the operation. `ping` gets a `pong`; legacy `ka` keep-alives are ignored.
- **Unsubscribe** sends `complete` (legacy: `stop`, then `connection_terminate`) and closes with code 1000. Close codes 4400–4500 are shown with their meaning (for example `4403 Forbidden` when `connection_init` is rejected). A server that picks no subprotocol gets the hint "Is this a GraphQL WebSocket endpoint?".
- TLS checks follow the request's setting (skipped by default, as for HTTP requests).

## Session lifecycle

- Session key: `gql:<collectionId>:<requestId>`. It is a separate namespace from socket requests, so one request cannot hold both.
- Switching tabs keeps the subscription running. Closing the tab, or switching collection, ends it (`closeMissing` in `pages/editor/index.tsx`).
- The transcript holds at most 500 entries, stays in memory, and is never written to the collection or to history. Clear empties it.

## Tests

- Go: `resolve_test.go` (inherited auth, `{{vars}}`, payload, URL mapping, relative or absolute subscription URL, isolated errors). `usecase_update_body_test.go` (subscription URL keep, set and clear). The gRPC round trip is covered in `slice1_test.go`.
- Node: `testing/socket-sessions.test.mjs` runs the adapter against the real `graphql-ws` server and a hand-written legacy server. It covers handshake headers, `connection_init`, server complete, client `complete` on stop, a 4403 rejection, a validation error, and a missing subprotocol.
- Renderer: `utils/graphqlOperations.test.ts` (operation detection with `{{placeholders}}` and half-typed documents).
- E2E: `testing/scenario/graphql-subscription.spec.ts` runs against a local `graphql-transport-ws` server. It covers resolved auth, headers and variables, completion, Unsubscribe via Ctrl+Enter and the button, a relative subscription URL, switching back to a query, and ending the subscription by closing the tab.

## Limits (first release)

- No subscriptions over SSE or HTTP multipart (incremental delivery); WebSocket only.
- One operation per tab. Changing the query while subscribed does not restart the subscription; press Unsubscribe and Subscribe again.
- No reconnect or retry after the server closes the connection.

## Related pages

- [[decisions/graphql-requests]]
- [[tasks/graphql-request-feature]]
- [[decisions/websocket-and-socketio-collection-requests]]
- [[decisions/go-request-runtime]]
- [[decisions/grpc-ipc-contract]]
- [[decisions/usecase-rules-of-engagement]]
- [[tasks/backlog]]
