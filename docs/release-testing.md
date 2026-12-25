# How to test a Watchtower release

A regression is behavior that used to work and broke after a change. A failing test can also expose an older bug, an unclear requirement or a broken test environment. The first question to ask is **what was the last observation I trust?**

Use the directory containing `engine`, `extension`, `qa` and `scripts` as your working directory. Use a clean checkout for release builds. No command below publishes anything.

## Verify environment changes in 0.5.0

Read the [mode comparison](environments.md) first. The packaged checks exercise the default, preview, ending a preview, and saving Production. They keep a NaN warning visible in both modes to distinguish a working rescan from an engine that stopped.

```bash
(cd engine && go test ./internal/rules -run TestReadiness -v)
python3 qa/run.py --only static browser vscode
```

To refresh the two documentation screenshots, install the QA dependencies and run `WATCHTOWER_BROWSER=chrome node scripts/sidebar-preview.cjs` from the repository root with Chrome and Go available. This renders the actual webview scripts using sample diagnostics from the local engine and a simulated VS Code host. Repackage to include changed screenshots.

## Start with one experiment

This exercise uses the existing universal installer. It needs Python 3.12+, Git and the VSIX in extension/. Homebrew Python on the development Mac works. Open a terminal at the repository root.

```bash
python3 qa/run.py --only editor --keep
```

1. Read the Quick Fix result for torch_false.py in the printed report. The [0.3.0 baseline](../qa/baselines/0.3.0.json) records the original failure. On 0.3.1 the corrected call should compile.
2. Compare editor/torch_false.py and fixed/torch_false.py in the retained folder. The old edit appended a second keyword. Python rejects repeated keywords. The new edit changes only False to True.
3. Follow [the test](../qa/editor.py) through [the server](../engine/internal/lsp/server.go) to [the fixer](../engine/internal/fixer/quickfix.go). The parser finds each argument. If the keyword is missing, the insertion goes after the last argument and before any trailing comma. If a dictionary could supply the keyword, the fixer declines the automatic edit.
4. Try another input in [TestTorchArgumentEdits](../engine/internal/fixer/quickfix_test.go). Predict the exact edited text, including whitespace, then run the test.

```bash
(cd engine && go test -count=1 -run TestTorchArgumentEdits -v ./internal/fixer)
```

5. Rebuild before retesting the installer. The packaged tests run the binary in the VSIX. Check the package hash in the report if a source fix appears to have no effect.

## Stabilization checks for 0.3.1

| Check | What to observe | Focused suite |
|---|---|---|
| Edit while waiting for AI | A delayed result cannot replace newer text or restore an old warning | inflight |
| Quick Fix | Python compiles, imports are present and .env receives no Python edit | editor |
| Deep Scan off | Save, sidebar and command send no scan request. AI Fix remains separate | editor, browser, vscode |
| Emoji before a finding | The editor counts the emoji as two UTF-16 units. The parser counts four UTF-8 bytes | editor |
| False alarms | A Slovak locale and a plain sum stay clear | static |
| Missed cases | Recognize a pickle import alias and a direct SQL variable assignment. These rules do not trace every possible program path | static |
| Local Ollama | Patch reviews request structured JSON at temperature zero. Repeat the live checks because models can vary | ollama |
| Offline recovery | Restart remains available with cached findings | browser |
| Platform startup | Run the same archive on each of the six target hosts | compatibility workflow |
| Release comparison | Check passed, failed and incomplete totals separately | full release check |

When several files are open, a diagnostic notification can belong to any of them. Match the document URI before checking its contents. A timeout waiting for an edit may mean the server correctly rejected an outdated range. Compare the URI, document version and snippet before investigating the provider.

The temporary folder printed by --keep can contain a full disposable VS Code profile. Use it only for local debugging. Normal runs clean up their temporary projects.

## Choose the smallest useful check

