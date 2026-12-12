//go:build unix

package pbscommon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// File flags (FreeBSD, NetBSD) and system attributes (Solaris, illumos)
// across systems. pxar_fileflags_bsdsol_test.go backs them up and restores
// them on the system that made them and, in the restore matrix's produce
// step, saves its archive and details as "<system>-flags.pxar" and
// "<system>-flags.meta" (not .json: TestPermRestore reads every .json as a
// manifest). TestFileFlagsRestore restores every such archive on each
// system: the flags come back where the system has them (a FreeBSD backup
// on NetBSD too, as far as NetBSD has them), and elsewhere the restore says
// once per file that only that system puts them back.

// envFlagsArchive names, for a rerun as another user, root's saved archive
// (its path without ".pxar" or ".meta").
const envFlagsArchive = "SALVANZA_FLAGS_ARCHIVE"

// ffCheckHere checks a restored path against its recorded entry, on a
// system that puts such flags back (set by the BSD and Solaris test files).
// design is set when part of the record was left out by design: root's
// flags in a restore not run as root, or flags this system does not have.
var ffCheckHere func(path string, e FileMetaEntry, root bool) (design bool, err error)

// ffAppliesHere reports whether a restore here puts e's flags back.
func ffAppliesHere(e FileMetaEntry) bool {
	switch e.FlagsOS {
	case FlagsOSFreeBSD, FlagsOSNetBSD:
		return runtime.GOOS == FlagsOSFreeBSD || runtime.GOOS == FlagsOSNetBSD
	case FlagsOSSolaris:
		return runtime.GOOS == "solaris"
	}
	return false
}

// ffTempDir makes a folder for a test tree, on a file system that has the
// flags (Solaris: /var/tmp on ZFS, not the tmpfs /tmp), whose flags are
// cleared before the clean-up removes it.
func ffTempDir(t *testing.T) string {
	t.Helper()
	base := ""
	if runtime.GOOS == "solaris" {
		base = "/var/tmp"
	}
	d, err := os.MkdirTemp(base, "salvanza-flags-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = filepath.Walk(d, func(p string, fi os.FileInfo, err error) error {
			if err == nil && unlockOS != nil && fi.Mode()&os.ModeSymlink == 0 {
				_, _ = unlockOS(p)
			}
			if err == nil && fi.IsDir() {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
		_ = os.RemoveAll(d)
	})
	return d
}

// ffRestore restores an archive and its details into dest as the app does
// (RestoreChoices: extraction, then FinishRestoreOf), and returns the notes,
// the lines about folders whose protection was put back (Relocked), and what
// the details' apply did. Every entry must be written.
func ffRestore(t *testing.T, pxar []byte, meta *BackupFileMeta, dest string, overwrite bool) ([]string, FileMetaApplyResult) {
	t.Helper()
	var c RestoreChoices
	if overwrite {
		c.Overwrite = OverwriteAll()
	}
	pr := NewPXARReader(pxar)
	c.PrepareReader(pr, nil, meta)
	files, err := pr.ExtractList(func(p string) string { return filepath.Join(dest, filepath.FromSlash(p)) }, nil, overwrite)
	defer func() { _ = files.Close() }()
	if err != nil {
		t.Fatal(err)
	}
	_ = files.Each(func(_ int, f *PXARExtractedFile) bool {
		if f.Skipped && !f.Expected {
			t.Errorf("%s not restored: %s", f.Path, f.SkipReason())
		}
		return true
	})
	fin, err := c.FinishRestoreOf(files, meta)
	if err != nil {
		t.Fatal(err)
	}
	notes := append(fin.Notes, fin.Meta.Errors...)
	return append(notes, fin.Relocked...), fin.Meta
}

// ffCheckTree compares every recorded entry of meta with what is at dest.
func ffCheckTree(t *testing.T, meta *BackupFileMeta, dest string, root bool) permTally {
	t.Helper()
	var r permTally
	for _, e := range meta.Entries {
		if e.FlagsOS == "" || e.Path == "" || e.Path == "." {
			continue
		}
		p := filepath.Join(dest, filepath.FromSlash(e.Path))
		if !ffAppliesHere(e) || ffCheckHere == nil {
			if _, d := OtherSystemDetails(e, runtime.GOOS); d != "" {
				r.design++
			} else {
				r.ok++
			}
			continue
		}
		design, err := ffCheckHere(p, e, root)
		switch {
		case err != nil:
			r.fail++
			t.Errorf("%s: %v", e.Path, err)
		case design:
			r.design++
		default:
			r.ok++
		}
	}
	return r
}

func ffSave(t *testing.T, base string, pxar []byte, meta *BackupFileMeta) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(base), 0o755); err != nil {
		t.Fatal(err)
	}
	js, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base+".pxar", pxar, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base+".meta", js, 0o644); err != nil {
		t.Fatal(err)
	}
}

func ffLoad(t *testing.T, base string) ([]byte, *BackupFileMeta) {
	t.Helper()
	pxar, err := os.ReadFile(base + ".pxar")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(base + ".meta")
	if err != nil {
		t.Fatal(err)
	}
	var meta BackupFileMeta
	if err := json.Unmarshal(js, &meta); err != nil {
		t.Fatal(err)
	}
	return pxar, &meta
}

// TestFileFlagsRestore restores every saved flags archive here, as the
// current user (root in the restore matrix).
func TestFileFlagsRestore(t *testing.T) {
	dir := os.Getenv(envPermArchives)
	if dir == "" {
		t.Skip(envPermArchives + " not set")
	}
	metas, _ := filepath.Glob(filepath.Join(dir, "*-flags.meta"))
	if len(metas) == 0 {
		t.Skip("no flags archive in " + dir)
	}
	sort.Strings(metas)
	root := os.Geteuid() == 0
	for _, m := range metas {
		base := strings.TrimSuffix(m, ".meta")
		from := filepath.Base(base)
		t.Run(from, func(t *testing.T) {
			pxar, meta := ffLoad(t, base)
			dest := filepath.Join(ffTempDir(t), "out")
			notes, res := ffRestore(t, pxar, meta, dest, false)
			for _, n := range notes {
				t.Logf("note: %s", n)
			}
			tally := ffCheckTree(t, meta, dest, root)
			// Elsewhere, one note per entry whose flags only their system
			// puts back, and nothing failed for them.
			want := 0
			for _, e := range meta.Entries {
				if _, d := OtherSystemDetails(e, runtime.GOOS); d != "" {
					want++
				}
			}
			if res.OtherSystemOnly != want {
				tally.fail++
				t.Errorf("%d entries noted as another system's, want %d", res.OtherSystemOnly, want)
			}
			permReport(t, tally, permManifest{System: strings.TrimSuffix(from, "-flags") + " flags"}, "")
		})
	}
}
