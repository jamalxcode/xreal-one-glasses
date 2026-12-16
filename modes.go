package main

// Use-case modes: ready-made setups that change what the Mac can change and
// list the steps that must be done on the glasses themselves.

import (
	"fmt"
	"log"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type UseMode struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Blurb     string   `json:"blurb"`
	Mac       []string `json:"mac"`       // what the app changes on the Mac
	Checklist []string `json:"checklist"` // what you do on the glasses
	Guide     []string `json:"guide,omitempty"`
	Kind      string   `json:"kind"`          // "apply", "guide" or "reader"
	Ongoing   bool     `json:"ongoing"`       // keeps the Mac awake while on
	Key       string   `json:"key,omitempty"` // global shortcut, e.g. "⌃⌥⌘3"
}

var useModes = []UseMode{
	{
		ID: "second", Name: "Second monitor", Kind: "apply", Key: "⌃⌥⌘1",
		Blurb: "Use the glasses as an extra screen next to your Mac's.",
		Mac: []string{
			"Extended desktop (not mirrored)",
			"1920×1080 at 120 Hz, or 90 Hz if 120 isn't offered",
			"Glasses screen placed above, left or right of the Mac screen",
		},
		Checklist: []string{"Set the glasses to Anchor so the screen stays in place when you turn your head"},
	},
	{
		ID: "ultrawide", Name: "Ultrawide desk", Kind: "apply", Key: "⌃⌥⌘2",
		Blurb: "One very wide screen for timelines, spreadsheets and side-by-side windows.",
		Mac: []string{
			"Extended desktop (not mirrored)",
			"Picks a 32:9 resolution, but only if the glasses offer one to the Mac",
		},
		Checklist: []string{
			"Turn on Ultrawide in the glasses' menu",
			"Then start this mode again so the Mac can pick the wide resolution",
		},
	},
	{
		ID: "cinema", Name: "Cinema in bed", Kind: "apply", Ongoing: true, Key: "⌃⌥⌘3",
		Blurb: "A big, dark, steady screen for films while lying down.",
		Mac: []string{
			"Mirror the Mac screen, with the glasses as the main screen",
			"1920×1080 at 120 Hz: full resolution, and an even multiple of 24 fps film so motion doesn't judder",
			"Keeps the Mac awake until you turn the mode off or unplug the glasses",
		},
		Checklist: []string{
			"Set dimming to maximum (darkest lenses)",
			"Set the glasses to Anchor so the screen doesn't move with your head",
		},
	},
	{
		ID: "flight", Name: "In-flight cinema", Kind: "apply", Ongoing: true, Key: "⌃⌥⌘4",
		Blurb: "Cinema mode for planes and trains, with a battery check and stretch reminders.",
		Mac: []string{
			"Everything in Cinema in bed",
			"A reminder every 45 minutes to stretch and rest your eyes",
		},
		Checklist: []string{
			"Set dimming to maximum (darkest lenses)",
			"Set the glasses to Anchor",
			"Lower the glasses' brightness: they run on the Mac's battery, so dimmer lasts longer",
		},
	},
	{
		ID: "console", Name: "Console gaming", Kind: "guide",
		Blurb: "Play a Switch, PlayStation or Xbox on the big screen. Nothing to change on the Mac.",
		Guide: []string{
			"Switch: connect the glasses to the Switch dock's video output, or use a USB‑C video adapter that also passes power through, so the Switch is powered while it outputs video.",
			"PlayStation or Xbox: these output HDMI, so you need an HDMI to USB‑C adapter that supports DisplayPort Alt Mode and has its own power input. The glasses can't take HDMI directly.",
			"Consoles usually output 60 Hz, so expect 60 Hz on the glasses even if they can do more.",
			"Check an adapter's description for “DisplayPort Alt Mode” and power pass-through before buying; this app doesn't verify specific adapters.",
		},
		Checklist: []string{
			"Set the glasses to Anchor",
			"Pick a comfortable brightness and dimming for the room",
		},
	},
	{
		ID: "reading", Name: "Low-vision reading", Kind: "reader",
		Blurb: "Very large, high-contrast text with a line guide and read-aloud.",
		Mac: []string{
			"Opens the reading view in the control panel",
			"Text size, contrast, spacing and voice are set there; nothing changes system-wide",
		},
		Checklist: []string{"Raise the glasses' brightness and lower dimming for the most contrast"},
	},
}

func modeByID(id string) *UseMode {
	for i := range useModes {
		if useModes[i].ID == id {
			return &useModes[i]
		}
	}
	return nil
}

var (
	modeMu      sync.Mutex
	breakCancel chan struct{}
)

// stopOngoing ends the side effects of cinema/flight modes.
func stopOngoing() {
	modeMu.Lock()
	defer modeMu.Unlock()
	keepAwake(false)
	if breakCancel != nil {
		close(breakCancel)
		breakCancel = nil
	}
}

