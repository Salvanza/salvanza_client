package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/salvanza/salvanza_client/gui/webui"
)

// placesOf is the user folder places in a listing, by kind.
func placesOf(t *testing.T, list []DirEntry) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, e := range list {
		if e.Place != "" {
			out[e.Place] = e.Path
		}
	}
	return out
}

// From the web page the places are the signed-in account's own folders,
// never the service's (SYSTEM's profile, root's home); none when that
// account cannot be found. The app keeps its own user's.
func TestPlacesOfTheSignedInAccount(t *testing.T) {
	home := t.TempDir()
	desk := filepath.Join(home, "Desk")
	docs := filepath.Join(home, "Docs")
	for _, d := range []string{desk, docs} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var asked actor
	defer func(f func(actor) (string, map[string]string)) { accountUserFolders = f }(accountUserFolders)
	accountUserFolders = func(who actor) (string, map[string]string) {
		asked = who
		if who.Account != "alice" {
			return "", nil
		}
		// Downloads is not there: left out.
		return home, map[string]string{"desktop": desk, "documents": docs, "downloads": filepath.Join(home, "Missing")}
	}
	a := &App{}
	alice := webActor("alice")
	alice.System = true
	list, err := a.listFolderPlacesFor(alice)
	if err != nil {
		t.Fatal(err)
	}
	got := placesOf(t, list)
	if got["home"] != home || got["desktop"] != desk || got["documents"] != docs || len(got) != 3 {
		t.Errorf("places %v", got)
	}
	if asked.Account != "alice" || !asked.System {
		t.Errorf("asked for %+v", asked)
	}
	if len(list) == 0 || list[0].Place != "home" {
		t.Errorf("home not first: %+v", list)
	}

	// An account not found: no user places at all, not the service's.
	list, err = a.listFolderPlacesFor(webActor("nobody"))
	if err != nil {
		t.Fatal(err)
	}
	if got := placesOf(t, list); len(got) != 0 {
		t.Errorf("places for an unknown account %v", got)
	}

	// The app: its own user's home, as before (where it has one).
	list, err = a.ListFolderPlaces()
	if err != nil {
		t.Fatal(err)
	}
	if own, err := os.UserHomeDir(); err == nil {
		if fi, serr := os.Stat(own); serr == nil && fi.IsDir() {
			if got := placesOf(t, list); got["home"] != filepath.Clean(own) {
				t.Errorf("app home %q, want %q", got["home"], own)
			}
		}
	}
}

// The web call carries whether the computer's own sign-in let the account in.
func TestWebActorCarriesSystemSignIn(t *testing.T) {
	c := webui.NewCaller("alice", "10.0.0.1", nil, nil)
	c.System = true
	if who := webActorOf(c); !who.System || who.Account != "alice" {
		t.Errorf("actor %+v", who)
	}
	c.System = false
	if webActorOf(c).System {
		t.Error("System set for another sign-in")
	}
}

// A User Shell Folders value: %USERPROFILE% is the account's profile; any
// other variable is not expanded here.
func TestExpandShellFolder(t *testing.T) {
	cases := map[string]string{
		`%USERPROFILE%\Desktop`:  `C:\Users\alice\Desktop`,
		`%userprofile%\Docs`:     `C:\Users\alice\Docs`,
		`D:\Redirected\Docs`:     `D:\Redirected\Docs`,
		`%OneDrive%\Desktop`:     "",
		`%USERPROFILE%\%TEMP%\x`: "",
		"":                       "",
		"  ":                     "",
	}
	for raw, want := range cases {
		if got := expandShellFolder(raw, `C:\Users\alice`); got != want {
			t.Errorf("%q: %q, want %q", raw, got, want)
		}
	}
}
