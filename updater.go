package main

// Self-updater: checks the GitHub Releases of the project, downloads the
// universal macOS binary, verifies its SHA-256, swaps it in and restarts.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// version is set at build time: -ldflags "-X main.version=0.2.0"
var version = "0.0.0-dev"

const (
	updateRepo  = "jamalxcode/xreal-one-glasses"
	updateAsset = "xreal-deck-darwin-universal"
)

type release struct {
	Tag    string `json:"tag_name"`
	Name   string `json:"name"`
	Body   string `json:"body"`
	URL    string `json:"html_url"`
	Draft  bool   `json:"draft"`
	Pre    bool   `json:"prerelease"`
	Date   string `json:"published_at"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

type UpdateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Notes     string `json:"notes"`
	URL       string `json:"url"`
	Date      string `json:"date"`
	Size      int64  `json:"size"`
	Checked   string `json:"checked"`
	Error     string `json:"error,omitempty"`
}

var (
	httpc     = &http.Client{Timeout: 60 * time.Second}
	updMu     sync.Mutex
	lastCheck *UpdateInfo
)

// semver compare of "1.2.3" style strings; non-numeric parts count as 0.
func newer(a, b string) bool {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(strings.SplitN(pa[i], "-", 2)[0])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(strings.SplitN(pb[i], "-", 2)[0])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func getJSON(url string, v any) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "xreal-one-deck/"+version)
	res, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return fmt.Errorf("no releases published yet")
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("GitHub answered %s", res.Status)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

func latestRelease() (*release, error) {
	var r release
	if err := getJSON("https://api.github.com/repos/"+updateRepo+"/releases/latest", &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func checkUpdate() *UpdateInfo {
	info := &UpdateInfo{Current: version, Checked: time.Now().Format(time.RFC3339)}
	r, err := latestRelease()
	if err != nil {
		info.Error = err.Error()
	} else {
		info.Latest = strings.TrimPrefix(r.Tag, "v")
		info.Notes, info.URL, info.Date = r.Body, r.URL, r.Date
		for _, a := range r.Assets {
			if a.Name == updateAsset {
				info.Size = a.Size
			}
		}
		info.Available = newer(info.Latest, version) && info.Size > 0
	}
	updMu.Lock()
	lastCheck = info
	updMu.Unlock()
	return info
}

func download(url string, max int64) ([]byte, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "xreal-one-deck/"+version)
	res, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("download failed: %s", res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, max))
}

// applyUpdate downloads, verifies and installs the latest binary. It returns
// the path of the installed executable; the caller restarts into it.
func applyUpdate() (string, string, error) {
	r, err := latestRelease()
	if err != nil {
		return "", "", err
	}
	latest := strings.TrimPrefix(r.Tag, "v")
	if !newer(latest, version) {
		return "", "", fmt.Errorf("already up to date (%s)", version)
	}
	var binURL, sumURL string
	for _, a := range r.Assets {
		switch a.Name {
		case updateAsset:
			binURL = a.URL
		case updateAsset + ".sha256":
			sumURL = a.URL
		}
	}
	if binURL == "" || sumURL == "" {
		return "", "", fmt.Errorf("release %s has no macOS binary yet", r.Tag)
	}
	sumRaw, err := download(sumURL, 4096)
	if err != nil {
		return "", "", err
	}
	want := strings.Fields(string(sumRaw))
	if len(want) == 0 {
		return "", "", fmt.Errorf("empty checksum file")
	}
	bin, err := download(binURL, 200<<20)
	if err != nil {
		return "", "", err
	}
	got := sha256.Sum256(bin)
	if !strings.EqualFold(hex.EncodeToString(got[:]), want[0]) {
		return "", "", fmt.Errorf("checksum mismatch, update refused")
	}

	exe, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", "", err
	}
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return "", "", fmt.Errorf("can't write update next to %s: %v", exe, err)
	}
	// Keep the previous version for a manual rollback.
	_ = os.Remove(exe + ".old")
	_ = os.Link(exe, exe+".old")
	if err := os.Rename(tmp, exe); err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	// Re-sign the bundle (ad-hoc) so macOS still accepts it.
	if i := strings.Index(exe, ".app/Contents/MacOS/"); i > 0 {
		exec.Command("codesign", "--force", "--deep", "-s", "-", exe[:i+4]).Run()
	} else {
		exec.Command("codesign", "--force", "-s", "-", exe).Run()
	}
	return exe, latest, nil
}

// restartInto replaces this process with the new binary, keeping the port.
func restartInto(exe string, closeListener func()) {
	time.Sleep(400 * time.Millisecond) // let the HTTP reply go out
	closeListener()
	args := []string{exe}
	hasNoOpen := false
	for _, a := range os.Args[1:] {
		if a == "-no-open" || a == "--no-open" {
			hasNoOpen = true
		}
		args = append(args, a)
	}
	// Reopen the panel window after the restart only if it was open.
	if !hasNoOpen && !panelIsOpen() {
		args = append(args, "-no-open")
	}
	// Inside the .app, relaunch through LaunchServices: a process replaced in
	// place isn't registered again with macOS, so its menu bar icon wouldn't show.
	if app := appBundlePath(); app != "" {
		openArgs := append([]string{"-n", "-g", "-a", app, "--args"}, args[1:]...)
		if err := exec.Command("open", openArgs...).Run(); err == nil {
			os.Exit(0)
		}
		// fall back to replacing the process
	}
	if err := syscall.Exec(exe, args, os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "restart failed:", err)
		os.Exit(1)
	}
}

// syncBundleVersion keeps the .app's Info.plist in step with the running
// binary after a self-update (version, and the xreal-deck:// link type added
// in 0.5.0), then re-signs the bundle and registers it again with macOS.
func syncBundleVersion() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	exe, _ = filepath.EvalSymlinks(exe)
	i := strings.Index(exe, ".app/Contents/MacOS/")
	if i < 0 || strings.Contains(version, "dev") {
		return
	}
	app := exe[:i+4]
	plist := filepath.Join(app, "Contents", "Info.plist")
	changed := false
	out, err := exec.Command("plutil", "-extract", "CFBundleShortVersionString", "raw", plist).Output()
	if err == nil && strings.TrimSpace(string(out)) != version {
		if exec.Command("plutil", "-replace", "CFBundleShortVersionString", "-string", version, plist).Run() == nil {
			changed = true
		}
	}
	if exec.Command("plutil", "-extract", "CFBundleURLTypes", "json", "-o", "-", plist).Run() != nil {
		const types = `[{"CFBundleURLName":"com.jamalxcode.xreal-one-deck","CFBundleURLSchemes":["xreal-deck"]}]`
		if err := exec.Command("plutil", "-insert", "CFBundleURLTypes", "-json", types, plist).Run(); err == nil {
			changed = true
		} else {
			log.Printf("add link type to Info.plist: %v", err)
		}
	}
	if !changed {
		return
	}
	exec.Command("codesign", "--force", "--deep", "-s", "-", app).Run()
	exec.Command("/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", "-f", app).Run()
}
