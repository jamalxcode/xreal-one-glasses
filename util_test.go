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
