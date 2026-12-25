import { chooseEnvironment, detectDeployment, environment, preview, resetPreview } from './environment';
import { registerReview } from './review';
import { aiSettings, engineEnvironment } from './providers';
import * as fs from 'fs';
import * as path from 'path';
import { enginePath } from './enginePath';
import * as vscode from 'vscode';
import {
  LanguageClient,
  LanguageClientOptions,
  ServerOptions,
  TransportKind,
} from 'vscode-languageclient/node';
import { configureAIProvider } from './aiSetup';
import { AIScanState, describeFinding, SentinelFlagsViewProvider } from './flagsView';

let output: vscode.OutputChannel;
let watchers: vscode.FileSystemWatcher[];

// The Node language client routes even a requested, successful exit through error().
class WatchtowerClient extends LanguageClient {
  private stopReason?: string;

  shutdownFor(reason: string) {
    this.stopReason = reason;
    return this.stop();
  }

  override error(message: string, data?: unknown, notify?: boolean | 'force') {
    if (this.stopReason && message === 'Server process exited with code 0.') {
      output.appendLine(`Engine stopped normally (${this.stopReason}).`);
      return;
    }
    super.error(message, data, notify);
  }
}

let client: WatchtowerClient | undefined;
let transition: Promise<void> | undefined;
function changeEngine(action: () => Promise<void>) {
  if (!transition) {
    transition = Promise.resolve().then(action).finally(() => { transition = undefined; });
  }
  return transition;
}
let statusBarItem: vscode.StatusBarItem | undefined;
let redGutterDecoration: vscode.TextEditorDecorationType | undefined;
let yellowGutterDecoration: vscode.TextEditorDecorationType | undefined;
let flagsViewProvider: SentinelFlagsViewProvider | undefined;
let isScanningAI = false;

function isAnalysisEnabled(): boolean {
  return vscode.workspace.getConfiguration('sentinel').get<boolean>('enabled', true);
}

