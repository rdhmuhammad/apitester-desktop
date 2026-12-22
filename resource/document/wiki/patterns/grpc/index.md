# gRPC Patterns

**Summary**: Patterns for the gRPC transport between Electron and the Go backend: contracts, handlers, streams, and renderer exposure.
**Sources**: `proto/apitester/v1/*.proto`, `internal/adapter/grpc/*.go`, `frontend/electron/rpcClient.ts`, `frontend/src/rpc/*.ts`
**Last updated**: 2026-12-22

---

- [[patterns/grpc/example-of-grpc-service-module]] - End-to-end workflow from `.proto` to handler, registration, Main registry, and renderer contract.

gRPC replaced the Gin controller patterns (`patterns/controller/*`) and Socket.IO module patterns (`patterns/socket/*`) in Phase 4. Those pages were removed.

## Related pages

- [[patterns/backend/index]]
- [[patterns/frontend/index]]
- [[decisions/grpc-ipc-contract]]
