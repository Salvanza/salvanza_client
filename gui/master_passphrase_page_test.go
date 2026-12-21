package main

import (
	"os"
	"strings"
	"testing"

	"pbscommon"
)

// The page checks the master key passphrase before asking the service
// (frontend/src/masterPassphrase.js): its hint and its list of common
// passwords must be pbscommon's.
func TestMasterPassphrasePageMatches(t *testing.T) {
	raw, err := os.ReadFile("frontend/src/masterPassphrase.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)
	if !strings.Contains(js, "'"+pbscommon.MasterPassphraseHint+"'") {
		t.Error("the page's hint differs from pbscommon.MasterPassphraseHint")
	}
	goList := pbscommon.CommonMasterPassphrases()
	for _, p := range goList {
		if !strings.Contains(js, "'"+p+"'") {
			t.Errorf("%q is not on the page's list of common passwords", p)
		}
	}
	// And none more on the page's list.
	start := strings.Index(js, "new Set([")
	end := strings.Index(js[start:], "])")
	if start < 0 || end < 0 {
		t.Fatal("the page's list of common passwords was not found")
	}
	if n := strings.Count(js[start:start+end], "'") / 2; n != len(goList) {
		t.Errorf("the page lists %d common passwords, pbscommon %d", n, len(goList))
	}
}
