#!/bin/bash
# Builds "XREAL One Deck.app" (double-click to start; it opens the control panel in its own window).
# The version comes from the VERSION file. The app updates itself from GitHub releases.
set -euo pipefail
cd "$(dirname "$0")"
APP="XREAL One Deck.app"
V="$(cat VERSION)"
BIN="${BIN:-xreal-deck}"
if [ -z "${SKIP_BUILD:-}" ]; then
  go build -trimpath -ldflags "-s -w -X main.version=$V" -o "$BIN" .
fi
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS"
cp "$BIN" "$APP/Contents/MacOS/xreal-deck"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>XREAL One Deck</string>
  <key>CFBundleIdentifier</key><string>com.jamalxcode.xreal-one-deck</string>
  <key>CFBundleExecutable</key><string>xreal-deck</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$V</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>LSUIElement</key><true/>
  <key>CFBundleURLTypes</key><array><dict>
    <key>CFBundleURLName</key><string>com.jamalxcode.xreal-one-deck</string>
    <key>CFBundleURLSchemes</key><array><string>xreal-deck</string></array>
  </dict></array>
</dict></plist>
PLIST
codesign --force --deep -s - "$APP" >/dev/null 2>&1 || true
echo "Built $APP v$V"
