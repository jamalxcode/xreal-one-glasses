package main

/*
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework Carbon
#include <stdlib.h>
#include "menubar.h"
*/
import "C"

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

// Menu actions, matching the enum in menubar.h.
const (
	mOpen    = 1 + iota
	mProfile // unused: modes and profiles send commands
	mUpdate
	mLogin
	mQuit
)

// Cocoa needs the main thread; keep main() on it.
func init() { runtime.LockOSThread() }

func cstr(s string, f func(*C.char)) {
	c := C.CString(s)
	defer C.free(unsafe.Pointer(c))
	f(c)
}

func menuSetStatus(s string) { cstr(s, func(c *C.char) { C.menubarSetStatus(c) }) }

func menuSetUpdate(label string, install bool) {
	i := 0
	if install {
		i = 1
	}
	cstr(label, func(c *C.char) { C.menubarSetUpdate(c, C.int(i)) })
}

// menuRefreshProfiles rebuilds the "Modes & profiles" submenu: the use-case
// modes, a turn-off item, a separator, then the saved profiles. Each item
// carries its command, so a click acts on the item shown even if the list
// changed while the menu was open. Lines are "command\ttitle\tkey\ttooltip".
func menuRefreshProfiles() {
	clean := strings.NewReplacer("\n", " ", "\t", " ").Replace
	cfgMu.Lock()
	active := cfg.ActiveMode
	var lines []string
	for _, m := range useModes {
		n := m.Name
		tip := m.Blurb
		switch {
		case m.ID == active:
			n = "✓ " + n
			tip = "On. Choose again to turn it off and restore your screens."
		case m.Kind != "apply":
			n += "…"
		}
		lines = append(lines, "mode:"+m.ID+"\t"+n+"\t"+hotkeyFor("mode:"+m.ID)+"\t"+clean(tip))
	}
	if active != "" || cfg.Saved != nil {
		name := "mode"
		if m := modeByID(active); m != nil {
			name = m.Name
		}
		lines = append(lines, "off\tTurn off "+name+" and restore screens\t0\tPuts your screens back as they were before the mode")
	}
	lines = append(lines, "-")
	for _, p := range cfg.Profiles {
		n, tip := clean(p.Name), profileSummary(p)
		if p.Name == cfg.AutoProfile {
			n += "  (on connect)"
			tip += ". Applied automatically when the glasses connect"
		}
		lines = append(lines, "profile:"+clean(p.Name)+"\t"+n+"\t\t"+clean(tip))
	}
	cfgMu.Unlock()
	cstr(strings.Join(lines, "\n"), func(c *C.char) { C.menubarSetProfiles(c) })
}

//export goCommand
func goCommand(c *C.char, toggle C.int) {
	cmd := C.GoString(c)
	go runCommand(cmd, toggle != 0)
}

//export goOpenURL
func goOpenURL(c *C.char) {
	u := C.GoString(c)
	go openLink(u)
}

//export goHotkey
func goHotkey(i C.int) {
	if n := int(i); n >= 0 && n < len(hotkeys) {
		go runCommand(hotkeys[n].Cmd, true)
	}
}

func registerHotkeys() {
	for i, h := range hotkeys {
		C.hotkeyRegister(C.int(i), C.int(h.Code))
	}
}

func menuRefreshUpdate() {
	updMu.Lock()
	info := lastCheck
	updMu.Unlock()
	switch {
	case info != nil && info.Available:
		menuSetUpdate("Install update "+info.Latest+"…", true)
	default:
		menuSetUpdate("Check for updates (v"+version+")", false)
	}
}

func menuRefreshLogin() {
	on, ok := 0, 0
	if appBundlePath() != "" {
		ok = 1
	}
	if _, err := os.Stat(launchAgentPath()); err == nil {
		on = 1
	}
	C.menubarSetLogin(C.int(on), C.int(ok))
}

//export goMenuAction
func goMenuAction(action, index C.int) {
	go handleMenu(int(action), int(index))
}

