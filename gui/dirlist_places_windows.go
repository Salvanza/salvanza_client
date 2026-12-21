//go:build windows

package main

import (
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// defaultShellFolderName is the usual name in a Windows profile of the
// desktop, documents and downloads folders.
var defaultShellFolderName = map[string]string{"desktop": "Desktop", "documents": "Documents", "downloads": "Downloads"}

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

// shellFolderValues are the value names of the desktop, documents and
// downloads folders in an account's (User) Shell Folders key.
var shellFolderValues = map[string]string{
	"desktop":   "Desktop",
	"documents": "Personal",
	"downloads": "{374DE290-123F-4565-9164-39C4925E467B}",
}

// systemAccountUserFolders is accountUserFolders on Windows: the profile
// folder of the account signed in to the web page (by its SID from the
// sign-in's logon token, never found from a name, which with a directory
// sign-in could be another person's: ProfileList\<SID>), and its desktop,
// documents and downloads where its own registry puts them (moved to OneDrive
// or a server, say: HKEY_USERS\<SID>, there while the account is signed in on
// the computer, never loaded for this), else the usual names in the profile.
// Nothing without a SID or a profile.
func systemAccountUserFolders(who actor) (string, map[string]string) {
	if !validUserSID(who.SID) {
		return "", nil
	}
	profile := profileOfSID(who.SID)
	if profile == "" {
		return "", nil
	}
	folders := map[string]string{}
	user := readShellFolders(who.SID, "User Shell Folders")
	plain := readShellFolders(who.SID, "Shell Folders")
	for kind, value := range shellFolderValues {
		p := expandShellFolder(user[value], profile)
		if p == "" || !filepath.IsAbs(p) {
			p = plain[value]
		}
		if p == "" || !filepath.IsAbs(p) || strings.Contains(p, "%") {
			p = filepath.Join(profile, defaultShellFolderName[kind])
		}
		folders[kind] = filepath.Clean(p)
	}
	return profile, folders
}

// profileOfSID is the profile folder of the account with sid
// (ProfileList\<sid>\ProfileImagePath), or "".
func profileOfSID(sid string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\`+sid, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue("ProfileImagePath")
	if err != nil || v == "" {
		return ""
	}
	// %SystemDrive% and the like: the same for every account.
	if exp, err := registry.ExpandString(v); err == nil {
		v = exp
	}
	if !filepath.IsAbs(v) || strings.Contains(v, "%") {
		return ""
	}
	return filepath.Clean(v)
}

// readShellFolders reads the folder values of HKEY_USERS\<sid>\...\Explorer\
// <key>, unexpanded (nothing when the hive is not loaded).
func readShellFolders(sid, key string) map[string]string {
	out := map[string]string{}
	k, err := registry.OpenKey(registry.USERS, sid+`\Software\Microsoft\Windows\CurrentVersion\Explorer\`+key, registry.QUERY_VALUE)
	if err != nil {
		return out
	}
	defer k.Close()
	for _, value := range shellFolderValues {
		if v, _, err := k.GetStringValue(value); err == nil {
			out[value] = strings.TrimSpace(v)
		}
	}
	return out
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
