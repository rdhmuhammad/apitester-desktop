### Apitester Staging 0.6.0-staging.2

This is a **staging build** for testing the new engine and GraphQL support before they reach production. It installs
as a separate app, **Apitester Staging**, and does not touch an existing **Apitester** install:

- Own install folder (`C:\Program Files\Apitester Staging`), Start menu entry, desktop shortcut and uninstall entry.
- Own data folder (`C:\ProgramData\Apitester Staging`): collections and history are not shared with production.
- Own process names (`apitester-staging.exe`, `apitester-staging-backend.exe`), so installing, updating or
  uninstalling staging never stops or removes the production app, and vice versa.
- Updates only from newer staging prereleases; production installs never see staging builds.
- A **Staging** badge in the title bar tells the two apps apart.

### New in 0.6.0-staging.2: GraphQL

- **GraphQL requests.** Choose **GraphQL** as the body of any HTTP request, or create one with **New Tab → New GraphQL
  Request** or a folder's menu. The editor has Query and Variables panes, and `{{variables}}` work in both. These
  requests show a **GQL** label in the sidebar and tabs. The body is stored in Postman's format.
- **Schema.** The schema is fetched from the endpoint automatically (introspection, with the request's URL, auth and
  headers) and cached for each request. **Refresh** fetches it again. If the server has introspection turned off, use
  **Import schema…** to load an SDL file (`.graphql`, `.graphqls`, `.gql`) or an introspection JSON file. An imported
  file is used until you choose **Clear imported schema**.
- **Schema-aware editor.** Autocomplete, error underlines and hover docs for fields and arguments. The **Docs** panel
  browses every type, and Ctrl/Cmd+click on a field opens it there. When the query has more than one operation, a
  selector picks the one to send.
- **Errors in responses.** GraphQL servers report errors in the response body, often with HTTP 200. A
  **GraphQL errors (n)** badge now appears next to the status and opens a list of each error's message, code, path and
  location.
- **Subscriptions.** When the operation is a `subscription`, Send becomes **Subscribe** and the response area shows a
  live transcript over WebSocket (`graphql-transport-ws`, or the older `graphql-ws` protocol). An optional
  **Subscription URL** covers servers that serve subscriptions on a separate endpoint. Scripts don't run for
  subscriptions.
- **Scripts.** Pre-request scripts can read and replace the GraphQL body with
  `pm.request.body.update({mode: "graphql", graphql: {query, variables}})`, and tests can check
  `pm.response.json().errors`.

### New since 0.5.0 (already in 0.6.0-staging.1)

- The backend now talks to the app over gRPC instead of local HTTP/Socket.IO. Electron starts and supervises it
  directly, so the separate Windows service from v0.5.0 and earlier is gone.
- Requests are sent by the Go backend instead of the renderer: custom `Host`, `Cookie` and `User-Agent` headers are
  sent as entered, and gzip, deflate and Brotli responses are decoded.
- Pre-request and test scripts run in a sandboxed WebAssembly (QuickJS) engine with a 5 second and 64 MiB limit per
  script.
- Query parameters are sent in the order shown in the Params table.
- Responses larger than 50 MiB show a notice that only the first 50 MiB is displayed.
- If the backend crashes repeatedly right after starting, the app stops retrying after 3 attempts and shows an error
  instead of restarting forever.
