#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../extension"
npm run compile
node <<'JS'
const {enginePath,supportedTargets} = require('./out/enginePath');
const fs = require('node:fs');
for (const target of supportedTargets) {
  const binary = enginePath('.', ...target.split('-'));
  if (!fs.existsSync(binary)) throw Error('Missing '+binary+'. Run bash scripts/build-engines.sh first.');
}
JS
vsix="code-watch-tower-$(node -p "require('./package.json').version").vsix"
images="https://raw.githubusercontent.com/pravincoder/WatchTower/main/extension/"
if [[ -n "${VSCE:-}" ]]; then
  "$VSCE" package --baseImagesUrl "$images" --out "$vsix"
else
  npx --yes @vscode/vsce@4.1.1 package --baseImagesUrl "$images" --out "$vsix"
fi
python3 ../scripts/check-package.py "$vsix" "$(node -p "process.platform+'-'+process.arch")"
