#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
out="$PWD/../dist/Blueitz.app/Contents"
mkdir -p "$out/MacOS" "$out/Resources"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export MACOSX_DEPLOYMENT_TARGET=14.0
(cd bridge; go build -buildmode=c-archive -trimpath -ldflags="-s -w" -o "$tmp/transport.a" .)
./swift -O -whole-module-optimization -import-objc-header Transport.h Phone.swift Display.swift Window.swift main.swift "$tmp/transport.a" -framework Security -framework SystemConfiguration -framework CoreFoundation -lresolv -o "$out/MacOS/Blueitz"
mkdir "$tmp/Blueitz.iconset"
./swift MakeIcon.swift -o "$tmp/make-icon"
"$tmp/make-icon" "$tmp/Blueitz.iconset"
iconutil -c icns "$tmp/Blueitz.iconset" -o "$out/Resources/Blueitz.icns"
cp Info.plist "$out/"
cp Notices.txt "$out/Resources/"
plutil -lint "$out/Info.plist"
codesign --force --sign - --identifier dev.blueitz.phone "$out/.."
codesign --verify --strict --verbose "$out/.."
