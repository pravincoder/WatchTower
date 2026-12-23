import { launchLocalOllama, secretId } from './providers';
import * as http from 'http';
import * as https from 'https';
import * as vscode from 'vscode';

interface ProviderPreset {
  label: string;
  description: string;
  provider: string;
  baseUrl?: string;
  defaultModels?: string[];
  needsApiKey?: boolean;
}

const PRESETS: ProviderPreset[] = [
  {
    label: '$(sparkle) Auto-Detect Local CLI',
    description: 'Uses installed claude, codex, or gemini CLI (no API key needed)',
    provider: 'auto',
  },
  {
    label: '$(server) Ollama (Local)',
    description: 'http://127.0.0.1:11434/v1 — auto-lists installed Ollama models',
    provider: 'openai_compat',
    baseUrl: 'http://127.0.0.1:11434/v1',
    defaultModels: ['qwen2.5-coder:7b', 'qwen2.5-coder:14b', 'codellama:7b', 'deepseek-coder-v2'],
  },
  {
    label: '$(server) LM Studio (Local)',
    description: 'http://localhost:1234/v1 — auto-lists loaded LM Studio models',
    provider: 'openai_compat',
    baseUrl: 'http://localhost:1234/v1',
  },
  {
    label: '$(terminal) Claude Code CLI',
    description: 'claude -p (headless)',
    provider: 'claude-cli',
  },
  {
    label: '$(terminal) OpenAI Codex CLI',
    description: 'codex exec (headless)',
    provider: 'codex-cli',
  },
  {
    label: '$(terminal) Gemini CLI',
    description: 'gemini -p (headless)',
    provider: 'gemini-cli',
  },
  {
    label: '$(cloud) OpenAI API',
    description: 'https://api.openai.com/v1',
    provider: 'openai_compat',
    baseUrl: 'https://api.openai.com/v1',
    defaultModels: ['gpt-4o-mini', 'gpt-4o', 'o3-mini'],
    needsApiKey: true,
  },
  {
    label: '$(cloud) Groq API',
    description: 'https://api.groq.com/openai/v1',
    provider: 'openai_compat',
    baseUrl: 'https://api.groq.com/openai/v1',
    defaultModels: ['llama-3.3-70b-versatile', 'qwen-2.5-coder-32b'],
    needsApiKey: true,
  },
  {
    label: '$(cloud) OpenRouter API',
    description: 'https://openrouter.ai/api/v1',
    provider: 'openai_compat',
    baseUrl: 'https://openrouter.ai/api/v1',
    defaultModels: ['anthropic/claude-3.5-sonnet', 'qwen/qwen-2.5-coder-32b-instruct'],
    needsApiKey: true,
  },
];

function fetchAvailableModels(baseUrl: string): Promise<string[]> {
  return new Promise((resolve) => {
    const clean = baseUrl.replace(/\/+$/, '');
    const targetUrl = `${clean}/models`;
    const mod = targetUrl.startsWith('https://') ? https : http;

    const req = mod.get(targetUrl, { timeout: 2500 }, (res) => {
      if (!res.statusCode || res.statusCode < 200 || res.statusCode >= 300) {
        res.resume();
        resolve([]);
        return;
      }
      let raw = '';
      res.on('data', (chunk) => {
        raw += String(chunk);
      });
      res.on('end', () => {
        try {
          const parsed = JSON.parse(raw) as { data?: Array<{ id?: string }> };
          const ids = (parsed.data ?? []).map((m) => m.id).filter((id): id is string => Boolean(id));
          resolve(ids);
        } catch {
          resolve([]);
        }
      });
    });
    req.on('error', () => resolve([]));
    req.on('timeout', () => {
      req.destroy();
      resolve([]);
    });
  });
}

