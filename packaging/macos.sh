#!/bin/bash
# Run from the project directory on macOS with Go and Xcode Command Line Tools.
set -euo pipefail
cd "$(dirname "$0")/.."
arch=${1:-$(go env GOARCH)}
case "$arch" in arm64|amd64) ;; *) echo 'Choose arm64 or amd64'; exit 2 ;; esac
root="dist/macos-$arch"
bundle="$root/PDF Stamp.app"
mkdir -p "$bundle/Contents/MacOS" "$bundle/Contents/Resources" "$root/AppIcon.iconset"
for n in 16 32 128 256 512; do
 sips -z "$n" "$n" packaging/icon.png --out "$root/AppIcon.iconset/icon_${n}x${n}.png" >/dev/null
 sips -z "$((2*n))" "$((2*n))" packaging/icon.png --out "$root/AppIcon.iconset/icon_${n}x${n}@2x.png" >/dev/null
done
iconutil -c icns "$root/AppIcon.iconset" -o "$bundle/Contents/Resources/AppIcon.icns"
cp packaging/Info.plist "$bundle/Contents/"
cp LICENSE THIRD_PARTY.txt "$bundle/Contents/Resources/"
GOOS=darwin GOARCH="$arch" CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o "$bundle/Contents/MacOS/PDFStamp" .
plutil -lint "$bundle/Contents/Info.plist"
codesign --force --sign - "$bundle"
codesign --verify --strict "$bundle"
ditto -c -k --sequesterRsrc --keepParent "$bundle" "dist/PDFStamp-macOS-$arch.zip"
echo "Created dist/PDFStamp-macOS-$arch.zip"
