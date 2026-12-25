import * as vscode from 'vscode';

export type Environment = 'development' | 'production';
export let preview = false;
export let deploymentHint = false;
let session: Environment | undefined;

export function environment(): Environment {
  if (preview) return 'production';
  return session ?? (vscode.workspace.getConfiguration('sentinel').get('environment') === 'production'
    ? 'production' : 'development');
}

// A deployment file is a hint, never proof that an app is hosted.
export async function detectDeployment() {
  if (!vscode.workspace.workspaceFolders?.length) return;
  const files = await vscode.workspace.findFiles('**/{Dockerfile,vercel.json,netlify.toml,fly.toml,render.yaml,Procfile}', '**/{node_modules,.venv,vendor,dist,build}/**', 1);
  deploymentHint = files.length > 0;
}

export function resetPreview() {
  preview = false;
  session = undefined;
}

export async function chooseEnvironment(value?: string) {
  if (!value) {
    const selection = await vscode.window.showQuickPick([
      { label: 'Development', value: 'development', description: 'Everyday checks' },
      { label: 'Production', value: 'production', description: 'Include deployment checks' },
      { label: preview ? 'End preview' : 'Preview production checks', value: 'preview', description: 'Keep the saved setting' }
    ], { title: 'Watchtower checks for this workspace' });
    value = selection?.value;
  }
  if (value === 'preview') {
    preview = !preview;
  } else if (value === 'development' || value === 'production') {
    if (!preview && value === environment()) return;
    if (vscode.workspace.workspaceFolders?.length) {
      const cfg = vscode.workspace.getConfiguration('sentinel');
      if (cfg.get('environment') !== value) {
        await cfg.update('environment', value, vscode.ConfigurationTarget.Workspace);
        return; // The configuration listener refreshes the engine.
      }
    } else {
      session = value;
    }
    preview = false;
  } else return;
  await vscode.commands.executeCommand('sentinel.restartServer');
}
