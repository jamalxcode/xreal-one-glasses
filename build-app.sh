#!/bin/bash
# Builds "XREAL One Deck.app" (double-click to start; it opens the deck in your browser).
set -euo pipefail
cd "$(dirname "$0")"
APP="XREAL One Deck.app"
go build -trimpath -ldflags "-s -w" -o xreal-deck .
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS"
cp xreal-deck "$APP/Contents/MacOS/xreal-deck"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>XREAL One Deck</string>
  <key>CFBundleIdentifier</key><string>com.jamalxcode.xreal-one-deck</string>
  <key>CFBundleExecutable</key><string>xreal-deck</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>0.1.0</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>LSUIElement</key><true/>
</dict></plist>
PLIST
codesign --force --deep -s - "$APP" 2>/dev/null || true
echo "Built $APP"