// breakEvery is how often In-flight cinema reminds you to take a break.
var breakEvery = 45 * time.Minute

func startOngoing(id string) error {
	modeMu.Lock()
	defer modeMu.Unlock()
	if err := keepAwake(true); err != nil {
		return err
	}
	if id == "flight" && breakCancel == nil {
		ch := make(chan struct{})
		breakCancel = ch
		go func() {
			t := time.NewTicker(breakEvery)
			defer t.Stop()
			for {
				select {
				case <-ch:
					return
				case <-t.C:
					notifyFn("Time for a break", "Stand up, stretch and look at something far away for 20 seconds.")
				}
			}
		}()
	}
	return nil
}

// setActiveMode records the running mode and refreshes the menu.
func setActiveMode(id string) {
	cfgMu.Lock()
	cfg.ActiveMode = id
	saveConfigLocked()
	cfgMu.Unlock()
	go menuRefreshProfiles()
}

func activeMode() string {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return cfg.ActiveMode
}

// resumeMode re-creates a running mode's side effects after a restart. If the
// glasses were unplugged while the app wasn't running, it restores the screens.
func resumeMode() {
	id := activeMode()
	m := modeByID(id)
	if m == nil && savedSetup() == nil {
		return
	}
	if glassesConnected() {
		if m != nil && m.Ongoing {
			startOngoing(id)
		}
		return
	}
	onUnplug()
}

// setNativeMode selects w×h (non-HiDPI) at the first refresh rate offered.
func setNativeMode(g *Display, w, h int, rates []float64) (float64, error) {
	no := false
	for _, hz := range rates {
		if idx, err := findMode(g.ID, g.Current, w, h, 0, &no, hz); err == nil {
			return hz, setDisplayMode(g.ID, idx)
		}
	}
	return 0, fmt.Errorf("the glasses don't offer %d×%d at %v Hz", w, h, rates)
}

func ensureLayout(mirror bool) (*Display, error) {
	g := glassesDisplay()
	if g == nil {
		return nil, fmt.Errorf("glasses display not found: plug the glasses in first")
	}
	// Mirrored the right way round means the glasses are the source.
	if g.Mirrored == mirror && (!mirror || g.MirrorOf == 0) {
		return g, nil
	}
	if err := setLayout(mirror); err != nil {
		return nil, err
	}
	time.Sleep(1500 * time.Millisecond)
	if g = glassesDisplay(); g == nil {
		return nil, fmt.Errorf("glasses display went away")
	}
	return g, nil
}

// placeGlasses puts the glasses screen above, left or right of the reference
// screen (the built-in one, or the first other screen).
func placeGlasses(place string) error {
	disp := listDisplays(displayVendor)
	var g, ref *Display
	for i := range disp {
		d := &disp[i]
		if d.Glasses {
			g = d
		} else if ref == nil || d.Builtin {
			ref = d
		}
	}
	if g == nil || ref == nil {
		return fmt.Errorf("need the glasses and one other screen")
	}
	gb, rb := boundsOf(g.ID), boundsOf(ref.ID)
	var x, y float64
	switch place {
	case "left":
		x, y = rb.X-gb.W, rb.Y+(rb.H-gb.H)/2
	case "right":
		x, y = rb.X+rb.W, rb.Y+(rb.H-gb.H)/2
	default: // above
		x, y = rb.X+(rb.W-gb.W)/2, rb.Y-gb.H
	}
	// The main screen always sits at 0,0, so if the glasses are the main
	// screen, move the other screen to the mirror-image spot instead.
	if g.Main {
		return setDisplayOrigin(ref.ID, int(math.Round(rb.X-(x-gb.X))), int(math.Round(rb.Y-(y-gb.Y))))
	}
	return setDisplayOrigin(g.ID, int(math.Round(x)), int(math.Round(y)))
}

type ModeResult struct {
	OK    bool     `json:"ok"`
	Done  []string `json:"done"`
	Notes []string `json:"notes"`
	Open  string   `json:"open,omitempty"` // a panel view to show, e.g. "reading"
}

// startMode applies a use-case mode. place is for "second" (above/left/right).
func startMode(id, place string) (ModeResult, error) {
	m := modeByID(id)
	if m == nil {
		return ModeResult{}, fmt.Errorf("unknown mode %q", id)
	}
	res := ModeResult{OK: true}
	switch m.Kind {
	case "guide", "reader":
		res.Open = id
		return res, nil
	}
	if err := lockDisplays(false); err != nil {
		return res, err
	}
	defer unlockDisplays()
	if glassesDisplay() == nil {
		return res, fmt.Errorf("glasses display not found: plug the glasses in first")
	}
	stopOngoing() // switching modes ends the previous one's side effects
	fresh := snapshotIfNone()
	res, err := runMode(m, place, res)
	if err != nil {
		if len(res.Done) > 0 {
			setActiveMode(id) // something changed: Turn off restores it
		} else if fresh {
			setSavedSetup(nil)
		}
		return res, err
	}
	setActiveMode(id)
	log.Printf("mode %s: %v %v", id, res.Done, res.Notes)
	return res, nil
}

