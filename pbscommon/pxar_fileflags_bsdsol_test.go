//go:build freebsd || netbsd || solaris

package pbscommon

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// File flags (FreeBSD, NetBSD: chflags) and system attributes (Solaris,
// illumos: chmod S+v) through a backup and restore on the system that made
// them: set with the system's own tool, recorded in the details (never in
// the archive's records, so a flag change alone does not make change
// detection read the content again), put back by a restore, and put back
// again by a second restore over the first, whose files and folders are
// then immutable. As root, the user's part runs again as uid 1000, which
// also restores root's backup: root's flags are then left out with a note.
// The system's own listing (ls -lo, ls -/v) is logged and checked.

// ffCase is one file or folder of the test tree and the flags it gets.
type ffCase struct {
	name string
	dir  bool
	set  []string // chflags names, or Solaris attribute names
	root bool     // only root may set them
}

// ffRecordsKey is the key change detection compares for path: its archive
// records (pxar_entrymeta.go ReuseKey).
func ffRecordsKey(t *testing.T, path string) []byte {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := collectEntryMeta(path, fi, filepath.Dir(path))
	if err != nil {
		t.Logf("%s: %v", path, err)
	}
	return m.ReuseKey()
}

func ffLsOutput(t *testing.T, dir string) string {
	t.Helper()
	args := append(ffLsArgs(), dir)
	out, err := exec.Command("ls", args...).CombinedOutput()
	if err != nil {
		t.Errorf("ls %v: %v: %s", args, err, out)
	}
	return string(out)
}

// ffLsLine returns the line of ls's listing (ffLsArgs) about name, with the
// lines after it that belong to it (Solaris lists the attributes on the
// next line).
func ffLsLine(listing, name string) string {
	lines := strings.Split(listing, "\n")
	for i, l := range lines {
		f := strings.Fields(l)
		if len(f) == 0 || f[len(f)-1] != name {
			continue
		}
		out := l
		for j := i + 1; j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "{"); j++ {
			out += " " + strings.TrimSpace(lines[j])
		}
		return out
	}
	return ""
}

// ffRestoreAndCheck restores into dest, checks every entry, and checks that
// a restore not run as root said which flags need root.
func ffRestoreAndCheck(t *testing.T, pxar []byte, meta *BackupFileMeta, dest string, overwrite, root bool) permTally {
	t.Helper()
	notes, res := ffRestore(t, pxar, meta, dest, overwrite)
	for _, n := range notes {
		t.Logf("note: %s", n)
	}
	r := ffCheckTree(t, meta, dest, root)
	if !root && r.design > 0 && !strings.Contains(strings.Join(notes, "\n"), "need a restore run as root") {
		r.fail++
		t.Errorf("flags left out (%d entries) without a note that they need root: %v", r.design, notes)
	}
	if res.OtherSystemOnly != 0 {
		r.fail++
		t.Errorf("%d entries noted as another system's", res.OtherSystemOnly)
	}
	return r
}

func TestFileFlags(t *testing.T) {
	root := os.Geteuid() == 0
	src := ffTempDir(t)
	var cases []ffCase
	for _, c := range ffCases() {
		if c.root && !root {
			continue
		}
		p := filepath.Join(src, c.name)
		var err error
		if c.dir {
			if err = os.Mkdir(p, 0o755); err == nil {
				err = os.WriteFile(filepath.Join(p, "in"), []byte("inside "+c.name), 0o644)
			}
		} else {
			err = os.WriteFile(p, []byte("content of "+c.name), 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
		before := ffRecordsKey(t, p)
		if len(c.set) > 0 {
			if out, err := ffSet(p, c.set); err != nil {
				t.Logf("%s: setting %v not possible here (%v: %s): left out", c.name, c.set, err, out)
				continue
			}
		}
		// The flags are not in the archive's records: change detection's key
		// stays the same, so a flag change alone never has the content read
		// again (issue #180).
		if after := ffRecordsKey(t, p); !bytes.Equal(before, after) {
			t.Errorf("%s: flags changed the archive records: % x, then % x", c.name, before, after)
		}
		cases = append(cases, c)
	}
	srcList := ffLsOutput(t, src)
	t.Logf("source (ls %v):\n%s", ffLsArgs(), srcList)

	pxar, meta := gap8Archive(t, src)
	if meta == nil {
		t.Fatal("no details recorded")
	}
	recorded := map[string]FileMetaEntry{}
	for _, e := range meta.Entries {
		recorded[e.Path] = e
	}
	for _, c := range cases {
		e, ok := recorded[c.name]
		if !ok && len(c.set) == 0 {
			continue
		}
		if got := ffRecordedNames(e); !ok || !ffHasAll(got, c.set) {
			t.Errorf("%s: recorded %q (%+v), want %v", c.name, got, e, c.set)
		}
		if l := ffLsLine(srcList, c.name); !ffHasAll(ffLsNames(l), c.set) {
			t.Errorf("%s: ls shows %q, want %v", c.name, l, c.set)
		}
	}

	dest := filepath.Join(ffTempDir(t), "out")
	sys := permSystem() + " flags"
	permReport(t, ffRestoreAndCheck(t, pxar, meta, dest, false, root), permManifest{System: sys}, "own backup")
	// Again over it, as a second restore or a roll back does: the files and
	// folders made immutable by the first are replaced all the same.
	permReport(t, ffRestoreAndCheck(t, pxar, meta, dest, true, root), permManifest{System: sys}, "own backup, again over it")
	destList := ffLsOutput(t, dest)
	t.Logf("restored (ls %v):\n%s", ffLsArgs(), destList)
	for _, c := range cases {
		if l := ffLsLine(destList, c.name); !ffHasAll(ffLsNames(l), c.set) {
			t.Errorf("%s restored: ls shows %q, want %v", c.name, l, c.set)
		}
	}

	// A rerun as another user restores root's backup as well.
	if base := os.Getenv(envFlagsArchive); base != "" && !root {
		rp, rm := ffLoad(t, base)
		rdest := filepath.Join(ffTempDir(t), "out")
		permReport(t, ffRestoreAndCheck(t, rp, rm, rdest, false, false), permManifest{System: sys}, "root's backup")
		t.Logf("root's backup restored (ls %v):\n%s", ffLsArgs(), ffLsOutput(t, rdest))
	}
	if !root || isPermChild() {
		return
	}
	if out := os.Getenv(envPermProduce); out != "" {
		ffSave(t, filepath.Join(out, permSystem()+"-flags"), pxar, meta)
	}
	shared := permSharedDir(t)
	base := filepath.Join(shared, "flags", permSystem()+"-flags")
	ffSave(t, base, pxar, meta)
	runPermAs(t, shared, permUser{"richard", 1000}, "^TestFileFlags$", envFlagsArchive+"="+base)
}

// ffHasAll reports whether have holds every name of want.
func ffHasAll(have, want []string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			if h == w {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}
