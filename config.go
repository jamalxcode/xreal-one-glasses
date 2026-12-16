package main

// Saved state: profiles, the on-connect profile and wear sessions, kept in
// ~/Library/Application Support/XREAL One Deck/config.json.

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Profile struct {
	Name   string `json:"n"`
	Mode   string `json:"m"`   // on-glasses screen mode (note only)
	Hz     string `json:"hz"`  // refresh rate, e.g. "90 Hz" (applied)
	Bright int    `json:"b"`   // on-glasses brightness (note only)
	Dim    int    `json:"d"`   // on-glasses dimming (note only)
	W      int    `json:"w"`   // resolution to apply; 0 keeps the current one
	H      int    `json:"h"`   //
	HiDPI  bool   `json:"hi"`  // scaled (HiDPI) variant of W×H
	Layout string `json:"lay"` // "", "mirror" or "extend"
}

type Session struct {
	Start int64 `json:"start"` // unix ms
	Secs  int64 `json:"secs"`
}

type Config struct {
	Profiles    []Profile `json:"profiles"`
	AutoProfile string    `json:"autoProfile"`
	Sessions    []Session `json:"sessions"`
	ActiveStart int64     `json:"activeStart,omitempty"` // unix ms of the open session
	LastSeen    int64     `json:"lastSeen,omitempty"`    // unix ms the glasses were last seen
	Imported    bool      `json:"imported,omitempty"`    // browser data already migrated
	ActiveMode  string    `json:"activeMode,omitempty"`  // running use-case mode
	SecondPlace string    `json:"secondPlace,omitempty"` // above, left or right
}

var (
	cfgMu sync.Mutex
	cfg   = Config{Profiles: []Profile{
		{Name: "Flight movie", Mode: "Anchor", Hz: "60 Hz", Bright: 5, Dim: 3, Layout: "mirror"},
		{Name: "Laptop work", Mode: "Anchor", Hz: "90 Hz", Bright: 7, Dim: 2, W: 1920, H: 1080, Layout: "extend"},
		{Name: "Gaming", Mode: "Follow", Hz: "120 Hz", Bright: 8, Dim: 3, W: 1920, H: 1080},
	}}
)

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "XREAL One Deck", "config.json")
}

func loadConfig() {
	b, err := os.ReadFile(configPath())
	if err != nil {
		return // first run: keep the sample profiles
	}
	cfgMu.Lock()
	defer cfgMu.Unlock()
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		log.Printf("config unreadable, starting fresh: %v", err)
		return
	}
	cfg = c
}

// saveConfigLocked writes the config; the caller holds cfgMu.
func saveConfigLocked() {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		log.Printf("save config: %v", err)
		return
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		os.Rename(tmp, p)
	}
}

func parseHz(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "Hz")))
	return n
}

func profileSummary(p Profile) string {
	var parts []string
	if p.W > 0 {
		s := fmt.Sprintf("%d×%d", p.W, p.H)
		if p.HiDPI {
			s += " HiDPI"
		}
		parts = append(parts, s)
	}
	if hz := parseHz(p.Hz); hz > 0 {
		parts = append(parts, fmt.Sprintf("%d Hz", hz))
	}
	switch p.Layout {
	case "mirror":
		parts = append(parts, "mirrored")
	case "extend":
		parts = append(parts, "extended")
	}
	if len(parts) == 0 {
		return "No Mac-side settings in this profile"
	}
	return strings.Join(parts, " · ")
}

func glassesDisplay() *Display {
	for _, d := range listDisplays(displayVendor) {
		if d.Glasses {
			dd := d
			return &dd
		}
	}
	return nil
}

// findMode picks a usable mode of display id. w==0 keeps the current size;
// hz==0 keeps the current refresh rate.
func findMode(id uint32, cur Mode, w, h, pw int, hidpi *bool, hz float64) (int, error) {
	if w == 0 {
		w, h = cur.W, cur.H
		if hidpi == nil {
			pw = cur.PW
		}
	}
	if hz == 0 {
		hz = cur.Hz
	}
	best := -1
	for _, m := range displayModes(id) {
		if !m.Usable || m.W != w || m.H != h || math.Round(m.Hz) != math.Round(hz) {
			continue
		}
		if pw > 0 && m.PW != pw {
			continue
		}
		if hidpi != nil && (m.PW != m.W) != *hidpi {
			continue
		}
		best = m.Index
		break
	}
	if best < 0 {
		return -1, fmt.Errorf("the glasses don't offer %d×%d at %.0f Hz", w, h, hz)
	}
	return best, nil
}

func setLayout(mirror bool) error {
	disp := listDisplays(displayVendor)
	var g, builtin uint32
	for _, d := range disp {
		if d.Glasses {
			g = d.ID
		}
		if d.Builtin {
			builtin = d.ID
		}
	}
	if g == 0 {
		return fmt.Errorf("glasses display not found")
	}
	if mirror {
		if builtin == 0 {
			return fmt.Errorf("no built-in screen to mirror")
		}
		// The glasses are the source and the Mac screen copies them, so the
		// glasses keep their own 1920×1080 instead of the Mac's resolution.
		for _, d := range disp {
			if d.ID == g && d.MirrorOf != 0 { // glasses copying the Mac: undo first
				if err := setMirror(g, 0); err != nil {
					return err
				}
				time.Sleep(time.Second)
			}
		}
		return setMirror(builtin, g)
	}
	// Turning mirroring off for one screen of a mirror set ends it for the
	// whole set, and macOS then refuses the same call for the other screen,
	// so only ask once and judge the result by the layout afterwards.
	var err error
	for _, d := range listDisplays(displayVendor) {
		if d.MirrorOf != 0 || d.Mirrored {
			err = setMirror(d.ID, 0)
			break
		}
	}
	if err == nil {
		return nil
	}
	time.Sleep(time.Second)
	for _, d := range listDisplays(displayVendor) {
		if d.MirrorOf != 0 || d.Mirrored {
			return err
		}
	}
	return nil
}

