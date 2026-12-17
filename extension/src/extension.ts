import * as fs from 'fs';
import * as path from 'path';
import * as vscode from 'vscode';
import {
  LanguageClient,
  LanguageClientOptions,
  ServerOptions,
  TransportKind,
} from 'vscode-languageclient/node';
import { configureAIProvider } from './aiSetup';
import { AIScanState, getRuleExplanation, SentinelFlagsViewProvider } from './flagsView';

let client: LanguageClient | undefined;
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
  let redCount = 0;
  let yellowCount = 0;

  if (enabled) {
    for (const [, diagnostics] of vscode.languages.getDiagnostics()) {
      for (const diag of diagnostics) {
        if (diag.source !== 'sentinel') {
          continue;
        }
        if (diag.severity === vscode.DiagnosticSeverity.Error) {
          redCount++;
        } else if (diag.severity === vscode.DiagnosticSeverity.Warning) {
          yellowCount++;
        }
      }
    }
  }

  if (statusBarItem) {
    statusBarItem.backgroundColor = undefined;
    if (!enabled) {
      statusBarItem.text = '$(circle-slash)';
      statusBarItem.tooltip = 'Watchtower: Paused — click for Floating Control';
    } else if (isScanningAI) {
      statusBarItem.text = '$(sync~spin)';
      statusBarItem.tooltip = `Watchtower: AI Deep Scan running (${redCount} Red · ${yellowCount} Yellow)`;
    } else if (redCount === 0 && yellowCount === 0) {
      statusBarItem.text = '$(eye)';
      statusBarItem.tooltip = 'Watchtower: Clean — click for Floating Control';
    } else {
      statusBarItem.text = '$(eye)';
      statusBarItem.tooltip = `Watchtower: ${redCount} Red · ${yellowCount} Yellow — click for Floating Control`;
    }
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

  if (customPath && fs.existsSync(customPath)) {
    return customPath;
  }

  const binaryName = process.platform === 'win32' ? 'sentinel.exe' : 'sentinel';
  const packagedPath = path.join(context.extensionPath, 'bin', binaryName);
  if (fs.existsSync(packagedPath)) {
    return packagedPath;
  }

  const bundledPath = path.join(context.extensionPath, '..', 'engine', binaryName);
  if (fs.existsSync(bundledPath)) {
    return bundledPath;
  }

  void vscode.window.showErrorMessage(
    `Sentinel binary not found at "${packagedPath}" or "${bundledPath}". Run "go build -o ${binaryName} ./cmd/sentinel" inside engine/ or configure "sentinel.binaryPath".`
  );
  return undefined;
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
    transport: TransportKind.stdio,
  };

  const clientOptions: LanguageClientOptions = {
    documentSelector: [
      { scheme: 'file', language: 'python' },
      { scheme: 'file', pattern: '**/.env*' },
    ],
    synchronize: {
      configurationSection: 'sentinel',
      fileEvents: [
        vscode.workspace.createFileSystemWatcher('**/*.py'),
        vscode.workspace.createFileSystemWatcher('**/.env*'),
      ],
    },
    outputChannelName: 'Watchtower Engine',
  };

  client = new LanguageClient(
    'sentinel',
    'Watchtower',
    serverOptions,
    clientOptions
  );

  await client.start();

  client.onNotification('sentinel/aiError', async (params: { message?: string }) => {
    const msg = params?.message ?? 'Sentinel AI operation failed.';
    const choice = await vscode.window.showErrorMessage(
      msg,
      'Configure AI Provider',
      'Open Settings'
    );
    if (choice === 'Configure AI Provider') {
      await configureAIProvider();
    } else if (choice === 'Open Settings') {
      await vscode.commands.executeCommand('workbench.action.openSettings', 'sentinel.ai');
    }
  });

  client.onNotification('sentinel/aiScanState', (params: AIScanState) => {
    isScanningAI = params.status === 'scanning';
    flagsViewProvider?.setAIScanState(params);
    updateFlagsUI();
  });

  updateFlagsUI();
}

