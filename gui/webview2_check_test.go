package main

import "testing"

func TestWebview2PvInstalled(t *testing.T) {
	cases := []struct {
		pv   string
		want bool
	}{
		{"", false},
		{"   ", false},
		{"0.0.0.0", false},
		{" 0.0.0.0 ", false},
		{"109.0.1518.140", true},
		{"131.0.2903.112", true},
	}
	for _, c := range cases {
		if got := webview2PvInstalled(c.pv); got != c.want {
			t.Errorf("webview2PvInstalled(%q) = %v, want %v", c.pv, got, c.want)
		}
	}
}

func TestDecideWebview2(t *testing.T) {
	cases := []struct {
		name      string
		major     uint32
		installed bool
		want      webview2Action
	}{
		{"win7 missing", 6, false, webview2BlockLegacy},
		{"win81 missing", 6, false, webview2BlockLegacy},
		{"win7 installed", 6, true, webview2Continue},
		{"win10 missing", 10, false, webview2AskDownload},
		{"win10 installed", 10, true, webview2Continue},
		{"version unknown", 0, false, webview2Continue},
		{"xp missing", 5, false, webview2BlockLegacy},
	}
	for _, c := range cases {
		if got := decideWebview2(c.major, c.installed); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
