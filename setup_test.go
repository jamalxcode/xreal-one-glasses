package main

import (
	"fmt"
	"testing"
)

func TestParseLink(t *testing.T) {
	cases := []struct {
		in, cmd string
		toggle  bool
		bad     bool
	}{
		{"xreal-deck://mode/cinema", "mode:cinema", false, false},
		{"xreal-deck://toggle/Cinema", "mode:cinema", true, false},
		{"xreal-deck:mode/second", "mode:second", false, false},
		{"xreal-deck://off", "off", false, false},
		{"xreal-deck://restore/", "off", false, false},
		{"xreal-deck://profile/Laptop%20work", "profile:Laptop work", false, false},
		{"xreal-deck://panel/reading", "panel:reading", false, false},
		{"xreal-deck://panel", "panel", false, false},
		{"xreal-deck://mode/nope", "", false, true},
		{"xreal-deck://profile", "", false, true},
		{"https://example.com/mode/cinema", "", false, true},
		{"xreal-deck://launch-missiles", "", false, true},
	}
	for _, c := range cases {
		cmd, tg, err := parseLink(c.in)
		if (err != nil) != c.bad || cmd != c.cmd || tg != c.toggle {
			t.Errorf("%s: got %q %v %v", c.in, cmd, tg, err)
		}
	}
}

func TestHotkeysUnique(t *testing.T) {
	seen := map[int]bool{}
	for _, h := range hotkeys {
		if seen[h.Code] {
			t.Errorf("key code %#x used twice", h.Code)
		}
		seen[h.Code] = true
		if h.Cmd != "off" {
			if _, _, err := parseLink("xreal-deck://mode/" + h.Cmd[5:]); err != nil {
				t.Errorf("hotkey %s: %v", h.Cmd, err)
			}
		}
	}
	for _, m := range useModes {
		if m.Key != "" && hotkeyFor("mode:"+m.ID) == "" {
			t.Errorf("mode %s shows shortcut %s but none is registered", m.ID, m.Key)
		}
	}
}

// Extended desktop with the glasses above the Mac, as saved before Cinema.
var savedExtended = &Setup{Screens: []ScreenState{
	{Role: "builtin", W: 1512, H: 982, PW: 3024, Hz: 120, X: 0, Y: 0},
	{Role: "glasses", W: 1920, H: 1080, PW: 1920, Hz: 90, X: -204, Y: -1080},
}}

// What Cinema leaves: Mac screen copying the glasses, at the glasses' size.
var cinemaNow = []ScreenState{
	{Role: "builtin", W: 1920, H: 1080, PW: 1920, Hz: 60, Mirror: "glasses", X: 0, Y: 0},
	{Role: "glasses", W: 1920, H: 1080, PW: 1920, Hz: 120, X: 0, Y: 0},
}

func TestRestoreFromCinema(t *testing.T) {
	un, pairs, change := layoutOps(savedExtended, cinemaNow)
	if !change || !un || len(pairs) != 0 {
		t.Fatalf("layout: unmirror=%v pairs=%v change=%v", un, pairs, change)
	}
	// After unmirroring, macOS keeps the cinema sizes.
	after := []ScreenState{
		{Role: "builtin", W: 1920, H: 1080, PW: 1920, Hz: 60, X: 0, Y: 0},
		{Role: "glasses", W: 1920, H: 1080, PW: 1920, Hz: 120, X: 1920, Y: 0},
	}
	if un, _, change := layoutOps(savedExtended, after); change || un {
		t.Fatal("layout already matches but a change was planned")
	}
	ms := modeOps(savedExtended, after)
	if fmt.Sprint(roles(ms)) != "[builtin glasses]" {
		t.Fatalf("modes to restore: %v", roles(ms))
	}
	org := originOps(savedExtended, after)
	if len(org) != 2 || org[1].X != -204 || org[1].Y != -1080 {
		t.Fatalf("origins: %+v", org)
	}
	if originOps(savedExtended, savedExtended.Screens) != nil {
		t.Fatal("origins already match but a move was planned")
	}
}

func TestRestoreToMirror(t *testing.T) {
	saved := &Setup{Screens: cinemaNow}
	ext := savedExtended.Screens
	un, pairs, change := layoutOps(saved, ext)
	if !change || un || fmt.Sprint(pairs) != "[[builtin glasses]]" {
		t.Fatalf("unmirror=%v pairs=%v change=%v", un, pairs, change)
	}
	if originOps(saved, ext) != nil {
		t.Fatal("no arrangement should be set for a mirrored setup")
	}
}

func TestRestoreAfterUnplug(t *testing.T) {
	// Glasses gone: only the Mac's own screen is put back; no mirroring or
	// arrangement is attempted.
	now := []ScreenState{{Role: "builtin", W: 1920, H: 1080, PW: 1920, Hz: 60}}
	if _, _, change := layoutOps(&Setup{Screens: cinemaNow}, now); change {
		t.Fatal("tried to mirror with the glasses unplugged")
	}
	ms := modeOps(savedExtended, now)
	if len(ms) != 1 || ms[0].Role != "builtin" || ms[0].PW != 3024 {
		t.Fatalf("modes: %+v", ms)
	}
	if originOps(savedExtended, now) != nil {
		t.Fatal("arrangement attempted with a screen missing")
	}
}

func TestLockDisplays(t *testing.T) {
	if err := lockDisplays(false); err != nil {
		t.Fatal(err)
	}
	if err := lockDisplays(false); err != errBusy {
		t.Fatalf("second lock: %v, want errBusy", err)
	}
	unlockDisplays()
	if err := lockDisplays(false); err != nil {
		t.Fatal(err)
	}
	unlockDisplays()
}

func roles(ss []ScreenState) []string {
	var r []string
	for _, s := range ss {
		r = append(r, s.Role)
	}
	return r
}
