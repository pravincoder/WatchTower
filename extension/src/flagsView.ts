import * as vscode from 'vscode';

export interface FlagItem {
  uri: string;
  fileName: string;
  isActive: boolean;
  tier: 'red' | 'yellow' | 'gray';
  code: string;
  line: number;
  message: string;
  explanation: string;
  isAI: boolean;
}

export interface AIScanState {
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
  public static readonly viewType = 'sentinel.flagsView';
  private view?: vscode.WebviewView;
  private activeFilter: 'all' | 'red' | 'yellow' | 'green' | 'gray' = 'all';
  private expandedIndex: number | null = null;
  private aiScanState: AIScanState = { status: 'idle' };

  public setAIScanState(state: AIScanState): void {
    this.aiScanState = state;
    this.refresh();
  }

  public resolveWebviewView(webviewView: vscode.WebviewView): void {
    this.view = webviewView;
    webviewView.webview.options = { enableScripts: true };

    webviewView.webview.onDidReceiveMessage(async (msg) => {
      if (msg.type === 'filter') {
        this.activeFilter = this.activeFilter === msg.tier ? 'all' : msg.tier;
        this.expandedIndex = null;
        this.refresh();
      } else if (msg.type === 'toggleEnabled') {
        await vscode.commands.executeCommand('sentinel.toggleAnalysis');
      } else if (msg.type === 'jump' && typeof msg.line === 'number') {
        if (typeof msg.idx === 'number') {
          this.expandedIndex = this.expandedIndex === msg.idx ? null : msg.idx;
          this.refresh();
        }
        let editor = vscode.window.activeTextEditor;
        if (typeof msg.uri === 'string' && (!editor || editor.document.uri.toString() !== msg.uri)) {
          const doc = await vscode.workspace.openTextDocument(vscode.Uri.parse(msg.uri));
          editor = await vscode.window.showTextDocument(doc);
        }
        if (editor) {
          const pos = new vscode.Position(msg.line, 0);
          editor.selection = new vscode.Selection(pos, pos);
          editor.revealRange(new vscode.Range(pos, pos), vscode.TextEditorRevealType.InCenter);
        }
      } else if (msg.type === 'fix' && typeof msg.line === 'number') {
        let editor = vscode.window.activeTextEditor;
        if (typeof msg.uri === 'string' && (!editor || editor.document.uri.toString() !== msg.uri)) {
          const doc = await vscode.workspace.openTextDocument(vscode.Uri.parse(msg.uri));
          editor = await vscode.window.showTextDocument(doc);
        }
        if (editor) {
          const pos = new vscode.Position(msg.line, 0);
          editor.selection = new vscode.Selection(pos, pos);
          await vscode.commands.executeCommand('editor.action.quickFix');
        }
      } else if (msg.type === 'ignore' && typeof msg.line === 'number' && typeof msg.code === 'string') {
        let editor = vscode.window.activeTextEditor;
        if (typeof msg.uri === 'string' && (!editor || editor.document.uri.toString() !== msg.uri)) {
          const doc = await vscode.workspace.openTextDocument(vscode.Uri.parse(msg.uri));
          editor = await vscode.window.showTextDocument(doc);
        }
        if (editor) {
          const lineText = editor.document.lineAt(msg.line).text;
          const indent = lineText.slice(0, lineText.length - lineText.trimStart().length);
          await editor.edit((eb) => {
            eb.insert(new vscode.Position(msg.line, 0), `${indent}# sentinel-ignore: ${msg.code}\n`);
          });
        }
      } else if (msg.type === 'setupAI') {
        await vscode.commands.executeCommand('sentinel.configureAI');
      } else if (msg.type === 'deepScan') {
        await vscode.commands.executeCommand('sentinel.runAIDeepScan');
      }
    });

    this.refresh();
  }

