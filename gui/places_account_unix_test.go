//go:build !windows

package main

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"testing"
)

// On Linux and macOS the web page's account is looked up by name only for
// the computer's own sign-in; its folders come from its own home (and on
// Linux its own user-dirs.dirs), not the service's environment.
func TestSystemAccountUserFoldersUnix(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	dirs := "XDG_DESKTOP_DIR=\"$HOME/Bureau\"\nXDG_DOWNLOAD_DIR=\"$HOME/Telechargements\"\n"
	if err := os.WriteFile(filepath.Join(home, ".config", "user-dirs.dirs"), []byte(dirs), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // the service's own: not read
	defer func(f func(string) (*user.User, error)) { lookupAccount = f }(lookupAccount)
	lookupAccount = func(name string) (*user.User, error) {
		switch name {
		case "alice":
			return &user.User{Username: name, HomeDir: home}, nil
		case "rooted":
			return &user.User{Username: name, HomeDir: "/"}, nil
		}
		return nil, errors.New("unknown user")
	}
	alice := webActor("alice")
	if h, _ := systemAccountUserFolders(alice); h != "" {
		t.Errorf("a sign-in that is not the computer's own: %q", h)
	}
	alice.System = true
	h, f := systemAccountUserFolders(alice)
	if h != home {
		t.Fatalf("home %q", h)
	}
	wantDesk, wantDown := filepath.Join(home, "Desktop"), filepath.Join(home, "Downloads")
	if runtime.GOOS == "linux" {
		wantDesk, wantDown = filepath.Join(home, "Bureau"), filepath.Join(home, "Telechargements")
	}
	if f["desktop"] != wantDesk || f["downloads"] != wantDown || f["documents"] != filepath.Join(home, "Documents") {
		t.Errorf("folders %v", f)
	}
	for _, name := range []string{"bob", "rooted", ""} {
		who := webActor(name)
		who.System = true
		if h, _ := systemAccountUserFolders(who); h != "" {
			t.Errorf("%q: home %q", name, h)
		}
	}
}