// applyProfile sets the Mac-side parts of a profile: layout, resolution, refresh.
func applyProfile(p Profile) error {
	g := glassesDisplay()
	if g == nil {
		return fmt.Errorf("glasses display not found")
	}
	if p.Layout == "mirror" || p.Layout == "extend" {
		mirrored := g.Mirrored
		if (p.Layout == "mirror") != mirrored {
			if err := setLayout(p.Layout == "mirror"); err != nil {
				return err
			}
			time.Sleep(1500 * time.Millisecond)
			if g = glassesDisplay(); g == nil {
				return fmt.Errorf("glasses display went away")
			}
		}
	}
	hz := float64(parseHz(p.Hz))
	if p.W == 0 && (hz == 0 || math.Round(hz) == math.Round(g.Current.Hz)) {
		return nil
	}
	var hidpi *bool
	if p.W > 0 {
		h := p.HiDPI
		hidpi = &h
	}
	idx, err := findMode(g.ID, g.Current, p.W, p.H, 0, hidpi, hz)
	if err != nil {
		return err
	}
	return setDisplayMode(g.ID, idx)
}

// ---------- wear tracking ----------

func glassesConnected() bool {
	return len(hidList()) > 0 || glassesDisplay() != nil
}

const minSession = 30 // seconds; shorter plug-ins aren't logged

func closeSessionLocked(endMs int64) {
	if cfg.ActiveStart == 0 {
		return
	}
	secs := (endMs - cfg.ActiveStart) / 1000
	if secs >= minSession {
		cfg.Sessions = append(cfg.Sessions, Session{cfg.ActiveStart, secs})
		if len(cfg.Sessions) > 1000 {
			cfg.Sessions = cfg.Sessions[len(cfg.Sessions)-1000:]
		}
	}
	cfg.ActiveStart, cfg.LastSeen = 0, 0
}

// wearLoop opens a session when the glasses connect and closes it when they
// disconnect. An open session survives an app restart (e.g. after an update)
// if the glasses are still connected.
func wearLoop() {
	time.Sleep(1500 * time.Millisecond) // let HID enumerate
	now := time.Now().UnixMilli()
	connected := glassesConnected()
	cfgMu.Lock()
	if cfg.ActiveStart != 0 && (!connected || now-cfg.LastSeen > 5*60*1000) {
		end := cfg.LastSeen
		if end == 0 {
			end = now
		}
		closeSessionLocked(end)
	}
	if connected && cfg.ActiveStart == 0 {
		cfg.ActiveStart = now
	}
	cfg.LastSeen = now
	saveConfigLocked()
	cfgMu.Unlock()

	lastSave := now
	for {
		time.Sleep(2 * time.Second)
		now := time.Now().UnixMilli()
		c := glassesConnected()
		cfgMu.Lock()
		switch {
		case c && !connected:
			cfg.ActiveStart, cfg.LastSeen = now, now
			saveConfigLocked()
			lastSave = now
			go autoApply()
		case !c && connected:
			closeSessionLocked(now)
			saveConfigLocked()
			lastSave = now
			go func() {
				if m := modeByID(activeMode()); m != nil && m.Ongoing {
					modeOff()
					notify(m.Name+" turned off", "The glasses were unplugged, so the Mac can sleep again.")
				}
			}()
		case c:
			cfg.LastSeen = now
			if now-lastSave > 60*1000 {
				saveConfigLocked()
				lastSave = now
			}
		}
		cfgMu.Unlock()
		connected = c
	}
}

func autoApply() {
	cfgMu.Lock()
	name := cfg.AutoProfile
	var p *Profile
	for _, x := range cfg.Profiles {
		if x.Name == name {
			xx := x
			p = &xx
		}
	}
	cfgMu.Unlock()
	if p == nil {
		return
	}
	time.Sleep(3 * time.Second) // let macOS finish setting up the display
	if err := applyProfile(*p); err != nil {
		log.Printf("auto-apply %q: %v", p.Name, err)
		notify("Couldn’t apply “"+p.Name+"”", err.Error())
		return
	}
	notify("Glasses connected", "Applied “"+p.Name+"”: "+profileSummary(*p))
}

type WearInfo struct {
	Active   int64     `json:"active"` // unix ms, 0 if not wearing
	Sessions []Session `json:"sessions"`
	Today    int64     `json:"today"` // seconds, including the open session
	Week     []int64   `json:"week"`  // seconds per day, oldest first, last = today
}

func wearInfo() WearInfo {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	now := time.Now()
	day0 := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	week := make([]int64, 7)
	add := func(start, secs int64) {
		t := time.UnixMilli(start)
		d := int(day0.Sub(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())).Hours()/24 + 0.5)
		if d >= 0 && d < 7 {
			week[6-d] += secs
		}
	}
	for _, s := range cfg.Sessions {
		add(s.Start, s.Secs)
	}
	if cfg.ActiveStart != 0 {
		add(cfg.ActiveStart, (now.UnixMilli()-cfg.ActiveStart)/1000)
	}
	n := len(cfg.Sessions)
	recent := append([]Session(nil), cfg.Sessions[max(0, n-20):]...)
	return WearInfo{Active: cfg.ActiveStart, Sessions: recent, Today: week[6], Week: week}
}
