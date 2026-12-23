import { execFile } from 'child_process';
import { promises as fs } from 'fs';
import * as os from 'os';
import * as path from 'path';
import { promisify } from 'util';
import * as vscode from 'vscode';
import { aiSettings, engineEnvironment } from './providers';

// The engine uses Git's one-based line numbers. Convert only when opening an editor.
interface Location { File: string; Line: number }
interface Note { Line: number; Message: string }
interface Change {
  File: string;
  Status: string;
  Patch: string;
  Issues: Location[] | null;
  Notes?: Note[];
}
interface Impact extends Location { Status: string; References: Location[] | null }
interface Report { Changes: Change[] | null; Impacts: Impact[] | null }

// GUI launchers can drop empty environment values. Git requires a value for
// every numbered config key, including intentionally empty overrides.
function reviewEnvironment() {
  const env = engineEnvironment();
  for (const key of Object.keys(env)) {
    const match = /^GIT_CONFIG_KEY_(\d+)$/.exec(key);
    if (match) env[`GIT_CONFIG_VALUE_${match[1]}`] ??= '';
  }
  return env;
}

async function run<T>(binary: string, cwd: string, input?: object): Promise<T> {
  return new Promise((resolve, reject) => {
    const child = execFile(binary, [input ? 'review-ai' : 'review'], {
      cwd, env: reviewEnvironment(), timeout: 165000, maxBuffer: 32 * 1024 * 1024,
      windowsHide: true, encoding: 'utf8',
    }, (error, stdout, stderr) => {
      if (error) {
        reject(new Error(stderr.trim() || error.message));
        return;
      }
      try {
        resolve(JSON.parse(stdout) as T);
      } catch {
        reject(new Error('The engine returned an invalid review. Check sentinel.binaryPath.'));
      }
    });
    child.stdin?.on('error', reject);
    child.stdin?.end(input ? JSON.stringify(input) : '');
  });
}

async function repository() {
  if (!vscode.workspace.isTrusted) throw new Error('Review requires a trusted Git workspace.');
  const active = vscode.window.activeTextEditor?.document.uri;
  const folder = (active && vscode.workspace.getWorkspaceFolder(active)) ??
    (vscode.workspace.workspaceFolders?.length === 1 ? vscode.workspace.workspaceFolders[0] :
      await vscode.window.showWorkspaceFolderPick());
  if (!folder || folder.uri.scheme !== 'file') throw new Error('Open a local Git folder to review changes.');
  try {
    const result = await promisify(execFile)('git', ['rev-parse', '--show-toplevel'], {
      cwd: folder.uri.fsPath, env: reviewEnvironment(), windowsHide: true,
    });
    return result.stdout.trimEnd();
  } catch {
    throw new Error('Git could not find a repository. Check your Git installation and workspace folder.');
  }
}

async function reviewWithAI(context: vscode.ExtensionContext, binary: string, change: Change) {
  const settings = await aiSettings(context);
  const provider = settings.provider === 'auto' ? 'Auto (installed CLI or configured endpoint)' : settings.provider;
  const destination = settings.provider.endsWith('-cli') ? provider :
    provider + ' · ' + new URL(settings.baseUrl).host + ' · ' + settings.model;
  const answer = await vscode.window.showWarningMessage(
    `Send the saved patch for ${change.File} to ${destination}?`,
    { modal: true, detail: 'Includes added and removed lines, which may contain secrets. The provider may process them remotely. AI comments are suggestions only.' },
    'Review patch'
  );
  if (!answer) return;
  const lines = [...change.Patch.matchAll(/^\+(\d+) /gm)].map(match => Number(match[1]));
  // Run CLI providers outside the project. Pass the patch and credentials over stdin.
  const temp = await fs.mkdtemp(path.join(os.tmpdir(), 'watchtower-review-'));
  try {
    change.Notes = await run<Note[]>(binary, temp, {...settings, patch: change.Patch, lines});
  } finally {
    await fs.rm(temp, { recursive: true, force: true });
  }
}

