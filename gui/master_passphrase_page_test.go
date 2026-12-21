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
	for _, p := range pbscommon.CommonMasterPassphrases() {
		if !strings.Contains(js, "'"+p+"'") {
			t.Errorf("%q is not on the page's list of common passwords", p)
		}
	}
}
