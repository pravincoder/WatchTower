# Sentinel Engine (`engine/`)

Go 1.27+ static analysis engine powered by `go-tree-sitter` and `tree-sitter-python`.

## Package Layout

- `cmd/sentinel/` — Dual-mode entrypoint (`sentinel scan` CLI and `sentinel serve` LSP server).
- `internal/model/` — 0-indexed `Position`, `Range`, `Severity`, `Category`, and `Diagnostic` structs.
- `internal/walker/` — Workspace directory walker (`WalkSourceFiles`) skipping `.git`, `.venv`, `.idea`, `.vscode`, `node_modules`, and `__pycache__`.
- `internal/parser/` — Thread-safe `ParsePythonFile` and `RunQuery` wrapper around `go-tree-sitter` with deterministic C memory cleanup.
- `internal/rules/` — Bounded `runtime.NumCPU()` worker pool `Engine` and the 6 deterministic AST/secret rules (`SEC-001`..`SEC-003`, `AI-001`, `ML-001`, `ML-002`).
- `internal/lsp/` — Standard `Content-Length` framed JSON-RPC 2.0 transport, URI/path conversion, in-memory document store, 300ms debounced analysis, and LSP lifecycle handlers.

## Build & Test

```bash
go test -race -v ./...
go build -o sentinel ./cmd/sentinel
```
