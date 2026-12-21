//go:build darwin

package main

import (
	"io/fs"
	"strings"
	"syscall"
)

// ufHidden is the BSD file flag Finder hides an entry for (UF_HIDDEN).
const ufHidden = 0x8000

// hiddenEntry reports an entry Finder and the Open panel hide by default: a
// name with a dot first, or one with the hidden flag (chflags hidden).
func hiddenEntry(name string, info fs.FileInfo, err error) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if err != nil || info == nil {
		return false
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		return st.Flags&ufHidden != 0
	}
	return false
}
