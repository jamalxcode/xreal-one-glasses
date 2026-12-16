// XREAL One Deck: a local macOS control app for XREAL One glasses.
// Serves the UI on 127.0.0.1 and talks to the glasses natively
// (IOKit HID for the USB interfaces, CoreGraphics for the display).
package main

import (
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web
var webFS embed.FS

const (
	usbVendor     = 0x3318 // XREAL USB vendor id
	displayVendor = 0x3647 // XREAL EDID vendor id as reported by macOS
)

type USBDevice struct {
	Name   string `json:"name"`
	Vendor string `json:"vendor"`
	VID    int    `json:"vid"`
	PID    int    `json:"pid"`
	Serial string `json:"serial,omitempty"`
	Speed  string `json:"speed,omitempty"`
}

var (
	reDev  = regexp.MustCompile(`\+-o (.+?)@[0-9a-fA-F]+\s+<class IOUSBHostDevice`)
	reProp = regexp.MustCompile(`"([^"]+)" = (.+)$`)
)

// usbDevices lists XREAL devices from the IORegistry (no special permissions needed).
func usbDevices() []USBDevice {
	out, err := exec.Command("ioreg", "-p", "IOUSB", "-l", "-w", "0").Output()
	if err != nil {
		return nil
	}
	var devs []USBDevice
	var cur *USBDevice
	flush := func() {
		if cur != nil && cur.VID == usbVendor {
			devs = append(devs, *cur)
		}
		cur = nil
	}
	for _, line := range strings.Split(string(out), "\n") {
		if m := reDev.FindStringSubmatch(line); m != nil {
			flush()
			cur = &USBDevice{Name: m[1]}
			continue
		}
		if strings.Contains(line, "+-o ") {
			flush()
			continue
		}
		if cur == nil {
			continue
		}
		m := reProp.FindStringSubmatch(strings.TrimSpace(strings.TrimLeft(line, " |")))
		if m == nil {
			continue
		}
		v := strings.Trim(m[2], `"`)
		switch m[1] {
		case "USB Product Name":
			cur.Name = v
		case "USB Vendor Name":
			cur.Vendor = v
		case "idVendor":
			cur.VID, _ = strconv.Atoi(v)
		case "idProduct":
			cur.PID, _ = strconv.Atoi(v)
		case "USB Serial Number", "kUSBSerialNumberString":
			cur.Serial = v
		case "Device Speed":
			cur.Speed = map[string]string{"0": "Low", "1": "Full", "2": "High (USB 2)", "3": "Super (USB 3)", "4": "Super+ (USB 3.1)"}[v]
		}
	}
	flush()
	return devs
}

func macVersion() string {
	b, _ := exec.Command("sw_vers", "-productVersion").Output()
	return strings.TrimSpace(string(b))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func readBody(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16)).Decode(v)
}

func parseHex(s string) ([]byte, error) {
	s = strings.NewReplacer(" ", "", ",", "", "0x", "", "\n", "").Replace(s)
	return hex.DecodeString(s)
}

