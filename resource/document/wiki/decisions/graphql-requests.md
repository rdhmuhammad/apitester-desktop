# GraphQL Requests

**Summary**: How GraphQL works in Apitester: a body mode of an HTTP request (like Postman), saved through `UpdateGraphQLBody`, created with a New GraphQL Request shortcut, and edited in a schema-aware CodeMirror editor. The schema comes from introspection or an imported file and is cached in BoltDB. Responses show GraphQL errors even on HTTP 200, and scripts read and change GraphQL bodies the Postman way.
**Sources**: User decisions on 2026-12-25 in [[tasks/graphql-request-feature]]; code on `claude/lucid-wright-1pfvt9`: `internal/service/restrequest/usecase.go`, `internal/service/requestruntime/graphql_schema.go`, `internal/service/requestruntime/resolver.go`, `frontend/src/pages/editor/components/RequestConfig/GraphQLBodyEditor.tsx`, `GraphQLSchemaBar.tsx`, `GraphQLDocsPanel.tsx`, `frontend/src/pages/editor/hooks/useGraphQLSchema.ts`, `frontend/src/pages/editor/utils/graphqlSchemaTools.ts`, `frontend/src/pages/editor/utils/graphqlEditorExtensions.ts`, `frontend/src/pages/editor/utils/graphqlOperations.ts`, `frontend/src/pages/editor/utils/graphqlResponse.ts`, `frontend/src/pages/editor/components/RequestConfig/ResponseView.tsx`, `internal/service/requestruntime/graphql_scripts_test.go`, `frontend/testing/scenario/graphql-*.spec.ts`
**Last updated**: 2026-12-25

---

## Decision

GraphQL is `body.mode = "graphql"` on an ordinary HTTP request, not a new request type. The user chose this on 2026-12-25 because it ships faster and matches Postman. URL, auth, headers, scripts, examples and history work unchanged, and Postman collections round-trip.

The body is stored in Postman's shape: `body.graphql = {query, variables, operationName?, subscriptionUrl?}`. `variables` stays a string, so `{{var}}` placeholders and half-typed JSON survive saving.

## Editing and saving (GQL-01)

- `RestRequestService.UpdateGraphQLBody` saves `query` and `variables`. For `operation_name` and `subscription_url`, unset keeps the stored value and an empty string clears it.
- Switching the body type keeps the other modes' content in the file (as Postman does), so switching back restores the query.
- The engine sends `{"query", "variables", "operationName"?}` as `application/json`. Empty variables are sent as `{}`, because Apollo rejects a string.
- The editor has two panes: Query (CodeMirror with `cm6-graphql` highlighting) and Variables (JSON with the `{{var}}` overlay and an invalid-JSON warning that ignores unquoted placeholders).

## Creating GraphQL requests (GQL-02)

`CreateRestRequest` with `type = "graphql"` creates an HTTP `POST` with `Content-Type: application/json` and an empty GraphQL body. The New Tab menu and the folder context menu offer New GraphQL Request. The shared `requestLabel` helper labels these requests GQL in the sidebar, drag preview and tabs, using the tree's `body_mode`.

## Schema: introspection, import and cache (GQL-03)

Four `RuntimeService` RPCs fetch, read, import and clear a request's schema. The schema is cached in BoltDB (bucket `GraphQLSchema`), never in the collection file. An imported file takes priority over introspection until it is cleared. Details are in [[decisions/go-request-runtime]].

## Schema-aware editor (GQL-04)

**Placeholders are masked first.** Lint, hover and completion run on a copy of the query where each `{{var}}` outside strings is replaced by underscores of the same length (`scanGraphQLPlaceholders`), so the document parses and positions stay the same. Problems that touch a placeholder are dropped, because the value is filled in before sending.

**Engines.** The editor uses `graphql-language-service` (pinned to the version `cm6-graphql` uses, so there is one `graphql` copy):

