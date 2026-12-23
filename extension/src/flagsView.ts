import * as vscode from 'vscode';

export interface FlagItem {
  uri: string;
  fileName: string;
  isActive: boolean;
  tier: 'red' | 'yellow' | 'gray';
  code: string;
  line: number;
  column: number;
  message: string;
  explanation: string;
  isAI: boolean;
}

export interface AIScanState {
  uri?: string;
  status: 'idle' | 'scanning' | 'done' | 'error';
  count?: number;
  model?: string;
  message?: string;
}

const RULE_EXPLANATIONS: Record<string, string> = {
  'SEC-001': 'Exposed secrets or .env files can be harvested from source control. Move credentials to environment variables.',
  'SEC-002': 'Untrusted pickle/joblib/torch.load deserialization can execute arbitrary code. Use JSON or pass weights_only=True.',
  'SEC-003': 'Interpolating or concatenating user input into SQL queries enables SQL injection. Use parameterized queries.',
  'AI-001': 'Interpolating untrusted input into system prompts allows attackers to override model instructions (prompt injection).',
  'ML-001': 'Fitting scalers/encoders before train_test_split leaks validation statistics into training (data leakage).',
  'ML-002': 'Running PyTorch inference without torch.no_grad() or @torch.inference_mode() wastes memory and compute.',
};

export function getRuleExplanation(code: string, message: string): string {
  if (RULE_EXPLANATIONS[code]) {
    return RULE_EXPLANATIONS[code];
  }
  if (message.startsWith('[AI Audit]')) {
    return 'Detected dynamically by the Sentinel AI/LLM deep audit. Review the dataflow and apply a targeted fix.';
  }
  return 'Review this finding in the Problems panel or trigger Quick Fix (Cmd+.) for automated remediation.';
}

export class SentinelFlagsViewProvider implements vscode.WebviewViewProvider {
  static readonly viewType = 'sentinel.flagsView';
  private view?: vscode.WebviewView;
  private readonly files = new Map<string, FlagItem[]>();
  private readonly scans = new Map<string, AIScanState>();
  private snapshot: FlagItem[] = [];
  private revision = 0;
  private timer?: NodeJS.Timeout;
  private ignores?: { doc: vscode.TextDocument; version: number; rows: FlagItem[] };

  constructor(private root: vscode.Uri, private running: () => boolean) {
    for (const [uri, diagnostics] of vscode.languages.getDiagnostics()) this.index(uri, diagnostics);
  }

  private index(uri: vscode.Uri, diagnostics: readonly vscode.Diagnostic[]) {
    const key = uri.toString();
    const rows: FlagItem[] = [];
    for (const d of diagnostics) {
      if (d.source !== 'sentinel') continue;
      const code = String(typeof d.code === 'object' ? d.code.value : d.code ?? 'SENTINEL');
      rows.push({
        uri: key, fileName: vscode.workspace.asRelativePath(uri), isActive: false,
        tier: d.severity === vscode.DiagnosticSeverity.Error ? 'red' : 'yellow',
        code, line: d.range.start.line, column: d.range.start.character,
        message: d.message, explanation: getRuleExplanation(code, d.message),
        isAI: d.message.startsWith('[AI Audit]')
      });
    }
    if (rows.length) this.files.set(key, rows);
    else this.files.delete(key);
  }

  update(uris: readonly vscode.Uri[]) {
    let changed = false;
    for (const uri of uris) {
      const hadRows = this.files.has(uri.toString());
      this.index(uri, vscode.languages.getDiagnostics(uri));
      changed ||= hadRows || this.files.has(uri.toString());
    }
    return changed;
  }

  counts() {
    let redCount = 0, yellowCount = 0;
    for (const rows of this.files.values()) {
      for (const row of rows) row.tier === 'red' ? redCount++ : yellowCount++;
    }
    return { redCount, yellowCount };
  }

  setAIScanState(state: AIScanState) {
    if (state.status === 'idle') {
      if (state.uri) this.scans.delete(vscode.Uri.parse(state.uri).toString());
      else this.scans.clear();
    }
    else if (state.uri) this.scans.set(vscode.Uri.parse(state.uri).toString(), state);
    return [...this.scans.values()].some(s => s.status === 'scanning');
  }

