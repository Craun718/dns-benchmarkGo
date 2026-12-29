#!/usr/bin/env bash
set -euo pipefail

platform=$1
arch=$2
output=$3
goos=$platform
suffix=
gui_flags="-s -w"

case "$platform" in
  macos) goos=darwin ;;
  windows)
    suffix=.exe
    gui_flags+=" -H=windowsgui"
    ;;
  linux) ;;
  *) exit 2 ;;
esac

export CGO_ENABLED=0 GOOS="$goos" GOARCH="$arch"
go build -ldflags "-s -w" -tags release -o "$output/dns-benchmarkGo-cli-$platform-$arch$suffix" ./cmd/dns-benchmarkGo
gui="$output/dns-benchmarkGo-gui-$platform-$arch$suffix"
go build -ldflags "$gui_flags" -tags release,mygo_nowebview -o "$gui" ./cmd/dns-benchmarkGo-gui

if [[ "$platform" == macos && $(uname -s) == Darwin ]]; then
  swift -module-cache-path "${TMPDIR:-/tmp}/dns-benchmarkgo-swift-cache" \
    packaging/macos-file-icon.swift cmd/dns-benchmarkGo-gui/icon.png "$gui"
fi
