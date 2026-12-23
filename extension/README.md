# Watchtower — Python Security, AI Hygiene & ML Linter

**Watchtower** is a fast, local-first static analysis and AI-assisted security extension for Python and `.env` files, powered by a Go + Tree-sitter AST engine and an optional hybrid AI/LLM deep audit.

## Desktop compatibility

The universal VSIX includes native engines for Windows, macOS and Linux on x64 and ARM64. Watchtower selects the engine on the machine running the VS Code extension host. Go and Python installations are unnecessary for static checks. Browser-only editors and 32-bit hosts are unsupported.

If you previously set `sentinel.binaryPath` to an engine from another device, reset that setting to use the bundled engine. Check **Output → Watchtower Engine** for the selected platform and file. On Windows, the engine filename is `sentinel.exe`.

## Key Features

- **Instant AST Security & ML Rules (~1ms)**:
  - `SEC-001` *(Critical)*: Exposed `.env*` files, hardcoded API key prefixes (`sk-`, `ghp_`, `AKIA`), and high-entropy secrets.
  - `SEC-002` *(Critical)*: Unsafe deserialization (`pickle.load`/`loads`, `joblib.load`, `torch.load` without `weights_only=True`).
  - `SEC-003` *(Error)*: SQL injection via f-strings or `+` concatenation in `.execute()` / `.executemany()`.
  - `AI-001` *(Error)*: Prompt injection risk from f-string interpolation in `system_prompt` or `"role": "system"` messages.
  - `ML-001` *(Warning)*: Data leakage from `.fit()` / `.fit_transform()` before `train_test_split()`.
  - `ML-002` *(Warning)*: PyTorch inference in `predict*` / `infer*` functions missing `torch.no_grad()` or `@torch.inference_mode()`.
- **Findings sidebar**
  - Filter reported errors and warnings by severity, file, rule or message. Select Ignored to inspect inline directives in the current file.
  - Use `/` to search, `j` and `k` to navigate, and Enter to expand a finding. Choose Go to line, Quick fix or Ignore. Ignore inserts a comment in your file.
  - The ring counts open findings. Zero means no findings reported in scope. AI scans may send file contents to the configured provider. Set `sentinel.ai.deepScan` to `manual` to prevent automatic scans on save.
  - Native Activity Bar badge, color-coded editor gutter dots, hover explanations, and a compact Floating Control HUD (`Cmd+Shift+P` $\rightarrow$ `Watchtower: Toggle Floating Control`).
- **One-Click Quick Fixes & AI Remediation**:
  - Instant deterministic fixes for `SEC-001`, `SEC-002` (`torch.load`), and `ML-002`.
  - **Fix with AI** & **AI Deep Scan** supporting local CLI agents (`claude`, `codex`, `gemini`), local Ollama / LM Studio, or OpenAI-compatible APIs (OpenAI, Groq, OpenRouter) with SHA-256 caching.

## Commands

- `Watchtower: Toggle Floating Control` — Open compact HUD for counts, findings, and quick actions.
- `Watchtower: Run AI Deep Scan on Current File` — Run an on-demand AI security/logic audit.
- `Watchtower: Configure AI Provider & Model` — Interactive setup wizard (auto-detects local Ollama models).
- `Watchtower: Toggle Security Analysis On/Off` — Pause or resume analysis.
- `Watchtower: Restart Analysis Engine` — Restart the Go LSP server.

## Settings

| Setting | Default | Description |
| --- | --- | --- |
| `sentinel.enabled` | `true` | Enable or pause real-time Watchtower analysis. |
| `sentinel.ai.provider` | `"auto"` | `"auto"`, `"openai_compat"`, `"claude-cli"`, `"codex-cli"`, or `"gemini-cli"`. |
| `sentinel.ai.baseUrl` | `"http://localhost:11434/v1"` | OpenAI-compatible base URL. |
| `sentinel.ai.model` | `"qwen2.5-coder:7b"` | Model identifier for OpenAI-compatible APIs. |
| `sentinel.ai.apiKey` | `""` | Legacy plaintext key. Prefer Configure AI to save a key in SecretStorage. |
| `sentinel.ai.deepScan` | `"onSave"` | `"onSave"`, `"manual"`, or `"off"`. |
| `sentinel.binaryPath` | `""` | Optional custom path to the `sentinel` Go binary. |

## AI connection troubleshooting

- On macOS, Watchtower starts /Applications/Ollama.app on demand for the standard local port 11434. Select an installed chat model in **Watchtower: Configure AI Provider & Model**. If startup fails, open the app or use `ollama serve`.
- CLI providers need their own sign-in. Watchtower checks the inherited PATH and common Homebrew, npm, nvm and local install locations, including Codex bundled with ChatGPT on macOS. Restart the analysis engine after installing a CLI. Auto mode can select a signed-in CLI and send code to its service. Choose Ollama explicitly for local scans.
- Hosted presets require HTTPS. New keys are saved in VS Code SecretStorage for the chosen base URL. An empty key prompt keeps the stored key. For the built-in hosted endpoints, `SENTINEL_AI_API_KEY` is a fallback if VS Code inherited it at launch. Remove any old plaintext keys from settings after saving them in the wizard.
- Check **Output → Watchtower Engine** for scan results and errors. Set `sentinel.ai.deepScan` to `manual` to avoid automatic scans on save.

## Review Python changes

Open a trusted Git workspace, save your Python edits, and choose **Review changes** or **Change impact** in Watchtower. The commands are also available as **Watchtower: Review Git Changes** and **Watchtower: Analyze Change Impact**. Refresh after saving or switching branches.

- **Review changes** compares saved Python files against HEAD. It includes untracked files that Git has not ignored and the combined result of staged and unstaged edits. The report includes patch previews, local checks and test suggestions.
- **Change impact** lists changed definitions, estimated callers and calls from test files. Select a location to open it. Watchtower does not run the tests or prove that a caller is broken.
- **Review patch with AI** appears inside Preview patch. After confirmation, the configured provider receives the selected patch, including removed lines. Review it for secrets first. This command does not edit code. Existing AI Deep Scan settings are independent.

This is an on-demand snapshot. Files over 1 MiB and symbolic links are skipped. Patch preview and AI review require a patch no larger than 24,000 bytes. AI comments must reference added lines. Git renames appear as removal and addition. Dynamic calls, indirect tests and complex import patterns can be missed.