export function registerReview(context: vscode.ExtensionContext, resolveEngine: () => string | undefined) {
  let panel: vscode.WebviewPanel | undefined;
  // A delayed click from a previous snapshot must never act on a new patch.
  let revision = 0;
  let report: Report | undefined;
  let root = '';
  let tab = 'changes';
  let error = '';
  let busy = false;
  let stale = false;
  const targets: Location[] = [];

  function publish() {
    if (!panel) return;
    targets.length = 0;
    for (const change of report?.Changes ?? []) {
      if (change.Status !== 'Deleted') targets.push({File: change.File, Line: 1});
      targets.push(...change.Issues ?? []);
      for (const note of change.Notes ?? []) targets.push({File: change.File, Line: note.Line});
    }
    for (const impact of report?.Impacts ?? []) {
      if (impact.Status !== 'Removed') targets.push(impact);
      targets.push(...impact.References ?? []);
    }
    void panel.webview.postMessage({report, root: path.basename(root), tab, revision, busy, stale, error});
  }

  async function openLocation(file: string, line: number) {
    if (!targets.some(target => target.File === file && target.Line === line)) return;
    const absolute = await fs.realpath(path.resolve(root, file));
    const relative = path.relative(await fs.realpath(root), absolute);
    if (relative.startsWith('..' + path.sep) || path.isAbsolute(relative)) return;
    const doc = await vscode.workspace.openTextDocument(absolute);
    const pos = doc.validatePosition(new vscode.Position(line - 1, 0));
    await vscode.window.showTextDocument(doc, {
      viewColumn: vscode.ViewColumn.Beside, selection: new vscode.Range(pos, pos), preview: true,
    });
  }

  async function load(view: string, refresh = false) {
    if (busy) return;
    busy = true;
    try {
      const binary = resolveEngine();
      if (!binary) return;
      if (!refresh) root = await repository();
      tab = view;
      revision++;
      report = undefined;
      stale = false;
      error = '';
      if (!panel) {
        const dir = vscode.Uri.joinPath(context.extensionUri, 'resources');
        panel = vscode.window.createWebviewPanel('watchtower.review', 'Watchtower · Git review',
          vscode.ViewColumn.Active, {enableScripts: true, localResourceRoots: [dir]});
        const web = panel.webview;
        const asset = (name: string) => web.asWebviewUri(vscode.Uri.joinPath(dir, name));
        panel.onDidDispose(() => { panel = undefined; report = undefined; targets.length = 0; });
        web.onDidReceiveMessage(async msg => {
          if (msg.type === 'ready') return publish();
          if (msg.revision !== revision) return;
          if (msg.type === 'tab' && ['impact','changes'].includes(msg.tab)) tab = msg.tab;
          if (busy) return;
          if (msg.type === 'refresh') return load(tab, true);
          try {
            if (msg.type === 'open') await openLocation(msg.file, msg.line);
            if (msg.type === 'ai' && Number.isInteger(msg.index)) {
              const change = report?.Changes?.[msg.index];
              if (!change?.Patch || stale || !vscode.workspace.isTrusted) return;
              busy = true;
              error = '';
              publish();
              await reviewWithAI(context, binary, change);
            }
          } catch (err) {
            error = err instanceof Error ? err.message : String(err);
          } finally {
            if (msg.type === 'ai') busy = false;
            if (msg.type === 'ai' || error) publish();
          }
        });
        web.html = `<!doctype html><html lang="en"><head>
          <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src ${web.cspSource}; script-src ${web.cspSource}">
          <link rel="stylesheet" href="${asset('review.css')}"></head>
          <body><main></main><script src="${asset('review.js')}"></script></body></html>`;
      } else panel.reveal();
      publish();
      const result = await run<Report>(binary, root);
      if (panel) report = result;
      return {files: result.Changes?.length ?? 0, symbols: result.Impacts?.length ?? 0};
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);

      if (!panel) void vscode.window.showErrorMessage(error);
    } finally {
      busy = false;
      publish();
    }
  }

  context.subscriptions.push(
    vscode.commands.registerCommand('sentinel.reviewChanges', () => load('changes')),
    vscode.commands.registerCommand('sentinel.changeImpact', () => load('impact')),
    vscode.workspace.onDidSaveTextDocument(doc => {
      if (panel && doc.fileName.endsWith('.py') && doc.fileName.startsWith(root + path.sep)) {
        stale = true;
        publish();
      }
    }),
    {dispose: () => panel?.dispose()}
  );
}