function createGutterDotIcon(colorHex: string): vscode.Uri {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="5" fill="${colorHex}"/></svg>`;
  return vscode.Uri.parse(`data:image/svg+xml;utf8,${encodeURIComponent(svg)}`);
}

function updateFlagsUI(): void {
  const enabled = isAnalysisEnabled();
  const { redCount, yellowCount } = flagsViewProvider?.counts() ?? { redCount: 0, yellowCount: 0 };

  if (statusBarItem) {
    statusBarItem.backgroundColor = undefined;
    if (!enabled) {
      statusBarItem.text = '$(circle-slash)';
      statusBarItem.tooltip = 'Watchtower: Paused — click for Floating Control';
    } else if (!client?.isRunning()) {
      statusBarItem.text = '$(warning)';
      statusBarItem.tooltip = 'Watchtower engine unavailable';
    } else if (isScanningAI) {
      statusBarItem.text = '$(sync~spin)';
      statusBarItem.tooltip = `Watchtower: AI Deep Scan running (${redCount} errors · ${yellowCount} warnings)`;
    } else if (redCount === 0 && yellowCount === 0) {
      statusBarItem.text = '$(eye)';
      statusBarItem.tooltip = 'Watchtower: No reported findings — click for Floating Control';
    } else {
      statusBarItem.text = '$(eye)';
      statusBarItem.tooltip = `Watchtower: ${redCount} errors · ${yellowCount} warnings — click for Floating Control`;
    }
    statusBarItem.text += preview ? ' PROD*' : environment() === 'production' ? ' PROD' : ' DEV';
  }

  flagsViewProvider?.refresh();

  const editor = vscode.window.activeTextEditor;
  if (!editor || !redGutterDecoration || !yellowGutterDecoration) {
    return;
  }

  if (!enabled) {
    editor.setDecorations(redGutterDecoration, []);
    editor.setDecorations(yellowGutterDecoration, []);
    return;
  }

  const redRanges: vscode.Range[] = [];
  const yellowRanges: vscode.Range[] = [];
  const docDiags = vscode.languages.getDiagnostics(editor.document.uri);

  for (const diag of docDiags) {
    if (diag.source !== 'sentinel') {
      continue;
    }
    if (diag.severity === vscode.DiagnosticSeverity.Error) {
      redRanges.push(diag.range);
    } else if (diag.severity === vscode.DiagnosticSeverity.Warning) {
      yellowRanges.push(diag.range);
    }
  }

  editor.setDecorations(redGutterDecoration, redRanges);
  editor.setDecorations(yellowGutterDecoration, yellowRanges);
}

function resolveBinaryPath(context: vscode.ExtensionContext): string | undefined {
  const customPath = vscode.workspace
    .getConfiguration('sentinel')
    .get<string>('binaryPath')
    ?.trim();

  const target = `${process.platform}-${process.arch}`;
  const packaged = enginePath(context.extensionPath);
  const binaryName = process.platform === 'win32' ? 'sentinel.exe' : 'sentinel';
  const development = context.extensionMode === vscode.ExtensionMode.Development
    ? path.join(context.extensionPath, '..', 'engine', binaryName) : undefined;
  for (const executable of [customPath, packaged, development]) {
    if (!executable) continue;
    try {
      if (!fs.statSync(executable).isFile()) continue;
      fs.accessSync(executable, fs.constants.X_OK);
      output.appendLine(`Using ${target} engine at ${executable}`);
      return executable;
    } catch {
      output.appendLine(`Missing or inaccessible engine at ${executable}`);
    }
  }
  const reason = packaged ? 'The executable is missing or cannot run. Install the universal Watchtower package.'
    : 'This platform has no bundled engine. Set sentinel.binaryPath to a compatible executable.';
  void vscode.window.showErrorMessage(`Watchtower cannot start on ${target}. ${reason}`);
  updateFlagsUI();
  return undefined;
}

let settingsVersion = 0;
async function syncAI(context: vscode.ExtensionContext) {
  const version = ++settingsVersion;
  const active = client;
  if (!active?.isRunning()) return;
  const ai = await aiSettings(context);
  if (version !== settingsVersion || active !== client || !active.isRunning()) return;
  await active.sendNotification('workspace/didChangeConfiguration', { settings: { sentinel: { ai } } });
}

async function startLanguageClient(context: vscode.ExtensionContext): Promise<void> {
  if (!isAnalysisEnabled()) {
    updateFlagsUI();
    return;
  }

  const binaryPath = resolveBinaryPath(context);
  if (!binaryPath) {
    return;
  }

  const serverOptions: ServerOptions = {
    command: binaryPath,
    args: ['serve'],
    options: { env: engineEnvironment() },
    transport: TransportKind.stdio,
  };

  const clientOptions: LanguageClientOptions = {
    documentSelector: [
      { scheme: 'file', language: 'python' },
      { scheme: 'file', pattern: '**/*.{js,jsx,ts,tsx,cjs,mjs,cts,mts}' },
      { scheme: 'file', pattern: '**/.env*' },
    ],
    synchronize: {
      fileEvents: watchers,
    },
    outputChannel: output,
  };

  output.appendLine('Starting Watchtower engine…');
  client = new WatchtowerClient(
    'sentinel',
    'Watchtower',
    serverOptions,
    clientOptions
  );

  client.onDidChangeState(() => {
    updateFlagsUI();
    if (client?.isRunning()) void syncAI(context);
  });
  try {
    await client.start();
    await syncAI(context);
    output.appendLine('Engine ready.');
  } catch (error) {
    output.appendLine(`Engine startup failed: ${String(error)}`);
    void vscode.window.showErrorMessage(
      `Watchtower could not run the ${process.platform}-${process.arch} engine. Check sentinel.binaryPath and see Output → Watchtower Engine for details.`
    );
    client = undefined;
    updateFlagsUI();
    throw error;
  }

  client.onNotification('sentinel/aiError', async (params: { message?: string }) => {
    const msg = params?.message ?? 'Sentinel AI operation failed.';
    const choice = await vscode.window.showErrorMessage(
      msg,
      'Configure AI Provider',
      'Open Settings'
    );
    if (choice === 'Configure AI Provider') {
      await configureAIProvider(context);
      await syncAI(context);
    } else if (choice === 'Open Settings') {
      await vscode.commands.executeCommand('workbench.action.openSettings', 'sentinel.ai');
    }
  });

  client.onNotification('sentinel/aiScanState', (params: AIScanState) => {
    if (params.status === 'done') output.appendLine(`AI scan complete · ${params.model} · ${params.count} findings`);
    if (params.status === 'error') output.appendLine(params.message ?? 'AI scan failed.');
    isScanningAI = !!flagsViewProvider?.setAIScanState(params);
    updateFlagsUI();
  });

  updateFlagsUI();
}

export async function activate(context: vscode.ExtensionContext): Promise<void> {
  output = vscode.window.createOutputChannel('Watchtower Engine');
  output.appendLine(`Watchtower v${context.extension.packageJSON.version} · ${process.platform} ${process.arch}`);
  watchers = ['**/*.py', '**/.env*', '**/.gitignore', '**/.git/index', '**/.git/info/exclude', '**/*.{js,jsx,ts,tsx,cjs,mjs,cts,mts}'].map(pattern => vscode.workspace.createFileSystemWatcher(pattern));
  context.subscriptions.push(output, ...watchers);
  redGutterDecoration = vscode.window.createTextEditorDecorationType({
    gutterIconPath: createGutterDotIcon('#e51400'),
    gutterIconSize: '65%',
  });
  yellowGutterDecoration = vscode.window.createTextEditorDecorationType({
    gutterIconPath: createGutterDotIcon('#cca700'),
    gutterIconSize: '65%',
  });
  context.subscriptions.push(redGutterDecoration, yellowGutterDecoration);

  context.subscriptions.push(vscode.commands.registerCommand('sentinel.environment', async value => {
    await chooseEnvironment(value);
    updateFlagsUI();
  }));
  void detectDeployment().then(() => flagsViewProvider?.refresh()).catch(() => undefined);
  registerReview(context, () => resolveBinaryPath(context));
  flagsViewProvider = new SentinelFlagsViewProvider(context.extensionUri, () => !!client?.isRunning());
  context.subscriptions.push(
    vscode.window.registerWebviewViewProvider(SentinelFlagsViewProvider.viewType, flagsViewProvider)
  );

  statusBarItem = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Right, 100);
  statusBarItem.text = '$(eye)';
  statusBarItem.tooltip = 'Watchtower — click for Floating Control';
  statusBarItem.command = 'sentinel.toggleFloatingControl';
  statusBarItem.show();
  context.subscriptions.push(statusBarItem);

  const hoverProvider = vscode.languages.registerHoverProvider(
    [
      { scheme: 'file', language: 'python' },
      { scheme: 'file', pattern: '**/*.{js,jsx,ts,tsx,cjs,mjs,cts,mts}' },
      { scheme: 'file', pattern: '**/.env*' },
    ],
    {
      provideHover(document, position) {
        if (!isAnalysisEnabled()) {
          return undefined;
        }
        const diags = vscode.languages
          .getDiagnostics(document.uri)
          .filter((d) => d.source === 'sentinel' && d.range.contains(position));

        if (diags.length === 0) {
          return undefined;
        }

        const md = new vscode.MarkdownString('', true);
        md.isTrusted = { enabledCommands: ['editor.action.quickFix'] };

        for (const d of diags) {
          const code = typeof d.code === 'string' ? d.code : String(d.code ?? 'SENTINEL');
          const tierLabel =
            d.severity === vscode.DiagnosticSeverity.Error ? 'Error' : 'Warning';
          const finding = describeFinding(d.message);
          md.appendMarkdown('**').appendText(finding.message).appendMarkdown('**\n\n');
          md.appendText([tierLabel, code, finding.isAI ? 'AI suggestion' : ''].filter(Boolean).join(' · '));
          if (finding.explanation) {
            md.appendMarkdown('\n\n**Why it matters**  \n').appendText(finding.explanation);
          }
          if (finding.fix) {
            md.appendMarkdown('\n\n**How to fix it**  \n').appendText(finding.fix);
          }
          if (document.fileName.endsWith('.py')) {
            md.appendMarkdown('\n\n[Show available fixes](command:editor.action.quickFix)');
          }
          md.appendMarkdown('\n\n---\n\n');
        }

        // Keep escaped message text safe while allowing narrow hovers to wrap.
        md.value = md.value.replace(/&nbsp;/g, ' ');
        return new vscode.Hover(md);
      },
    }
  );
  context.subscriptions.push(hoverProvider);

  context.subscriptions.push(
    vscode.commands.registerCommand('sentinel.showProblems', async () => {
      await vscode.commands.executeCommand('workbench.actions.view.problems');
    }),
    vscode.commands.registerCommand('sentinel.openFlagsPanel', async () => {
      await vscode.commands.executeCommand('sentinel.flagsView.focus');
    }),
    vscode.commands.registerCommand('sentinel.toggleFloatingControl', async () => {
      const enabled = isAnalysisEnabled();
      const editor = vscode.window.activeTextEditor;
      const diags =
        enabled && editor
          ? vscode.languages.getDiagnostics(editor.document.uri).filter((d) => d.source === 'sentinel')
          : [];

      const redCount = diags.filter((d) => d.severity === vscode.DiagnosticSeverity.Error).length;
      const yellowCount = diags.filter((d) => d.severity === vscode.DiagnosticSeverity.Warning).length;

      interface HudItem extends vscode.QuickPickItem {
        action?: () => Thenable<unknown> | void;
      }

      const items: HudItem[] = [
        { label: '$(settings-gear) Choose environment', description: environment(),
          action: () => vscode.commands.executeCommand('sentinel.environment') },
        {
          label: '$(sparkle) Run AI Deep Scan',
          description: 'Check this file using your selected AI provider',
          action: () => vscode.commands.executeCommand('sentinel.runAIDeepScan'),
        },
        {
          label: enabled ? '$(debug-pause) Pause Security Analysis' : '$(play) Resume Security Analysis',
          description: enabled ? 'Currently active' : 'Currently paused',
          action: () => vscode.commands.executeCommand('sentinel.toggleAnalysis'),
        },
        {
          label: '$(gear) Configure AI Provider & Model',
          description: vscode.workspace.getConfiguration('sentinel').get<string>('ai.model', 'qwen2.5-coder:7b'),
          action: () => vscode.commands.executeCommand('sentinel.configureAI'),
        },
        {
          label: '$(layout-sidebar-left) Open Watchtower Sidebar',
          description: `${redCount} errors · ${yellowCount} warnings`,
          action: () => vscode.commands.executeCommand('sentinel.openFlagsPanel'),
        },
      ];

      if (diags.length > 0 && editor) {
        items.push({ label: 'Active File Findings', kind: vscode.QuickPickItemKind.Separator });
        for (const d of diags) {
          const code = typeof d.code === 'string' ? d.code : String(d.code ?? 'SENTINEL');
          const icon = d.severity === vscode.DiagnosticSeverity.Error ? '$(error)' : '$(warning)';
          items.push({
            label: `${icon} ${describeFinding(d.message).message}`,
            description: `Line ${d.range.start.line + 1} · ${code}`,
            action: () => {
              const pos = new vscode.Position(d.range.start.line, d.range.start.character);
              editor.selection = new vscode.Selection(pos, pos);
              editor.revealRange(d.range, vscode.TextEditorRevealType.InCenter);
            },
          });
        }
      }

      const picked = await vscode.window.showQuickPick(items, {
        title: `Watchtower — ${enabled ? `${redCount} errors · ${yellowCount} warnings` : 'Paused'}`,
        placeHolder: 'Jump to a finding or run an action',
      });
      if (picked?.action) {
        await picked.action();
      }
    }),
    vscode.commands.registerCommand('sentinel.runAIDeepScan', async () => {
      if (vscode.workspace.getConfiguration('sentinel').get<string>('ai.deepScan') === 'off') {
        void vscode.window.showInformationMessage('Deep Scan is off. Choose Manual or On Save in Sentinel settings to enable it.');
        return;
      }
      if (!isAnalysisEnabled()) {
        void vscode.window.showWarningMessage('Sentinel analysis is paused. Turn it ON first.');
        return;
      }
      const editor = vscode.window.activeTextEditor;
      if (!editor || editor.document.uri.scheme !== 'file' || !editor.document.fileName.endsWith('.py') || !editor.document.getText().trim()) {
        void vscode.window.showWarningMessage('Open a non-empty Python file to run AI Deep Scan.');
        return;
      }
      if (!client?.isRunning()) {
        void vscode.window.showWarningMessage('The Watchtower engine is offline. Restart the analysis engine and retry.');
        return;
      }
      await client.sendRequest('workspace/executeCommand', {
        command: 'sentinel.aiDeepScan',
        arguments: [editor.document.uri.toString()],
      });
    }),
    vscode.commands.registerCommand('sentinel.configureAI', async () => {
      await configureAIProvider(context);
      await syncAI(context);
      flagsViewProvider?.refresh();
    }),
    vscode.commands.registerCommand('sentinel.toggleAnalysis', () => changeEngine(async () => {
      const cfg = vscode.workspace.getConfiguration('sentinel');
      const next = !cfg.get<boolean>('enabled', true);
      const target = vscode.workspace.workspaceFolders?.length
        ? vscode.ConfigurationTarget.Workspace
        : vscode.ConfigurationTarget.Global;
      await cfg.update('enabled', next, target);
      if (!next && client) {
        await client.shutdownFor('pause');
        client = undefined;
        isScanningAI = false;
        flagsViewProvider?.setAIScanState({ status: 'idle' });
      } else if (next && !client) {
        await startLanguageClient(context);
      }
      updateFlagsUI();
    })),
    vscode.commands.registerCommand('sentinel.restartServer', () => changeEngine(async () => {
      if (!isAnalysisEnabled()) {
        output.appendLine('Restart skipped because analysis is paused.');
        return;
      }
      if (client) {
        await client.shutdownFor('restart');
        client = undefined;
      }
      isScanningAI = false;
      flagsViewProvider?.setAIScanState({ status: 'idle' });
      await startLanguageClient(context);
    }))
  );

  context.subscriptions.push(
    vscode.languages.onDidChangeDiagnostics(event => {
      if (flagsViewProvider?.update(event.uris)) updateFlagsUI();
    }),
    vscode.window.onDidChangeActiveTextEditor(() => {
      updateFlagsUI();
    }),
    vscode.workspace.onDidChangeTextDocument(event => {
      if (event.document === vscode.window.activeTextEditor?.document && event.contentChanges.length) flagsViewProvider?.refresh(350);
    }),
    vscode.workspace.onDidChangeConfiguration(event => {
      if (event.affectsConfiguration('sentinel.environment')) {
        resetPreview();
        updateFlagsUI();
        void vscode.commands.executeCommand('sentinel.restartServer');
      }
      if (event.affectsConfiguration('sentinel.ai')) {
        flagsViewProvider?.setAIScanState({status:'idle'});
        isScanningAI = false;
        void syncAI(context);
      }
      flagsViewProvider?.refresh();
    })
  );

  await changeEngine(() => startLanguageClient(context));
}

export function deactivate(): Thenable<void> | undefined {
  if (!client) {
    return undefined;
  }
  return client.shutdownFor('deactivation');
}
