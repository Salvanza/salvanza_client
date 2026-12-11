package pbscommon

import (
	"fmt"
	"hash/maphash"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Two names that differ only in case (a.txt and A.txt) can both exist in a
// case-sensitive folder (a Linux or macOS backup, or a Windows folder with the
// case-sensitive flag), but not in an ordinary Windows folder: the second file
// would silently take the place of the first, or be taken for it. A restore
// that meets such a pair reports the second as failed, with the reason, instead
// of leaving it out as "already there and kept".

// caseFolds reports whether this system may treat names that differ only in
// case as one (an ordinary NTFS folder does).
const caseFolds = runtime.GOOS == "windows"

// caseClash says why the file about to be written at fullPath cannot be, when
// another file this restore wrote (noteCaseName) differs from it only in case
// and the folder holding them is not case sensitive: "" when there is no
// clash. Called from the walk, never from a worker.
func (pr *PXARReader) caseClash(fullPath string) string {
	if !caseFolds || pr.caseNames == nil {
		return ""
	}
	written, ok := pr.caseNames[maphash.String(pr.caseSeed, strings.ToLower(fullPath))]
	if !ok || written == maphash.String(pr.caseSeed, fullPath) {
		return ""
	}
	// Only the hashes of the names are kept (a map of millions of paths took
	// about 200 MB for a million files): the name written first is the one now
	// on disk, which a folder that folds case finds by either spelling.
	first, ok := onDiskSpelling(fullPath)
	if !ok {
		// Not on disk yet (a worker of a parallel extraction is writing it).
		dir := filepath.Dir(fullPath)
		if dirCaseSensitive(OSPath(dir)) {
			return ""
		}
		return fmt.Sprintf("%s differs only in case from another file of this restore and this folder is not case-sensitive: restore one of them to another folder, or make the folder case-sensitive first with fsutil file setCaseSensitiveInfo %s enable", fullPath, dir)
	}
	if first == fullPath {
		return ""
	}
	return caseClashNote(first, fullPath)
}

// caseClashNote says why fullPath cannot be written next to first, which
// differs from it only in case, unless the folder holding them is case
// sensitive.
func caseClashNote(first, fullPath string) string {
	dir, written, this := caseDifference(first, fullPath)
	if dirCaseSensitive(OSPath(dir)) {
		return "" // two different files there
	}
	// The name that cannot be restored first, then the one already written.
	return fmt.Sprintf("%s and %s differ only in case and this folder is not case-sensitive: restore one of them to another folder, or make the folder case-sensitive first with fsutil file setCaseSensitiveInfo %s enable", this, written, dir)
}

// noteCaseName records that this restore is about to write fullPath.
func (pr *PXARReader) noteCaseName(fullPath string) {
	if !caseFolds {
		return
	}
	if pr.caseNames == nil {
		pr.caseNames = make(map[uint64]uint64)
		pr.caseSeed = maphash.MakeSeed()
	}
	k := maphash.String(pr.caseSeed, strings.ToLower(fullPath))
	if _, ok := pr.caseNames[k]; !ok {
		pr.caseNames[k] = maphash.String(pr.caseSeed, fullPath)
	}
}

// onDiskSpelling returns path as the names on disk spell it, each name
// matched without regard to case (an exact match first), and false when some
// part of it is not there. For the rare name that clashes: it lists every
// folder on the way.
func onDiskSpelling(path string) (string, bool) {
	clean := filepath.Clean(path)
	vol := filepath.VolumeName(clean)
	sep := string(filepath.Separator)
	rest := clean[len(vol):]
	cur := vol
	if strings.HasPrefix(rest, sep) {
		cur += sep
		rest = rest[1:]
	} else if cur == "" {
		cur = "."
	}
	if rest == "" {
		return clean, true
	}
	for _, name := range strings.Split(rest, sep) {
		ents, err := os.ReadDir(OSPath(cur))
		if err != nil {
			return "", false
		}
		found := ""
		for _, e := range ents {
			if e.Name() == name {
				found = name
				break
			}
			if found == "" && strings.EqualFold(e.Name(), name) {
				found = e.Name()
			}
		}
		if found == "" {
			return "", false
		}
		cur = filepath.Join(cur, found)
	}
	if vol == "" && !strings.HasPrefix(clean, sep) {
		cur = filepath.Clean(cur)
	}
	return cur, true
}

// caseDifference finds where two paths that differ only in case first differ:
// the folder holding that name (the same in both) and the two spellings.
func caseDifference(p, q string) (dir, a, b string) {
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == '\\' || r == '/' })
	}
	ps, qs := split(p), split(q)
	sep := `\`
	if !strings.Contains(p, `\`) {
		sep = "/"
	}
	for i := 0; i < len(ps) && i < len(qs); i++ {
		if ps[i] != qs[i] {
			prefix := strings.TrimSuffix(p, strings.Join(ps[i:], sep))
			prefix = strings.TrimRight(prefix, `\/`)
			if prefix == "" {
				prefix = sep
			}
			return prefix, ps[i], qs[i]
		}
	}
	return p, p, q
}
