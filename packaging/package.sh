#!/usr/bin/env bash
set -euo pipefail

platform=$1
arch=$2
tag=$3
binary=$4
output=$(dirname "$binary")
name=$(basename "$binary")
assets=$(cd "$(dirname "$0")" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

case "$platform" in
  macos|darwin)
    app="$stage/DNS Benchmark.app"
    mkdir -p "$app/Contents/MacOS"
    install -m 755 "$binary" "$app/Contents/MacOS/dns-benchmarkGo"
    install -m 644 "$assets/Info.plist" "$app/Contents/Info.plist"
    ditto -c -k --keepParent "$app" "$output/$name.zip"
    ;;
  linux)
    case "$arch" in
      amd64|arm64) ;;
      *) exit 2 ;;
    esac
    version=${tag#v}
    version=${version/-/\~}
    mkdir -p "$stage/DEBIAN" "$stage/usr/bin" "$stage/usr/share/applications"
    chmod 755 "$stage"
    install -m 755 "$binary" "$stage/usr/bin/dns-benchmarkGo"
    install -m 644 "$assets/dns-benchmarkGo.desktop" "$stage/usr/share/applications/dns-benchmarkGo.desktop"
    cat > "$stage/DEBIAN/control" <<CONTROL
Package: dns-benchmarkgo
Version: $version
Architecture: $arch
Maintainer: dns-benchmarkGo contributors <https://github.com/NtskwK/dns-benchmarkGo>
Section: net
Priority: optional
Depends: libgtk-4-1 (>= 4.14), libwebkitgtk-6.0-4
Description: DNS benchmark and visual result analysis
CONTROL
    dpkg-deb --root-owner-group --build "$stage" "$output/$name.deb"
    ;;
  *) exit 2 ;;
esac
