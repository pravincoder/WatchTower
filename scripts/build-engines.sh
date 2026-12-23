#!/usr/bin/env bash
# Run on macOS with Go, Xcode command line tools and Zig 0.14.1.
set -euo pipefail
cd "$(dirname "$0")/../engine"
export CGO_ENABLED=1
zig="${ZIG:-zig}"
targets=("$@")
if [[ $# == 0 ]]; then
  targets=(win32-x64 win32-arm64 linux-x64 linux-arm64 darwin-x64 darwin-arm64)
fi
for target in "${targets[@]}"; do
  case "${target##*-}" in
    x64) export GOARCH=amd64; cpu=x86_64 ;;
    arm64) export GOARCH=arm64; cpu=aarch64 ;;
    *) exit 2 ;;
  esac
  name=sentinel
  flags="-s -w"
  case "${target%-*}" in
    win32) export GOOS=windows CC="$zig cc -target $cpu-windows-gnu"; name=sentinel.exe ;;
    linux) export GOOS=linux CC="$zig cc -target $cpu-linux-musl"; flags="$flags -linkmode external -extldflags=-static" ;;
    darwin) export GOOS=darwin CC=clang ;;
    *) exit 2 ;;
  esac
  out="../extension/bin/$target/$name"
  echo "Building $target"
  go build -trimpath -ldflags "$flags" -o "$out" ./cmd/sentinel
  file "$out"
done
