# gRPC Server Composition

**Summary**: How `cmd/api` builds the single shared `*bbolt.DB` and logger, creates the token-protected gRPC server, and registers every service handler in `cmd/bootstrap/register.go`.
**Sources**: `cmd/api/main.go`, `cmd/bootstrap/register.go`, `shared/api/api.go`, `shared/api/default.go`, `internal/adapter/grpc/server.go`, `internal/adapter/grpc/interceptor.go`
**Last updated**: 2026-12-22

---

## Layers

```mermaid
flowchart LR
  Main["cmd/api/main.go"] --> Default["shared/api.Default()"]
  Main --> Register["cmd/bootstrap.Register(app)"]
  Register --> Factory["ConfigureGRPC: grpcadapter.NewServer(token)"]
  Register --> Regs["RegisterGRPC: handlers + Register*ServiceServer"]
  Regs --> Handlers["internal/adapter/grpc handlers"]
  Handlers --> Usecases["internal/service/* usecases"]
```

- **`shared/api.Default()`** opens the one BoltDB file (`BOLT_DB_PATH`, else `<UserConfigDir>/apitester/collection.db`) and builds the logger (`LOG_PATH` optional). Both go into `api.Conns{DB, Logger}`.
- **`api.Api`** owns the gRPC listener and server only. It has no HTTP router or Socket.IO server.
  - `ConfigureGRPC(factory)` sets how the `*grpc.Server` is built.
  - `RegisterGRPC(registrar)` queues service registrations. `Start()` runs them, then serves.
  - `ListenGRPC(addr)` binds early so `main.go` can print the `READY` handshake before serving. Without it, `Start()` binds `127.0.0.1:$APP_PORT` (default `8999`).
  - `Shutdown(ctx)` runs `GracefulStop`, closing the watcher, BoltDB, and logger. It falls back to `Stop` when `ctx` expires.
- **`cmd/bootstrap.Register(app)`** is the composition root. It is the only place that decides which services exist.

## Server construction

`grpcadapter.NewServer(logger, os.Getenv("APITESTER_LAUNCH_TOKEN"))`:

- Sets 32 MiB send/receive limits (`MaxMessageBytes`).
- Adds unary and stream interceptors that require `authorization: Bearer <launch token>` metadata. A missing or wrong token returns `Unauthenticated`. The token comparison is constant-time.
- Adds an `UnknownServiceHandler` that also checks the token before answering `Unimplemented`, so unknown services can't be probed without it.
- If the token is empty, auth is disabled and a warning goes to stderr. This is only meant for a manually started dev backend.

## Registering services

```go
app.RegisterGRPC(func(conn api.Conns, reg grpc.ServiceRegistrar) {
    colService := collectionService.NewUsecase(conn.Logger, conn.DB)
    scriptService := scriptruntime.NewUsecase(conn.Logger)
    go func() { _ = scriptService.Warmup(context.Background()) }()
    runtimeService := requestruntime.NewUsecase(conn.Logger, colService, scriptService)

    apitesterv1.RegisterProjectServiceServer(reg, grpcadapter.NewProjectHandler(conn.Logger, conn.DB))
    apitesterv1.RegisterRuntimeServiceServer(reg, grpcadapter.NewRuntimeHandler(conn.Logger, runtimeService, scriptService))
    // ... Environment, TestSuite, Tree, Collection, RestRequest, Documentation
})
```

- Most handlers receive `(logger, *bbolt.DB)` and build their own usecase. Usecases create typed repositories locally with `db.NewRepository`.
- Usecases shared by several services, like the collection usecase and the script runtime used by `requestruntime`, are built once in the registrar and passed in.
- Expensive one-time work (compiling `scripthost.wasm`) is warmed up in a goroutine, so startup and the `READY` handshake aren't delayed.

## Process flags (`cmd/api/main.go`)

| Flag | Purpose |
|---|---|
| `--env <file>` | Loads an env file. A missing file only logs a warning. |
| `--grpc-listen <addr>` | Address to bind, e.g. `127.0.0.1:0`. Defaults to `127.0.0.1:0` when `--handshake-stdout` is set. |
| `--handshake-stdout` | Prints exactly one stdout line, `READY {"grpcPort":N}`, and sends all logs to stderr. |
| `--exit-on-stdin-eof` | Shuts down gracefully when stdin closes, so Go exits even if Electron is killed. |

The `READY` line is flushed best-effort: `Sync()` errors are ignored because `fsync` on a pipe fails on Linux/macOS (see [[decisions/electron-managed-backend-process]]).

## Related pages

- [[patterns/backend/index]]
- [[patterns/grpc/example-of-grpc-service-module]]
- [[patterns/usecase/new-usecase-workflow]]
- [[decisions/grpc-ipc-contract]]
- [[decisions/electron-managed-backend-process]]
