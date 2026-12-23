const fs = require('fs'),
  Module = require('module'),
  old = Module._load;
let choice = '',
  settings = {},
  cancel = false,
  allow = true,
  stored = new Map(),
  calls = 0,
  rows = [];
const check = (name, ok) =>
  rows.push([name, ok ? 'PASS' : 'FAIL', 'Simulated VS Code picker and SecretStorage']);
const cfg = {
  get: (k, d) => settings[k] ?? d,
  inspect: (k) => ({ workspaceValue: settings[k] }),
  update: async (k, v) => (settings[k] = v),
};
const vscode = {
  ConfigurationTarget: { Workspace: 2, Global: 1 },
  workspace: { workspaceFolders: [{}], getConfiguration: () => cfg },
  window: {
    showQuickPick: async (opts) =>
      opts[0].provider ? opts.find((o) => o.label.includes(choice)) : opts[0],
    showInputBox: async (opts) =>
      opts.password
        ? cancel
          ? undefined
          : 'dummy_key'
        : allow
          ? opts.value
          : 'http://example.invalid',
    showInformationMessage: () => {},
    showErrorMessage: () => calls++,
  },
};
Module._load = function (n, ...args) {
  if (n === 'vscode') return vscode;
  return old.call(this, n, ...args);
};
const { configureAIProvider } = require('./package/extension/out/aiSetup');
const { aiSettings } = require('./package/extension/out/providers');
const ctx = {
  secrets: { get: async (k) => stored.get(k), store: async (k, v) => stored.set(k, v) },
};
(async () => {
  for (const [label, key] of [
    ['Auto-Detect', 'auto'],
    ['Claude Code', 'claude-cli'],
    ['OpenAI Codex', 'codex-cli'],
    ['Gemini CLI', 'gemini-cli'],
  ]) {
    choice = label;
    await configureAIProvider(ctx);
    check(label, settings['ai.provider'] === key);
  }
  choice = 'OpenAI API';
  cancel = true;
  await configureAIProvider(ctx);
  check(
    'Cancel leaves settings unchanged',
    settings['ai.provider'] === 'gemini-cli' && !stored.size,
  );
  cancel = false;
  allow = false;
  await configureAIProvider(ctx);
  check('Reject plaintext hosted endpoint', calls === 1 && !stored.size);
  allow = true;
  for (const label of ['OpenAI API', 'Groq API', 'OpenRouter API']) {
    choice = label;
    await configureAIProvider(ctx);
    check(
      label + ' wizard stores key outside settings',
      (await aiSettings(ctx)).apiKey === 'dummy_key' &&
        !JSON.stringify(settings).includes('dummy_key'),
    );
  }
  check('Credential isolated by provider URL', stored.size === 3);
  settings['ai.baseUrl'] = 'http://127.0.0.1:11434/v1';
  check('No hosted credential sent to Ollama', !(await aiSettings(ctx)).apiKey);
  fs.writeFileSync('results/setup.json', JSON.stringify(rows, null, 2));
  console.log(rows.filter((x) => x[1] === 'FAIL'));
})();
