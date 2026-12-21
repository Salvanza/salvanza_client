//go:build unix

package pbscommon

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// dirModeBits is what a folder's mode is compared on: the permission bits,
// setgid and sticky. Setuid is not put back by a user's restore.
const dirModeBits = os.ModePerm | os.ModeSetgid | os.ModeSticky

// A user restores a tree whose folders have a mix of modes into an empty
// folder: a whole restore, the same with the parallel extraction, and one
// file deep inside it alone (the folder tree's lone file rules). Every folder
// the restore creates must come back with its recorded mode, group write
// (0775), setgid (2775) and sticky (1777) included, whatever the umask, and a
// folder without owner write (0555) must still receive its contents first.
// It was found on a real restore: l1, recorded 0775, came back 0755 (the
// mode MkdirAll made it with under umask 022), because a user's restore only
// ever took bits away from a folder.
func TestFinishDirsCreatedFoldersGetRecordedMode(t *testing.T) {
	src := t.TempDir()
	unlockOnCleanup(t, src)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const lone = "l1/l2/l3/l4/l5/target.txt"
	dirs := []struct {
		path string
		mode os.FileMode
	}{
		{"l1", 0o775},
		{"l1/l2", 0o750},
		{"l1/l2/l3", os.ModeSetgid | 0o775},
		{"l1/l2/l3/l4", 0o700},
		{"l1/l2/l3/l4/l5", 0o555},
		{"l1/other", 0o777},
		{"l1/l2/shared", os.ModeSticky | 0o777},
		{"l1/l2/sg", os.ModeSetgid | 0o750},
	}
	for _, d := range dirs {
		must(os.MkdirAll(filepath.Join(src, filepath.FromSlash(d.path)), 0o700))
	}
	for _, f := range []string{lone, "l1/sib1.txt", "l1/l2/sib2.txt", "l1/l2/l3/l4/sib4.txt",
		"l1/other/o.txt", "l1/l2/shared/s.txt", "l1/l2/sg/g.txt"} {
		must(os.WriteFile(filepath.Join(src, filepath.FromSlash(f)), []byte(f), 0o644))
	}
	// Deepest first, so that a read-only folder is closed after its contents.
	recorded := map[string]os.FileMode{}
	for i := len(dirs) - 1; i >= 0; i-- {
		p := filepath.Join(src, filepath.FromSlash(dirs[i].path))
		if os.Chmod(p, dirs[i].mode) != nil {
			// The BSDs refuse setgid on a folder whose group the user is
			// not in: the test then checks what the file system allowed.
			must(os.Chmod(p, dirs[i].mode&^os.ModeSetgid))
		}
		fi, err := os.Lstat(p)
		must(err)
		recorded[dirs[i].path] = fi.Mode() & dirModeBits
	}
	pxar, _, _ := writePosixArchive(t, src)

	check := func(name, dest string, res []PXARExtractedFile, err error, only func(string) bool) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, f := range res {
			if f.Skipped {
				t.Errorf("%s: %s skipped: %s", name, f.Path, f.SkipReason())
			}
		}
		FinishDirs(res, false)
		for _, d := range dirs {
			if !only(d.path) {
				continue
			}
			fi, err := os.Lstat(filepath.Join(dest, filepath.FromSlash(d.path)))
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			if got, want := fi.Mode()&dirModeBits, recorded[d.path]; got != want {
				t.Errorf("%s: %s is %v, recorded %v", name, d.path, got, want)
			}
			if st, ok := fi.Sys().(*syscall.Stat_t); ok && uint32(st.Mode)&uint32(ISUID) != 0 {
				t.Errorf("%s: %s has setuid", name, d.path)
			}
		}
		b, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(lone)))
		if err != nil || string(b) != lone {
			t.Errorf("%s: %s = %q, %v", name, lone, b, err)
		}
	}
	all := func(string) bool { return true }
	onTheWay := func(p string) bool { return strings.HasPrefix(lone, p+"/") }

	dest := t.TempDir()
	unlockOnCleanup(t, dest)
	res, err := NewPXARReader(pxar).ExtractAll(dest)
	check("whole restore", dest, res, err, all)

	dest = t.TempDir()
	unlockOnCleanup(t, dest)
	rewriter := func(p string) string { return filepath.Join(dest, filepath.FromSlash(p)) }
	res, err = NewPXARReader(pxar).ExtractWithRewriterParallel(rewriter, nil, false, 4)
	check("whole restore, parallel", dest, res, err, all)

	dest = t.TempDir()
	unlockOnCleanup(t, dest)
	res, err = NewPXARReader(pxar).ExtractFiltered(dest, []string{lone}, false)
	check("lone file", dest, res, err, onTheWay)

	dest = t.TempDir()
	unlockOnCleanup(t, dest)
	rewriter = func(p string) string { return filepath.Join(dest, filepath.FromSlash(p)) }
	res, err = NewPXARReader(pxar).ExtractWithRewriterParallel(rewriter, []string{lone}, false, 4)
	check("lone file, parallel", dest, res, err, onTheWay)
}

// A restore into a folder that inherits setgid (its parent has it) gives the
// folders it creates exactly their recorded mode: a folder recorded without
// setgid does not keep the one it inherited at creation.
func TestFinishDirsCreatedFolderDropsInheritedSetgid(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(src, "plain"), 0o750); err != nil {
		t.Fatal(err)
	}
	pxar, _, _ := writePosixArchive(t, src)
	dest := t.TempDir()
	if err := os.Chmod(dest, os.ModeSetgid|0o755); err != nil {
		t.Skip("setgid cannot be set on a folder here")
	}
	if fi, err := os.Lstat(dest); err != nil || fi.Mode()&os.ModeSetgid == 0 {
		t.Skip("setgid cannot be set on a folder here")
	}
	res, err := NewPXARReader(pxar).ExtractAll(dest)
	if err != nil {
		t.Fatal(err)
	}
	FinishDirs(res, false)
	fi, err := os.Lstat(filepath.Join(dest, "plain"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode() & dirModeBits; got != 0o750 {
		t.Errorf("plain is %v, recorded -rwxr-x---", got)
	}
}
