package pbscommon

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/dchest/siphash"
)

// winNamesFiles is a backup made on Linux, with names Windows refuses: the
// archive path of each file and its content.
var winNamesFiles = map[string]string{
	"plain.txt":       "plain",
	"a:b.txt":         "colon",
	"a_b.txt":         "real a_b",
	"q*m?.txt":        "chars",
	`back\slash.txt`:  "backslash",
	"con.txt":         "device",
	"trail.":          "dot",
	"sp ace ":         "space",
	"ctl\x01x.txt":    "control",
	"dir:x/inner.txt": "inner",
	"dir:x/nul.log":   "device below",
	"LPT3.d/file1":    "device folder",
	"lt<gt>|.dir/a.b": "chars folder",
}

// winNamesWant is what a restore on Windows makes of it, by path below the
// destination.
var winNamesWant = map[string]string{
	"plain.txt":       "plain",
	"a_b (2).txt":     "colon",
	"a_b.txt":         "real a_b",
	"q_m_.txt":        "chars",
	"back_slash.txt":  "backslash",
	"con_.txt":        "device",
	"trail_":          "dot",
	"sp ace_":         "space",
	"ctl_x.txt":       "control",
	"dir_x/inner.txt": "inner",
	"dir_x/nul_.log":  "device below",
	"LPT3_.d/file1":   "device folder",
	"lt_gt__.dir/a.b": "chars folder",
}

// winNamesTime is the time of every file and folder of the backup.
var winNamesTime = time.Date(2021, 3, 4, 5, 6, 7, 0, time.UTC)

// winNamesArchive makes an archive of files, whose names need not be possible
// on this system: it is made with others of the same length, which are then
// replaced, and the folders' GOODBYE tables made again for the real names (as
// a backup made on Linux has them). Each changed name is at least five bytes.
func winNamesArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	src := t.TempDir()
	stand := map[string]string{} // real name to the one it is made with
	var dirs []string
	for p, content := range files {
		parts := strings.Split(p, "/")
		for i, n := range parts {
			if windowsNameFor(n, false) != n {
				if _, ok := stand[n]; !ok {
					if len(n) < 5 {
						t.Fatalf("%q is too short", n)
					}
					stand[n] = fmt.Sprintf("w%02dw", len(stand)) + strings.Repeat("z", len(n)-4)
				}
				parts[i] = stand[n]
			}
		}
		full := filepath.Join(src, filepath.Join(parts...))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		for d := filepath.Dir(full); d != src; d = filepath.Dir(d) {
			dirs = append(dirs, d)
		}
	}
	_ = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			_ = os.Chtimes(p, winNamesTime, winNamesTime)
		}
		return nil
	})
	for _, d := range dirs {
		_ = os.Chtimes(d, winNamesTime, winNamesTime)
	}
	archive, _ := writeTestArchive(t, src, false)
	for real, fake := range stand {
		if bytes.Count(archive, []byte(fake)) != 1 {
			t.Fatalf("%q is %d times in the archive", fake, bytes.Count(archive, []byte(fake)))
		}
		archive = bytes.ReplaceAll(archive, []byte(fake), []byte(real))
	}
	rehashGoodbyes(t, archive)
	// Made on Linux: the top folder has a real mode and owner, not the
	// placeholder ones of a Windows backup (RecordsNoPermissions).
	le := binary.LittleEndian
	for pos := 0; pos+16 <= len(archive); pos += int(le.Uint64(archive[pos+8:])) {
		if typ := le.Uint64(archive[pos:]); typ == PXAR_ENTRY || typ == PXAR_ENTRY_V1 {
			le.PutUint64(archive[pos+16:], le.Uint64(archive[pos+16:])&^0o7777|0o755)
			le.PutUint32(archive[pos+32:], 0)
			le.PutUint32(archive[pos+36:], 0)
			break
		}
	}
	if NewPXARReader(archive).RecordsNoPermissions() {
		t.Fatal("the archive reads as one made on Windows")
	}
	return archive
}