func handleMenu(action, index int) {
	switch action {
	case mOpen:
		openPanel("")
	case mUpdate:
		if index == 1 {
			if err := beginUpdate(); err != nil {
				notify("Update failed", err.Error())
			}
			return
		}
		menuSetUpdate("Checking…", false)
		info := checkUpdate()
		menuRefreshUpdate()
		switch {
		case info.Error != "":
			notify("Couldn’t check for updates", info.Error)
		case info.Available:
			notify("Update available", "Version "+info.Latest+" is ready. Choose Install update in the menu.")
		default:
			notify("You’re up to date", "XREAL One Deck "+version)
		}
	case mLogin:
		if err := toggleLaunchAtLogin(); err != nil {
			notify("Launch at login", err.Error())
		}
		menuRefreshLogin()
	case mQuit:
		C.menubarQuit()
		time.Sleep(2 * time.Second)
		os.Exit(0)
	}
}

// notify shows a macOS notification.
// notifyFn is how the app shows notifications; tests replace it.
var notifyFn = notify

func notify(title, body string) {
	q := func(s string) string { return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) }
	exec.Command("osascript", "-e", fmt.Sprintf(`display notification "%s" with title "XREAL One Deck" subtitle "%s"`, q(body), q(title))).Run()
}

// appBundlePath returns the .app this binary runs from, or "".
func appBundlePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	exe, _ = filepath.EvalSymlinks(exe)
	if i := strings.Index(exe, ".app/Contents/MacOS/"); i > 0 {
		return exe[:i+4]
	}
	return ""
}

const agentLabel = "com.jamalxcode.xreal-one-deck"

func launchAgentPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", agentLabel+".plist")
}

func toggleLaunchAtLogin() error {
	p := launchAgentPath()
	if _, err := os.Stat(p); err == nil {
		return os.Remove(p)
	}
	app := appBundlePath()
	if app == "" {
		return fmt.Errorf("only available when running from XREAL One Deck.app")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(launchAgentPlist(app)), 0o644)
}

// launchAgentPlist is the LaunchAgent that opens the app at login, without the panel.
func launchAgentPlist(app string) string {
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>Label</key><string>` + agentLabel + `</string>
  <key>ProgramArguments</key><array>
    <string>/usr/bin/open</string><string>-a</string><string>` + esc(app) + `</string>
    <string>--args</string><string>-no-open</string>
  </array>
  <key>RunAtLoad</key><true/>
</dict></plist>
`
}

// menuLoop keeps the status line and update item current.
func menuLoop() {
	menuRefreshProfiles()
	menuRefreshLogin()
	for {
		menuSetStatus(statusLine())
		menuRefreshUpdate()
		time.Sleep(3 * time.Second)
	}
}

func statusLine() string {
	for _, d := range listDisplays(displayVendor) {
		if d.Glasses {
			lay := "extended"
			if d.Mirrored {
				lay = "mirrored"
			}
			return fmt.Sprintf("XREAL One · %d×%d @ %.0f Hz · %s", d.Current.W, d.Current.H, d.Current.Hz, lay)
		}
	}
	if len(hidList()) > 0 {
		return "XREAL One connected (no display)"
	}
	return "Glasses not connected"
}

func runMenubar() {
	registerHotkeys()
	go menuLoop()
	log.Printf("menu bar ready")
	C.menubarRun()
}

// menubarOn is set once the Cocoa app (menu bar icon and panel window) runs.
var menubarOn bool

// openPanel shows the control panel window, at a view such as "reading" if
// given. Without the menu bar (-no-menubar) it falls back to the browser.
func openPanel(view string) {
	u := baseURL + "/"
	if view != "" {
		u += "#" + view
	}
	if !menubarOn {
		exec.Command("open", u).Start()
		return
	}
	cs := C.CString(u)
	defer C.free(unsafe.Pointer(cs))
	C.panelShow(cs)
}

func panelIsOpen() bool { return menubarOn && C.panelVisible() != 0 }
