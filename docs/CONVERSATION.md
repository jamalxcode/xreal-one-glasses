# Build conversation

How this project was made, 16 December 2026, with Claude Code (Claude Opus 5.5).

## 1. Request

> Build an app that that help me control and set my xreal one glasses, give me 20 features that i can use

**What was done:** designed a single-page control deck with 20 tools in four tabs (Connect, Display tests, Comfort, Setup & profiles). The first version used the browser's WebHID API to reach the glasses, plus full-screen canvas test patterns, timers, a screen-size calculator and saved profiles.

Key decision: XREAL hasn't published a control protocol for the One, so features are honest about what they do. Settings that live on the glasses (brightness, dimming, anchor mode) are tracked and saved as profiles rather than faked as remote controls.

## 2. Request

> make it a local go app for macos

**What was done:**

- Checked the Mac: Go 1.27 installed, no Chrome or Edge (so WebHID wasn't an option), and the glasses were plugged in. `ioreg` showed `XREAL One` at USB `0x3318:0x0438`; `system_profiler` showed a display named `One` at 1920×1080 @ 120 Hz, mirrored, with EDID vendor `0x3647`.
- Wrote `native.go` (cgo):
  - **CoreGraphics:** list displays, list modes, change the glasses' resolution/refresh rate, mirror or extend.
  - **IOKit HID manager:** match vendor `0x3318`, register input-report callbacks into a ring buffer, send output/feature reports, read feature reports.
- Wrote `main.go`: embeds the UI, serves it on `127.0.0.1:8737`, exposes `/api/*`, opens the browser. Writes from other origins are refused.
- Switched the UI from WebHID to the local API; feature 5 became native display control and feature 19 a system check.
- Port 8787 was already taken by another app on this Mac, so the default became 8737.
- Tested: the API found the glasses on USB, both HID interfaces (usage pages `0x41` vendor and `0x0C` consumer control), the display, and 33 usable modes (800×600 to 1920×1080 at 60/90/120 Hz). The UI loaded with live data and no console errors. Mode switching and mirror toggling were built but **not** exercised in testing, to avoid changing the live display mid-session.

## 3. Request

> save code and readme and convo and design ideas on https://github.com/jamalxcode/xreal-one-glasses

**What was done:** added README, this log, `docs/DESIGN_IDEAS.md`, `build-app.sh` (makes `XREAL One Deck.app`), and pushed to `main`.

## 4. Request

> build the app and open it, also include an update item that alows the software to be updated when there are new updates

**What was done:** added `updater.go` and feature 21, **Software update**. The app checks GitHub releases on start and every 6 hours, shows an *Update ready* button, and installs with one click: it downloads the universal binary, checks it against the published SHA-256, swaps it in place, keeps a backup, re-signs and restarts on the same port while the page reloads itself. Added a release workflow that builds and publishes on every `v*` tag, a `VERSION` file, and a host-name check on the local API. Published v0.2.0, then built the app and opened it.

## 5. Request

> review the code, how can it be made better and more useful

**What was done:** a review that found eight problems — reopening the app did nothing while it was running; no way to quit; the display-mode Apply sent a list position that macOS can reorder; mirror/extend untested and fragile on Macs without a built-in screen; the input monitor cut reports to 64 bytes; no automatic rollback after a bad update; update checksums come from the same release as the binary; the status poll re-read all USB devices every 3 seconds — plus a list of ways to make it more useful.

## 6. Request

> Build v0.3.0

**What was done:**

- **Menu bar icon** (`menubar.go`, `menubar.m`): status line, Open control panel, Apply profile, Check for updates / Install update, Launch at login, Quit.
- **Profiles that apply settings** (`config.go`): resolution, HiDPI, refresh rate and mirror/extend, saved by the app (not the browser) and shared with the menu bar. Optional profile applied automatically when the glasses connect.
- **Automatic wear tracking:** sessions start and end on plug-in and unplug, survive update restarts, with a 7-day chart. Older hand-logged sessions and browser-saved profiles are imported once.
- **Fixes:** opening the app again brings the panel back instead of silently failing; display modes are applied by size and refresh rate, not by list position; native modes are listed first; USB and macOS version lookups are cached.
- **CI** on every push (gofmt, vet, tests, build) and first unit tests.
- Released v0.3.0 and updated the installed app through its own updater.
- v0.3.1: after an update the app relaunches through macOS instead of replacing itself in place, so the menu bar icon comes back.

## 7. Request

> give me 20 ways to make the glasses useful

**What was done:** answered in the chat with a list of 20 uses for the glasses with this app. The user picked six to build.

## 8. Request

> do 2 3 7 8 11 16

**What was done (v0.4.0):** a **Modes** tab and a *Modes & profiles* menu with six use-case modes: Second monitor, Ultrawide desk, Cinema in bed, In-flight cinema, Console gaming and Low-vision reading. Each card is honest about the split: the Mac part is done in one click (layout, resolution, refresh, screen placement, keeping the Mac awake), and the on-glasses part is a short checklist. Ultrawide only selects a 32:9 resolution the glasses actually offer. Cinema modes keep the Mac awake with a power assertion that is released when the mode is turned off or the glasses are unplugged. In-flight adds a battery panel and a 45-minute break reminder. Console gaming is a guide only. The reading view has large high-contrast text, line spacing, a line guide, read-aloud and a button to open macOS Zoom settings.

**v0.4.1:** tested Second monitor on the real glasses. Switching from mirrored to extended failed with "macOS refused the mirror change (code 1001)": the app asked to stop mirroring once per screen, but the first call already ends mirroring for the whole set, so macOS refused the second. It now asks once and checks the layout afterwards. Verified on the glasses: mirrored → extended, 1920×1080 at 120 Hz, glasses screen centered above the Mac screen.

## Request 9

> the control panel should be an app, not goingto a web browser, other interface feaatures the same. fix it

**What was done (v0.4.2):** the control panel is now a native window (`panel.m`, WebKit) inside the app instead of a browser tab. The page and every feature are the same. While the window is open the app shows in the Dock with standard Edit, View and Window menus (copy, paste, reload, full screen, close); closing it leaves the menu bar icon running. Opening the app again, *Open control panel*, and modes that open a view (Reading, Console guide) all go to that window. File pickers, confirm dialogs and full screen work in the window; links to other sites open in the browser. After an update the window reopens if it was open. Text saved in the browser before (for example the reading view's last text) doesn't carry over, because the window has its own storage; profiles and wear history live in the app and are unaffected.

## Request 10

> the glasses window is unescarily large, make it more compact but preserving all functionality

**What was done (v0.4.3):** the window opens at 940×660 instead of 1180×820 (it can shrink to 480×360 and remembers its size). The big title area and glasses drawing became one slim bar that stays at the top: a small glasses icon whose dot turns green when they're connected, the title, the virtual-screen size label, and an *About* button holding the intro text. Text, buttons, cards and spacing are tighter, so the Modes tab fits three cards across. All tabs, tools and views are unchanged.

## Request 11

> too many whte areas , and i dont want it scrollable
> putting tabs on the top if needed

**What was done (v0.4.4):** the panel never scrolls. Under the main tabs each tab now has a row of tool tabs. If all of a tab's tools fit in the window they are shown together in a tight grid (cards only as tall as their content); otherwise neighbouring tools that fit together share a view, and the tool tabs show which ones are on screen. A tool taller than the window flows into two or three columns across its width. The reading view's text area shrinks to fit and scrolls inside itself, like any reading pane. The layout re-fits when the window is resized. The page is served with `Cache-Control: no-cache` so the window never shows a stale copy after an update.

**v0.4.5:** in the real app window the layout was measured before the tools had loaded their data, so the Connect tab showed every tool at once with a scrollbar. The panel now re-fits whenever a tool or the window changes size. Checked in the app window itself.

## Request 12

> this list is way too long to be useful, shorten it and only include what can be puseful and at max performance

**What was done (v0.4.6):** the Glasses display control list went from 39 modes to 4, each at its highest refresh rate (120 Hz on the One) and labelled: 1920×1080 (native, sharpest), 960×540 HiDPI (large, sharp text), 1600×900 (bigger text) and 1280×720 (biggest text). 4:3 and odd sizes are left out because they don't fill the 16:9 panel. A 32:9 ultrawide mode is added at the top if the glasses offer one, and the current mode stays in the list if it is something else. The profile resolution list uses the same short set.

## Request 13

> theres too much text and space taken up, convery it to images / info style, where workflow is clear and function is clear
> also these screens should not scroll
> too much empty space

**What was done (v0.4.7):** the Modes tab is now six picture tiles that fit on one screen. Each tile has a small drawing of the setup, then its workflow as icon steps: a laptop row for what the Mac does (Extend, 1080p · 120 Hz, Place…), a glasses row for what you do on the glasses (Anchor, Dim max… click a step to tick it), then Start. The full sentences are kept as tooltips on each step. The tool cards in the other tabs got icons in place of numbers, and their descriptions moved into an ⓘ tooltip. Cards now stack in columns like a pinboard, so short cards fill the gaps, and tools are packed into views by fit rather than by order. Result: Modes, Connect, Display tests and Comfort each fit on one screen; Setup & profiles uses two views (profiles on their own). Nothing scrolls.

## Request 14: live test, and pictures instead of text

> Run the live test
> reduce the text dramatically and have images representing the funtions instead , second montir (draw 2 mointors) , ultrawide desk have a very large screen showing what you can expect
> this is still scrollable, again reduce text , inflight cinema , comsoloe gaming etc it needs to be reprresented pictorialy and turned on

**Live test on the glasses (v0.4.8):** Ultrawide desk correctly reports that no 32:9 resolution is offered and leaves the resolution alone. Second monitor works from mirrored with either screen as the source. Cinema had a real problem: it mirrored with the Mac as the source, so the glasses ran at the Mac's 1728×1117 and films were scaled. Mirroring now makes the glasses the source at their native 1920×1080 at 120 Hz, with the Mac copying them; checked on the glasses. Keep-awake turns on and off correctly. Launch at login and the 45-minute break reminder now have automated tests (the LaunchAgent file is valid and escapes the app path; the reminder fires, stops with the mode, and releases keep-awake).

**Modes as pictures (v0.4.8):** each mode tile is now its name, a large drawing and one row of icon steps with Start: two screens for Second monitor (redrawn when you pick above, left or right), a very wide screen showing a timeline, spreadsheet and chart side by side for Ultrawide desk, a film screen over a bed, a screen in an aircraft window with a battery, a game with a controller, and large yellow text with a line guide. Step names and full explanations are tooltips. All six fit on one screen; nothing scrolls.

## Request 15: pictures everywhere, and no empty space (v0.4.9)

> still too much text, and empty spaces, revisit it all and make it more pictorial and better to look at especially with glasses on , give me 10 ideas
> i meant pictorial ideas
> what are you doing about empty spaces, give me 10 ideas
> Build all 10

Every tool is now a picture you tap or drag, on a dark theme (black is see-through on the glasses):
Connect is one drawing of the glasses with a green light for USB, screen and buttons (tinkering tools behind Advanced);
display layout is two pictures, Mirror and Extend, and resolutions are boxes sized like the screen they give;
the refresh meter shows a ball moving at 60, 90 and 120 Hz; display tests are thumbnails of their own pattern;
dim and warm preview on a colour swatch between sun and moon icons; the break timer is a countdown ring;
wear time is a 7-day bar chart; screen size is a person and a screen that grows as you drag it away;
the speaker test is a head with L and R ears; the button map is a drawing of the glasses with a field by each button.
A status strip in the header shows mirror or extend, resolution, refresh rate and battery; software update moved to a
version badge in the header. Saved profiles are one-click chips and the new-profile form folds away. System check is
a row of ticks. When the window is on the glasses, everything gets bigger.

Empty space: tiles sit in an even grid and stretch to fill the window, pictures grow with their tile, and the last tile
in a part-filled row stretches across the rest of it. All tabs fit at 940×632 without scrolling.

## v0.5.0: review fixes

**User:** critique the app so far, how can it be made better

**Claude:** The biggest gap is that the app only changes the Mac side: brightness, dimming, Anchor/Follow and Ultrawide on the glasses stay a manual checklist until the HID protocol is mapped. Then reliability: unplug detection depended on the menu bar's run loop; turning a mode off didn't put the screens back; nothing stopped two screen changes running at once; menu clicks were matched by position. Then safety (the checksum only catches corruption, raw HID send is open to local programs, notifications go through osascript), usefulness (wear time is really connected time; shortcuts, links and auto-cinema; fold one-off tests into Diagnostics; show release notes), tests and distribution.

**User:** Build v0.5.0

**Claude:** Built the reliability fixes plus shortcuts and links:
- Plug and unplug wake the app at once (screen-change and HID add/remove events), and without the menu bar the app now runs the main run loop so macOS keeps the screen list current.
- Modes save your screen setup first; Turn off, ⌃⌥⌘0 or unplugging puts it back.
- One lock for all screen changes; a second request gets "try again in a moment".
- Menu items carry their command instead of a list position.
- Global shortcuts ⌃⌥⌘1–4 and ⌃⌥⌘0, and `xreal-deck://` links. Self-updated copies get the link type added to their Info.plist.
- Tests for link parsing, restore planning and the lock.
