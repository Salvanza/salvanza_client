//go:build !windows

package main

import (
	"os"
	"os/user"
	"path/filepath"
	"runtime"
)

// userFolder is the account's own folder of kind (desktop, documents,
// downloads): on Linux where its user-dirs.dirs puts it (xdg-user-dirs,
// as the GTK file chooser reads it), else the usual name in home.
func userFolder(home, kind string) string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	return userFolderIn(home, config, kind)
}

// userFolderIn is userFolder with the account's configuration folder given
// (where its user-dirs.dirs is).
func userFolderIn(home, config, kind string) string {
	names := map[string]string{"desktop": "Desktop", "documents": "Documents", "downloads": "Downloads"}
	keys := map[string]string{"desktop": "XDG_DESKTOP_DIR", "documents": "XDG_DOCUMENTS_DIR", "downloads": "XDG_DOWNLOAD_DIR"}
	if names[kind] == "" {
		return ""
	}
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile(filepath.Join(config, "user-dirs.dirs")); err == nil { // #nosec G304 G703 -- the account's own xdg user-dirs.dirs, a fixed name, read only
			if p, ok := xdgUserDir(string(data), keys[kind], home); ok {
				return p
			}
		}
	}
	return filepath.Join(home, names[kind])
}

// lookupAccount finds an account of this computer by name (a variable for
// tests).
var lookupAccount = user.Lookup

// systemAccountUserFolders is accountUserFolders on Linux and macOS: the
// home folder the user database gives the account signed in to the web page
// by this computer's own sign-in, and its desktop, documents and downloads
// there (on Linux as its own user-dirs.dirs puts them; the service's own
// XDG_CONFIG_HOME is not the account's). Nothing for another sign-in (the web
// password, a directory: its name may be another person's here), an account
// not found, or one whose home is the system's root.
func systemAccountUserFolders(who actor) (string, map[string]string) {
	if !who.System || who.Account == "" {
		return "", nil
	}
	u, err := lookupAccount(who.Account)
	if err != nil || u == nil {
		return "", nil
	}
	home := filepath.Clean(u.HomeDir)
	if u.HomeDir == "" || !filepath.IsAbs(home) || home == "/" {
		return "", nil
	}
	folders := map[string]string{}
	for _, kind := range []string{"desktop", "documents", "downloads"} {
		folders[kind] = userFolderIn(home, filepath.Join(home, ".config"), kind)
	}
	return home, folders
}
