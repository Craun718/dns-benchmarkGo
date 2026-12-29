#!/usr/bin/env bash
set -euo pipefail

platform=$1
arch=$2
tag=$3
binary=$4
output=$(dirname "$binary")
name=$(basename "$binary")
assets=$(cd "$(dirname "$0")" && pwd)
[[ "$platform" == linux ]] || exit 2
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

case "$arch" in
  amd64|arm64) ;;
  *) exit 2 ;;
esac
version=${tag#v}
version=${version/-/\~}
icons="$stage/usr/share/icons/hicolor/scalable/apps"
mkdir -p "$stage/DEBIAN" "$stage/usr/bin" "$stage/usr/share/applications" "$icons"
chmod 755 "$stage"
install -m 755 "$binary" "$stage/usr/bin/dns-benchmarkGo-gui"
install -m 644 "$assets/dns-benchmarkGo.desktop" "$stage/usr/share/applications/dns-benchmarkGo.desktop"
install -m 644 "$assets/../web/public/dns-benchmarkgo.svg" "$icons/dns-benchmarkgo.svg"
cat > "$stage/DEBIAN/control" <<CONTROL
Package: dns-benchmarkgo-gui
Version: $version
Architecture: $arch
Maintainer: dns-benchmarkGo contributors <https://github.com/NtskwK/dns-benchmarkGo>
Section: net
Priority: optional
Depends: libgtk-4-1 (>= 4.14), libwebkitgtk-6.0-4
Conflicts: dns-benchmarkgo
Replaces: dns-benchmarkgo
Description: DNS benchmark and visual result analysis
CONTROL
dpkg-deb --root-owner-group --build "$stage" "$output/$name.deb"
