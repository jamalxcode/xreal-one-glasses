# Design ideas

## Look

- **Instrument panel, not a dashboard.** Near-black header (`#0d0f12`) like the glasses' frame, one sharp accent (signal red `#ff3b2f`), white/graphite panels below. Follows the system light/dark setting.
- **One picture:** an SVG of the glasses casting a light cone onto a virtual screen. The screen label updates live from the size calculator (“≈ 147 in at 4 m”), and the bridge dot turns green when the glasses are connected.
- Numbered red pills mark the 20 features so you can find "feature 13" fast.
- System font only, so it works offline.

## Principles

1. **Honest controls.** Only show a control as live when the app really changes something. On-glasses settings become saved profiles until the protocol is known.
2. **Local first.** Native code, localhost only, nothing sent anywhere, settings in the browser's local storage.
3. **Test on the glasses.** Every test is full screen, steps with ← →, closes with Esc or a click.

## Next ideas

### Real on-glasses control
- **Map the HID protocol.** Use the input monitor while pressing each button and changing each menu setting to capture reports on the vendor interface (usage page `0x41`). Build a table of report → setting, then add real controls for brightness, dimming and display mode.
- **IMU / head tracking.** Community drivers report that the One streams sensor data over a USB network interface rather than HID; worth confirming on this firmware. A Go reader for that stream would enable a live head-pose view, a recenter button and a drift test.
- **Firmware version readout** from a feature report once found.

### Mac integration
- **Menu bar item** (via `systray`) with quick mode presets: "Movie 60 Hz mirrored", "Work 1080p 90 Hz extended", "Game 120 Hz".
- **Auto-profile on connect:** when the glasses appear, apply the last used display mode automatically.
- ~~**Global hotkeys**~~ done in 0.5.0 (⌃⌥⌘1–4 for modes, ⌃⌥⌘0 to restore), plus `xreal-deck://` links for Shortcuts and Raycast.
- **Auto-Cinema** when a video app goes full screen on the glasses.
- **Move a window to the glasses** with the Accessibility API, so tests open on the right screen in extended mode.
- **Auto-dim the Mac's screen** while the glasses are worn to save battery.

### Comfort and health
- Break timer as macOS notifications, even when the deck's tab is closed.
- Weekly wear-time chart and a daily limit warning.
- IPD and nose-pad fit wizard using the sharpness chart, with saved results.

### Content
- Ultrawide (32:9) and 3D SBS video player with per-file settings.
- Virtual screen planner: pick a room size and see which screen sizes fit.

### Packaging
- Signed and notarised `.app` with an icon, launch at login, auto-update from GitHub releases.
- Universal binary (arm64 + x86_64).
