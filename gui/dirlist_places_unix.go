//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
)

// userFolder is the account's own folder of kind (desktop, documents,
// downloads): on Linux where its user-dirs.dirs puts it (xdg-user-dirs,
// as the GTK file chooser reads it), else the usual name in home.
func userFolder(home, kind string) string {
	names := map[string]string{"desktop": "Desktop", "documents": "Documents", "downloads": "Downloads"}
	keys := map[string]string{"desktop": "XDG_DESKTOP_DIR", "documents": "XDG_DOCUMENTS_DIR", "downloads": "XDG_DOWNLOAD_DIR"}
	if names[kind] == "" {
		return ""
	}
	if runtime.GOOS == "linux" {
		config := os.Getenv("XDG_CONFIG_HOME")
		if config == "" {
			config = filepath.Join(home, ".config")
		}
		if data, err := os.ReadFile(filepath.Join(config, "user-dirs.dirs")); err == nil {
			if p, ok := xdgUserDir(string(data), keys[kind], home); ok {
				return p
			}
		}
	}
	return filepath.Join(home, names[kind])
}
