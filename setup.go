package main

// Screen setup snapshots: before a mode changes the screens, the app saves how
// they were (layout, resolution, refresh rate, arrangement), and turning the
// mode off puts them back. Every screen change goes through one lock, so a
// menu click, a shortcut and the panel can't rearrange the screens at once.

import (
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"sync"
	"time"
)

// ScreenState is one screen as it was when the snapshot was taken.
type ScreenState struct {
	Role   string  `json:"role"` // "glasses", "builtin" or "screen-<vendor>-<model>"
	W      int     `json:"w"`
	H      int     `json:"h"`
	PW     int     `json:"pw"`
	Hz     float64 `json:"hz"`
	Mirror string  `json:"mirror,omitempty"` // role of the screen this one copies
	X      int     `json:"x"`
	Y      int     `json:"y"`
}

// Setup is a saved screen arrangement.
type Setup struct {
	At      int64         `json:"at"` // unix ms
	Screens []ScreenState `json:"screens"`
}

// ---------- one screen change at a time ----------

var dispMu sync.Mutex

var errBusy = errors.New("another screen change is still running; try again in a moment")

// lockDisplays takes the screen-change lock. With wait false it fails at once
// if a change is running, so repeated shortcut presses don't pile up.
func lockDisplays(wait bool) error {
	if wait {
		dispMu.Lock()
		return nil
	}
	if dispMu.TryLock() {
		return nil
	}
	return errBusy
}

func unlockDisplays() { dispMu.Unlock() }

// ---------- capture ----------

// roleOf names a screen so it can be found again after the glasses are
// unplugged and plugged back in (macOS may give them a new display ID).
func roleOf(d Display) string {
	switch {
	case d.Glasses:
		return "glasses"
	case d.Builtin:
		return "builtin"
	}
	return fmt.Sprintf("screen-%d-%d", d.Vendor, d.Model)
}

func currentScreens() ([]ScreenState, map[string]uint32) {
	disp := listDisplays(displayVendor)
	roles := map[uint32]string{}
	ids := map[string]uint32{}
	for _, d := range disp {
		r := roleOf(d)
		roles[d.ID], ids[r] = r, d.ID
	}
	var out []ScreenState
	for _, d := range disp {
		b := boundsOf(d.ID)
		s := ScreenState{Role: roles[d.ID], W: d.Current.W, H: d.Current.H, PW: d.Current.PW,
			Hz: d.Current.Hz, X: int(math.Round(b.X)), Y: int(math.Round(b.Y))}
		if d.MirrorOf != 0 {
			s.Mirror = roles[d.MirrorOf]
		}
		out = append(out, s)
	}
	return out, ids
}

func captureSetup() *Setup {
	s, _ := currentScreens()
	return &Setup{At: time.Now().UnixMilli(), Screens: s}
}

// ---------- planning (pure, tested) ----------

func byRole(ss []ScreenState) map[string]ScreenState {
	m := map[string]ScreenState{}
	for _, s := range ss {
		m[s.Role] = s
	}
	return m
}