export async function activate(context: vscode.ExtensionContext): Promise<void> {
  redGutterDecoration = vscode.window.createTextEditorDecorationType({
    gutterIconPath: createGutterDotIcon('#e51400'),
    gutterIconSize: '65%',
  });
  yellowGutterDecoration = vscode.window.createTextEditorDecorationType({
    gutterIconPath: createGutterDotIcon('#cca700'),
    gutterIconSize: '65%',
  });
  context.subscriptions.push(redGutterDecoration, yellowGutterDecoration);

  flagsViewProvider = new SentinelFlagsViewProvider();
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
        md.isTrusted = true;

        for (const d of diags) {
          const code = typeof d.code === 'string' ? d.code : String(d.code ?? 'SENTINEL');
          const tierLabel =
            d.severity === vscode.DiagnosticSeverity.Error ? '🔴 Red Flag (Critical/Error)' : '🟡 Yellow Flag (Warning)';
          const explanation = getRuleExplanation(code, d.message);
          md.appendMarkdown(`**${tierLabel} — \`${code}\`**\n\n`);
          md.appendMarkdown(`${d.message}\n\n`);
          md.appendMarkdown(`*Why it matters:* ${explanation}\n\n`);
          md.appendMarkdown(`[Quick Fix / AI Fix](command:editor.action.quickFix)\n\n---\n\n`);
        }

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
        {
          label: '$(sparkle) Run AI Deep Scan',
          description: 'Analyze active file with configured LLM/CLI',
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
          description: `${redCount} Red · ${yellowCount} Yellow`,
          action: () => vscode.commands.executeCommand('sentinel.openFlagsPanel'),
        },
      ];

      if (diags.length > 0 && editor) {
        items.push({ label: 'Active File Findings', kind: vscode.QuickPickItemKind.Separator });
        for (const d of diags) {
          const code = typeof d.code === 'string' ? d.code : String(d.code ?? 'SENTINEL');
          const icon = d.severity === vscode.DiagnosticSeverity.Error ? '$(error)' : '$(warning)';
          items.push({
            label: `${icon} ${code} (Line ${d.range.start.line + 1})`,
            description: d.message,
            action: () => {
              const pos = new vscode.Position(d.range.start.line, d.range.start.character);
              editor.selection = new vscode.Selection(pos, pos);
              editor.revealRange(d.range, vscode.TextEditorRevealType.InCenter);
            },
          });
        }
      }

      const picked = await vscode.window.showQuickPick(items, {
        title: `Watchtower — ${enabled ? `${redCount} Red · ${yellowCount} Yellow` : 'Paused'}`,
        placeHolder: 'Jump to a finding or run an action',
      });
      if (picked?.action) {
        await picked.action();
      }
    }),
    vscode.commands.registerCommand('sentinel.runAIDeepScan', async () => {
      if (!isAnalysisEnabled()) {
        void vscode.window.showWarningMessage('Sentinel analysis is paused. Turn it ON first.');
        return;
      }
      const editor = vscode.window.activeTextEditor;
      if (!editor || !client) {
        return;
      }
      await client.sendRequest('workspace/executeCommand', {
        command: 'sentinel.aiDeepScan',
        arguments: [editor.document.uri.toString()],
      });
    }),
    vscode.commands.registerCommand('sentinel.configureAI', async () => {
      await configureAIProvider();
      flagsViewProvider?.refresh();
    }),
    vscode.commands.registerCommand('sentinel.toggleAnalysis', async () => {
      const cfg = vscode.workspace.getConfiguration('sentinel');
      const next = !cfg.get<boolean>('enabled', true);
      const target = vscode.workspace.workspaceFolders?.length
        ? vscode.ConfigurationTarget.Workspace
        : vscode.ConfigurationTarget.Global;
      await cfg.update('enabled', next, target);
      if (!next && client) {
        await client.stop();
        client = undefined;
        isScanningAI = false;
        flagsViewProvider?.setAIScanState({ status: 'idle' });
      } else if (next && !client) {
        await startLanguageClient(context);
      }
      updateFlagsUI();
    }),
    vscode.commands.registerCommand('sentinel.restartServer', async () => {
      if (client) {
        await client.stop();
        client = undefined;
      }
      isScanningAI = false;
      flagsViewProvider?.setAIScanState({ status: 'idle' });
      await startLanguageClient(context);
      void vscode.window.showInformationMessage('Sentinel analysis engine restarted.');
    })
  );

  context.subscriptions.push(
    vscode.languages.onDidChangeDiagnostics(() => {
      updateFlagsUI();
    }),
    vscode.window.onDidChangeActiveTextEditor(() => {
      updateFlagsUI();
    }),
    vscode.workspace.onDidChangeTextDocument(() => {
      flagsViewProvider?.refresh();
    }),
    vscode.workspace.onDidChangeConfiguration(() => {
      flagsViewProvider?.refresh();
    })
  );

  await startLanguageClient(context);
}

export function deactivate(): Thenable<void> | undefined {
  if (!client) {
    return undefined;
  }
  return client.stop();
}
