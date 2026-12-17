# Watchtower (`code-assist`)

Deterministic, local-first AST security and AI/ML hygiene static analysis engine written in Go using [Tree-sitter](https://tree-sitter.github.io/tree-sitter/), paired with the **Watchtower** VS Code extension (`v0.1.0`).

## Repository Structure

```
code-assist/
├── engine/      # Go static analysis engine, Tree-sitter wrapper, AST rules, CLI & LSP server
├── extension/   # Watchtower TypeScript VS Code extension (LSP client, Flags sidebar, AI setup)
└── testdata/    # Vulnerable and clean Python fixtures for rule verification
```

## Implemented Rules

| Rule ID | Category | Severity | Description |
| --- | --- | --- | --- |
| `SEC-001` | `SECURITY` | `CRITICAL` | Exposed `.env*` files, hardcoded token prefixes (`sk-`, `ghp_`, `AKIA`), and high-entropy secrets (`> 4.5`) |
| `SEC-002` | `SECURITY` | `CRITICAL` | Unsafe deserialization via `pickle.load`/`loads`, `joblib.load`, or `torch.load` without `weights_only=True` |
| `SEC-003` | `SECURITY` | `ERROR` | Potential SQL injection in `.execute()` / `.executemany()` via f-string interpolation or `+` concatenation |
| `AI-001` | `AI_HYGIENE` | `ERROR` | Prompt injection risk from f-string interpolation into `system_prompt` or `"role": "system"` prompts |
| `ML-001` | `ML_LEAK` | `WARN` | `.fit()` or `.fit_transform()` called before `train_test_split()` in the same scope |
| `ML-002` | `ML_LEAK` | `WARN` | Inference calls inside `predict*` / `infer*` functions missing `torch.no_grad()` or `torch.inference_mode()` |

## Quick Start

```bash
cd engine
go test -race ./...
go build -o sentinel ./cmd/sentinel

# CLI scan (JSON or text)
./sentinel scan --path ../testdata --format json
./sentinel scan --path ../testdata --format text

# Language Server Protocol mode (stdio)
./sentinel serve
```