  public refresh(): void {
    if (!this.view) {
      return;
    }

    const cfg = vscode.workspace.getConfiguration('sentinel');
    const enabled = cfg.get<boolean>('enabled', true);
    const provider = cfg.get<string>('ai.provider', 'auto');
    const model = cfg.get<string>('ai.model', 'qwen2.5-coder:7b');

    const editor = vscode.window.activeTextEditor;
    const items: FlagItem[] = [];
    let redCount = 0;
    let yellowCount = 0;
    let grayCount = 0;
    let workspaceRed = 0;
    let workspaceYellow = 0;

    if (enabled) {
      const allDiagnostics = vscode.languages.getDiagnostics();
      for (const [docUri, diags] of allDiagnostics) {
        const isActive = Boolean(editor && docUri.toString() === editor.document.uri.toString());
        const shortName = docUri.path.split('/').pop() ?? docUri.toString();

        for (const d of diags) {
          if (d.source !== 'sentinel') {
            continue;
          }
          const isErr = d.severity === vscode.DiagnosticSeverity.Error;
          if (isErr) {
            workspaceRed++;
          } else {
            workspaceYellow++;
          }
          const code = typeof d.code === 'string' ? d.code : String(d.code ?? 'SENTINEL');
          const tier = isErr ? 'red' : 'yellow';
          if (tier === 'red') {
            redCount++;
          } else {
            yellowCount++;
          }
          items.push({
            uri: docUri.toString(),
            fileName: shortName,
            isActive,
            tier,
            code,
            line: d.range.start.line,
            message: d.message,
            explanation: getRuleExplanation(code, d.message),
            isAI: d.message.startsWith('[AI Audit]'),
          });
        }
      }

      if (editor) {
        const uriStr = editor.document.uri.toString();
        const shortName = editor.document.fileName.split('/').pop() ?? '';
        const lines = editor.document.getText().split('\n');
        lines.forEach((lineText, idx) => {
          if (lineText.includes('# sentinel-ignore')) {
            grayCount++;
            items.push({
              uri: uriStr,
              fileName: shortName,
              isActive: true,
              tier: 'gray',
              code: 'IGNORED',
              line: idx,
              message: lineText.trim(),
              explanation: 'Suppressed inline via # sentinel-ignore.',
              isAI: false,
            });
          }
        });
      }

      // Prioritize active file issues first, then by severity (red -> yellow -> gray), file, and line.
      const tierOrder: Record<string, number> = { red: 0, yellow: 1, gray: 2 };
      items.sort((a, b) => {
        if (a.isActive !== b.isActive) {
          return a.isActive ? -1 : 1;
        }
        if (tierOrder[a.tier] !== tierOrder[b.tier]) {
          return tierOrder[a.tier] - tierOrder[b.tier];
        }
        if (a.fileName !== b.fileName) {
          return a.fileName.localeCompare(b.fileName);
        }
        return a.line - b.line;
      });
    }

    const greenCount = enabled && redCount === 0 && yellowCount === 0 ? 1 : 0;
    const totalBadge = workspaceRed + workspaceYellow;
    this.view.badge =
      enabled && totalBadge > 0
        ? {
            value: totalBadge,
            tooltip: `${workspaceRed} Critical/Error, ${workspaceYellow} Warning across workspace`,
          }
        : undefined;

    const filtered =
      this.activeFilter === 'all'
        ? items
        : this.activeFilter === 'green'
          ? []
          : items.filter((i) => i.tier === this.activeFilter);

    this.view.webview.html = this.renderHtml(
      { redCount, yellowCount, greenCount, grayCount },
      filtered,
      {
        enabled,
        providerLabel: provider === 'openai_compat' ? model : provider,
        fileName: editor?.document.fileName
          ? editor.document.fileName.split('/').pop() ?? ''
          : 'Workspace Scan',
      }
    );
  }

