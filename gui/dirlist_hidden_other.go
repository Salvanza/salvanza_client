//go:build !windows && !darwin

package main

import (
	"io/fs"
	"strings"
)

// hiddenEntry reports an entry the GTK file chooser and the file managers
// hide by default: a name with a dot first.
func hiddenEntry(name string, info fs.FileInfo, err error) bool {
	return strings.HasPrefix(name, ".")
}
