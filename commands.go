package main

// Commands shared by the menu bar, global shortcuts and xreal-deck:// links.
//
//	xreal-deck://mode/cinema     start a mode (second, ultrawide, cinema, flight, console, reading)
//	xreal-deck://toggle/cinema   start it, or turn it off if it's on
//	xreal-deck://off             turn off the running mode and restore the screens
//	xreal-deck://profile/Gaming  apply a saved profile
//	xreal-deck://panel           open the control panel (also panel/modes, panel/reading …)

import (
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync/atomic"
)

// gotLink is set when the app was started by a link, so it doesn't also
// open the control panel window.
var gotLink atomic.Bool

// hotkeys are the global shortcuts (Control-Option-Command plus a number).
// Each toggles its command. Key codes are macOS virtual key codes.
var hotkeys = []struct {
	Code int
	Key  string
	Cmd  string
}{
	{0x12, "1", "mode:second"},
	{0x13, "2", "mode:ultrawide"},
	{0x14, "3", "mode:cinema"},
	{0x15, "4", "mode:flight"},
	{0x1D, "0", "off"},
}

func hotkeyFor(cmd string) string {
	for _, h := range hotkeys {
		if h.Cmd == cmd {
			return h.Key
		}
	}
	return ""
}

// parseLink turns a xreal-deck:// link into a command.
func parseLink(raw string) (cmd string, toggle bool, err error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "xreal-deck" {
		return "", false, fmt.Errorf("not a xreal-deck:// link")
	}
	// xreal-deck://mode/cinema has host "mode"; xreal-deck:mode/cinema has an opaque part.
	parts := strings.Split(strings.Trim(u.Host+u.Path+u.Opaque, "/"), "/")
	what := strings.ToLower(parts[0])
	arg := ""
	if len(parts) > 1 {
		arg = strings.Join(parts[1:], "/")
	}
	switch what {
	case "off", "restore":
		return "off", false, nil
	case "panel", "open":
		if arg != "" {
			return "panel:" + strings.ToLower(arg), false, nil
		}
		return "panel", false, nil
	case "mode", "toggle":
		if modeByID(strings.ToLower(arg)) == nil {
			return "", false, fmt.Errorf("no mode called %q", arg)
		}
		return "mode:" + strings.ToLower(arg), what == "toggle", nil
	case "profile":
		if arg == "" {
			return "", false, fmt.Errorf("the link doesn't name a profile")
		}
		return "profile:" + arg, false, nil
	}
	return "", false, fmt.Errorf("unknown link %q", raw)
}

// openLink carries out a xreal-deck:// link.
func openLink(raw string) {
	gotLink.Store(true)
	log.Printf("link %s", raw)
	cmd, toggle, err := parseLink(raw)
	if err != nil {
		notifyFn("Couldn’t open link", err.Error())
		return
	}
	runCommand(cmd, toggle)
}

// runCommand carries out a command and reports the result as a notification.
func runCommand(cmd string, toggle bool) {
	switch {
	case cmd == "panel":
		openPanel("")
	case strings.HasPrefix(cmd, "panel:"):
		openPanel(strings.TrimPrefix(cmd, "panel:"))
	case cmd == "off":
		m := modeByID(activeMode())
		had := m != nil || savedSetup() != nil
		notes, err := turnOff()
		switch {
		case err != nil:
			notifyFn("Couldn’t turn off", err.Error())
		case !had:
			notifyFn("No mode is on", "Nothing to turn off.")
		default:
			name := "Mode"
			if m != nil {
				name = m.Name
			}
			body := "Your screens are back as they were."
			if len(notes) > 0 {
				body = strings.Join(notes, " ")
			}
			notifyFn(name+" off", body)
		}
	case strings.HasPrefix(cmd, "mode:"):
		id := strings.TrimPrefix(cmd, "mode:")
		m := modeByID(id)
		if m == nil {
			return
		}
		if toggle && m.Kind == "apply" && activeMode() == id {
			runCommand("off", false)
			return
		}
		res, err := startMode(id, "")
		switch {
		case err != nil:
			notifyFn("Couldn’t start "+m.Name, err.Error())
		case res.Open != "":
			openPanel(res.Open)
		default:
			body := strings.Join(res.Done, " · ")
			if len(res.Notes) > 0 {
				body += ". " + strings.Join(res.Notes, " ")
			}
			if len(m.Checklist) > 0 {
				body += ". On the glasses: " + strings.Join(m.Checklist, "; ")
			}
			notifyFn(m.Name+" on", body)
		}
	case strings.HasPrefix(cmd, "profile:"):
		name := strings.TrimPrefix(cmd, "profile:")
		cfgMu.Lock()
		var p *Profile
		for _, x := range cfg.Profiles {
			if strings.EqualFold(x.Name, name) {
				xx := x
				p = &xx
			}
		}
		cfgMu.Unlock()
		if p == nil {
			notifyFn("No such profile", "There's no profile called “"+name+"”.")
			return
		}
		if err := applyProfileNow(*p); err != nil {
			notifyFn("Couldn’t apply “"+p.Name+"”", err.Error())
		} else {
			notifyFn("Applied “"+p.Name+"”", profileSummary(*p))
		}
	}
}