// rehashGoodbyes makes every GOODBYE table of archive again for the names its
// entries have now.
func rehashGoodbyes(t *testing.T, archive []byte) {
	t.Helper()
	le := binary.LittleEndian
	for pos := 0; pos+16 <= len(archive); {
		typ, size := le.Uint64(archive[pos:]), int(le.Uint64(archive[pos+8:]))
		if size < 16 || pos+size > len(archive) {
			t.Fatalf("a record of %d bytes at %d", size, pos)
		}
		if typ == PXAR_GOODBYE {
			n := (size-16)/24 - 1
			items := make([]GoodByeItem, n)
			for i := range items {
				at := pos + 16 + 24*i
				it := GoodByeItem{offset: le.Uint64(archive[at+8:]), len: le.Uint64(archive[at+16:])}
				start := pos - int(it.offset)
				if le.Uint64(archive[start:]) != PXAR_FILENAME {
					t.Fatalf("no FILENAME at %d", start)
				}
				l := int(le.Uint64(archive[start+8:]))
				name := bytes.TrimRight(archive[start+16:start+l], "\x00")
				it.hash = siphash.Hash(siphashKey0, siphashKey1, name)
				items[i] = it
			}
			sort.Slice(items, func(i, j int) bool { return items[i].hash < items[j].hash })
			tree := make([]GoodByeItem, n)
			if n > 0 {
				ca_make_bst(items, &tree)
			}
			for i, it := range tree {
				at := pos + 16 + 24*i
				le.PutUint64(archive[at:], it.hash)
				le.PutUint64(archive[at+8:], it.offset)
				le.PutUint64(archive[at+16:], it.len)
			}
		}
		pos += size
	}
}

// restoredTree is every file below dir with its content, by slash path.
func restoredTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// failedWhy is why each entry failed.
func failedWhy(files []PXARExtractedFile) string {
	var out []string
	for _, f := range files {
		if f.Skipped && !f.Expected {
			out = append(out, f.Path+": "+f.SkipReason())
		}
	}
	return strings.Join(out, "; ")
}

func sameTree(got, want map[string]string) bool {
	if len(got) != len(want) {
		return false
	}
	for k, v := range want {
		if got[k] != v {
			return false
		}
	}
	return true
}

// useWinNames changes names as on Windows for the test, on every system.
func useWinNames(t *testing.T) {
	if runtime.GOOS != "windows" {
		winNamesEverywhere = true
		t.Cleanup(func() { winNamesEverywhere = false })
	}
}

// renameExtract restores archive to dest with the changes told.
func renameExtract(t *testing.T, archive []byte, dest string, parallel bool, kinds OverwriteKinds) ([]PXARExtractedFile, []NameChange) {
	t.Helper()
	pr := NewPXARReader(archive)
	var told []NameChange
	pr.SetNameChangeCallback(func(a, p string) { told = append(told, NameChange{a, p}) })
	files, err := extractSome(t, pr, nil, dest, parallel, kinds)
	if err != nil {
		t.Fatal(err)
	}
	return files, told
}

