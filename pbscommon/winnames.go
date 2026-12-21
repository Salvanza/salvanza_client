package pbscommon

import (
	"hash/maphash"
	"path/filepath"
	"strconv"
	"strings"
)

// A backup made on Linux or macOS may hold names Windows refuses: a backslash,
// colon, asterisk, question mark, double quote, less than or greater than sign,
// vertical bar or control character anywhere in the name, a dot or space at
// its end, or a device name (CON, PRN, AUX, NUL, COM0 to COM9, LPT0 to LPT9,
// alone or before an extension). A restore on Windows gives such an entry a
// name Windows takes (windowsNameFor), so nothing is lost, and reports each
// change (SetNameChangeCallback). A folder renamed so keeps what is below it.
//
// The name an entry gets depends on the backup only, never on what is at the
// destination: restoring the same backup again gives every entry the same name,
// so an entry renamed by an earlier restore is found there as itself (kept, or
// replaced with overwriting on), and a file of the destination that has the new
// name by chance is taken for the entry as any file of the entry's name would
// be. A name another entry of the same folder of the backup has is never given
// (" (2)", " (3)" are added), so a renamed entry never takes the place of
// another one.

// windowsRefusedChars are the characters Windows refuses in a name, beside the
// control characters (below 0x20) and the slash, which no archive name holds.
const windowsRefusedChars = `\:*?"<>|`

// windowsNameFor returns name as Windows takes it: every refused character
// (and control character) becomes "_", a dot or space at the end becomes "_",
// and a device name gets "_" after its base name ("con.txt" becomes
// "con_.txt", "aux" becomes "aux_"). keepExact keeps a dot or space at the end
// and a device name: an archive made on Windows had them so on its disk, and
// they are made again with their exact names (through the \\?\ form). The
// name is worked on byte by byte: every character changed is ASCII, so a name
// that is not valid UTF-8 keeps its other bytes as they are.
func windowsNameFor(name string, keepExact bool) string {
	var b []byte
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x20 || strings.IndexByte(windowsRefusedChars, c) >= 0 {
			if b == nil {
				b = []byte(name)
			}
			b[i] = '_'
		}
	}
	if b != nil {
		name = string(b)
	}
	if keepExact || name == "" {
		return name
	}
	if last := name[len(name)-1]; last == '.' || last == ' ' {
		name = name[:len(name)-1] + "_"
	}
	if isReservedName(name) {
		if i := strings.IndexByte(name, '.'); i >= 0 {
			name = name[:i] + "_" + name[i:]
		} else {
			name += "_"
		}
	}
	return name
}

// numberedName is name with " (n)" before its extension (the part from its
// last dot, when that dot is not its first character): "a_b.txt" becomes
// "a_b (2).txt", "a_b" becomes "a_b (2)".
func numberedName(name string, n int) string {
	suffix := " (" + strconv.Itoa(n) + ")"
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		return name[:i] + suffix + name[i:]
	}
	return name + suffix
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

// NameChange is one entry a restore gave another name: its path in the
// archive and the path it was restored to.
type NameChange struct {
	ArchivePath string `json:"archive_path"`
	Path        string `json:"path"`
}

// winNames gives the entries of one extraction the names Windows takes. The
// zero value changes nothing. Touched only by the walk.
type winNames struct {
	on        bool
	keepExact bool
	seed      maphash.Seed
	// claims are the names given: the hash of the folder's archive path and
	// the name (in upper case, as Windows compares names) to the hash of the
	// archive path of the entry that has it (never 0).
	claims map[uint64]uint64
	// inArchive reports whether the folder parent of the archive holds an
	// entry called name (nil: none is known).
	inArchive func(parent, name string) bool
	// report is told of each name given, once (nil: nobody is).
	report func(archivePath, path string)
}

// begin starts an extraction. on: the names are changed (a restore on
// Windows).
func (w *winNames) begin(on, keepExact bool, inArchive func(parent, name string) bool, report func(archivePath, path string)) {
	*w = winNames{on: on, keepExact: keepExact, seed: maphash.MakeSeed(), inArchive: inArchive, report: report}
}

// end forgets the names given.
func (w *winNames) end() { *w = winNames{} }

// maxNumbered bounds the numbers tried for one name.
const maxNumbered = 100000

