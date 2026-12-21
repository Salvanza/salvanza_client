package pbscommon

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"sync"
)

// NameChangeLine is the log line of one entry restored under another name
// (SetNameChangeCallback).
func NameChangeLine(archivePath, path string) string {
	return fmt.Sprintf("Name changed so that Windows accepts it: %s restored as %s", archivePath, path)
}

// NameChangesShown is how many name changes a restore's result lists; the
// log has them all.
const NameChangesShown = 20

// NameChanges collects the name changes of a restore for its result: the
// first NameChangesShown and how many there were. The zero value is ready.
// Safe for use from several goroutines.
type NameChanges struct {
	mu    sync.Mutex
	first []NameChange
	count int
}

// Add records one change.
func (c *NameChanges) Add(archivePath, path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.count++
	if len(c.first) < NameChangesShown {
		c.first = append(c.first, NameChange{ArchivePath: archivePath, Path: path})
	}
}

// Result is how many changes there were and the first of them.
func (c *NameChanges) Result() (int, []NameChange) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.count, append([]NameChange(nil), c.first...)
}

// Lines are the result as text: one line for each change shown, and, when
// there were more, more with their number (such as "and %d more, see the
// log").
func (c *NameChanges) Lines(more string) []string {
	n, first := c.Result()
	var out []string
	for _, ch := range first {
		out = append(out, ch.ArchivePath+" restored as "+ch.Path)
	}
	if n > len(first) {
		out = append(out, fmt.Sprintf(more, n-len(first)))
	}
	return out
}

// winNamesEverywhere makes extractions change names as on Windows on every
// system: for tests only.
var winNamesEverywhere = false

// SetNameChangeCallback makes the extraction tell fn of each entry it gives
// another name, because Windows refuses the one the backup has (a backup made
// on Linux or macOS restored on Windows, winnames.go): the entry's path in the
// archive and the path it is restored to. Each entry is told once; what is
// below a renamed folder keeps its own names and is not told. fn is called
// from the walk, one entry at a time. Call before Extract*.
func (pr *PXARReader) SetNameChangeCallback(fn func(archivePath, path string)) {
	pr.onNameChange = fn
}

// beginWinNames starts the names of an extraction: changed on Windows only.
// An archive made on Windows keeps names that end in a dot or space and
// device names, which were so on its disk.
func (pr *PXARReader) beginWinNames() {
	on := runtime.GOOS == "windows" || winNamesEverywhere
	pr.winSpan = winSpan{}
	pr.win.begin(on, on && pr.windowsMadeArchive(), pr.archiveHas, pr.onNameChange)
}

// unsafeArchivePath is isUnsafeArchivePath for an entry of this extraction.
// When names are changed as on Windows, a colon in a name becomes "_"
// (winnames.go), so "a:b" at the top is a name like "a_b", not a drive.
func (pr *PXARReader) unsafeArchivePath(p string) bool {
	if pr.win.on {
		p = strings.ReplaceAll(p, ":", "_")
	}
	return isUnsafeArchivePath(p)
}

// endWinNames forgets them, once the extraction is done.
func (pr *PXARReader) endWinNames() {
	pr.win.end()
	pr.winSpan = winSpan{}
}

// winSpan is the folder archiveHas looked in last: its archive path and the
// end of its span (-1 when it could not be found).
type winSpan struct {
	path string
	end  int64
	set  bool
}

// archiveHas reports whether the folder parent of the archive holds an entry
// called name, looked up in the folder's GOODBYE table as a selection is
// (findChildSpan), and its name read to be sure. false when it cannot be said.
func (pr *PXARReader) archiveHas(parent, name string) bool {
	end := pr.size
	if parent != "" {
		if !pr.winSpan.set || pr.winSpan.path != parent {
			pr.winSpan = winSpan{path: parent, end: -1, set: true}
			if _, e, _, err := pr.ResolveArchivePathBST(parent); err == nil {
				pr.winSpan.end = e
			}
		}
		if end = pr.winSpan.end; end < 0 {
			return false
		}
	}
	start, _, err := pr.findChildSpan(end, name)
	if err != nil {
		return false
	}
	return pr.filenameAt(start) == name
}

// filenameAt reads the FILENAME record at off: "" when there is none.
func (pr *PXARReader) filenameAt(off int64) string {
	var head [16]byte
	if off < 0 || off+16 > pr.size {
		return ""
	}
	if _, err := pr.ra.ReadAt(head[:], off); err != nil {
		return ""
	}
	if binary.LittleEndian.Uint64(head[0:8]) != PXAR_FILENAME {
		return ""
	}
	size := binary.LittleEndian.Uint64(head[8:16])
	if size <= 16 || size > 16+4096+1 || int64(size) > pr.size-off {
		return ""
	}
	data := make([]byte, size-16)
	if _, err := pr.ra.ReadAt(data, off+16); err != nil {
		return ""
	}
	return string(bytes.TrimRight(data, "\x00"))
}
