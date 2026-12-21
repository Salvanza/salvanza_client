//go:build windows

package main

import (
	"io/fs"
	"syscall"

	"golang.org/x/sys/windows"
)

// userFolder is the account's own folder of kind (desktop, documents,
// downloads) where the system keeps it (it may be moved, to OneDrive say),
// or "".
func userFolder(home, kind string) string {
	var id *windows.KNOWNFOLDERID
	switch kind {
	case "desktop":
		id = windows.FOLDERID_Desktop
	case "documents":
		id = windows.FOLDERID_Documents
	case "downloads":
		id = windows.FOLDERID_Downloads
	default:
		return ""
	}
	p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY)
	if err != nil {
		return ""
	}
	return p
}

// hiddenEntry reports an entry File Explorer hides by default: one with the
// Hidden attribute (with or without System). A name with a dot first is no
// hidden item on Windows.
func hiddenEntry(name string, info fs.FileInfo, err error) bool {
	if err != nil || info == nil {
		return false
	}
	if d, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && d != nil {
		return d.FileAttributes&windows.FILE_ATTRIBUTE_HIDDEN != 0
	}
	return false
}