| Question | Command from the repository root |
| --- | --- |
| Can the test runner detect missing checks and failures? | `python3 -m unittest discover -s qa -v` |
| Does the Go source work? | `(cd engine && go test -count=1 ./...)` |
| Can I reproduce a timing problem? | `(cd engine && go test -race -count=10 ./internal/lsp)` |
| Does the extension compile? | `npm run compile --prefix extension` |
| Does the package detect the expected findings? | `python3 qa/run.py --only static` |
| Can an AI reply update a file that has changed? | `python3 qa/run.py --only inflight` |
| Did Git indexing change? | `python3 qa/run.py --only git` |
| Are the provider and setup flows correct? | `python3 qa/run.py --only providers setup` |
| Does the browser view work? | `python3 qa/run.py --only browser` |
| Does VS Code load the installed extension? | `python3 qa/run.py --only vscode` |
| How does a local model behave? | `python3 qa/run.py --only ollama --ollama qwen2.5:1.5b` |

`--only` accepts multiple choices. Browser tests first generate the Git fixture. With no selection the runner exercises all eight deterministic suites. For a saved candidate use `--vsix /path/to/file.vsix`. Test only trusted packages because these checks execute their contents.

## Set up the full suite

The complete release builder runs on macOS. Use Node 22+, npm, Python 3.12+, Git, the VS Code `code` launcher, Go matching engine/go.mod, Xcode command line tools and Zig 0.14.1. Use an absolute ZIG executable path without spaces if it is outside PATH. A Python virtual environment is one way to install Zig.

```bash
python3 -m venv "$HOME/.watchtower-tools"
"$HOME/.watchtower-tools/bin/python" -m pip install ziglang==0.14.1
export ZIG="$("$HOME/.watchtower-tools/bin/python" -c 'import ziglang,os; print(os.path.join(os.path.dirname(ziglang.__file__),"zig"))')"
npm ci --prefix extension --ignore-scripts
npm ci --prefix qa --ignore-scripts
qa/node_modules/.bin/playwright install chromium
```

If Chrome is already installed you can use `export WATCHTOWER_BROWSER=chrome` instead of downloading Chromium. The QA dependencies are separate from the extension. The VS Code suite opens a temporary test window using its own profile and extensions directory. The package runs first against a temporary repository. Python fixture code is inspected or compiled without running the generated snippets.

## Before every release

1. Review the changes and update the version in extension/package.json and its lockfile. Make sure all new source files, scripts, test data and the workflow are in the candidate commit. The universal build outputs and local reports are ignored by Git.
2. On the release Mac, run the command below. It installs the locked dependencies, tests the runner, checks Go code and races, checks JavaScript syntax, builds six engines, compiles TypeScript, packages the universal VSIX, verifies its contents and runs the packaged tests.

```bash
bash scripts/release-check.sh --compare qa/baselines/0.3.0.json
```

3. Read the first failing stage. An early build or unit test failure stops the shell before the packaged report exists. If the package ran, open the printed report.md in .qa-results/. The baseline is evidence of prior behavior. Known failures still block the run.
4. Review the GitHub Actions jobs for the same commit. The workflow builds one universal installer and distributes that same archive to six native jobs and a full Ubuntu desktop run. The native jobs exercise engine startup, static checks, editor protocol, delayed AI responses and simulated setup. Real VS Code GUI coverage runs separately. A skipped or unavailable runner leaves a platform unverified.
5. Manually check what automation cannot prove. Use a disposable project to inspect keyboard focus, high contrast and narrow panes. Try a clean installation and an upgrade with saved settings. Check the actual providers you plan to support using synthetic code and explicit consent. On Windows, verify a path with spaces and non-English text. On a slow device, look for editor freezes. Record version, OS, steps, expectation, result and evidence.
6. Hold the candidate on any failed required check or missing evidence. In particular, never waive stale edits, invalid automatic fixes or unintended network requests based on a high overall pass percentage. Clarify disputed requirements in writing before changing a test.
7. Publish only the exact artifact that passed. Download the universal CI artifact and compare its SHA-256 with the CI report, or run all required checks on your local artifact. Separate rebuilds can produce different hashes. After publication, check both registry versions and install the public package in a fresh profile. Keep the last working package and reports for comparison.

```bash
shasum -a 256 extension/code-watch-tower-*.vsix
```

## Read a failure like a developer

