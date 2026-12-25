# Choosing checks for a workspace

Open **Watchtower → Environment** or run **Watchtower: Choose Environment** from the Command Palette. Pick the checks that fit your task, even if you already have a live site.

| Development · DEV | Production · PROD |
| --- | --- |
| ![Development shows an empty error handler](../extension/resources/development.png) | ![Production adds a warning about localhost](../extension/resources/production.png) |

Both screenshots show the same file. An empty catch can hide a failed save during development too. The localhost warning becomes useful when preparing a browser app for other people.

```ts
const apiUrl = 'http://localhost:3000/api';
try { save(); } catch (err) {}
```

## Choose a mode

- **Development** is the default. Use it while building locally.
- **Preview production** runs the extra checks until you choose **End preview** or reload the window. The status bar shows **PROD***. Your saved preference stays unchanged.
- **Production** saves the choice in the workspace setting `sentinel.environment`. Use **Development** to switch back. With no folder open, the choice lasts for the session.

Switching restarts Watchtower’s local engine and refreshes the results. Let an AI scan finish first if you need its results. Switching does not deploy anything, edit application code or change environment variables in your app. A shared workspace settings file can affect teammates. Use preview for a personal check.

A Dockerfile or a supported hosting configuration can trigger a suggestion to preview. Watchtower never decides that your app is live. Local checks work without an AI account.

## What gets reported

| Check | Development | Production |
| --- | --- | --- |
| Possible exposed keys and other existing security checks | On | On |
| REL-001 · Empty catch or Python except with only pass | Warning | Warning |
| REL-002 · Python requests call without a timeout | Warning | Warning |
| REL-003 · Personal home directory in a path or file operation | Warning | Warning |
| REL-004 · TODO followed by immediate success in a function | Warning | Error |
| DEP-001 · Local address in an API setting or browser request | Off | Warning |
| DEP-002 · Explicit debug setting enabled | Off | Error |
| DEP-003 · Explicit mock data switch enabled | Off | Warning |
| DEP-004 · Explicitly empty API URL setting | Off | Warning |
| JS-001 · Leftover debugger statement | Off | Warning |

The checks look for common syntax patterns. For example, DEP-004 checks literal empty values assigned to names like `API_URL`. It cannot inspect a host’s actual configuration. REL-002 skips calls that pass a dictionary of options. A clean report does not guarantee a successful deployment.

Common test, fixture, example, documentation and local configuration paths skip these extra checks. Database connections and arbitrary strings containing localhost are outside the URL check. Ports 11434 and 1234 are reserved here for common local AI setups. For a deliberate local API, add `// sentinel-ignore: DEP-001` above the specific JavaScript or TypeScript line, or `# sentinel-ignore: DEP-001` in Python.

## Run from a terminal

After building the engine, run either command from the repository root. The second includes deployment checks for that scan only.

```sh
./engine/sentinel scan --path . --format text
./engine/sentinel scan --path . --environment production --format text
```

For an open Git review, click **Refresh** after switching. Git review uses saved Python changes. The sidebar also shows live editor changes.
