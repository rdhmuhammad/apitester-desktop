# Base URL Lifecycle

**Summary**: Explains the end-to-end lifecycle and mechanism of `baseUrl` in API Tester, from backend collection variable categorization to frontend header selection, Go `requestruntime` template/script resolution, `BASE_URL` mutation handling, and `net/http` dispatch.
**Sources**: `internal/service/collection/usecase.go`, `internal/service/requestruntime/resolver.go`, `internal/service/requestruntime/http_client.go`, `internal/service/requestruntime/usecase.go`, `frontend/src/layout/components/header/RequestHeader.tsx`, `frontend/src/layout/hooks/useSendRequest.ts`
**Last updated**: 2026-12-22

---

The `baseUrl` represents the root endpoint for API requests within a collection. Rather than being a static string, its lifecycle spans backend collection categorization, UI selection and dynamic generation, template variable interpolation, pre-request script sandboxing, and runtime transport resolution.

## 1. Backend Detection & Categorization

In the backend collection service, collection variables are evaluated to detect if they represent a base URL.

- **Pattern Matching**: The collection usecase defines a case-insensitive regular expression:
  ```go
  var baseURLRegex = regexp.MustCompile(`(?i)(base.*url|url.*base)`)
  ```
- **Lifecycle Evaluation**:
  - `PrepareCreate()`: When a collection is created or imported, any variable key matching `baseURLRegex` is assigned `Category = "BASE_URL"` and persisted directly to the collection JSON on disk.
  - `PrepareVariables()`: When a collection is loaded, any variable key matching `baseURLRegex` without an existing category is tagged with `Category = "BASE_URL"`. If no variable has `IsSelected == true`, the first `BASE_URL` found is automatically marked `IsSelected = true`. It also updates `RequestUrl.host` of every request to `{{<selected_key>}}` and replaces the old host inside `RequestUrl.raw` with the new host (e.g. `{{oldDev}}/auth/login` => `{{dev}}/auth/login`).
  - `SelectBaseURL()`: gRPC RPC (`CollectionService.SelectBaseURL`) to select a base URL by ID, key, or value, updating `isSelected` and persisting the change.
  - `AddVariable()` and `UpdateVariable()`: When a variable is inserted or updated via collection usecases, if `isBaseURLVar(key)` evaluates to `true`, the variable's category is set to `"BASE_URL"`.

## 2. Frontend Header Selection & Provisioning

The frontend editor header manages available base URLs for the active collection:

- **Option Extraction**: `RequestHeader.tsx` reads collection variables and filters for those with `category === "BASE_URL"`, deduplicating unique values into `baseUrlOptions`.
- **Active Selection**: When a request is loaded (or tab changed), `getBaseUrlFromRequest` resolves the base URL directly from the request (e.g. `raw` url with `{{variable}}` or origin). If not specified on the request, it resolves from the collection variable with `isSelected === true`, falling back to `baseUrlOptions[0]`.
- **On-the-fly Selection**: Selecting a base URL in the header dropdown calls the `selectBaseUrl` endpoint in the background, temporarily disabling the dropdown while the change persists.
- **Dynamic Creation**: Users can add a new base URL directly via the dropdown interface. `getNextBaseUrlKey()` sequentially generates keys (`base_url`, `base_url_1`, `base_url_2`, etc.) and invokes `createVariableMutation` followed by `selectBaseUrlMutation` to persist and select the new variable.

## 3. Template Resolution & Enforcement

During request preparation in `RequestHeader.tsx`, variable interpolation replaces Mustache-style tags (`{{...}}`):

- **Category-Enforced Resolution**: In `resolveVariableValue()`, a variable reference is resolved to `selectedBaseUrl` **only if** the matched collection variable has `category === "BASE_URL"`. Variables without this category are treated as standard collection variables.
- **Runtime Variables Synchronization**: All variables with `category === "BASE_URL"` in `effectiveRuntimeVariables` and `useSendRequest.ts` `varsObj` are dynamically bound to the current `selectedBaseUrl`.
- **Endpoint Prefix Extraction**: `formatEndpoint()` only strips leading variable tags from the endpoint URL if the variable belongs to `category === "BASE_URL"`, preserving URL path variables (e.g. `/users/{{userId}}`).

## 4. Pre-Request Script Sandboxing & Mutation

Before an HTTP request is dispatched by `requestruntime.Usecase.Execute`, pre-request scripts run inside Go's Extism/QuickJS WASM sandbox (`scriptruntime`) and can inspect or mutate `BASE_URL`:

- **Sandbox Injection**: `LoadExecutionContext` loads active collection variables and `SelectedBase` (`BASE_URL`), and `prepareInitialState` exposes `BASE_URL` in the script environment variable map.
- **Script Mutation & Persistence**: If a pre-request script mutates `BASE_URL` (e.g. `pm.environment.set("BASE_URL", "https://api.staging.example.com")`), mutations persist atomically via `collection.Usecase.ApplyVariableMutations`. When `pm.request.url` was not directly rewritten, Go retains the original relative `baseEndpoint` and resolves against the updated `BASE_URL`.
- **Origin Re-parsing**: If the script rewrites `pm.request.url` to an absolute URL (`https://...`), `buildRawRequest` / `buildTargetURL` preserve and resolve the full rewritten URL against any remaining path/query rules.

## 5. Go `net/http` Dispatch

The final HTTP transmission executes directly inside Go (`internal/service/requestruntime/http_client.go`) when the frontend invokes `RuntimeService.Execute` over Electron gRPC IPC via `RequestConfigServices.executeRequest` and `useSendRequest.ts` (`useRequestSender`):

- **Direct Transport**: Go's `net/http` client dispatches HTTP/HTTPS requests directly from localhost without browser CORS limits, and the renderer runs with `webSecurity: true` (see [[decisions/go-request-runtime]]).
- **Wire Headers & Preview**: `buildRawRequest` formats the canonical HTTP/1.1 preview (`METHOD target HTTP/1.1\nHost: ...`), and `applyWireHeaders` sets `Host` (`httpReq.Host`), `User-Agent`, `Cookie`, `Origin`, and `Content-Length` on the wire.

## Related pages

- [[decisions/go-request-runtime]]
- [[concepts/backend/postman-prerequest-script-dto]]
- [[patterns/frontend/rpc-service-and-query-hook-wiring]]
- [[decisions/debounced-request-config-mutations]]
- [[patterns/usecase/new-usecase-workflow]]
