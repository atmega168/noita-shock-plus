#!/bin/sh
# Builds into dist/:
#   noita_shock_plus.zip              the mod, for the mods folder and the Steam Workshop
#   noita-shock-plus-windows.zip      the program for Windows
#   noita-shock-plus-linux.zip        the program for Linux
# The Linux program needs cgo and the Gio libraries (see .github/workflows/build.yml).
# LINUX_TAGS=nogui builds it without the window.
set -eu
cd "$(dirname "$0")"
version=${VERSION:-dev}
flags="-s -w -X main.version=$version"
out=$(mktemp -d)
mkdir -p dist "$out/mod/noita_shock_plus" "$out/windows" "$out/linux"

(cd program && go vet -tags nogui ./... && go test -tags nogui ./...)
cp -r mod/. "$out/mod/noita_shock_plus"
cp README.md LICENSE "$out/mod/noita_shock_plus"

(cd program
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$flags -H windowsgui" -o "$out/windows/noita-shock-plus.exe" .
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -tags "${LINUX_TAGS:-}" -ldflags "$flags" -o "$out/linux/noita-shock-plus" .)
for d in windows linux; do cp README.md LICENSE "$out/$d"; done

dist=$PWD/dist
(cd "$out/mod" && zip -qr - noita_shock_plus) > "$dist/noita_shock_plus.zip"
(cd "$out/windows" && zip -qr - .) > "$dist/noita-shock-plus-windows.zip"
(cd "$out/linux" && zip -qr - .) > "$dist/noita-shock-plus-linux.zip"
rm -rf "$out"
ls dist
