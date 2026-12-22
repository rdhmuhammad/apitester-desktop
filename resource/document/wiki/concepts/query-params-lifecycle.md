# Query Params Lifecycle

**Summary**: How the endpoint input and Params table stay in sync, and how Apitester serializes the query when sending a request.
**Sources**: `frontend/src/pages/editor/components/RequestConfig/ParamsContent.tsx`, `frontend/src/layout/components/header/RequestHeader.tsx`, `frontend/src/pages/editor/hooks/useRequestConfig.ts`, `frontend/src/pages/editor/services/requestConfig.ts`, `internal/service/restrequest/usecase.go`, `internal/service/requestruntime/resolver.go`
**Last updated**: 2026-12-22

---

## Data model

Query parameters reside on the request URL model as `Request.URL.Query` (`url.query` in JSON, omitted when empty). In Go, each entry is represented by `collectionService.Property` (`internal/service/collection/dto.go`) containing:
- `id`: unique UUID string
- `key`: query parameter key
- `value`: parameter value (supports `{{variable}}` templates)
- `description`: optional human-readable parameter documentation
- `disabled`: boolean flag indicating whether the parameter is excluded from the outgoing request and raw URL

In the frontend TypeScript definitions (`frontend/src/pages/editor/types/api.ts`), each query parameter item adheres to `ItemUrl`.

## Sync on endpoint change (Endpoint -> Params Table)

When typing or editing in the endpoint bar (`RequestHeader.tsx`):
1. Input changes trigger a debounced (300ms) call to `updateUrl(nextUrl)` via `useDebouncedCallback`.
2. The hook `useRequestConfig` calls `RequestConfigServices.updateUrl`, which makes the `RestRequestService.UpdateURL` gRPC call.
3. The backend usecase method `UpdateURL` (`internal/service/restrequest/usecase.go`) resolves query parameters from the new raw URL string via `resolveQueryParams(req.URL.Raw)`:
   - Strips any fragment/hash component (`#...`).
   - Slices the query string after `?`.
   - Splits pairs on `&` and partitions keys and values on `=`.
   - Decodes percent-encoded characters using `url.QueryUnescape`.
   - Generates a UUID `id` for each parameter.
4. The updated `RequestURL.Query` is persisted and returned in the RPC response.
5. The TanStack Query cache (`["request-config", requestId]`) updates, prompting `ParamsContent.tsx` to re-render the Query Params table with the parsed parameters.

## Sync on table change (Params Table -> Endpoint)

When modifying query parameters in `ParamsContent.tsx`:
- **Editing values or descriptions**: `QueryParamRow` maintains local state while focused and debounces changes (300ms) with `debouncedOnChange.flush()` on blur or unmount.
- **Toggling active state**: Clicking the toggle button flips `disabled: !item.disabled`.
- **Deleting**: Clicking the trash icon removes the parameter by `id`.
- **Adding new rows**: Typing into the bottom draft inputs and clicking add appends a new item with `crypto.randomUUID()`.

All modifications invoke `updateQuery(nextQuery)`:
1. `useRequestConfig` optimistically updates the TanStack Query cache (`(current) => ({ url: { ...current.url, query } })`) for instantaneous UI feedback.
2. The hook calls `RestRequestService.UpdateQuery` over gRPC.
3. The backend `UpdateQuery` usecase assigns missing UUIDs and reconstructs the raw endpoint string using `updateRawURLQuery(item.Request.URL.Raw, req.Query)`:
   - `buildQueryString(properties)` omits disabled items and empty key/value pairs.
   - Pairs are serialized as `key=value`, `key` (if value is empty), or `=value` (if key is empty), joined by `&`.
   - The query string replaces any existing query portion in `rawURL` while preserving the base path and fragment.
4. The updated `request.url.raw` returned from the server (and updated in the query cache) triggers the `useEffect` in `RequestHeader.tsx` (`setEditedEndpoint(request?.url?.raw ?? "")`), keeping the URL input in sync with table changes.

## Serialization when sending a request

The Go request runtime (`buildQueryString` / `buildTargetURL` in `internal/service/requestruntime/resolver.go`) builds the query from the enabled Params rows after variable resolution and the pre-request script. It encodes unescaped characters, and it keeps valid percent escapes such as `%3A`, which Postman collections may already contain. The request on the wire and the Request Raw preview use the same query string (see [[decisions/go-request-runtime]]).

**Known limit**: serialization goes through Go's `url.Values.Encode()`, which **sorts parameters by key**, with duplicate keys grouped together. The wire order can therefore differ from the order in the Params table (e.g. `b=2&a=1` is sent as `a=1&b=2`). This matters for APIs that sign or depend on parameter order.

## UI

`ParamsContent` shows a **Query Params** table always. Each row provides an editable key, value (with `VariableInput` overlay), description, enable/disable toggle, and delete action. When path variables are also present on the URL, the **Path Variables** table renders beneath it.

## Related pages

- [[concepts/path-variable-lifecycle]]
- [[concepts/base-url-lifecycle]]
- [[decisions/debounced-request-config-mutations]]
- [[decisions/go-request-runtime]]
