#!/bin/sh
# Builds dist/noita_shock_plus.zip (full version for GitHub) and
# dist/noita_shock_plus_workshop.zip (safe mode, without the program, for the Steam Workshop).
set -eu
cd "$(dirname "$0")"
version=${VERSION:-dev}
flags="-s -w -X main.version=$version"
out=$(mktemp -d)
mkdir -p dist "$out/full/noita_shock_plus" "$out/workshop/noita_shock_plus"
full="$out/full/noita_shock_plus"
shop="$out/workshop/noita_shock_plus"

(cd program && go vet ./... && go test ./...)
cp -r mod/. "$full"
cp -r mod/. "$shop"
cp README.md LICENSE "$full"
rm "$full/workshop.xml"
sed 's/request_no_api_restrictions="1"/request_no_api_restrictions="0"/' mod/mod.xml > "$shop/mod.xml"

export CGO_ENABLED=0
(cd program
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$flags" -o "$full/noita-shock-plus.exe" .
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$flags" -o "$full/noita-shock-plus-linux" .)

dist=$PWD/dist
(cd "$out/full" && zip -qr - noita_shock_plus) > "$dist/noita_shock_plus.zip"
(cd "$out/workshop" && zip -qr - noita_shock_plus) > "$dist/noita_shock_plus_workshop.zip"
