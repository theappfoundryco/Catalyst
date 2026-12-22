#!/bin/sh
# Builds Catalyst Kit.app, the desktop Kit, into .cache/desk. macOS 13 or later, with Xcode's command line tools.
# Pass --install to copy it into ~/Applications and open it.
set -eu
cd "$(dirname "$0")/.."
APP=".cache/desk/Catalyst Kit.app"
rm -rf "$APP" .cache/desk/AppIcon.iconset
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
go run ./desk/gen .cache/desk/AppIcon.iconset
iconutil -c icns -o "$APP/Contents/Resources/AppIcon.icns" .cache/desk/AppIcon.iconset
VERSION=$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')
VERSION=${VERSION:-0.0.0}
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleIdentifier</key><string>co.theappfoundry.catalyst.kit</string>
  <key>CFBundleName</key><string>Catalyst Kit</string>
  <key>CFBundleExecutable</key><string>Catalyst Kit</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>LSUIElement</key><true/>
  <key>CatalystWinterScene</key><true/>
  <key>NSAppleEventsUsageDescription</key><string>Kit brings the window Catalyst is already open in to the front, instead of opening another.</string>
  <key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
for arch in arm64 x86_64; do
  swiftc -O -target "$arch-apple-macos13.0" -o ".cache/desk/kit-$arch" desk/main.swift desk/Art.swift desk/Scene.swift
done
lipo -create -output "$APP/Contents/MacOS/Catalyst Kit" .cache/desk/kit-arm64 .cache/desk/kit-x86_64
codesign --force --sign - "$APP" >/dev/null
echo "Built $APP"
if [ "${1:-}" = "--install" ]; then
  mkdir -p "$HOME/Applications"
  pkill -x "Catalyst Kit" 2>/dev/null || true
  rm -rf "$HOME/Applications/Catalyst Kit.app"
  cp -R "$APP" "$HOME/Applications/"
  open "$HOME/Applications/Catalyst Kit.app"
  echo "Installed in ~/Applications and opened"
fi