// sameOrigin blocks other websites from driving the local API.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only answer to our own host name (blocks DNS-rebinding pages).
		if h := r.Host; !strings.HasPrefix(h, "127.0.0.1:") && !strings.HasPrefix(h, "localhost:") {
			fail(w, http.StatusForbidden, fmt.Errorf("unexpected host"))
			return
		}
		if r.Method != http.MethodGet {
			o := r.Header.Get("Origin")
			if o != "" && o != "http://"+r.Host {
				fail(w, http.StatusForbidden, fmt.Errorf("cross-origin request refused"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

var (
	listener   net.Listener
	restarting atomic.Bool
	baseURL    string

	macOnce sync.Once
	macVer  string

	usbMu    sync.Mutex
	usbCache []USBDevice
	usbAt    time.Time
	usbHID   = -1
)

func macVersionCached() string {
	macOnce.Do(func() { macVer = macVersion() })
	return macVer
}

// cachedUSB re-reads the IORegistry only when the HID interface count changes
// or every 30 seconds.
func cachedUSB(hidCount int) []USBDevice {
	usbMu.Lock()
	defer usbMu.Unlock()
	if hidCount != usbHID || time.Since(usbAt) > 30*time.Second {
		usbCache, usbAt, usbHID = usbDevices(), time.Now(), hidCount
	}
	return usbCache
}

// beginUpdate installs the latest release and restarts into it.
func beginUpdate() error {
	if !restarting.CompareAndSwap(false, true) {
		return fmt.Errorf("an update is already being installed")
	}
	exe, v, err := applyUpdate()
	if err != nil {
		restarting.Store(false)
		return err
	}
	log.Printf("updated to %s, restarting", v)
	go restartInto(exe, func() { listener.Close() })
	return nil
}

// alreadyRunning reports whether our own app answers on addr.
func alreadyRunning(addr string) bool {
	c := &http.Client{Timeout: 2 * time.Second}
	res, err := c.Get("http://" + addr + "/api/update")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var info UpdateInfo
	return json.NewDecoder(res.Body).Decode(&info) == nil && info.Current != ""
}

func ok(w http.ResponseWriter) { writeJSON(w, map[string]bool{"ok": true}) }

func main() {
	port := flag.Int("port", 8737, "local port")
	noOpen := flag.Bool("no-open", false, "don't open the control panel at start")
	noMenu := flag.Bool("no-menubar", false, "run without the menu bar icon")
	flag.Parse()

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	baseURL = "http://" + addr
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if alreadyRunning(addr) {
			// Opening the app again just brings the panel window back.
			req, _ := http.NewRequest("POST", baseURL+"/api/show-panel", strings.NewReader("{}"))
			req.Header.Set("Origin", baseURL)
			req.Header.Set("Content-Type", "application/json")
			if res, err := (&http.Client{Timeout: 3 * time.Second}).Do(req); err == nil {
				res.Body.Close()
			}
			return
		}
		log.Fatalf("can't listen on %s: %v", addr, err)
	}
	listener = ln

	loadConfig()
	hidStart(usbVendor)
	go syncBundleVersion()
	go wearLoop()
	go func() { time.Sleep(2 * time.Second); resumeMode() }()

	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(sub))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The page is embedded in the binary: never let the window show a stale copy after an update.
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	}))

	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		disp := listDisplays(displayVendor)
		var glasses *Display
		for i := range disp {
			if disp[i].Glasses {
				glasses = &disp[i]
			}
		}
		hid := hidList()
		writeJSON(w, map[string]any{
			"usb":      cachedUSB(len(hid)),
			"displays": disp,
			"glasses":  glasses,
			"hid":      hid,
			"hidOpen":  hidOpenStatus(),
			"macos":    macVersionCached(),
			"go":       runtime.Version(),
			"arch":     runtime.GOARCH,
			"version":  version,
		})
	})

	mux.HandleFunc("GET /api/modes", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseUint(r.URL.Query().Get("id"), 10, 32)
		writeJSON(w, displayModes(uint32(id)))
	})

	// The mode is matched by its size and refresh rate, not a list position,
	// because macOS can reorder the list after a display change.
	mux.HandleFunc("POST /api/mode", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID       uint32
			W, H, PW int
			Hz       float64
		}
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
		if req.W == 0 || req.H == 0 || req.Hz == 0 {
			fail(w, 400, fmt.Errorf("W, H and Hz are required"))
			return
		}
		if err := lockDisplays(false); err != nil {
			fail(w, 409, err)
			return
		}
		idx, err := findMode(req.ID, Mode{}, req.W, req.H, req.PW, nil, req.Hz)
		if err == nil {
			err = setDisplayMode(req.ID, idx)
		}
		unlockDisplays()
		if err != nil {
			fail(w, 500, err)
			return
		}
		ok(w)
	})

	// mirror: true = glasses mirror the built-in screen, false = extended desktop
	mux.HandleFunc("POST /api/mirror", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Mirror bool }
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
		if err := lockDisplays(false); err != nil {
			fail(w, 409, err)
			return
		}
		err := setLayout(req.Mirror)
		unlockDisplays()
		if err != nil {
			fail(w, 500, err)
			return
		}
		ok(w)
	})

	mux.HandleFunc("GET /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		cfgMu.Lock()
		defer cfgMu.Unlock()
		writeJSON(w, map[string]any{"profiles": cfg.Profiles, "auto": cfg.AutoProfile, "imported": cfg.Imported})
	})
	mux.HandleFunc("POST /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Profiles []Profile `json:"profiles"`
			Auto     string    `json:"auto"`
		}
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
		if req.Profiles == nil {
			req.Profiles = []Profile{}
		}
		cfgMu.Lock()
		cfg.Profiles, cfg.AutoProfile, cfg.Imported = req.Profiles, req.Auto, true
		saveConfigLocked()
		cfgMu.Unlock()
		go menuRefreshProfiles()
		ok(w)
	})
	mux.HandleFunc("POST /api/profiles/apply", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Name string }
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
		cfgMu.Lock()
		var p *Profile
		for _, x := range cfg.Profiles {
			if x.Name == req.Name {
				xx := x
				p = &xx
			}
		}
		cfgMu.Unlock()
		if p == nil {
			fail(w, 404, fmt.Errorf("no profile named %q", req.Name))
			return
		}
		if err := applyProfileNow(*p); err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, map[string]string{"ok": "true", "summary": profileSummary(*p)})
	})

	mux.HandleFunc("GET /api/usemodes", func(w http.ResponseWriter, r *http.Request) {
		cfgMu.Lock()
		place := cfg.SecondPlace
		cfgMu.Unlock()
		writeJSON(w, map[string]any{"modes": useModes, "active": activeMode(), "awake": awakeActive(),
			"secondPlace": place, "saved": savedSetup() != nil, "offKey": "⌃⌥⌘0"})
	})
	mux.HandleFunc("POST /api/usemodes/start", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ ID, Place string }
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
		res, err := startMode(req.ID, req.Place)
		if err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, res)
	})
	mux.HandleFunc("POST /api/usemodes/off", func(w http.ResponseWriter, r *http.Request) {
		notes, err := turnOff()
		if err != nil {
			fail(w, 409, err)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "notes": notes})
	})
	mux.HandleFunc("POST /api/show-panel", func(w http.ResponseWriter, r *http.Request) {
		openPanel("")
		ok(w)
	})
	mux.HandleFunc("GET /api/battery", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, battery())
	})
	// Opens Accessibility > Zoom in System Settings; nothing is changed.
	mux.HandleFunc("POST /api/open-zoom-settings", func(w http.ResponseWriter, r *http.Request) {
		for _, u := range []string{
			"x-apple.systempreferences:com.apple.Accessibility-Settings.extension?Zoom",
			"x-apple.systempreferences:com.apple.preference.universalaccess?Seeing_Zoom",
		} {
			if exec.Command("open", u).Run() == nil {
				ok(w)
				return
			}
		}
		fail(w, 500, fmt.Errorf("couldn't open System Settings"))
	})

	mux.HandleFunc("GET /api/wear", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, wearInfo())
	})
	// One-time import of sessions logged by hand in earlier versions.
	mux.HandleFunc("POST /api/wear/import", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Sessions [][2]int64 }
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
		cfgMu.Lock()
		have := map[int64]bool{}
		for _, s := range cfg.Sessions {
			have[s.Start] = true
		}
		for _, s := range req.Sessions {
			if s[0] > 0 && s[1] > 0 && !have[s[0]] {
				cfg.Sessions = append(cfg.Sessions, Session{s[0], s[1]})
			}
		}
		sort.Slice(cfg.Sessions, func(i, j int) bool { return cfg.Sessions[i].Start < cfg.Sessions[j].Start })
		saveConfigLocked()
		cfgMu.Unlock()
		ok(w)
	})

	mux.HandleFunc("GET /api/hid/reports", func(w http.ResponseWriter, r *http.Request) {
		since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		reps, head := hidReports(since, 200)
		writeJSON(w, map[string]any{"reports": reps, "next": head})
	})

	mux.HandleFunc("POST /api/hid/send", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Iface   int
			ID      int
			Hex     string
			Feature bool
		}
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
		data, err := parseHex(req.Hex)
		if err != nil {
			fail(w, 400, fmt.Errorf("bad hex: %v", err))
			return
		}
		kind := 0
		if req.Feature {
			kind = 1
		}
		if err := hidSend(req.Iface, kind, req.ID, data); err != nil {
			fail(w, 500, err)
			return
		}
		ok(w)
	})

	mux.HandleFunc("GET /api/hid/feature", func(w http.ResponseWriter, r *http.Request) {
		iface, _ := strconv.Atoi(r.URL.Query().Get("iface"))
		id, _ := strconv.Atoi(r.URL.Query().Get("id"))
		b, err := hidGetFeature(iface, id)
		if err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, map[string]string{"hex": fmt.Sprintf("% x", b)})
	})

	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) {
		updMu.Lock()
		info := lastCheck
		updMu.Unlock()
		if info == nil || r.URL.Query().Get("refresh") == "1" {
			info = checkUpdate()
		}
		writeJSON(w, info)
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		updMu.Lock()
		latest := ""
		if lastCheck != nil {
			latest = lastCheck.Latest
		}
		updMu.Unlock()
		if err := beginUpdate(); err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, map[string]string{"ok": "true", "version": latest})
	})

	// Check for updates at start and every 6 hours.
	go func() {
		for {
			if info := checkUpdate(); info.Available {
				log.Printf("update available: %s -> %s", info.Current, info.Latest)
			}
			time.Sleep(6 * time.Hour)
		}
	}()

	log.Printf("XREAL One Deck %s running at %s", version, baseURL)
	menubarOn = !*noMenu
	if !*noOpen {
		// Wait briefly: if the app was started by a xreal-deck:// link, the
		// link arrives first and the panel stays closed.
		go func() {
			time.Sleep(800 * time.Millisecond)
			if !gotLink.Load() {
				openPanel("")
			}
		}()
	}
	watchDevices()

	serve := func() {
		err := http.Serve(ln, sameOrigin(mux))
		if restarting.Load() {
			select {} // restartInto replaces the process
		}
		log.Fatal(err)
	}
	if *noMenu {
		go serve()
		runMainLoop() // keeps the screen list current for plug detection
		return
	}
	go serve()
	runMenubar() // owns the main thread until Quit
}