  private renderHtml(
    counts: { redCount: number; yellowCount: number; greenCount: number; grayCount: number },
    items: FlagItem[],
    meta: { enabled: boolean; providerLabel: string; fileName: string }
  ): string {
    const tiles = [
      { id: 'red', count: counts.redCount, label: 'Critical', dot: '#e51400', aria: `${counts.redCount} critical or error flags` },
      { id: 'yellow', count: counts.yellowCount, label: 'Warning', dot: '#cca700', aria: `${counts.yellowCount} warning flags` },
      { id: 'green', count: counts.greenCount > 0 ? '✓' : '0', label: 'Clean', dot: '#28a745', aria: counts.greenCount > 0 ? 'File is clean' : 'Not clean' },
      { id: 'gray', count: counts.grayCount, label: 'Muted', dot: '#888888', aria: `${counts.grayCount} muted items` },
    ]
      .map(
        (t) => `
      <button
        class="tile ${this.activeFilter === t.id ? 'active' : ''}"
        onclick="send('filter',{tier:'${t.id}'})"
        aria-pressed="${this.activeFilter === t.id}"
        aria-label="${t.aria}"
      >
        <span class="tile-top">
          <span class="dot" style="background:${t.dot}"></span>
          <span class="tile-count">${t.count}</span>
        </span>
        <span class="tile-label">${t.label}</span>
      </button>`
      )
      .join('');

    let aiNotice = '';
    if (this.aiScanState.status === 'scanning') {
      aiNotice = `<div class="notice info" role="status">Scanning with ${escapeHtml(this.aiScanState.model || meta.providerLabel)}…</div>`;
    } else if (this.aiScanState.status === 'done') {
      const n = this.aiScanState.count ?? 0;
      aiNotice = `<div class="notice ok" role="status">AI Deep Scan: ${n} dynamic finding${n === 1 ? '' : 's'}</div>`;
    } else if (this.aiScanState.status === 'error') {
      aiNotice = `<div class="notice err" role="alert">AI Scan unavailable <button class="inline-link" onclick="send('setupAI',{})">Configure AI</button></div>`;
    }

    const listHtml = !meta.enabled
      ? `<div class="empty">
           <p>Security analysis is paused.</p>
           <button class="btn-primary" onclick="send('toggleEnabled',{})">Resume Analysis</button>
         </div>`
      : items.length === 0
        ? `<div class="empty">${
            counts.greenCount > 0 ? 'No issues detected in this file.' : 'No findings in this category.'
          }</div>`
        : `<ul class="list" role="list" id="issueList">
            ${items
              .map((item, idx) => {
                const expanded = this.expandedIndex === idx;
                const locLabel = `${item.fileName}:${item.line + 1}`;
                return `
              <li class="row ${item.tier} ${item.isActive ? 'active-file' : ''} ${expanded ? 'expanded' : ''}" style="animation-delay:${Math.min(idx * 28, 220)}ms">
                <div
                  class="row-main"
                  data-idx="${idx}"
                  role="button"
                  tabindex="0"
                  aria-expanded="${expanded}"
                  onclick="jumpItem(${idx})"
                >
                  <span class="dot-sm ${item.tier}" aria-hidden="true"></span>
                  <span class="row-code ${item.tier}">${escapeHtml(item.code)}</span>
                  ${item.isActive ? '<span class="open-tag">OPEN</span>' : ''}
                  ${item.isAI ? '<span class="ai-tag">AI</span>' : ''}
                  <span class="row-msg">${escapeHtml(item.message)}</span>
                  <span class="row-line">${escapeHtml(locLabel)}</span>
                </div>
                ${
                  expanded
                    ? `<div class="row-detail">
                         <p class="row-exp">${escapeHtml(item.explanation)}</p>
                         ${
                           item.tier !== 'gray'
                             ? `<div class="row-actions">
                                  <button class="btn-primary" onclick="fixItem(${idx})">Quick Fix <kbd>f</kbd></button>
                                  <button class="btn-ghost" onclick="muteItem(${idx})">Mute <kbd>m</kbd></button>
                                </div>`
                             : ''
                         }
                       </div>`
                    : ''
                }
              </li>`;
              })
              .join('')}
          </ul>
          <footer class="kbd-hint" aria-label="Keyboard shortcuts">
            <span><kbd>↑</kbd><kbd>↓</kbd> / <kbd>j</kbd><kbd>k</kbd> move</span>
            <span><kbd>Enter</kbd> open</span>
            <span><kbd>f</kbd> fix</span>
            <span><kbd>m</kbd> mute</span>
            <span><kbd>1</kbd>-<kbd>4</kbd> filter</span>
          </footer>`;

    return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8" />
<style>
  * { box-sizing: border-box; }
  body {
    font-family: var(--vscode-font-family);
    color: var(--vscode-foreground);
    background: transparent;
    margin: 0;
    padding: 12px;
    font-size: 12px;
    line-height: 1.4;
  }
  button:focus-visible, [role="button"]:focus-visible {
    outline: 1.5px solid var(--vscode-focusBorder);
    outline-offset: 2px;
  }
  .topbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 12px;
  }
  .file-meta { min-width: 0; }
  .file-name {
    font-weight: 600;
    font-size: 13px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .provider-link {
    background: none;
    border: none;
    padding: 0;
    margin-top: 2px;
    color: var(--vscode-descriptionForeground);
    font-size: 11px;
    cursor: pointer;
    text-align: left;
  }
  .provider-link:hover { color: var(--vscode-textLink-foreground); text-decoration: underline; }
  .switch {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    background: var(--vscode-input-background);
    border: 1px solid var(--vscode-widget-border);
    color: var(--vscode-foreground);
    border-radius: 999px;
    padding: 4px 10px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
    flex-shrink: 0;
  }
  .switch-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #888;
  }
  .switch[aria-checked="true"] .switch-dot { background: #28a745; }
  .ai-cta {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 9px 12px;
    margin-bottom: 12px;
    border-radius: 7px;
    border: 1px solid rgba(56, 189, 248, 0.55);
    background: linear-gradient(135deg, rgba(14, 165, 233, 0.22), rgba(99, 102, 241, 0.22));
    color: var(--vscode-foreground);
    cursor: pointer;
    font-size: 12px;
    font-weight: 700;
    letter-spacing: 0.2px;
    box-shadow: 0 0 12px rgba(56, 189, 248, 0.16);
    transition: transform 0.12s ease, box-shadow 0.15s ease, border-color 0.15s ease;
  }
  .ai-cta:hover {
    border-color: rgba(56, 189, 248, 0.9);
    box-shadow: 0 0 16px rgba(56, 189, 248, 0.32);
    transform: translateY(-1px);
  }
  .ai-cta.scanning {
    border-color: rgba(56, 189, 248, 0.95);
    animation: pulseGlow 1.4s infinite ease-in-out;
  }
  @keyframes pulseGlow {
    0%, 100% { box-shadow: 0 0 8px rgba(56, 189, 248, 0.2); }
    50% { box-shadow: 0 0 18px rgba(56, 189, 248, 0.55); }
  }
  .ai-cta-left { display: flex; align-items: center; gap: 7px; }
  .ai-cta-badge {
    font-size: 10px;
    font-weight: 600;
    padding: 2px 7px;
    border-radius: 999px;
    background: rgba(56, 189, 248, 0.2);
    border: 1px solid rgba(56, 189, 248, 0.45);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 6px;
    margin-bottom: 12px;
  }
  .tile {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    padding: 8px 8px;
    border-radius: 6px;
    border: 1px solid var(--vscode-widget-border);
    background: var(--vscode-editorWidget-background);
    color: var(--vscode-foreground);
    cursor: pointer;
  }
  .tile:hover { background: var(--vscode-list-hoverBackground); }
  .tile.active {
    border-color: var(--vscode-focusBorder);
    background: var(--vscode-list-inactiveSelectionBackground);
  }
  .tile-top { display: flex; align-items: center; gap: 6px; }
  .dot { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; }
  .tile-count { font-size: 15px; font-weight: 700; }
  .tile-label { font-size: 10px; color: var(--vscode-descriptionForeground); }
  .notice {
    padding: 7px 10px;
    border-radius: 5px;
    margin-bottom: 10px;
    font-size: 11px;
    background: var(--vscode-editorWidget-background);
    border-left: 3px solid var(--vscode-focusBorder);
  }
  .notice.ok { border-left-color: #28a745; }
  .notice.err { border-left-color: #e51400; }
  .inline-link {
    background: none;
    border: none;
    color: var(--vscode-textLink-foreground);
    text-decoration: underline;
    cursor: pointer;
    font-size: 11px;
    padding: 0 4px;
  }
  @keyframes rowIn {
    from { opacity: 0; transform: translateY(4px); }
    to { opacity: 1; transform: translateY(0); }
  }
  @keyframes detailIn {
    from { opacity: 0; transform: translateY(-3px); }
    to { opacity: 1; transform: translateY(0); }
  }
  .list { list-style: none; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 6px; }
  .row {
    border-radius: 7px;
    border: 1px solid var(--vscode-widget-border);
    border-left-width: 3px;
    background: var(--vscode-editorWidget-background);
    overflow: hidden;
    animation: rowIn 0.2s ease both;
    transition: border-color 0.15s ease, transform 0.12s ease, background 0.15s ease;
  }
  .row.red { border-left-color: #e51400; }
  .row.yellow { border-left-color: #cca700; }
  .row.gray { border-left-color: #888; opacity: 0.78; }
  .row.active-file {
    background: var(--vscode-list-inactiveSelectionBackground);
    box-shadow: inset 0 0 0 1px rgba(56, 189, 248, 0.25);
  }
  .row:hover { border-color: var(--vscode-focusBorder); transform: translateX(1px); }
  .row.expanded { border-color: var(--vscode-focusBorder); }
  .open-tag {
    font-size: 9px;
    font-weight: 700;
    padding: 1px 4px;
    border-radius: 3px;
    background: rgba(56, 189, 248, 0.18);
    color: #38bdf8;
    flex-shrink: 0;
  }
  .row-main {
    display: flex;
    align-items: center;
    gap: 7px;
    padding: 8px 10px;
    cursor: pointer;
    transition: background 0.12s ease;
  }
  .row-main:hover { background: var(--vscode-list-hoverBackground); }
  .dot-sm { width: 7px; height: 7px; border-radius: 50%; flex-shrink: 0; }
  .dot-sm.red { background: #e51400; box-shadow: 0 0 6px rgba(229,20,0,0.45); }
  .dot-sm.yellow { background: #cca700; box-shadow: 0 0 6px rgba(204,167,0,0.4); }
  .dot-sm.gray { background: #888; }
  .row-code {
    font-weight: 700;
    font-size: 10px;
    padding: 1px 5px;
    border-radius: 4px;
    flex-shrink: 0;
  }
  .row-code.red { background: rgba(229,20,0,0.16); color: #ff6b5b; }
  .row-code.yellow { background: rgba(204,167,0,0.16); color: #e5c04b; }
  .row-code.gray { background: rgba(136,136,136,0.18); }
  .ai-tag {
    font-size: 9px;
    font-weight: 700;
    padding: 1px 4px;
    border-radius: 3px;
    background: var(--vscode-badge-background);
    color: var(--vscode-badge-foreground);
    flex-shrink: 0;
  }
  .row-msg {
    flex: 1;
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--vscode-foreground);
  }
  .row-line {
    font-size: 10px;
    font-family: var(--vscode-editor-font-family, monospace);
    color: var(--vscode-descriptionForeground);
    flex-shrink: 0;
  }
  .row-detail {
    padding: 8px 10px 10px 22px;
    border-top: 1px solid var(--vscode-widget-border);
    animation: detailIn 0.16s ease both;
  }
  .row-exp {
    margin: 0 0 8px 0;
    font-size: 11px;
    color: var(--vscode-descriptionForeground);
    line-height: 1.45;
  }
  .row-actions { display: flex; gap: 6px; }
  kbd {
    font-family: var(--vscode-editor-font-family, monospace);
    font-size: 9px;
    padding: 1px 4px;
    border-radius: 3px;
    border: 1px solid var(--vscode-widget-border);
    background: var(--vscode-editor-background);
    opacity: 0.85;
  }
  .kbd-hint {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 12px;
    padding-top: 8px;
    border-top: 1px solid var(--vscode-widget-border);
    font-size: 10px;
    color: var(--vscode-descriptionForeground);
  }
  .btn-primary {
    background: var(--vscode-button-background);
    color: var(--vscode-button-foreground);
    border: none;
    border-radius: 4px;
    padding: 4px 10px;
    font-size: 11px;
    font-weight: 600;
    cursor: pointer;
  }
  .btn-primary:hover { background: var(--vscode-button-hoverBackground); }
  .btn-ghost {
    background: var(--vscode-button-secondaryBackground);
    color: var(--vscode-button-secondaryForeground);
    border: none;
    border-radius: 4px;
    padding: 4px 10px;
    font-size: 11px;
    cursor: pointer;
  }
  .empty {
    text-align: center;
    padding: 24px 12px;
    color: var(--vscode-descriptionForeground);
  }
</style>
</head>
<body>
  <header class="topbar">
    <div class="file-meta">
      <div class="file-name" title="${escapeHtml(meta.fileName)}">${escapeHtml(meta.fileName)}</div>
      <button class="provider-link" onclick="send('setupAI',{})" aria-label="Configure AI provider">
        AI: ${escapeHtml(meta.providerLabel)}
      </button>
    </div>
    <button
      class="switch"
      role="switch"
      aria-checked="${meta.enabled}"
      aria-label="Toggle Sentinel security analysis"
      onclick="send('toggleEnabled',{})"
    >
      <span class="switch-dot" aria-hidden="true"></span>
      <span>${meta.enabled ? 'Active' : 'Paused'}</span>
    </button>
  </header>

  <button
    class="ai-cta ${this.aiScanState.status === 'scanning' ? 'scanning' : ''}"
    onclick="send('deepScan',{})"
    aria-label="Run AI Deep Scan on current file"
    ${!meta.enabled ? 'disabled style="opacity:0.5;cursor:not-allowed;"' : ''}
  >
    <span class="ai-cta-left">
      <span>✨</span>
      <span>${this.aiScanState.status === 'scanning' ? 'AI Deep Scan Running…' : 'Run AI Deep Scan'}</span>
    </span>
    <span class="ai-cta-badge">${escapeHtml(meta.providerLabel)}</span>
  </button>

  <section class="grid" aria-label="Flag counts by severity">
    ${tiles}
  </section>

  ${aiNotice}

  <main>
    ${listHtml}
  </main>

  <script>
    const vscode = acquireVsCodeApi();
    const ITEMS = ${JSON.stringify(items.map((i) => ({ uri: i.uri, line: i.line, code: i.code, tier: i.tier }))).replace(/</g, '\\u003c')};
    const EXPANDED = ${this.expandedIndex !== null ? this.expandedIndex : -1};
    function send(type, payload) { vscode.postMessage({ type, ...payload }); }
    function jumpItem(idx) { const it = ITEMS[idx]; if (it) send('jump', { uri: it.uri, line: it.line, idx }); }
    function fixItem(idx) { const it = ITEMS[idx]; if (it) send('fix', { uri: it.uri, line: it.line }); }
    function muteItem(idx) { const it = ITEMS[idx]; if (it) send('ignore', { uri: it.uri, line: it.line, code: it.code }); }

    function getRows() { return Array.from(document.querySelectorAll('.row-main')); }
    function activeIdx() {
      const el = document.activeElement?.closest?.('.row-main');
      if (el && el.dataset.idx !== undefined) return Number(el.dataset.idx);
      return EXPANDED >= 0 ? EXPANDED : 0;
    }

    document.addEventListener('keydown', (e) => {
      if (e.target && (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA')) return;
      const rows = getRows();
      if (e.key === '1') { send('filter', { tier: 'red' }); return; }
      if (e.key === '2') { send('filter', { tier: 'yellow' }); return; }
      if (e.key === '3') { send('filter', { tier: 'green' }); return; }
      if (e.key === '4') { send('filter', { tier: 'gray' }); return; }
      if (e.key === '0' || e.key === 'Escape') { send('filter', { tier: 'all' }); return; }
      if (rows.length === 0) return;

      const cur = activeIdx();
      if (e.key === 'ArrowDown' || e.key === 'j') {
        e.preventDefault();
        const next = Math.min(cur + 1, rows.length - 1);
        rows[next]?.focus();
      } else if (e.key === 'ArrowUp' || e.key === 'k') {
        e.preventDefault();
        const prev = Math.max(cur - 1, 0);
        rows[prev]?.focus();
      } else if ((e.key === 'Enter' || e.key === ' ') && document.activeElement?.classList?.contains('row-main')) {
        e.preventDefault();
        jumpItem(cur);
      } else if (e.key === 'f' || e.key === 'F') {
        e.preventDefault();
        if (ITEMS[cur] && ITEMS[cur].tier !== 'gray') fixItem(cur);
      } else if (e.key === 'm' || e.key === 'M') {
        e.preventDefault();
        if (ITEMS[cur] && ITEMS[cur].tier !== 'gray') muteItem(cur);
      }
    });
  </script>
</body>
</html>`;
  }
}

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}