// runMode makes a mode's screen changes. The caller holds the lock.
func runMode(m *UseMode, place string, res ModeResult) (ModeResult, error) {
	id := m.ID

	switch id {
	case "second":
		if place == "" {
			cfgMu.Lock()
			place = cfg.SecondPlace
			cfgMu.Unlock()
		}
		if place != "left" && place != "right" {
			place = "above"
		}
		cfgMu.Lock()
		cfg.SecondPlace = place
		cfgMu.Unlock()
		g, err := ensureLayout(false)
		if err != nil {
			return res, err
		}
		res.Done = append(res.Done, "Extended desktop")
		hz, err := setNativeMode(g, 1920, 1080, []float64{120, 90})
		if err != nil {
			return res, err
		}
		res.Done = append(res.Done, fmt.Sprintf("1920×1080 at %.0f Hz", hz))
		time.Sleep(1 * time.Second)
		if err := placeGlasses(place); err != nil {
			res.Notes = append(res.Notes, "Couldn't place the screen: "+err.Error())
		} else {
			res.Done = append(res.Done, "Glasses screen "+map[string]string{"above": "above", "left": "left of", "right": "right of"}[place]+" the Mac screen")
		}

	case "ultrawide":
		g, err := ensureLayout(false)
		if err != nil {
			return res, err
		}
		res.Done = append(res.Done, "Extended desktop")
		best := Mode{}
		for _, md := range displayModes(g.ID) {
			if !md.Usable || md.H == 0 || float64(md.W)/float64(md.H) < 3.4 {
				continue
			}
			if md.W > best.W || (md.W == best.W && md.Hz > best.Hz) {
				best = md
			}
		}
		if best.W == 0 {
			res.Notes = append(res.Notes, "No 32:9 resolution is offered by the glasses right now. Turn on Ultrawide in the glasses' menu, then start this mode again.")
		} else if err := setDisplayMode(g.ID, best.Index); err != nil {
			return res, err
		} else {
			res.Done = append(res.Done, fmt.Sprintf("%d×%d at %.0f Hz", best.W, best.H, best.Hz))
		}

	case "cinema", "flight":
		g, err := ensureLayout(true)
		if err != nil {
			return res, err
		}
		res.Done = append(res.Done, "Mirroring, with the glasses as the main screen")
		if g.Current.W == 1920 && g.Current.H == 1080 && g.Current.PW == 1920 && math.Round(g.Current.Hz) == 120 {
			res.Done = append(res.Done, "1920×1080 at 120 Hz")
		} else if hz, err := setNativeMode(g, 1920, 1080, []float64{120, 90, 60}); err == nil {
			res.Done = append(res.Done, "1920×1080 at "+strconv.Itoa(int(hz))+" Hz")
		} else {
			res.Notes = append(res.Notes, "Couldn't set 1920×1080: "+err.Error()+"; kept "+strconv.Itoa(int(math.Round(g.Current.Hz)))+" Hz")
		}
		if err := startOngoing(id); err != nil {
			res.Notes = append(res.Notes, err.Error())
		} else {
			res.Done = append(res.Done, "Mac kept awake")
			if id == "flight" {
				res.Done = append(res.Done, "Break reminder every 45 minutes")
			}
		}
	}
	saveIfChanged()
	return res, nil
}

func saveIfChanged() {
	cfgMu.Lock()
	saveConfigLocked()
	cfgMu.Unlock()
}

// ---------- battery ----------

type Battery struct {
	Present   bool   `json:"present"`
	Percent   int    `json:"percent"`
	State     string `json:"state"`     // charging, discharging, charged, …
	Remaining string `json:"remaining"` // "3:42" or ""
	Source    string `json:"source"`    // "AC Power" or "Battery Power"
}

var (
	reBattPct  = regexp.MustCompile(`(\d+)%;\s*([^;]+);\s*([^\s;]+)?`)
	reBattFrom = regexp.MustCompile(`Now drawing from '([^']+)'`)
)

func parsePmset(out string) Battery {
	var b Battery
	if m := reBattFrom.FindStringSubmatch(out); m != nil {
		b.Source = m[1]
	}
	if m := reBattPct.FindStringSubmatch(out); m != nil {
		b.Present = true
		b.Percent, _ = strconv.Atoi(m[1])
		b.State = strings.TrimSpace(m[2])
		if len(m) > 3 && strings.Contains(m[3], ":") && m[3] != "0:00" {
			b.Remaining = m[3]
		}
	}
	return b
}

func battery() Battery {
	out, err := exec.Command("pmset", "-g", "batt").Output()
	if err != nil {
		return Battery{}
	}
	return parsePmset(string(out))
}
