# Example of a gRPC Service Module

**Summary**: Step-by-step workflow for adding or extending a backend feature end to end. It covers the `.proto` contract, `buf generate`, a thin Go handler over a narrow usecase interface, error mapping, registration, the Electron Main method registry, and the renderer contract.
**Sources**: `proto/apitester/v1/*.proto`, `buf.yaml`, `buf.gen.yaml`, `internal/adapter/grpc/project.go`, `internal/adapter/grpc/collection.go`, `internal/adapter/grpc/runtime.go`, `internal/adapter/grpc/errors.go`, `internal/adapter/grpc/mapper_common.go`, `internal/adapter/grpc/refresh_hub.go`, `internal/adapter/grpc/foundation_test.go`, `cmd/bootstrap/register.go`, `frontend/electron/rpcClient.ts`, `frontend/src/rpc/contracts.ts`, `frontend/src/rpc/client.ts`
**Last updated**: 2026-12-22

---

This replaces the former Gin controller and Socket.IO module patterns. Unary RPCs take the place of REST routes, and server-streaming RPCs take the place of socket broadcast events.

## 1. Define the contract

Add messages and RPCs to the relevant file in `proto/apitester/v1/` (one service per file; shared domain messages live in `types.proto`).

```proto
service ProjectService {
  rpc ListProjects(ListProjectsRequest) returns (ListProjectsResponse);
  rpc DeleteProject(DeleteProjectRequest) returns (DeleteProjectResponse);
}
```

- Every RPC gets its own `XxxRequest` / `XxxResponse` pair. That keeps `buf lint` (`STANDARD`) clean and lets fields be added later without breaking callers.
- Freeform JSON uses `google.protobuf.Value` / `Struct`. A field where "unset" differs from "empty" uses `optional` (e.g. `VariableMutation.value`).
- Push events use a server-streaming RPC (`rpc WatchXxx(WatchXxxRequest) returns (stream WatchXxxResponse);`).

## 2. Generate code

Run `buf lint` and `buf generate` from the repo root. The generated output is committed:

- Go: `internal/adapter/grpc/gen/apitester/v1/` (`protoc-gen-go` v1.36.12, `protoc-gen-go-grpc` v1.6.2).
- TypeScript: `frontend/electron/rpc/gen/apitester/v1/` (`ts-proto` from `frontend/node_modules`).

`buf` isn't a repo dependency. `npx @bufbuild/buf` works, with the two Go plugins installed on `PATH`.

## 3. Write the Go handler

One file per service in `internal/adapter/grpc/`. The handler only binds and maps: business logic stays in the usecase.

```go
type ProjectUsecase interface { // narrow: only what this handler calls
    ListProjects(ctx context.Context) ([]service.ProjectResponse, error)
    DeleteProject(ctx context.Context, id string) error
}

type ProjectHandler struct {
    apitesterv1.UnimplementedProjectServiceServer
    usecase ProjectUsecase
    logger  logger.Logger
}

func NewProjectHandler(lg logger.Logger, database *bbolt.DB) *ProjectHandler {
    return &ProjectHandler{usecase: service.NewUsecase(lg, database), logger: lg}
}

func (h *ProjectHandler) ListProjects(ctx context.Context, _ *apitesterv1.ListProjectsRequest) (*apitesterv1.ListProjectsResponse, error) {
    res, err := h.usecase.ListProjects(ctx)
    if err != nil {
        return nil, mapError(h.logger, err)
    }
    return &apitesterv1.ListProjectsResponse{Projects: sliceMap(res, projectRespToProto)}, nil
}
```

Rules:

- Embed `Unimplemented<Service>Server` and depend on a narrow interface. Tests can then swap in fakes.
- Pass the gRPC `ctx` straight into the usecase. Electron cancellation (`rpc-cancel`) and client disconnects reach the usecase as `ctx.Done()`.
- Read request fields with the generated `GetXxx()` getters (they're nil-safe). Put proto↔service conversions in `mapper_common.go` or a module-local `*ToProto` / `protoTo*` helper. Use `sliceMap` / `sliceMapErr` for lists.
- Return every usecase error through `mapError(h.logger, err)`:

| Usecase error | gRPC status |
|---|---|
| `localerror.InvalidDataError` | `InvalidArgument` (message shown to the user) |
| existing `status.Error` | passed through |
| `context.Canceled` / `DeadlineExceeded` | `Canceled` / `DeadlineExceeded` |
| anything else | `Internal` (also logged server-side) |

- Outcomes that are expected at runtime are **data, not errors**. A target-server network failure or a script error inside `RuntimeService.Execute`, for example, comes back as a successful response with an `error` field.

## 4. Streams (replacing socket broadcasts)

Use the generic `RefreshHub[T]` for fan-out. The usecase gets a callback that publishes, and the stream method subscribes until the client goes away:

```go
hub := NewRefreshHub[*apitesterv1.WatchCollectionRefreshResponse]()
uc.SetOnRefresh(func(refresh bool) {
    hub.Publish(&apitesterv1.WatchCollectionRefreshResponse{Refresh: refresh})
})

func (h *CollectionHandler) WatchCollectionRefresh(_ *apitesterv1.WatchCollectionRefreshRequest,
    stream grpc.ServerStreamingServer[apitesterv1.WatchCollectionRefreshResponse]) error {
    ch, cleanup := h.hub.Subscribe(stream.Context())
    defer cleanup()
    for ev := range ch {
        if err := stream.Send(ev); err != nil {
            return err
        }
    }
    return nil
}
```

`Publish` never blocks. Each subscriber has a 16-event buffer, and events beyond that are dropped, so payloads should be "refresh" hints, not state that must arrive.

## 5. Register the service

Add `apitesterv1.Register<Service>Server(reg, grpcadapter.New<Service>Handler(...))` to `cmd/bootstrap/register.go` (see [[patterns/backend/grpc-server-composition]]). Token auth comes from the server interceptors, so handlers never check the token.

## 6. Expose it to the renderer

1. **Electron Main**: add each method to `RPC_METHODS` in `frontend/electron/rpcClient.ts` via `methodSpec(<Service>Service.<method>, <Method>Request)`. Unlisted methods can't be called from the renderer.
2. **Renderer contract**: add `<method>: UnaryContract<Req, Res>` or `StreamContract<Req, Res>` under the service in `frontend/src/rpc/contracts.ts`. Import the generated types with `import type` only, so Vite never bundles `@grpc/grpc-js`.
3. **Feature service**: call it through `rpcInvoke` / `rpcStream` and map to UI DTOs (see [[patterns/frontend/rpc-service-and-query-hook-wiring]]).

## 7. Test

- Handler tests in `internal/adapter/grpc/*_test.go` run a real `grpc.Server` on a loopback listener with fake usecases. `foundation_test.go` holds the interceptor and `mapError` table tests.
- The `cmd/api` process test starts the real binary and checks the `READY` handshake, token rejection, and stdin-EOF shutdown.

## Related pages

- [[patterns/grpc/index]]
- [[patterns/backend/grpc-server-composition]]
- [[patterns/frontend/rpc-service-and-query-hook-wiring]]
- [[patterns/usecase/new-usecase-workflow]]
- [[patterns/usecase/usecase-rules-of-engagement]]
- [[decisions/grpc-ipc-contract]]
