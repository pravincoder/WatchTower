import * as path from 'path';

export const supportedTargets = [
  'win32-x64', 'win32-arm64', 'darwin-x64', 'darwin-arm64', 'linux-x64', 'linux-arm64'
];

export function enginePath(root: string, platform = process.platform, arch = process.arch) {
  const target = `${platform}-${arch}`;
  if (!supportedTargets.includes(target)) return undefined;
  return path.join(root, 'bin', target, platform === 'win32' ? 'sentinel.exe' : 'sentinel');
}