- Lint: syntax errors always; validation errors and deprecation warnings only with a valid schema. An empty or comment-only query shows nothing.
- Hover: the field or argument signature and its description.
- Completion: fields, arguments, types and enum values. Tab accepts, as in the other editors.
- Ctrl/Cmd+click on a field opens the Docs panel at its parent type with the field highlighted (`cm6-graphql`'s `jump`).

**Fixed extensions, changing schema.** Sandpack appends a changed `extensions` array to the editor instead of replacing it, which would stack duplicate linters. The editor therefore gets one fixed extension set per mount (`createGraphQLEditorBridge`), and the schema is swapped in through `cm6-graphql`'s state field (`updateSchema`). A remounted editor reads the latest schema when it is created.

**When the schema is fetched** (`useGraphQLSchema`):

- Automatically when nothing is cached, or when the request's resolved URL (`ResolveRequest`) no longer matches the URL the cached schema came from. This covers editing the URL (debounced, about 1 second) and switching the selected base URL. An imported file is never replaced automatically. Saved examples never fetch.
- A failed automatic fetch is not retried for the same URL until Refresh, import or clear. Its message comes back when the tab is reopened.
- Refresh fetches on demand. Import schema… opens the file picker (`openFileDialog` with GraphQL filters) and Clear imported schema goes back to introspection.

**Status and notices.** The schema bar shows "Schema fetched 3 min ago" or "Schema imported from schema.graphql". A failed fetch or import shows a quiet amber line under the bar, never a toast. Without a schema, the editor still works and shows only syntax errors.

**Docs panel.** It browses the query, mutation and subscription root types and every named type: fields with arguments and defaults, input fields, enum values, possible types, interfaces, descriptions and deprecations. It has a type search and a back stack. It opens as a third column next to Query and Variables.

**Operation selector.** It appears when the query has more than one operation, and the choice is saved as `operationName`. When a second operation is typed, the first named one is chosen and saved, so Send works. Renaming the chosen operation keeps it selected (matched by position). Going back to one operation clears the name. Half-typed documents keep the stored name. The selector also decides Send versus Subscribe ([[decisions/graphql-subscriptions-over-websocket]]).

## Responses and scripts (GQL-05)

- **Errors badge.** For a GraphQL request, a response whose body has a non-empty top-level `errors` shows a red **GraphQL errors (n)** badge next to the HTTP status, even on HTTP 200 (the usual case: GraphQL servers report errors in the body, often next to partial `data`). The badge opens a GraphQL errors tab beside Pretty and Console. It lists each error's message, `extensions.code`, path (`user.friends[0]`), locations (line and column) and other extensions. Saved examples get the same treatment. `readGraphQLErrors` (`utils/graphqlResponse.ts`) reads parsed JSON or JSON text and shows at most 200 errors.
- **Scripts.** No script host change was needed. A pre-request script can read `pm.request.body.mode` and `pm.request.body.graphql`, and replace them with `pm.request.body.update({mode: "graphql", graphql: {query, variables, operationName}})`. Tests read `pm.response.json().errors`.
- **Object variables.** A script (or an imported collection) may set `graphql.variables` to an object instead of a JSON string. The engine now resolves `{{vars}}` in every string value of the object (`resolveVarsDeep`), as it already did for the string form. Keys are left alone.
- Script completions list `graphql.operationName` and say that `variables` may be an object.

## Tests

- Go: `graphql_payload_test.go` (payload, `operationName`, object variables), `graphql_scripts_test.go` (a pre-request script replaces the GraphQL body; a test reads `errors` on HTTP 200; real WASM script engine), `graphql_schema_test.go` (introspection, import, cache), `resolve_test.go`, and the gRPC adapter round trips.
- Renderer units: `graphqlBody.test.ts`, `graphqlOperations.test.ts`, `graphqlSchemaTools.test.ts` (build, lint with placeholders, hover, completion, operation auto-select, Docs model), `graphqlResponse.test.ts` (errors parsing, paths).
- Playwright:
  - `graphql-body.spec.ts`, `graphql-create.spec.ts` and `graphql-subscription.spec.ts`.
  - `graphql-response.spec.ts`: the errors badge and list on HTTP 200, a test script reading `errors`, and no badge without errors.
  - `graphql-schema.spec.ts`: automatic fetch, lint, hover, completion, Docs, Ctrl+click, operation selection with Send, refetch on an endpoint change, the disabled-introspection notice, import (stubbed file picker), a broken file with line and column, and clear.

## Limits

- Completion for the Variables pane (from the operation's variable definitions) is not implemented.
- Federation subgraph SDL that only extends types (`extend type Query`) imports with a warning but can't be built into a schema, so autocomplete stays off for it.

## Related pages

- [[tasks/graphql-request-feature]]
- [[decisions/go-request-runtime]]
- [[decisions/graphql-subscriptions-over-websocket]]
- [[decisions/websocket-and-socketio-collection-requests]]
