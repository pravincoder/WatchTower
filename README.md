# Watchtower for VS Code

Catch common mistakes while you type in Python, JavaScript, TypeScript, JSX and TSX. Open a finding to see **why it matters** and **how to fix it**.

1. Open a project and select **Watchtower** in the Activity Bar.
2. Keep **Development** for everyday work. Select **Preview production** before a release or **Production** to remember it for this workspace.
3. Select a finding and choose **Go to line**. Correct the code and check that the warning clears.

| Development · everyday checks | Production · adds deployment checks |
| --- | --- |
| ![Development sidebar](extension/resources/development.png) | ![Production sidebar with a localhost warning](extension/resources/production.png) |

The same file has one warning in Development and two in Production. Both modes flag the empty error handler. Production also flags the API address pointing to the visitor’s own computer.

**Privacy** · Local checks need no account. Python AI Deep Scan defaults to on save and may send code to the selected provider. Choose `manual` or `off` in `sentinel.ai.deepScan` before saving sensitive files. Changing the environment only changes local checks.

| Task | Where to look |
| --- | --- |
| See current mode | Status bar · DEV, PROD or PROD* for temporary preview |
| Check a release | Preview production → review findings → End preview |
| Find a warning | Filter by file or severity, or press / to search |
| Review saved Python changes | Review changes or Change impact in a trusted Git workspace |
| Configure optional AI | Watchtower: Configure AI Provider & Model |

[Environment guide](docs/environments.md) · [Settings and troubleshooting](extension/README.md) · [Git review](docs/change-review.md) · [Release testing](docs/release-testing.md)

## Repository Structure

```
code-assist/
├── engine/      # Go static analysis engine, Tree-sitter wrapper, AST rules, CLI & LSP server
├── extension/   # Watchtower TypeScript VS Code extension (LSP client, Flags sidebar, AI setup)
└── testdata/    # Vulnerable and clean Python fixtures for rule verification
```

## Security and ML rules

| Rule ID | Category | Severity | Description |
| --- | --- | --- | --- |
| `SEC-001` | `SECURITY` | `WARN` / `ERROR` / `CRITICAL` | Unignored or tracked .env files, possible credentials in shared templates, hardcoded token prefixes (`sk-`, `ghp_`, `AKIA`), and high-entropy secrets (`> 4.5`) |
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


## Build the universal VSIX

Use macOS with Xcode command line tools, Go matching engine/go.mod, Node 22+, Python 3 and Zig 0.14.1. The Tree-sitter parser uses C, so these builds enable CGO. Linux uses static musl linking. Windows uses the GNU Windows toolchain bundled with Zig.

```bash
npm ci --prefix extension
bash scripts/build-engines.sh
bash scripts/package-universal.sh
```

Set ZIG to an absolute Zig executable path if needed. The packaging script checks for all six engines, verifies the executable headers in the VSIX, and runs the local language server from the archive. Use the resulting universal VSIX for both registries. Avoid passing a platform target when packaging it. The compatibility workflow also tests the package on native runners. It does not publish releases.

See [the Git review code guide](docs/change-review.md) for the implementation, conventions and test steps.

## Regression tests and release decisions

See the [hands-on testing guide](docs/release-testing.md) for setup, a worked debugging exercise and release criteria. Use `python3 qa/run.py --only editor` to test an existing universal package. Run `bash scripts/release-check.sh --compare qa/baselines/0.3.0.json` on the Mac builder before a release. The check never publishes. Inspect the report path printed by the runner.