// Every file of a backup made on Linux is restored, under a name Windows
// takes; each change is told once, the folder's and not what is below it; and
// a second restore to the same place finds every entry under the same name.
func TestRestoreRenamesForWindows(t *testing.T) {
	useWinNames(t)
	archive := winNamesArchive(t, winNamesFiles)
	for _, parallel := range []bool{false, true} {
		for _, kinds := range []OverwriteKinds{{}, OverwriteAll()} {
			name := fmt.Sprintf("parallel=%v overwrite=%v", parallel, kinds.Any())
			dest := t.TempDir()
			files, told := renameExtract(t, archive, dest, parallel, kinds)
			if got := failedNames(files); got != "" {
				t.Errorf("%s: failed %s: %s", name, got, failedWhy(files))
			}
			if got := restoredTree(t, dest); !sameTree(got, winNamesWant) {
				t.Errorf("%s: restored %q", name, got)
			}
			changed := map[string]string{}
			for _, c := range told {
				rel, _ := filepath.Rel(dest, c.Path)
				if _, twice := changed[c.ArchivePath]; twice {
					t.Errorf("%s: %s told twice", name, c.ArchivePath)
				}
				changed[c.ArchivePath] = filepath.ToSlash(rel)
			}
			want := map[string]string{
				"a:b.txt": "a_b (2).txt", "q*m?.txt": "q_m_.txt", `back\slash.txt`: "back_slash.txt",
				"con.txt": "con_.txt", "trail.": "trail_", "sp ace ": "sp ace_", "ctl\x01x.txt": "ctl_x.txt",
				"dir:x": "dir_x", "dir:x/nul.log": "dir_x/nul_.log", "LPT3.d": "LPT3_.d", "lt<gt>|.dir": "lt_gt__.dir",
			}
			if !sameTree(changed, want) {
				t.Errorf("%s: told %q", name, changed)
			}
			// The results carry the archive path with the new path, which the
			// passes after the extraction (times, attributes, ACLs) use.
			for _, f := range files {
				if f.ArchivePath == "dir:x" && (filepath.Base(f.Path) != "dir_x" || !f.IsDir) {
					t.Errorf("%s: the folder's result: %+v", name, f)
				}
				if f.ArchivePath == "con.txt" && filepath.Base(f.Path) != "con_.txt" {
					t.Errorf("%s: the file's result: %+v", name, f)
				}
			}
			if fi, err := os.Stat(filepath.Join(dest, "con_.txt")); err != nil || !fi.ModTime().Equal(winNamesTime) {
				t.Errorf("%s: the renamed file's time: %v %v", name, fi, err)
			}

			// Again, to the same place: the same names, kept or replaced, never
			// a third one beside them.
			files, told = renameExtract(t, archive, dest, parallel, kinds)
			if got := failedNames(files); got != "" {
				t.Errorf("%s, again: failed %s", name, got)
			}
			if got := restoredTree(t, dest); !sameTree(got, winNamesWant) {
				t.Errorf("%s, again: restored %q", name, got)
			}
			kept := 0
			for _, f := range files {
				if f.Skipped && f.Expected {
					kept++
				}
			}
			if kinds.Any() && kept != 0 || !kinds.Any() && kept != len(winNamesFiles) {
				t.Errorf("%s, again: %d kept", name, kept)
			}
			if len(told) != len(want) {
				t.Errorf("%s, again: told %d", name, len(told))
			}
		}
	}
}

// A file of the destination that has the name an entry gets is taken for it,
// as one of the entry's own name would be: kept without overwriting, replaced
// with it. One that has the name of another entry of the backup never is.
func TestRestoreRenamedOverWhatIsThere(t *testing.T) {
	useWinNames(t)
	archive := winNamesArchive(t, winNamesFiles)
	for _, kinds := range []OverwriteKinds{{}, OverwriteAll()} {
		dest := t.TempDir()
		writeFiles(t, dest, map[string]string{"q_m_.txt": "mine", "a_b (3).txt": "mine too"})
		files, _ := renameExtract(t, archive, dest, false, kinds)
		if got := failedNames(files); got != "" {
			t.Errorf("overwrite=%v: failed %s", kinds.Any(), got)
		}
		got := restoredTree(t, dest)
		wantMine := "mine"
		if kinds.Any() {
			wantMine = "chars"
		}
		if got["q_m_.txt"] != wantMine || got["a_b (2).txt"] != "colon" || got["a_b (3).txt"] != "mine too" || got["a_b.txt"] != "real a_b" {
			t.Errorf("overwrite=%v: %q", kinds.Any(), got)
		}
	}
}

// A selection of a renamed entry, or of a file below a renamed folder.
func TestRestoreRenamedSelected(t *testing.T) {
	useWinNames(t)
	archive := winNamesArchive(t, winNamesFiles)
	for _, parallel := range []bool{false, true} {
		dest := t.TempDir()
		pr := NewPXARReader(archive)
		files, err := extractSome(t, pr, []string{"dir:x/nul.log", "a:b.txt"}, dest, parallel, OverwriteKinds{})
		if err != nil {
			t.Fatal(err)
		}
		if got := failedNames(files); got != "" {
			t.Errorf("parallel=%v: failed %s", parallel, got)
		}
		got := restoredTree(t, dest)
		if !sameTree(got, map[string]string{"dir_x/nul_.log": "device below", "a_b (2).txt": "colon"}) {
			t.Errorf("parallel=%v: %q", parallel, got)
		}
	}
}