export async function configureAIProvider(context: vscode.ExtensionContext): Promise<void> {
  const picked = await vscode.window.showQuickPick(PRESETS, {
    title: 'Watchtower: Configure AI Provider & Model',
    placeHolder: 'Select an AI provider for Deep Scan & Fix with AI',
  });
  if (!picked) {
    return;
  }

  const config = vscode.workspace.getConfiguration('sentinel');
  const target = vscode.workspace.workspaceFolders?.length
    ? vscode.ConfigurationTarget.Workspace
    : vscode.ConfigurationTarget.Global;



  if (picked.provider === 'openai_compat') {
    const baseUrl = await vscode.window.showInputBox({
      title: 'Sentinel: API Base URL',
      value: picked.baseUrl ?? config.get<string>('ai.baseUrl') ?? 'http://127.0.0.1:11434/v1',
      prompt: 'Enter OpenAI-compatible base URL',
    });
    if (baseUrl === undefined) {
      return;
    }
    let url: URL;
    try {
      url = new URL(baseUrl.trim());
      if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password || url.search || url.hash ||
          (picked.needsApiKey && url.protocol !== 'https:')) throw new Error();
    } catch {
      void vscode.window.showErrorMessage('Enter a valid base URL without credentials or query parameters. Hosted keys require HTTPS.');
      return;
    }
    const endpoint = baseUrl.trim().replace(/\/+$/, '');

    let liveModels = picked.needsApiKey ? [] : await fetchAvailableModels(endpoint);
    if (!liveModels.length && /^http:\/\/(localhost|127\.0\.1):11434\/v1$/.test(endpoint) && process.platform === 'darwin') {
      try {
        await launchLocalOllama(endpoint);
        for (let i = 0; i < 12 && !liveModels.length; i++) {
          await new Promise(resolve => setTimeout(resolve,400));
          liveModels = await fetchAvailableModels(endpoint.replace('localhost','127.0.0.1'));
        }
      } catch {
        void vscode.window.showWarningMessage('Could not launch Ollama. Install the Ollama app or start ollama serve.');
      }
    }
    const candidates = Array.from(new Set([...liveModels, ...(liveModels.length ? [] : picked.defaultModels ?? [])]));

    let chosenModel: string | undefined;
    if (candidates.length > 0) {
      const customOption = '$(edit) Enter custom model name...';
      const pick = await vscode.window.showQuickPick(
        [
          ...candidates.map((m) => ({
            label: m,
            description: liveModels.includes(m) ? 'Detected running locally' : 'Preset',
          })),
          { label: customOption, description: 'Type any model ID' },
        ],
        {
          title: 'Sentinel: Select Model',
          placeHolder:
            liveModels.length > 0
              ? 'Models detected from your local server'
              : 'Pick a preset or enter a custom model ID',
        }
      );
      if (!pick) {
        return;
      }
      if (pick.label === customOption) {
        chosenModel = await vscode.window.showInputBox({
          title: 'Sentinel: Custom Model ID',
          value: config.get<string>('ai.model') ?? 'qwen2.5-coder:7b',
        });
      } else {
        chosenModel = pick.label;
      }
    } else {
      chosenModel = await vscode.window.showInputBox({
        title: 'Sentinel: Model ID',
        value: config.get<string>('ai.model') ?? 'qwen2.5-coder:7b',
        prompt: 'Enter the exact model ID served by this endpoint',
      });
    }

    if (chosenModel === undefined || !chosenModel.trim()) {
      return;
    }
    if (picked.needsApiKey) {
      const id = secretId(endpoint);
      const apiKey = await vscode.window.showInputBox({
        title: 'Watchtower · API key for ' + url.host,
        password: true,
        prompt: 'Stored in VS Code SecretStorage. Leave blank to keep the saved key or use SENTINEL_AI_API_KEY.',
      });
      if (apiKey === undefined) return;
      if (apiKey.trim()) await context.secrets.store(id, apiKey.trim());
    }
    await config.update('ai.baseUrl', endpoint, target);
    await config.update('ai.model', chosenModel.trim(), target);
  }
  await config.update('ai.provider', picked.provider, target);

  void vscode.window.showInformationMessage(
    `Watchtower AI configured (${picked.provider}${picked.provider === 'openai_compat' ? ` / ${config.get<string>('ai.model')}` : ''}).`
  );
}