  resolveWebviewView(view: vscode.WebviewView) {
    this.view = view;
    const web = view.webview;
    const dir = vscode.Uri.joinPath(this.root, 'resources');
    web.options = { enableScripts: true, localResourceRoots: [dir] };
    const asset = (name: string) => web.asWebviewUri(vscode.Uri.joinPath(dir, name));
    view.onDidDispose(() => { if (this.view === view) this.view = undefined; });
    view.onDidChangeVisibility(() => this.refresh());
    web.onDidReceiveMessage(async msg => {
      if (view !== this.view) return;
      switch (msg.type) {
        case 'impact': return vscode.commands.executeCommand('sentinel.changeImpact');
        case 'review': return vscode.commands.executeCommand('sentinel.reviewChanges');
        case 'ready': return this.refresh();
        case 'toggle': return vscode.commands.executeCommand('sentinel.toggleAnalysis');
        case 'setup': return vscode.commands.executeCommand('sentinel.configureAI');
        case 'restart': return vscode.commands.executeCommand('sentinel.restartServer');
        case 'scan':
          if (msg.uri === vscode.window.activeTextEditor?.document.uri.toString())
            return vscode.commands.executeCommand('sentinel.runAIDeepScan');
          return;
      }
      const row = this.snapshot[msg.index];
      if (!row || msg.revision !== this.revision || !['jump','fix','ignore'].includes(msg.type)) return;
      const doc = await vscode.workspace.openTextDocument(vscode.Uri.parse(row.uri));
      const editor = await vscode.window.showTextDocument(doc);
      if (row.line >= doc.lineCount) return;
      const pos = doc.validatePosition(new vscode.Position(row.line, row.column));
      editor.selection = new vscode.Selection(pos, pos);
      editor.revealRange(new vscode.Range(pos, pos), vscode.TextEditorRevealType.InCenterIfOutsideViewport);
      if (row.tier === 'gray') return;
      if (msg.type === 'fix') await vscode.commands.executeCommand('editor.action.quickFix');
      if (msg.type === 'ignore' && /^[\w.-]+$/.test(row.code) && this.files.get(row.uri)?.includes(row)) {
        if (row.line > 0 && doc.lineAt(row.line - 1).text.trim() === `# sentinel-ignore: ${row.code}`) return;
        const indent = doc.lineAt(row.line).text.match(/^\s*/)?.[0] ?? '';
        await editor.edit(edit => edit.insert(new vscode.Position(row.line, 0), `${indent}# sentinel-ignore: ${row.code}\n`));
      }
    });
    web.html = `<!doctype html><html lang="en"><head>
      <meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src ${web.cspSource}; script-src ${web.cspSource}">
      <link rel="stylesheet" href="${asset('flags.css')}"></head>
      <body><div id="app"></div><script src="${asset('flags.js')}"></script></body></html>`;
  }

  refresh(delay = 0) {
    if (!this.view) return;
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.render(), delay);
  }

  private render() {
    if (!this.view) return;
    const cfg = vscode.workspace.getConfiguration('sentinel');
    const enabled = cfg.get('enabled', true);
    const { redCount, yellowCount } = this.counts();
    const value = redCount + yellowCount;
    this.view.badge = enabled && value ? { value, tooltip: `${redCount} errors · ${yellowCount} warnings` } : undefined;
    if (!this.view.visible) return;
    const doc = vscode.window.activeTextEditor?.document;
    const uri = doc?.uri.toString();
    const python = doc?.uri.scheme === 'file' && doc.fileName.endsWith('.py');
    const rows = enabled ? [...this.files.values()].flat() : [];
    for (const row of rows) row.isActive = row.uri === uri;
    if (enabled && doc && (python || /\/\.env[^/]*$/.test(doc.uri.path))) {
      if (this.ignores?.doc !== doc || this.ignores.version !== doc.version) {
        const ignored: FlagItem[] = [];
        for (let line = 0; line < doc.lineCount; line++) {
          const match = /^\s*#\s*sentinel-ignore\b(.*)/.exec(doc.lineAt(line).text);
          if (match) ignored.push({
            uri: doc.uri.toString(), fileName: vscode.workspace.asRelativePath(doc.uri), isActive: true,
            line, column: 0, tier: 'gray', code: 'INLINE', message: 'Ignore directive' + match[1],
            explanation: 'Remove the comment to restore checks on the next line.', isAI: false
          });
        }
        this.ignores = { doc, version: doc.version, rows: ignored };
      }
      rows.push(...this.ignores.rows);
    }
    const order = {red: 0, yellow: 1, gray: 2};
    this.snapshot = rows.sort((a,b) => order[a.tier]-order[b.tier] || Number(b.isActive)-Number(a.isActive)
      || a.fileName.localeCompare(b.fileName) || a.line-b.line);
    void this.view.webview.postMessage({
      revision: ++this.revision, rows, enabled, running: this.running(), uri, python,
      file: doc?.uri.path.split('/').pop(), scan: uri && this.scans.get(uri),
      provider: cfg.get('ai.provider', 'auto'), mode: cfg.get('ai.deepScan', 'onSave')
    });
  }
}
