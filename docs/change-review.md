# How Watchtower reviews Python changes

The two tabs answer different questions about the same snapshot.

- **Change impact** asks which callers or tests might need editing when a definition changes.
- **Review changes** asks which lines in the current Git changes deserve a closer look.

## Walk through an example

Suppose the last commit defines `price(x)`. You edit it to accept `price(x, tax)` and save. A checkout module still calls `price(10)`, and a test imports the same function as `total` and calls `total(10)`.

1. Click **Change impact** in the Watchtower sidebar. The engine compares the saved files with the last commit, called HEAD. It notices that the definition changed and finds both call sites, even though those files were untouched.
2. The report shows the old and new parameter lists. Both calls have one argument and the new function requires two. Click a caller to inspect it beside the report. The test label means a call came from a test file. It says nothing about whether that test passes.
3. In **Review changes**, expand the patch. A line like `+7 return x + tax` means the new text is on line 7. A leading minus marks removed text. Patch previews use a compact format and cannot be applied with git apply.
4. Optionally choose **Review patch with AI** and check the destination before confirming. The extension sends the selected patch to the configured provider. Removed lines may contain private data. The report only accepts comments pointing to an added line.
5. Save any corrections and click **Refresh**. No feature in this report stages files, changes code, runs tests or commits anything.

## Code guide

Paths below start at the repository root. The function names are search terms you can use in VS Code.

### Entry points and data flow

| Code | What it does and why |
| --- | --- |
| extension/package.json and package-lock.json | Register both Command Palette entries and keep the release version aligned. No new runtime dependency is required. |
| extension/resources/flags.js and flags.css | Place two keyboard-accessible buttons below the sidebar header. The buttons use the same spacing, theme colors and message helper as the other actions. |
| extension/src/flagsView.ts | Route the two button messages to named VS Code commands. The sidebar cannot supply a shell command. |
| extension/src/extension.ts | Register the commands once at activation and reuse the existing native engine selector. The live diagnostics server can keep running during a review. |
| extension/src/review.ts — repository and run | Restore empty Git environment values omitted by GUI launchers. Resolve the active workspace's Git root. Launch an asynchronous child process with separate arguments and parse its JSON response. The trusted workspace requirement applies to the new report. A 165-second timeout and 32 MiB output limit bound the host request. |
| extension/src/review.ts — registerReview and load | Own one reusable report panel. Collect a fresh snapshot on command or refresh. Revision numbers prevent messages from an old report acting on new results. Saving a Python file marks the open report stale. |
| extension/src/review.ts — publish and openLocation | Build a list of valid destinations from actual results. Resolve the real path, check that it remains in the repository, convert Git line numbers to editor positions, then open the location beside the report. |
| engine/cmd/sentinel/main.go and review.go | Dispatch two short-lived commands. The local command writes the report to stdout. The AI command reads a bounded JSON request from stdin. Errors go to stderr so they cannot corrupt the JSON response. |

### Feature A — Change impact

| Code | Core logic |
| --- | --- |
| engine/internal/review/git.go — Run, git and paths | Read Git's tracked and untracked names, splitting on a zero byte so spaces survive. Compare saved files against HEAD. In a repository with no commits, treat present Python files as additions. Read the old version from Git itself so a deleted definition can still have callers. |
| engine/internal/review/git.go — readSource | Open files relative to the repository root. Skip symbolic links, binary content and files over 1 MiB. Show warnings when indexing is incomplete. |
| engine/internal/review/index.go — newIndex and parse | Tree-sitter turns a file into a tree of Python syntax. Walk its named nodes once for the index. Record functions, classes, parameter lists, return annotations, imports, aliases and calls. Release the native syntax tree after reading it. |
| index.go — finish | Pair definitions by file and qualified name. Compare signatures and content hashes. A hash is a compact fingerprint used here to detect text changes. Group call sites by their final name before checking each candidate. |
| index.go — match and isTest | Resolve direct imports, imported aliases and same-file calls. Calls on unknown objects receive a possible-method label. Test labels use the tests directory and common test filenames. |
| index.go — simpleArity | Count required parameters and supplied positional arguments for simple top-level functions. Skip ambiguous cases such as keyword calls, unpacking and decorators. Warn only when a call supplied enough arguments before and now appears short. |

### Feature B — Git and AI review

| Code | Core logic |
| --- | --- |
| git.go — readPatch and addedPatch | Interpret zero-context Git hunks. Additions advance the new-file line number. Deletions do not. Build equivalent additions for untracked files. Retain previews up to 24,000 bytes. |
| index.go — parse, add and finish | Run existing local checks and retain findings starting on added lines. Check for mutable defaults, bare exceptions and parser errors. Compare identical function bodies of at least four lines when the definition line changed. Suggest checking test coverage when a changed function has no detected direct test call. |
| extension/src/review.ts — reviewWithAI | Reuse provider settings and SecretStorage. Ask for confirmation per patch. Send the selected patch, allowed line numbers and provider configuration to the engine over stdin. Launch from a temporary directory and clean it up afterward. This directory is not a sandbox for third-party CLI tools. |
| engine/internal/llm/review.go — ReviewPatch | Reuse the configured CLI or chat client. Ask for concrete concerns about behavior, API use, error handling, duplication, complexity and tests. No authorship classification is attempted. |
| engine/internal/llm/review.go — decodeReview | Parse JSON, discard duplicates and comments outside added lines, and display up to five suggestions. A malformed response or a response with only invalid comments returns an error. A valid empty list means the model returned no comments. |
| extension/resources/review.js — render, changeCard and impactCard | Render totals and cards, preserve expanded previews during AI requests, and rank possible argument mismatches first. Render filenames, patches and model text with textContent so markup in source code remains plain text. |
| extension/resources/review.css | Use VS Code theme variables, a responsive grid and native focus indicators. Text labels accompany the colors. |

## Coding conventions and tradeoffs

- Go owns parsing, comparison and provider requests. TypeScript owns VS Code APIs, user consent and navigation. The webview renders results. This follows the existing division of responsibilities.
- Go files use gofmt, short package names, explicit errors, deferred cleanup and focused tests. The review has a separate process because indexing a repository should not block the live language server. Each refresh rebuilds the index, so large repositories can take longer.
- The extension uses strict TypeScript, typed message data, asynchronous process calls, context subscriptions and the existing sentinel command prefix. External scripts and styles use the existing webview content security policy.
- A saved working tree is one combined view of staged and unstaged edits. Unsaved editor buffers and changes canceled out by later edits are outside this view. Renames look like deletion plus addition. Refresh after a branch switch or external file change.
- Python allows dynamic imports, shadowed names, runtime dispatch and indirect test calls. A matching name is evidence for inspection. Only running the relevant tests can establish what they actually cover. Partial syntax, large files and model mistakes can affect results.
- Existing AI Deep Scan settings remain independent. To avoid separate scans on save, set sentinel.ai.deepScan to manual. This report does not automatically redact secrets.

## Reproduce the checks

From engine/, run `go test ./...`. The tests in internal/review/git_test.go create temporary Git repositories. The tests in internal/llm/review_test.go check invalid responses, deduplication and changed-line filtering. From extension/, run `npm run compile` and `node --check resources/review.js`. Follow the universal build instructions in the repository README.

For a manual test, use a trusted Python repository with the example above. Verify that the unchanged checkout and test files appear as callers, that clicking a row opens its source, and that the preview contains only the edited file. Cancel the AI prompt to verify the local-only path. Save a correction and refresh to check that the old warning disappears.
