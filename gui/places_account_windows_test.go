//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The account this test runs as, looked up by its SID as a web sign-in's
// would be: its profile is its home, and its folders are absolute.
func TestSystemAccountUserFoldersWindows(t *testing.T) {
	u, err := processTokenUser()
	if err != nil {
		t.Skip(err)
	}
	who := webActor("me")
	who.SID = u.User.Sid.String()
	home, folders := systemAccountUserFolders(who)
	own, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if !strings.EqualFold(home, filepath.Clean(own)) {
		t.Errorf("profile %q, want %q", home, own)
	}
	for _, kind := range []string{"desktop", "documents", "downloads"} {
		if p := folders[kind]; !filepath.IsAbs(p) {
			t.Errorf("%s: %q", kind, p)
		}
	}
	who.SID = ""
	if h, _ := systemAccountUserFolders(who); h != "" {
		t.Errorf("without a SID: %q", h)
	}
	who.SID = `S-1-5-21-1\..\x`
	if h, _ := systemAccountUserFolders(who); h != "" {
		t.Errorf("a SID with a path: %q", h)
	}
}