// diskName is the name the entry archivePath (whose last name is raw, in the
// folder parent) gets on disk, and whether it was given only now. The same
// entry always gets the same name in one extraction. With onlyGiven, a name
// not given before is not given now: raw comes back.
func (w *winNames) diskName(parent, archivePath, raw string, onlyGiven bool) (string, bool) {
	safe := windowsNameFor(raw, w.keepExact)
	if safe == raw {
		return raw, false
	}
	if w.claims == nil {
		if onlyGiven {
			return raw, false
		}
		w.claims = make(map[uint64]uint64)
	}
	me := maphash.String(w.seed, archivePath) | 1
	cand := safe
	for n := 2; ; n++ {
		k := maphash.String(w.seed, parent+"\x00"+strings.ToUpper(cand))
		c, claimed := w.claims[k]
		if claimed && c == me {
			return cand, false
		}
		if !claimed && (w.inArchive == nil || !w.inArchive(parent, cand)) || n > maxNumbered {
			if onlyGiven {
				return raw, false // it would get this one: it has none yet
			}
			w.claims[k] = me
			return cand, true
		}
		cand = numberedName(safe, n)
	}
}

// isPathSep reports whether c separates the names of a Windows path.
func isPathSep(c byte) bool { return c == '\\' || c == '/' }

// winParts are the names a raw archive name makes in a Windows path joined
// with filepath.Join: a backslash in it separates two, and "." and empty ones
// are dropped.
func winParts(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, `\`) {
		if p != "" && p != "." {
			out = append(out, p)
		}
	}
	return out
}

// cutNames takes the names parts off the end of path: what is before them
// (without the separator), whether a separator was there, and whether path
// ends with them. The beginning of a \\?\ or \\.\ path and a drive (C:) are
// never taken.
func cutNames(path string, parts []string) (rest string, sep, ok bool) {
	if len(parts) == 0 {
		return "", false, false
	}
	for j := len(parts) - 1; j >= 0; j-- {
		k := strings.LastIndexAny(path, `\/`)
		if path[k+1:] != parts[j] {
			return "", false, false
		}
		if k < 0 {
			if j != 0 || len(path) == 2 && path[1] == ':' {
				return "", false, false
			}
			return "", false, true
		}
		if k < 4 && (strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`)) {
			return "", false, false
		}
		path = path[:k]
	}
	return path, true, true
}

// path returns fullPath, where the entry archivePath is restored, with the
// names that come from the archive changed as Windows takes them. Those are the
// names at its end that are the archive's (a restore may leave out the
// folders above the selection, and puts the destination before them); a name
// given before (as the rewriter of an overwrite choice did) is known again.
// fullPath comes back as it is when no name changes.
func (w *winNames) path(archivePath, fullPath string) string {
	if !w.on || archivePath == "" || fullPath == "" {
		return fullPath
	}
	names := strings.Split(archivePath, "/")
	ends := make([]int, len(names))
	pos := 0
	for i, n := range names {
		pos += len(n)
		ends[i] = pos
		pos++
	}
	parentOf := func(i int) string {
		if i == 0 {
			return ""
		}
		return archivePath[:ends[i-1]]
	}
	// From the end: which names of the archive are in fullPath, and what is
	// before each.
	type hit struct {
		disk  string // its name on disk
		fresh bool   // given now
	}
	hits := make([]hit, len(names))
	rest, sep, first := fullPath, false, len(names)
	changed := false
	for i := len(names) - 1; i >= 0; i-- {
		raw := names[i]
		r, s, ok := cutNames(rest, winParts(raw))
		disk, fresh := raw, false
		if ok {
			disk, fresh = w.diskName(parentOf(i), archivePath[:ends[i]], raw, false)
		} else {
			// Perhaps the name given before is there.
			if disk, _ = w.diskName(parentOf(i), archivePath[:ends[i]], raw, true); disk == raw {
				break
			}
			if r, s, ok = cutNames(rest, []string{disk}); !ok {
				break
			}
		}
		hits[i] = hit{disk, fresh}
		rest, sep, first = r, s, i
		if disk != raw {
			changed = true
		}
	}
	if !changed {
		return fullPath
	}
	var b strings.Builder
	b.WriteString(rest)
	for i := first; i < len(names); i++ {
		if i > first || sep {
			b.WriteByte(filepath.Separator)
		}
		b.WriteString(hits[i].disk)
		if hits[i].fresh && w.report != nil {
			w.report(archivePath[:ends[i]], b.String())
		}
	}
	return b.String()
}

// diskNames are the names of archivePath as path gave them on disk; a name
// path has not changed stays as it is.
func (w *winNames) diskNames(archivePath string) []string {
	names := strings.Split(archivePath, "/")
	if !w.on || w.claims == nil {
		return names
	}
	out := make([]string, len(names))
	pos := 0
	for i, n := range names {
		parent := ""
		if i > 0 {
			parent = archivePath[:pos-1]
		}
		pos += len(n)
		out[i], _ = w.diskName(parent, archivePath[:pos], n, true)
		pos++
	}
	return out
}
