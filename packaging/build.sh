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
go build -ldflags "$gui_flags" -tags release -o "$output/dns-benchmarkGo-gui-$platform-$arch$suffix" ./cmd/dns-benchmarkGo-gui
