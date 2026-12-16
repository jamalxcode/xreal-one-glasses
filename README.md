# XREAL One Deck

A local macOS app to control, test and look after **XREAL One** AR glasses. It's a small Go program that talks to the glasses natively (IOKit HID for their USB interfaces, CoreGraphics for their display) and serves a control panel on `http://127.0.0.1:8737`.

Nothing leaves your Mac: the server only listens on localhost and refuses cross-origin writes.

## Run it

Needs macOS 13+, Go 1.22+ and the Xcode Command Line Tools (`xcode-select --install`) for cgo.

```bash
go run .
```

The control panel opens in its own app window (a native macOS window with a Dock icon while it is open; closing it keeps the menu bar icon running). Opening the app again, or *Open control panel* in the menu bar, brings the window back. Links to other sites open in your browser. Flags: `-port 8737`, `-no-open` (start without the window), `-no-menubar` (no icon or window; the panel opens in the browser instead).

To get a double-clickable app:

```bash
./build-app.sh
```

This makes `XREAL One Deck.app` (no Dock icon; quit it from Activity Monitor or with `pkill xreal-deck`). Or download `XREAL-One-Deck-macOS.zip` from the [latest release](https://github.com/jamalxcode/xreal-one-glasses/releases/latest).

## Modes

A **Modes** tab (and the menu bar's *Modes & profiles* list) has one-click setups. Each card says what the Mac changes and gives a short checklist of what you set on the glasses with their own buttons, because the app can't change on-glasses settings.

| Mode | The Mac does | You do on the glasses |
|---|---|---|
| Second monitor | Extended desktop, 1920×1080 at 120 Hz (90 if 120 isn't offered), glasses screen placed above, left or right of the Mac screen | Anchor |
| Ultrawide desk | Extended desktop; picks a 32:9 resolution only if the glasses offer one, and says so if they don't | Turn on Ultrawide, then start the mode again |
| Cinema in bed | Mirror, 120 Hz (5 × 24 fps), keeps the Mac awake until the mode is turned off or the glasses are unplugged | Dimming to maximum, Anchor |
| In-flight cinema | As cinema, plus a 45-minute break reminder and a battery panel (charge and time left) | Dimming to maximum, Anchor, lower brightness to save battery |
| Console gaming | Nothing; a guide to connecting a Switch, PlayStation or Xbox (video adapters with power pass-through, usually 60 Hz) | Anchor, brightness and dimming for the room |
| Low-vision reading | Opens a reading view: paste text or open .txt/.md, text up to 160 px, yellow/white on black or black on white, line spacing, a line guide, read aloud, and a button that opens Accessibility › Zoom in System Settings | Brightness up, dimming down |

### Turning a mode off restores your screens

Before a mode changes anything, the app saves your screen setup: mirrored or extended, each screen's resolution and refresh rate, and where the screens sit. **Turn off** (in the panel, the menu, or ⌃⌥⌘0) puts it back. Switching from one mode to another keeps the setup from before the first one. If you unplug the glasses while a mode is on, the mode ends, the Mac can sleep again, and the Mac's own screen goes back to its saved resolution. Applying a profile ends the mode and keeps the profile's settings.

### Shortcuts and links

Global shortcuts work from any app. Press a mode's shortcut again to turn it off:

| Shortcut | Does |
|---|---|
| ⌃⌥⌘1 | Second monitor |
| ⌃⌥⌘2 | Ultrawide desk |
| ⌃⌥⌘3 | Cinema in bed |
| ⌃⌥⌘4 | In-flight cinema |
| ⌃⌥⌘0 | Turn off and restore screens |

`xreal-deck://` links do the same from the Shortcuts app (*Open URLs*), Raycast, a browser or Terminal (`open "xreal-deck://toggle/cinema"`):

| Link | Does |
|---|---|
| `xreal-deck://mode/cinema` | Start a mode: `second`, `ultrawide`, `cinema`, `flight`, `console`, `reading` |
| `xreal-deck://toggle/cinema` | Start it, or turn it off if it's on |
| `xreal-deck://off` | Turn off the running mode and restore your screens |
| `xreal-deck://profile/Laptop%20work` | Apply a saved profile |
| `xreal-deck://panel` | Open the control panel (`panel/modes`, `panel/reading` …) |

All screen changes run one at a time: if one is still running, a second request is refused with a short message instead of interleaving.

## Menu bar

The app lives in the menu bar (glasses icon) and has no Dock icon. The menu shows whether the glasses are connected and their current mode, and has:

- **Open control panel** (opening the app again does the same)
- **Modes & profiles**: the six modes with their shortcuts (a tick on the running one; choosing it again turns it off), *Turn off … and restore screens*, then your saved profiles
- **Check for updates** / **Install update**
- **Launch at login** (adds a LaunchAgent; only when run from the .app)
- **Quit**

Profiles and wear sessions are saved in `~/Library/Application Support/XREAL One Deck/config.json`. Run with `-no-menubar` to skip the icon (e.g. from a terminal); plug and unplug detection still works, but shortcuts and links need the menu bar. Set `XREAL_DECK_CONFIG` to use another settings file (for test copies).

## Updates

The app checks this repo's GitHub releases at start and every 6 hours. When a newer version exists, an **Update ready** button appears in the header and the **Software update** card (Setup tab) offers **Update now**. It downloads the universal binary, verifies its SHA-256 against the release's checksum file, replaces itself (keeping the old binary as `xreal-deck.old`), re-signs the app and restarts on the same port; the page reloads by itself.

To ship an update: bump `VERSION`, commit, then tag and push:

```bash
git tag v$(cat VERSION) && git push origin v$(cat VERSION)
```

`.github/workflows/release.yml` builds the arm64 + Intel binary, the zipped app and the checksum, and publishes the release.

## Features

| # | Feature | What it does | How |
|---|---|---|---|
| 1 | USB connection | Auto-detects the glasses (vendor `0x3318`, One = product `0x0438`), shows USB speed | IORegistry (`ioreg`) |
| 2 | Device info | Lists the HID interfaces with usage page and report sizes | IOKit HID |
| 3 | Live input monitor | Streams input reports from the glasses (buttons, sensors) with a rate counter | IOKit HID callbacks |
| 4 | Raw report console | Send output/feature reports in hex, read feature reports | `IOHIDDeviceSetReport` / `GetReport` |
| 5 | Glasses display control | Change the glasses' resolution and refresh rate (60/90/120 Hz), switch mirror ↔ extended | CoreGraphics display config |
| 6 | Panel test patterns | Solid colours for dead/stuck pixels, colour bars, banding gradients | Full-screen canvas |
| 7 | Sharpness & edge chart | Grid with focus targets in the centre and corners, for nose-pad fit | Canvas |
| 8 | Text legibility | 10–40 px text lines, light and dark | Canvas |
| 9 | 3D side-by-side test | L/R image with a box that should float in front in 3D (3840×1080) mode | Canvas |
| 10 | Refresh rate meter | Measures the real frame rate of the screen the window is on | `requestAnimationFrame` |
| 11 | Motion clarity | Moving target at three speeds to judge blur | Canvas |
| 12 | Soft dimmer & warm filter | Extra dimming and warmth on top of the glasses' own brightness | CSS overlay |
| 13 | Eye break timer | 20-20-20 reminder (20/30/45/60 min) with a chime | Web Audio |
| 14 | Wear time log | Tracked automatically on plug-in/unplug: today, last 7 days, recent sessions | App config |
| 15 | Pixel refresher | Slow full-screen colour cycle for the micro-OLED | Canvas |
| 16 | Virtual screen size | Apparent screen size at a distance from the 50° diagonal FOV | Math |
| 17 | Setting profiles | One click applies resolution, refresh and mirror/extend; can apply automatically when the glasses connect; also in the menu bar | App config + CoreGraphics |
| 18 | Speaker test | Left / right / both tones and a 80 Hz–12 kHz sweep | Web Audio |
| 19 | System check | USB, display, HID access, refresh rate, macOS and build info | `/api/status` |
| 20 | Button map & notes | Your own notes on what each button does on your firmware | localStorage |
| 21 | Software update | Checks GitHub releases, verified one-click update and restart | `/api/update` |

## What it can and can't control

- **Can, from the Mac:** the glasses' display mode as macOS sees it (resolution, refresh rate, mirroring), and raw HID reports.
- **Can't (yet):** on-glasses settings such as brightness, electrochromic dimming, 3DoF anchor/follow and 3D mode. XREAL hasn't published the One's control protocol, so those stay on the glasses' buttons. The raw console and input monitor are there to help map it; see [docs/DESIGN_IDEAS.md](docs/DESIGN_IDEAS.md).

## API

| Method | Path | Body / query |
|---|---|---|
| GET | `/api/status` | – |
| GET | `/api/modes` | `?id=<displayID>` |
| POST | `/api/mode` | `{"ID":2,"W":1920,"H":1080,"PW":1920,"Hz":90}` |
| GET / POST | `/api/profiles` | `{"profiles":[…],"auto":"Laptop work"}` |
| POST | `/api/profiles/apply` | `{"Name":"Laptop work"}` |
| GET | `/api/usemodes` | – |
| POST | `/api/usemodes/start` | `{"ID":"second","Place":"above"}` |
| POST | `/api/usemodes/off` | – (restores the saved screen setup; returns `notes` for anything it couldn't restore) |
| GET | `/api/battery` | – |
| POST | `/api/open-zoom-settings` | – |
| GET | `/api/wear` | – |
| POST | `/api/wear/import` | `{"Sessions":[[startMs,secs],…]}` |
| POST | `/api/mirror` | `{"Mirror":true}` |
| GET | `/api/hid/reports` | `?since=<seq>` |
| POST | `/api/hid/send` | `{"Iface":1,"ID":0,"Hex":"aa 01","Feature":false}` |
| GET | `/api/hid/feature` | `?iface=1&id=0` |
| GET | `/api/update` | `?refresh=1` to re-check |
| POST | `/api/update` | – (installs and restarts) |

## Layout

```
main.go        HTTP server, USB detection, API routes
native.go      cgo: CoreGraphics display control + IOKit HID manager
menubar.go/.m  menu bar icon (Cocoa) and launch at login
config.go      profiles, auto-apply on connect, wear tracking
modes.go       use-case modes and battery status
setup.go       screen snapshot and restore, one-at-a-time screen-change lock
commands.go    commands shared by the menu, global shortcuts and xreal-deck:// links
events.go/.c   plug and unplug events (screen changes, HID add/remove)
power.go       cgo: keep-awake assertion and display placement
*_test.go      unit tests
updater.go     GitHub-release self-updater
VERSION        current version
web/index.html the control panel (embedded into the binary)
build-app.sh   builds XREAL One Deck.app
docs/          conversation log and design ideas
```

Not affiliated with XREAL. Use the raw HID console at your own risk.
