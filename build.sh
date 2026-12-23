#!/bin/sh
set -eu
cd "$(dirname "$0")"
export COPYFILE_DISABLE=1
mkdir -p build dist
stage=$(mktemp -d "$PWD/build/release.XXXXXXXX")
mkdir -p "$stage/Kindle/documents" "$stage/Kindle/toggl-timer"
cp kindle/documents/*.sh "$stage/Kindle/documents/"
cp kindle/toggl-timer/launch.sh kindle/toggl-timer/version "$stage/Kindle/toggl-timer/"
(cd src && CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -mod=readonly -buildvcs=false -trimpath -ldflags="-s -w" -o "$stage/Kindle/toggl-timer/timer" .)
app="$stage/Kindle Toggl.app/Contents"
mkdir -p "$app/MacOS"
cp mac/Info.plist "$app/"
for arch in arm64 x86_64; do
  swiftc -swift-version 5 -O -target "$arch-apple-macosx12.0" -module-cache-path "$PWD/build/cache" -file-prefix-map "$PWD"=. mac/Setup.swift -o "build/setup-$arch"
done
lipo -create build/setup-arm64 build/setup-x86_64 -output "$app/MacOS/KindleToggl"
codesign -s - --force "$stage/Kindle Toggl.app"
codesign --verify --deep --strict "$stage/Kindle Toggl.app"
cp -R src/licenses "$stage/"
cp README.md README.ru.md "$stage/"
(cd "$stage" && zip -Xqr ../bundle-new-$$.zip Kindle "Kindle Toggl.app" licenses README*.md)
mv "build/bundle-new-$$.zip" dist/Kindle-Toggl-0.4.3.zip
shasum -a 256 dist/*.zip
