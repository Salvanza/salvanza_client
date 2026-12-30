package main

import "strings"

// setFilePath is the full path of rel, a path under a set's folder with
// forward slashes as the backup stores it, as the system writes it:
// G:\Projects\Alpha\file1.txt for the folder G:\Projects or G:\Projects\,
// G:\Third\file4.txt for G:\, /home/ann/a.txt for /home/ann and /a.txt for /.
// A folder that starts with a drive letter or \\ is a Windows one, on any
// system, so the rule can be tested anywhere. The frontend has the same rule
// (frontend/src/components/setFilePath.mjs).
func setFilePath(folder, rel string) string {
	rel = strings.TrimLeft(rel, "/")
	if rel == "" {
		return folder
	}
	if isWindowsFolder(folder) {
		base := strings.ReplaceAll(strings.TrimRight(folder, `\/`), "/", `\`)
		return base + `\` + strings.ReplaceAll(rel, "/", `\`)
	}
	return strings.TrimRight(folder, "/") + "/" + rel
}

// isWindowsFolder: folder starts with a drive letter (C:) or \\ (a share,
// or the \\?\ form).
func isWindowsFolder(folder string) bool {
	if strings.HasPrefix(folder, `\\`) {
		return true
	}
	if len(folder) < 2 || folder[1] != ':' {
		return false
	}
	c := folder[0] | 0x20
	return c >= 'a' && c <= 'z'
}
