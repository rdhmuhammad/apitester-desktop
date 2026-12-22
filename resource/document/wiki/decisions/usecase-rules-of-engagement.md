# Usecase Rules of Engagement Standards

**Summary**: Architectural decision establishing strict code formatting, error propagation, parameter bounds, decomposition limits, and timeout controls for all backend usecase methods.
**Sources**: `resource/document/raw/patterns/backend/Usecase Rule of engagement.md`, `internal/adapter/grpc/errors.go`
**Last updated**: 2026-12-22

---

## Context

As the backend codebase grows across collection management, request execution, and history recording, usecase methods risk accumulating mixed responsibilities, unstructured error returns, unbounded method signatures, and uncoordinated timeouts. 

Without consistent conventions:
- Errors returned without wrapping bypass centralized console logging.
- Methods with dozens of lines without spacing become difficult to scan and maintain.
- Long parameter lists create high coupling and fragile signatures.
- Usecases that ignore the caller's context keep working after the caller has gone away.

## Decision

All backend usecase methods must adhere to the standardized rules of engagement:

1. **Mandatory Error Logging Entrypoint**: All returned errors must pass through `u.errHandler.ErrorReturn(err)`. This ensures consistent console logging without requiring manual log statements before every `return`.
2. **Context Paragraphing**: Code blocks representing distinct operational stages must be visually isolated with blank lines.
3. **4-Line Single Separation of Concern**: Any sub-context or operational block inside a usecase method spanning more than 4 lines must be extracted to a helper method.
4. **Parameter and Return Budgeting**: Input parameters are capped at 3 (excluding `context.Context`); return values are capped at 2 (excluding `error`). Any excess must be encapsulated into dedicated typed request or response structs.
5. **Struct Encapsulation for State and View**: Field mutations (> 2 lines) must be moved into struct setters; field extractions or presentations (> 2 lines) must be moved into struct getters.
6. **Caller Context Propagation**: Usecases receive the gRPC handler's `ctx` unchanged, so client disconnects and Electron `rpc-cancel` stop the work. Any extra limit is derived from that `ctx` (e.g. the 5 s script timeout), never from `context.Background()`. *(Superseded: the earlier Socket.IO 3-second deadline and Gin request-context rule were dropped with the Phase 4 gRPC migration.)*

## Consequences

- **Maintainability**: Usecase methods remain high-level workflows that are easy to audit and reason about.
- **Observability**: Error logging is guaranteed across all endpoints through the centralized error handler.
- **Stability**: Cancelled or abandoned RPCs release their goroutines, and the usecase never outlives the caller.
- **Refactoring Requirement**: Existing usecase implementations that violate these rules must be progressively refactored when touched.

## Related pages

- [[patterns/usecase/usecase-rules-of-engagement]]
- [[patterns/usecase/new-usecase-workflow]]
- [[concepts/backend/usecase-design-rules]]
- [[patterns/grpc/example-of-grpc-service-module]]
- [[decisions/index]]
