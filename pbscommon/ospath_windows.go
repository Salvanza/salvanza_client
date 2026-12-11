//go:build windows

package pbscommon

import (
	"os"
	"path/filepath"
	"strings"
)

// OSPath returns the form of path to hand to Windows. Windows takes a name
// such as CON, NUL, COM1 or LPT1 (also with an extension, as nul.txt or
// com1.log) as a device wherever it appears in a path, and strips a trailing
// dot or space from every element, so a file or folder of such a name, made by
// Git Bash, WSL or a Linux program on a shared disk, cannot be reached by its
// normal path: "Cannot stat directory ... GetFileAttributesEx ... cannot find
// the file". Its \\?\ form turns that translation off and reaches the real
// entry. A path already in \\?\ form (also a VSS shadow copy path,
// \\?\GLOBALROOT\...) is never prefixed twice. Any other path comes back
// unchanged, so logs and messages keep the paths people know.
//
// The path is made absolute with plain string handling: filepath.Abs asks
// Windows (GetFullPathName), which turns such a path into the device itself.
func OSPath(path string) string {
	if path == "" || strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`) ||
		strings.HasPrefix(path, `//?/`) || strings.HasPrefix(path, `//./`) {
		return path
	}
	if !hasReservedName(path) && !hasTrailingDotOrSpace(path) {
		return path
	}
	return LongPath(path)
}

// LongPath always returns the \\?\ (or \\?\UNC\) form of path, made absolute
// with plain string handling. A walk of a whole tree uses it when any folder
// below may end in a dot or space (OSPath looks only at the path it is given).
func LongPath(path string) string {
	if path == "" || strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`) ||
		strings.HasPrefix(path, `//?/`) || strings.HasPrefix(path, `//./`) {
		return path
	}
	p := filepath.Clean(path)
	if !filepath.IsAbs(p) {
		wd, err := os.Getwd()
		if err != nil {
			return path
		}
		p = filepath.Join(wd, p)
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}

// AbsPath is filepath.Abs without Windows' tidying of the name: filepath.Abs
// calls GetFullPathName, which strips a trailing dot or space from every
// element, so a folder called "data." would come back as "data". An absolute
// path is only cleaned; a relative one is joined to the working folder.
func AbsPath(path string) (string, error) {
	if path == "" || strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`) {
		return filepath.Abs(path)
	}
	if !hasTrailingDotOrSpace(path) {
		return filepath.Abs(path)
	}
	p := filepath.Clean(path)
	if !filepath.IsAbs(p) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		p = filepath.Join(wd, p)
	}
	// Keep the exact name only when an entry of that exact name exists, so a
	// folder typed with a stray trailing space ("D:\Data ") still means
	// D:\Data, as it always has.
	if _, err := os.Lstat(LongPath(p)); err != nil {
		return filepath.Abs(path)
	}
	return p, nil
}

// hasTrailingDotOrSpace reports whether any element of path ends in a dot or
// a space (but is not the "." or ".." element itself). Win32 path
// normalisation strips those characters, so "notes." is looked up as "notes"
// and a Linux-made file of that name cannot be found; the \\?\ form is not
// normalised.
func hasTrailingDotOrSpace(path string) bool {
	start := 0
	for i := 0; i <= len(path); i++ {
		if i == len(path) || path[i] == '\\' || path[i] == '/' {
			if i > start {
				el := path[start:i]
				if el != "." && el != ".." {
					if last := el[len(el)-1]; last == '.' || last == ' ' {
						return true
					}
				}
			}
			start = i + 1
		}
	}
	return false
}

// hasReservedName reports whether any element of path is a Windows device
// name (see isReservedName).
func hasReservedName(path string) bool {
	start := 0
	for i := 0; i <= len(path); i++ {
		if i == len(path) || path[i] == '\\' || path[i] == '/' {
			if i > start && isReservedName(path[start:i]) {
				return true
			}
			start = i + 1
		}
	}
	return false
}

// isReservedName reports whether Windows takes name for a device: CON, PRN,
// AUX, NUL, COM0 to COM9, LPT0 to LPT9 (also with a superscript 1, 2 or 3),
// CONIN$ and CONOUT$, in any case, alone or before an extension, and with
// trailing spaces or dots ignored ("nul", "NUL.txt", "com1 .log").
func isReservedName(name string) bool {
	if i := strings.IndexByte(name, '.'); i >= 0 {
		name = name[:i]
	}
	name = strings.TrimRight(name, " ")
	switch strings.ToUpper(name) {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if len(name) < 4 {
		return false
	}
	head := strings.ToUpper(name[:3])
	if head != "COM" && head != "LPT" {
		return false
	}
	switch name[3:] {
	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "\u00b9", "\u00b2", "\u00b3":
		return true
	}
	return false
}
