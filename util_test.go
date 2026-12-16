package main

import "testing"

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
