# Watchtower — Python Security, AI Hygiene & ML Linter

**Watchtower** is a fast, local-first static analysis and AI-assisted security extension for Python and `.env` files, powered by a Go + Tree-sitter AST engine and an optional hybrid AI/LLM deep audit.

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
| `sentinel.ai.apiKey` | `""` | Optional API key for hosted providers. |
| `sentinel.ai.deepScan` | `"onSave"` | `"onSave"`, `"manual"`, or `"off"`. |
| `sentinel.binaryPath` | `""` | Optional custom path to the `sentinel` Go binary. |
