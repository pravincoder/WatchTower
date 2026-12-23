# Watchtower release builds

Build a single universal VSIX unless the user explicitly requests a platform-specific build. Include Windows, macOS and Linux engines for both x64 and ARM64. Use the same verified VSIX for both registries.

From the repository root, run `bash scripts/build-engines.sh` followed by `bash scripts/package-universal.sh`. See README.md for prerequisites. Verify the archive with scripts/check-package.py and distinguish binary format checks from tests run on each operating system.
