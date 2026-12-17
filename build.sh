#!/bin/sh
# Builds dist/noita_shock_plus.zip.
# Needs pollnet.dll, 32-bit Windows, at $POLLNET_DLL (default vendor/pollnet.dll).
# GitHub builds it from source, see .github/workflows/build.yml.
set -eu
cd "$(dirname "$0")"
version=${VERSION:-dev}
dll=${POLLNET_DLL:-vendor/pollnet.dll}
if [ ! -f "$dll" ]; then
	echo "pollnet.dll not found at $dll" >&2
	exit 1
fi
out=$(mktemp -d)
mod="$out/noita_shock_plus"
mkdir -p dist "$mod"
cp -r mod/. "$mod"
cp README.md LICENSE "$mod"
cp "$dll" "$mod/pollnet.dll"
sed "s/^local VERSION = \"dev\"/local VERSION = \"$version\"/" mod/init.lua > "$mod/init.lua"
dist=$PWD/dist
(cd "$out" && zip -qr - noita_shock_plus) > "$dist/noita_shock_plus.zip"
rm -rf "$out"
echo "dist/noita_shock_plus.zip"