| Observation | First place to look | Next experiment |
| --- | --- | --- |
| No report or INCOMPLETE | Build output, package.log or the named suite log | Check tools, testdata, permissions and timeouts. Missing input means no result. |
| Expected a finding, got none | qa/cases.py and engine/internal/rules | Reduce the file to a single expression. Compare the direct call with its alias. |
| Correct rule, wrong highlighted column | Editor protocol range | Put an emoji before the call. Compare UTF-8 bytes with UTF-16 code units. |
| Fix compiles but uses an undefined name | fixed/ and engine/internal/fixer | Check imports and names. A syntax check cannot prove runtime behavior. |
| Old result appears after a new edit | evidence/aiFix-trace.txt or aiDeepScan-trace.txt | Follow the sequence open → request → edit → reply. Check which document version the reply targets. |
| Off still sends a request | Browser button, editor command, engine configuration | Run browser, vscode and editor separately. Look for the earliest layer allowing it. |
| Provider simulations pass but live calls fail | evidence/live-local.json | Check model ID, latency and response structure. Repeat the same input and retain the first result. |
| One OS fails | package.log and native job | Compare the selected target with the extension host. Check executable permissions and separators. |

The runner returns **0** when all selected checks pass, **1** for failed assertions and **2** for incomplete runs. A focused pass covers only the requested groups. report.json is the machine-readable record. junit.xml is for automated test readers. evidence/ holds raw results and screenshots. Compare two runs using `--compare path/to/previous/report.json`. A missing case appears as NOT RUN. A change from FAIL to PASS is a candidate fix. A change from PASS to FAIL is a possible regression.

## Add a case yourself

Write the smallest example that should trigger a rule and a nearly identical one that should stay quiet. For example, in qa/cases.py before the expectations file is written, add these two lines.

```python
case("practice/ordinary.py", "value = 2 + 2")
case("practice/flagged.py", "import pickle\npickle.loads(payload)", "SEC-002")
```

Add those exact two filenames to the static list in qa/catalog.json. Run `python3 qa/run.py --only static`. Change the expected rule temporarily on your practice branch and check that the failure names the right file. Restore the correct expectation. If you delete one case without updating the inventory, the suite should say INCOMPLETE. This is how you check the test itself.

## Coverage boundaries

The original 0.3.0 baseline has 184 checks, with two additional opt-in local model checks. The original sandbox ran the same bulk workload on two Mac architectures. The repeatable suite runs it on the host architecture and checks that a corrected project rescans cleanly. Treat the new baseline as a separate comparison series. Synthetic provider, CLI and SecretStorage checks do not verify paid account access. The complete default run is intended for macOS and Linux with a desktop. Native Windows jobs use the portable subset. The tests do not certify real-world accuracy, performance on every machine or an absence of bugs.

## Check language support in 0.4.0

Run `python3 qa/run.py --only static vscode` after packaging. The static examples cover Python, JavaScript, TypeScript, JSX, TSX and module extensions. In 0.5.0 the suite switches to Production before checking debugger statements. The VS Code checks open a JavaScript file and a TSX file, then replace a debugger statement without saving. Both diagnostics should clear.

| Try this in a scratch file | Expected result | Edit to try |
|---|---|---|
| Python · `if status is "ready": pass` | PY-001 warns about identity | Use `==`. Keep `is None` for a None check. |
| JavaScript · `debugger;` | JS-001 warns about a pause | Remove the statement. A comment containing the same word should stay clear. |
| JSX · `if (ready = true) render();` | JS-002 warns about changing a value | Use `if (ready === true)` if you intended to compare. |
| TypeScript · `const bad = n === NaN;` | JS-003 warns that this test cannot work | Use `Number.isNaN(n)`. |

To isolate a failure, start with `(cd engine && go test -run TestLanguageRouting ./internal/rules)`. If this passes but the packaged static test fails, check the file extension in the workspace walker and the VSIX version. If only the live editor fails, inspect the document selector and the language server's file filter.

## Test Git-aware .env warnings

From the repository root, run the following test. It uses dummy values in a temporary repository and leaves your real Git index alone.

```bash
(cd engine && go test -v -count=1 -run 'TestEnvironmentTrackingChanges|TestTemplateDoesNotEchoCredentials' ./internal/rules)
```

The first test follows one file through several states. It starts untracked with a warning. Staging the file and then ignoring it should still give an error. Removing it from the temporary index should clear the error. Removing the ignore rule should bring the warning back. The second test checks the serialized finding for accidental disclosure of the dummy password.

For a real file, run `git ls-files -- .env` in its folder. A printed path means Git tracks it. If nothing prints, `git check-ignore -v -- .env` can show which rule applies. Neither command reports whether someone pushed the file in the past.
