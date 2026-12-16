package main

import (
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.3.0", "0.2.1", true},
		{"v0.2.10", "0.2.9", true},
		{"0.2.1", "0.2.1", false},
		{"0.2.0", "0.2.1", false},
		{"1.0.0", "0.0.0-dev", true},
	}
	for _, c := range cases {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestParseHz(t *testing.T) {
	for in, want := range map[string]int{"90 Hz": 90, "120Hz": 120, "": 0, "60": 60} {
		if got := parseHz(in); got != want {
			t.Errorf("parseHz(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseHex(t *testing.T) {
	b, err := parseHex("aa 01, 0xff")
	if err != nil || len(b) != 3 || b[0] != 0xaa || b[2] != 0xff {
		t.Fatalf("parseHex = %x, %v", b, err)
	}
	if _, err := parseHex("zz"); err == nil {
		t.Fatal("expected an error for bad hex")
	}
}

func TestProfileSummary(t *testing.T) {
	p := Profile{W: 1920, H: 1080, Hz: "90 Hz", Layout: "extend"}
	if got := profileSummary(p); got != "1920×1080 · 90 Hz · extended" {
		t.Errorf("summary = %q", got)
	}
	if got := profileSummary(Profile{}); got != "No Mac-side settings in this profile" {
		t.Errorf("empty summary = %q", got)
	}
}

func TestParsePmset(t *testing.T) {
	out := "Now drawing from 'Battery Power'\n -InternalBattery-0 (id=123)\t87%; discharging; 5:12 remaining present: true\n"
	b := parsePmset(out)
	if !b.Present || b.Percent != 87 || b.State != "discharging" || b.Remaining != "5:12" || b.Source != "Battery Power" {
		t.Errorf("parsePmset = %+v", b)
	}
	b = parsePmset("Now drawing from 'AC Power'\n -InternalBattery-0 (id=1)\t100%; charged; 0:00 remaining present: true\n")
	if b.Percent != 100 || b.State != "charged" {
		t.Errorf("charged = %+v", b)
	}
	b = parsePmset("Now drawing from 'AC Power'\n -InternalBattery-0 (id=1)\t64%; charging; (no estimate) present: true\n")
	if b.Remaining != "" || b.State != "charging" {
		t.Errorf("no estimate = %+v", b)
	}
	if parsePmset("Now drawing from 'AC Power'\n").Present {
		t.Error("desktop Mac should have no battery")
	}
}

func TestModesDefined(t *testing.T) {
	for _, id := range []string{"second", "ultrawide", "cinema", "flight", "console", "reading"} {
		if modeByID(id) == nil {
			t.Errorf("mode %q missing", id)
		}
	}
}

func TestLaunchAgentPlist(t *testing.T) {
	app := "/Users/x/Apps & Tools/XREAL One Deck.app"
	s := launchAgentPlist(app)
	var v struct {
		Dict struct {
			Keys    []string `xml:"key"`
			Strings []string `xml:"string"`
			Array   struct {
				Strings []string `xml:"string"`
			} `xml:"array"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("plist isn't valid XML: %v", err)
	}
	want := []string{"/usr/bin/open", "-a", app, "--args", "-no-open"}
	if strings.Join(v.Dict.Array.Strings, "|") != strings.Join(want, "|") {
		t.Fatalf("ProgramArguments = %q, want %q", v.Dict.Array.Strings, want)
	}
	if len(v.Dict.Strings) == 0 || v.Dict.Strings[0] != agentLabel {
		t.Fatalf("Label = %q", v.Dict.Strings)
	}
	if path, err := exec.LookPath("plutil"); err == nil {
		f := filepath.Join(t.TempDir(), "a.plist")
		os.WriteFile(f, []byte(s), 0o644)
		if out, err := exec.Command(path, "-lint", f).CombinedOutput(); err != nil {
			t.Fatalf("plutil -lint: %v %s", err, out)
		}
	}
}

func TestBreakReminder(t *testing.T) {
	old, oldN := breakEvery, notifyFn
	defer func() { breakEvery, notifyFn = old, oldN }()
	breakEvery = 30 * time.Millisecond
	got := make(chan string, 4)
	notifyFn = func(title, body string) { got <- title }
	if err := startOngoing("flight"); err != nil {
		t.Fatalf("startOngoing: %v", err)
	}
	select {
	case title := <-got:
		if title != "Time for a break" {
			t.Fatalf("title %q", title)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no break reminder")
	}
	stopOngoing()
	if awakeActive() {
		t.Fatal("Mac still kept awake after stopOngoing")
	}
	for len(got) > 0 {
		<-got
	}
	time.Sleep(100 * time.Millisecond)
	if len(got) != 0 {
		t.Fatal("reminder kept firing after the mode was turned off")
	}
}
