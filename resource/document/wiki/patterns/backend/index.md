# Backend Patterns

**Summary**: Patterns for composing the Go backend: the shared DB and logger, the token-protected gRPC server, and service registration.
**Sources**: `cmd/api/main.go`, `cmd/bootstrap/register.go`, `shared/api/api.go`, `shared/api/default.go`
**Last updated**: 2026-12-22

---

- [[patterns/backend/grpc-server-composition]] - Composition root, server construction, service registration, and process flags.

The earlier Gin HTTP + Socket.IO registration pattern was removed with the Phase 4 gRPC migration. See [[decisions/grpc-ipc-contract]].

## Related pages

- [[patterns/grpc/index]]
- [[patterns/usecase/index]]
