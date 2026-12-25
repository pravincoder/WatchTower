import { environment } from './environment';
import * as vscode from 'vscode';
import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { execFile } from 'child_process';
import { promisify } from 'util';

export function engineEnvironment(): NodeJS.ProcessEnv {
  const home = os.homedir();
  const dirs = (process.env.PATH ?? '').split(path.delimiter).filter(dir => path.isAbsolute(dir));
  if (process.platform === 'win32') {
    dirs.push(path.join(process.env.APPDATA || path.join(home,'AppData','Roaming'), 'npm'),
      path.join(home,'.local','bin'), path.join(home,'AppData','Local','Programs','Ollama'));
  } else {
    dirs.push('/opt/homebrew/bin', '/usr/local/bin', '/usr/bin', '/bin',
      ...['.local/bin', '.npm-global/bin', '.volta/bin', '.bun/bin', '.asdf/shims'].map(dir => path.join(home,dir)));
    const nvm = path.join(home, '.nvm/versions/node');
    if (fs.existsSync(nvm)) {
      const versions = fs.readdirSync(nvm).filter(v => /^v[\d.]+$/.test(v))
        .sort((a,b) => b.localeCompare(a, 'en', {numeric:true}));
      dirs.push(...versions.map(v => path.join(nvm,v,'bin')));
    }
    if (process.platform === 'darwin') dirs.push('/Applications/Codex.app/Contents/Resources',
      '/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS');
  }
  const env = {...process.env, WATCHTOWER_ENVIRONMENT: environment(), PATH:[...new Set(dirs)].join(path.delimiter)};
  // Only pass the selected endpoint's credential through the configuration message.
  (env as NodeJS.ProcessEnv).SENTINEL_AI_API_KEY = '';
  return env;
}

export function secretId(url: string) {
  return 'watchtower.ai.key.' + url.trim().replace(/\/+$/, '');
}

export async function aiSettings(context: vscode.ExtensionContext) {
  const cfg = vscode.workspace.getConfiguration('sentinel');
  const provider = cfg.get<string>('ai.provider','auto');
  const baseUrl = cfg.get<string>('ai.baseUrl','').trim();
  const model = cfg.get<string>('ai.model','').trim();
  const deepScan = cfg.get<string>('ai.deepScan','onSave');
  let apiKey = '';
  try {
    const url = new URL(baseUrl);
    if (url.protocol === 'https:' && (provider === 'openai_compat' || provider === 'auto')) {
      const stored = await context.secrets.get(secretId(baseUrl));
      const endpoint = cfg.inspect<string>('ai.baseUrl');
      const legacy = cfg.inspect<string>('ai.apiKey');
      const workspace = endpoint?.workspaceValue !== undefined;
      const key = workspace ? legacy?.workspaceValue : legacy?.globalValue;
      const known = ['https://api.openai.com/v1','https://api.groq.com/openai/v1','https://openrouter.ai/api/v1'];
      const fallback = !workspace || known.includes(baseUrl.replace(/\/+$/, '')) ? process.env.SENTINEL_AI_API_KEY : '';
      apiKey = (stored || key || fallback || '').trim();
    }
  } catch (err) {
    if (!(err instanceof TypeError)) throw err;
  }
  return {provider,baseUrl,model,deepScan,apiKey};
}

export async function launchLocalOllama(baseUrl: string) {
  if (process.platform !== 'darwin' || !/^http:\/\/(localhost|127\.0\.0\.1):11434\/v1\/?$/.test(baseUrl)) return;
  await promisify(execFile)('/usr/bin/open',['-g','-j','-a','/Applications/Ollama.app'], {timeout:5000});
}
