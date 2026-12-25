# Watchtower for VS Code

Catch common mistakes while you type in Python, JavaScript, TypeScript, JSX and TSX. Open a finding to see **why it matters** and **how to fix it**.

1. Open a project and select **Watchtower** in the Activity Bar.
2. Keep **Development** for everyday work. Select **Preview production** before a release or **Production** to remember it for this workspace.
3. Select a finding and choose **Go to line**. Correct the code and check that the warning clears.

| Development · everyday checks | Production · adds deployment checks |
| --- | --- |
| ![Development sidebar](resources/development.png) | ![Production sidebar with a localhost warning](resources/production.png) |

The same file has one warning in Development and two in Production. Both modes flag the empty error handler. Production also flags the API address pointing to the visitor’s own computer.

**Privacy** · Local checks need no account. Python AI Deep Scan defaults to on save and may send code to the selected provider. Choose `manual` or `off` in `sentinel.ai.deepScan` before saving sensitive files. Changing the environment only changes local checks.

| Task | Where to look |
| --- | --- |
| See current mode | Status bar · DEV, PROD or PROD* for temporary preview |
| Check a release | Preview production → review findings → End preview |
| Find a warning | Filter by file or severity, or press / to search |
| Review saved Python changes | Review changes or Change impact in a trusted Git workspace |
| Configure optional AI | Watchtower: Configure AI Provider & Model |

## What the modes check

Both modes check for possible exposed keys, silent failures, personal file paths, incomplete functions and Python requests without timeouts. Production adds checks for localhost API addresses, explicit debug and mock settings, empty API addresses and debugger statements. Existing security checks stay active. A deployment file can prompt a suggestion. Watchtower never changes your application or deploys it.

Use **Watchtower: Choose Environment** to switch. Switching restarts the local engine and refreshes findings. A preview ends when you select **End preview** or reload the window. Common test and development paths skip the extra checks. A clean report cannot verify a live service.

## Files and privacy

For .env files, Watchtower asks Git whether the file is tracked (error), untracked and eligible for staging (warning), or ignored and untracked (no warning). If Git is unavailable or the file is outside a repository, it skips the Git check. Shared templates ending in .example, .sample, .template or .dist are checked separately for possible credentials. These checks cannot tell whether a file was previously pushed.

JavaScript and TypeScript checks cover .js, .jsx, .ts, .tsx, .mjs, .cjs, .mts and .cts. Watchtower flags possible keys in quoted strings, leftover debugger statements, assignments directly inside if conditions and comparisons with NaN. Add `// sentinel-ignore: JS-001` above an intentional debugger statement to hide that warning. Workspace scans skip .min.js bundles. AI scans, automatic fixes and Git review currently support Python only.

## Desktop compatibility

The universal VSIX includes native engines for Windows, macOS and Linux on x64 and ARM64. Watchtower selects the engine on the machine running the VS Code extension host. Go and Python installations are unnecessary for static checks. Browser-only editors and 32-bit hosts are unsupported.

If you previously set `sentinel.binaryPath` to an engine from another device, reset that setting to use the bundled engine. Check **Output → Watchtower Engine** for the selected platform and file. On Windows, the engine filename is `sentinel.exe`.

## Python checks and editor tools

- **Local security and ML checks**:
  - `SEC-001` *(Critical)*: Possible credentials in templates, hardcoded API key prefixes (`sk-`, `ghp_`, `AKIA`), and high-entropy secrets.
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
| `sentinel.environment` | `development` | Select `production` for deployment checks in this workspace. |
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
