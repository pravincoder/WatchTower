#!/usr/bin/env bash
# Run from a clean checkout on the Mac release builder. Never publishes.
set -euo pipefail
cd "$(dirname "$0")/.."
for tool in python3 git node npm code go clang "${ZIG:-zig}"; do
  command -v "$tool" >/dev/null || { echo "Required tool unavailable: $tool" >&2; exit 2; }
done
if [[ $# -gt 0 && ( $# -ne 2 || $1 != --compare ) ]]; then
  echo 'Usage: bash scripts/release-check.sh [--compare prior/report.json]' >&2
  exit 2
fi
npm ci --prefix extension --ignore-scripts
npm ci --prefix qa --ignore-scripts
if [[ -z "${WATCHTOWER_BROWSER:-}" ]]; then
  qa/node_modules/.bin/playwright install chromium
fi
python3 -m unittest discover -s qa -p 'test_*.py'
(cd engine && go vet ./... && go test -race -count=1 ./...)
for script in extension/resources/*.js; do node --check "$script"; done
bash scripts/build-engines.sh
bash scripts/package-universal.sh
python3 qa/run.py "$@"
