package main

import "testing"

// Wails uses our message set in place of its defaults, so none may be blank.
func TestWebview2MessagesKeepDefaults(t *testing.T) {
	m := webview2Messages()
	for name, v := range map[string]string{
		"InstallationRequired": m.InstallationRequired,
		"UpdateRequired":       m.UpdateRequired,
		"MissingRequirements":  m.MissingRequirements,
		"Webview2NotInstalled": m.Webview2NotInstalled,
		"Error":                m.Error,
		"FailedToInstall":      m.FailedToInstall,
		"WebView2ProcessCrash": m.WebView2ProcessCrash,
	} {
		if v == "" {
			t.Errorf("%s is empty", name)
		}
	}
	if m.InstallationRequired != webview2InstallRequiredText || m.FailedToInstall != webview2FailedText {
		t.Error("our texts were not applied")
	}
}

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
		{"win10 missing", 10, false, webview2Continue},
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
