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
	"strconv"
	"strings"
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

func main() {
	port := flag.Int("port", 8737, "local port")
	noOpen := flag.Bool("no-open", false, "don't open the browser")
	flag.Parse()

	hidStart(usbVendor)
	go syncBundleVersion()

	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))

	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		disp := listDisplays(displayVendor)
		var glasses *Display
		for i := range disp {
			if disp[i].Glasses {
				glasses = &disp[i]
			}
		}
		writeJSON(w, map[string]any{
			"usb":      usbDevices(),
			"displays": disp,
			"glasses":  glasses,
			"hid":      hidList(),
			"hidOpen":  hidOpenStatus(),
			"macos":    macVersion(),
			"go":       runtime.Version(),
			"arch":     runtime.GOARCH,
		})
	})

	mux.HandleFunc("GET /api/modes", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseUint(r.URL.Query().Get("id"), 10, 32)
		writeJSON(w, displayModes(uint32(id)))
	})

	mux.HandleFunc("POST /api/mode", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID    uint32
			Index int
		}
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
		if err := setDisplayMode(req.ID, req.Index); err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})

	// mirror: true = glasses mirror the built-in screen, false = extended desktop
	mux.HandleFunc("POST /api/mirror", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Mirror bool }
		if err := readBody(r, &req); err != nil {
			fail(w, 400, err)
			return
		}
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
			fail(w, 404, fmt.Errorf("glasses display not found"))
			return
		}
		var err error
		if req.Mirror {
			if builtin == 0 {
				err = fmt.Errorf("no built-in screen to mirror")
			} else {
				err = setMirror(g, builtin)
			}
		} else {
			for _, d := range disp {
				if d.MirrorOf != 0 || d.Mirrored {
					if e := setMirror(d.ID, 0); e != nil {
						err = e
					}
				}
			}
		}
		if err != nil {
			fail(w, 500, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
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
		writeJSON(w, map[string]bool{"ok": true})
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

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("can't listen on %s: %v (is the app already running?)", addr, err)
	}
	url := "http://" + addr
	log.Printf("XREAL One Deck %s running at %s", version, url)
	if !*noOpen {
		exec.Command("open", url).Start()
	}

	// Check for updates at start and every 6 hours.
	go func() {
		for {
			if info := checkUpdate(); info.Available {
				log.Printf("update available: %s -> %s", info.Current, info.Latest)
			}
			time.Sleep(6 * time.Hour)
		}
	}()

	var restarting atomic.Bool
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
		if !restarting.CompareAndSwap(false, true) {
			fail(w, 409, fmt.Errorf("an update is already being installed"))
			return
		}
		exe, v, err := applyUpdate()
		if err != nil {
			restarting.Store(false)
			fail(w, 500, err)
			return
		}
		log.Printf("updated to %s, restarting", v)
		writeJSON(w, map[string]string{"ok": "true", "version": v})
		go restartInto(exe, func() { ln.Close() })
	})

	err = http.Serve(ln, sameOrigin(mux))
	if restarting.Load() {
		select {} // restartInto replaces the process
	}
	log.Fatal(err)
}
