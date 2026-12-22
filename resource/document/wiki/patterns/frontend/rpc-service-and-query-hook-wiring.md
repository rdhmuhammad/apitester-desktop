# RPC Service and Query Hook Wiring

**Summary**: Frontend features call the Go backend through typed `rpcInvoke` / `rpcStream` service methods, map protobuf replies to UI DTOs, and expose server data through a feature-local TanStack Query hook. This replaces the earlier Axios and Socket.IO wiring.
**Sources**: `resource/document/raw/patterns/frontend/Pattern of wiring.md`, `frontend/src/rpc/client.ts`, `frontend/src/rpc/contracts.ts`, `frontend/src/rpc/mappers.ts`, `frontend/src/layout/services/collection.ts`, `frontend/src/layout/hooks/useCollection.ts`, `frontend/src/pages/editor/services/requestConfig.ts`, `frontend/src/pages/editor/hooks/useRequestConfig.ts`, `frontend/src/pages/editor/services/documentation.ts`, `frontend/electron/preload.cjs`, `frontend/electron/rpcClient.ts`
**Last updated**: 2026-12-22

---

## Transport in one picture

```mermaid
flowchart LR
  Hook["Feature hook (useQuery / useMutation)"] --> Svc["Feature service (services/*.ts)"]
  Svc --> Client["src/rpc/client.ts rpcInvoke / rpcStream"]
  Client --> Preload["preload.cjs window.electronAPI.rpc"]
  Preload --> Main["Electron Main rpcClient.ts (@grpc/grpc-js + token)"]
  Main --> Go["Go gRPC server"]
```

The renderer never opens a network connection to the backend and never sees the launch token. Only Electron Main talks gRPC. The renderer has no `axios` and no app Socket.IO client. (`socket.io-client` is still a dependency for Electron Main's user-facing Socket.IO *request* feature, see [[decisions/websocket-and-socketio-collection-requests]].)

## Service layer

Create a service object in a feature-local `services` folder. Each method makes one RPC, maps the reply to the UI shape, and returns only the useful value.

```ts
import {rpcInvoke} from "@/rpc/client.ts"
import {requireProtoField, toUiActiveCollection, toUiCollection} from "@/rpc/mappers.ts"

export const CollectionServices = {
  listCollections: async (rescan = false): Promise<Collection[]> => {
    const res = await rpcInvoke("CollectionService", "listCollections", {rescan})
    return res.collections.map(toUiCollection)
  },
  getActiveCollection: async (): Promise<Collection> => {
    const res = await rpcInvoke("CollectionService", "getActiveCollection")
    return toUiActiveCollection(requireProtoField(res.collection, "collection"))
  },
}
```

- `rpcInvoke(service, method, payload?, {signal?})` is fully typed from `src/rpc/contracts.ts`. A typo in a service or method name fails `tsc`.
- Payloads are `Partial<Request>`. Main fills defaults through the generated `fromPartial`.
- Put DTO conversion in `src/rpc/mappers.ts` (`toUi*` / `toProto*`). Keep the UI types already used by components (snake_case fields on `Collection`/`Project`, ISO date strings) instead of leaking protobuf shapes.
- Use `requireProtoField(value, name)` for message fields the backend always sets but protobuf marks optional.

## Errors and cancellation

- A failed call throws `RpcClientError` with the gRPC `code` and message. Use `rpcErrorMessage(err, fallback)` for toasts. `InvalidArgument` messages come straight from `localerror.InvalidData` and are written for the user.
- Pass an `AbortSignal` to cancel. Main cancels the in-flight call (`rpc-cancel`), the Go `ctx` is cancelled, and the promise rejects with an `AbortError`. Check for it with `isRpcAbortError(err)`, as `useSendRequest` does so a cancelled send isn't reported as a failure.

## Streams (replacing socket listeners)

Server-streaming RPCs push change hints. Wrap them in a subscribe function that reconnects and returns a disposer:

```ts
onNotifyChanges: (callback: (p: NotifyChangesPayload) => void): (() => void) => {
  let disposed = false
  let closeStream: (() => void) | null = null
  let retryTimer: ReturnType<typeof setTimeout> | null = null

  const connect = () => {
    if (disposed) return
    closeStream = rpcStream("CollectionService", "watchCollectionRefresh", {}, {
      onData: (ev) => callback({refresh: ev.refresh, ...(ev.scope === "list" ? {scope: "list" as const} : {})}),
      onError: () => scheduleReconnect(),
      onEnd: () => scheduleReconnect(),
    })
  }
  const scheduleReconnect = () => {
    if (disposed || retryTimer) return
    retryTimer = setTimeout(() => { retryTimer = null; connect() }, 1000)
  }

  connect()
  return () => { disposed = true; if (retryTimer) clearTimeout(retryTimer); closeStream?.() }
}
```

Call it from a `useEffect` and return the disposer. On an event, invalidate or refetch the affected query keys rather than trusting the event payload as state. Main closes all streams of a `webContents` on navigation or destroy.

Live document editing (`DocumentationService.EditDocumentContent`) and request-config edits (`RestRequestService.Update*`) are ordinary unary calls now. Before, they were socket emits.

## Query hook

Create a feature-local hook in a `hooks` folder. Use `useQuery` for reads and `useMutation` (or a hook-owned mutation coordinator) for writes.

- Query keys include the feature name and any parameter that changes the result (`["collection", "list"]`, `["collection", "variables"]`).
- Disable dependent queries until their input exists (`enabled: Boolean(collectionId)`).
- Use `gcTime: 0` when data shouldn't be kept after it's unused, and `refetchOnWindowFocus: false` to avoid implicit refetches.
- Return stable empty fallbacks (`EMPTY_COLLECTIONS`) while data loads.
- Map mutation errors to toasts with `rpcErrorMessage`, and invalidate the affected keys in `onSuccess`.

Return domain-oriented data and flags, so components don't handle query objects:

```ts
return {
  collections: collectionsQuery.data ?? EMPTY_COLLECTIONS,
  variables: variablesQuery.data ?? EMPTY_VARIABLES,
  isLoadingVariables: variablesQuery.isLoading || variablesQuery.isFetching,
  refetchCollections: collectionsQuery.refetch,
  updateAuthMutation,
}
```

## Component usage

Components validate and normalize input, then call the hook's operation. After a successful mutation they close or reset the UI and select the returned resource. When several sibling components edit the same resource, share one stable query key and let the hook coordinate versioned writes, instead of adding a context proxy.

## Adding a new backend call

1. Add the RPC to the `.proto` file and run `buf generate`.
2. Register the method in `RPC_METHODS` (`frontend/electron/rpcClient.ts`) and in `src/rpc/contracts.ts`.
3. Add mappers and the service method, then use it from the hook.

See [[patterns/grpc/example-of-grpc-service-module]] for the backend side.

## Related pages

- [[patterns/frontend/index]]
- [[patterns/grpc/example-of-grpc-service-module]]
- [[decisions/grpc-ipc-contract]]
- [[concepts/frontend/redux-toolkit]]
- [[patterns/frontend/create-new-tabs-kind]]