// mirrorPairs lists "screen copies master" pairs among the given roles.
func mirrorPairs(ss []ScreenState, present map[string]ScreenState) [][2]string {
	var out [][2]string
	for _, s := range ss {
		if s.Mirror == "" {
			continue
		}
		if _, ok := present[s.Role]; !ok {
			continue
		}
		if _, ok := present[s.Mirror]; !ok {
			continue
		}
		out = append(out, [2]string{s.Role, s.Mirror})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// layoutOps says whether mirroring must change to match want: unmirror
// everything first if anything is mirrored now, then set the wanted pairs.
func layoutOps(want *Setup, cur []ScreenState) (unmirror bool, pairs [][2]string, change bool) {
	present := byRole(cur)
	target := mirrorPairs(want.Screens, present)
	now := mirrorPairs(cur, present)
	if fmt.Sprint(target) == fmt.Sprint(now) {
		return false, nil, false
	}
	return len(now) > 0, target, true
}

func sameMode(a, b ScreenState) bool {
	return a.W == b.W && a.H == b.H && a.PW == b.PW && math.Round(a.Hz) == math.Round(b.Hz)
}

// modeOps lists the saved screens, still connected, whose mode differs now.
func modeOps(want *Setup, cur []ScreenState) []ScreenState {
	present := byRole(cur)
	var out []ScreenState
	for _, s := range want.Screens {
		if c, ok := present[s.Role]; ok && s.W > 0 && !sameMode(s, c) {
			out = append(out, s)
		}
	}
	return out
}

// originOps returns the arrangement to restore, or nil if nothing needs
// moving. Only for an unmirrored setup whose screens are all still connected:
// otherwise macOS's own arrangement is the better guess.
func originOps(want *Setup, cur []ScreenState) []ScreenState {
	present := byRole(cur)
	if len(want.Screens) < 2 || len(want.Screens) != len(cur) {
		return nil
	}
	differs := false
	for _, s := range want.Screens {
		c, ok := present[s.Role]
		if !ok || s.Mirror != "" || c.Mirror != "" {
			return nil
		}
		if c.X != s.X || c.Y != s.Y {
			differs = true
		}
	}
	if !differs {
		return nil
	}
	return want.Screens
}

// ---------- restoring ----------

// unmirrorAll ends mirroring. Ending it for one screen of a mirror set ends
// it for the whole set, and macOS then refuses the same call for the other
// screen, so only ask once and judge the result by the layout afterwards.
func unmirrorAll() error {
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

// restoreSetup puts the screens back as saved. The caller holds the lock.
// It returns what it couldn't restore.
func restoreSetup(want *Setup) []string {
	var notes []string
	cur, ids := currentScreens()
	if unmirror, pairs, change := layoutOps(want, cur); change {
		if unmirror {
			if err := unmirrorAll(); err != nil {
				notes = append(notes, "Couldn't end mirroring: "+err.Error())
			}
			time.Sleep(time.Second)
		}
		_, ids = currentScreens()
		for _, p := range pairs {
			if err := setMirror(ids[p[0]], ids[p[1]]); err != nil {
				notes = append(notes, "Couldn't restore mirroring: "+err.Error())
			}
		}
		time.Sleep(1500 * time.Millisecond)
		cur, ids = currentScreens()
	}
	for _, s := range modeOps(want, cur) {
		id := ids[s.Role]
		idx, err := findMode(id, Mode{}, s.W, s.H, s.PW, nil, s.Hz)
		if err == nil {
			err = setDisplayMode(id, idx)
		}
		if err != nil {
			notes = append(notes, fmt.Sprintf("Couldn't restore %d×%d at %.0f Hz: %v", s.W, s.H, s.Hz, err))
		}
	}
	time.Sleep(500 * time.Millisecond)
	cur, ids = currentScreens()
	if arr := originOps(want, cur); arr != nil {
		var dids []uint32
		var xs, ys []int
		for _, s := range arr {
			dids, xs, ys = append(dids, ids[s.Role]), append(xs, s.X), append(ys, s.Y)
		}
		if err := setOrigins(dids, xs, ys); err != nil {
			notes = append(notes, "Couldn't restore the screen arrangement: "+err.Error())
		}
	}
	return notes
}

// ---------- saved snapshot ----------

func savedSetup() *Setup {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return cfg.Saved
}

func setSavedSetup(s *Setup) {
	cfgMu.Lock()
	cfg.Saved = s
	saveConfigLocked()
	cfgMu.Unlock()
}

// snapshotIfNone saves the current setup unless one is already saved (so
// switching from one mode to another still restores the setup from before
// the first). It reports whether it took a new snapshot.
func snapshotIfNone() bool {
	if savedSetup() != nil {
		return false
	}
	setSavedSetup(captureSetup())
	return true
}

// turnOff ends the running mode and puts the screens back as they were.
func turnOff() ([]string, error) {
	if err := lockDisplays(false); err != nil {
		return nil, err
	}
	defer unlockDisplays()
	stopOngoing()
	var notes []string
	if s := savedSetup(); s != nil {
		notes = restoreSetup(s)
		setSavedSetup(nil)
	}
	setActiveMode("")
	log.Printf("mode off, restored: %v", notes)
	return notes, nil
}

// onUnplug ends a running mode when the glasses go away and restores the
// Mac's own screen (macOS may leave it at the resolution the mode chose).
func onUnplug() {
	m := modeByID(activeMode())
	if m == nil && savedSetup() == nil {
		return
	}
	lockDisplays(true)
	stopOngoing()
	var notes []string
	if s := savedSetup(); s != nil {
		time.Sleep(2 * time.Second) // let macOS finish rearranging
		notes = restoreSetup(s)
		setSavedSetup(nil)
	}
	setActiveMode("")
	unlockDisplays()
	if m != nil {
		body := "The glasses were unplugged, so your screens are back as they were."
		if m.Ongoing {
			body = "The glasses were unplugged, so the Mac can sleep again and your screens are back as they were."
		}
		if len(notes) > 0 {
			body += " " + notes[0]
		}
		notifyFn(m.Name+" turned off", body)
	}
}

// endModeKeepScreens ends a running mode without restoring, because the user
// chose a new setup (a profile). The caller holds the lock.
func endModeKeepScreens() {
	stopOngoing()
	if savedSetup() != nil {
		setSavedSetup(nil)
	}
	if activeMode() != "" {
		setActiveMode("")
	}
}

// applyProfileNow applies a profile chosen by the user (menu, panel, link).
func applyProfileNow(p Profile) error {
	if err := lockDisplays(false); err != nil {
		return err
	}
	defer unlockDisplays()
	endModeKeepScreens()
	return applyProfile(p)
}
