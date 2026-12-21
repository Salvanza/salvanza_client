//go:build windows

package pbscommon

import (
	"os"
	"path/filepath"
	"testing"
)

// On Windows itself: a backup made on Linux, restored with the passes after
// the extraction, leaves only names Explorer opens by their normal path, none
// Windows would take for a device or strip a dot or space from, and no file
// with a data stream made of the part after a colon. The renamed folder gets
// its time from the backup.
func TestRestoreRenamesOnWindows(t *testing.T) {
	archive := winNamesArchive(t, winNamesFiles)
	for _, parallel := range []bool{false, true} {
		dest := t.TempDir()
		pr := NewPXARReader(archive)
		n := 0
		pr.SetNameChangeCallback(func(string, string) { n++ })
		rw := PathRewriter(func(p string) string { return filepath.Join(dest, filepath.FromSlash(p)) })
		var list *ExtractedList
		var err error
		if parallel {
			list, err = pr.ExtractListParallel(rw, nil, false, 3)
		} else {
			list, err = pr.ExtractList(rw, nil, false)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := (RestoreChoices{}).FinishRestoreOf(list, nil); err != nil {
			t.Fatal(err)
		}
		_ = list.Close()
		if n != 11 {
			t.Errorf("parallel=%v: %d changes told", parallel, n)
		}
		got := restoredTree(t, dest)
		if !sameTree(got, winNamesWant) {
			t.Errorf("parallel=%v: restored %q", parallel, got)
		}
		_ = filepath.Walk(dest, func(p string, fi os.FileInfo, err error) error {
			if err != nil || p == dest {
				return err
			}
			if hasReservedName(p) || hasTrailingDotOrSpace(p) {
				t.Errorf("parallel=%v: %s needs the \\\\?\\ form", parallel, p)
			}
			// The plain path, as Explorer uses it, reaches it.
			if _, err := os.Stat(p); err != nil {
				t.Errorf("parallel=%v: %v", parallel, err)
			}
			return nil
		})
		for _, there := range []string{"a", "q", "dir", "con.txt", "trail.", "LPT3.d"} {
			if _, err := os.Lstat(LongPath(filepath.Join(dest, there))); err == nil {
				t.Errorf("parallel=%v: %s is there", parallel, there)
			}
		}
		for _, d := range []string{"dir_x", "LPT3_.d", "lt_gt__.dir"} {
			if fi, err := os.Stat(filepath.Join(dest, d)); err != nil || !fi.IsDir() || !fi.ModTime().Equal(winNamesTime) {
				t.Errorf("parallel=%v: the folder %s: %v %v", parallel, d, fi, err)
			}
		}
	}
}
