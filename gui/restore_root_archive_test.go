package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

// A set holding a lone file is backed up from the top of its drive ("C:\" or
// "/"), an archive with no folder name. Kept as a tree, its files go straight
// into the destination as they were below the root (the hint's
// dest/Users/alice/doc.txt), not into a folder named after the archive's
// index (dest\c.mpxar.didx\...), found in the parity test of 21/12/2026.
func TestRootArchiveKeepsTreeBelowDestination(t *testing.T) {
	metas := map[string]*BackupMeta{
		"c.mpxar.didx":      {OriginalPath: `C:\`, OS: "windows"},
		"q.pxar.didx":       {OriginalPath: `C:\wr\data\q`, OS: "windows"},
		"archive.pxar.didx": {OriginalPath: "/", OS: "linux"},
	}
	display := map[string]string{"c.mpxar.didx": "c.mpxar.didx", "q.pxar.didx": "q", "archive.pxar.didx": "archive.pxar.didx"}
	for _, c := range []struct {
		archive string
		entry   string
		want    string // below the destination
	}{
		{"c.mpxar.didx", "wr/data/e2e/a/b/c/one.txt", "wr/data/e2e/a/b/c/one.txt"},
		{"archive.pxar.didx", "srv/wr/data/q/a.txt", "srv/wr/data/q/a.txt"},
		// An ordinary folder goes into its own name, as before.
		{"q.pxar.didx", "a/x.txt", "q/a/x.txt"},
	} {
		dest := t.TempDir()
		onDisk := diskFolderNames([]string{c.archive}, display, metas)
		opts := RestoreOptions{Mode: RestoreModeAlternateAbs, DestPath: dest, IncludePaths: []string{display[c.archive] + "/" + c.entry}}
		rw, err := buildPathRewriter(opts, nil)
		if err != nil {
			t.Fatal(err)
		}
		rw = archiveRewriterFor(rw, opts.Mode, opts.IncludePaths, display[c.archive], onDisk[c.archive], 1)
		if got, want := rw(c.entry), filepath.Join(dest, filepath.FromSlash(c.want)); got != want {
			t.Errorf("%s: %s goes to %q, want %q", c.archive, c.entry, got, want)
		}
		if got := ownFolder(opts.Mode, dest, onDisk[c.archive], 1); c.archive != "q.pxar.didx" && got != "" {
			t.Errorf("%s: own folder %q, want none", c.archive, got)
		}
	}
}

// A set of folders f2 and f1 and a lone file (the drive root): each folder in
// its own name, the drive root's files below the destination. Kept flat with
// the ticks in several folders, the same.
func TestRootArchiveInMultiFolderSet(t *testing.T) {
	names := []string{"f2.pxar.didx", "f1.pxar.didx", "c.mpxar.didx"}
	metas := map[string]*BackupMeta{
		"f2.pxar.didx": {OriginalPath: `C:\wr\data\q\f2`},
		"f1.pxar.didx": {OriginalPath: `C:\wr\data\q\f1`},
		"c.mpxar.didx": {OriginalPath: `C:\`},
	}
	display := map[string]string{"f2.pxar.didx": "f2", "f1.pxar.didx": "f1", "c.mpxar.didx": "c.mpxar.didx"}
	onDisk := diskFolderNames(names, display, metas)
	if want := map[string]string{"f2.pxar.didx": "f2", "f1.pxar.didx": "f1", "c.mpxar.didx": ""}; !reflect.DeepEqual(onDisk, want) {
		t.Fatalf("folders %q, want %q", onDisk, want)
	}
	sel := []string{"f1/x.txt", "c.mpxar.didx/wr/data/y.txt"}
	for _, mode := range []RestoreMode{RestoreModeAlternateAbs, RestoreModeAlternateFlat} {
		dest := t.TempDir()
		opts := RestoreOptions{Mode: mode, DestPath: dest, IncludePaths: sel}
		base, err := buildPathRewriter(opts, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ archive, entry, want string }{
			{"f1.pxar.didx", "x.txt", "f1/x.txt"},
			{"c.mpxar.didx", "wr/data/y.txt", "wr/data/y.txt"},
		} {
			rw := archiveRewriterFor(base, mode, sel, display[c.archive], onDisk[c.archive], len(names))
			if got, want := rw(c.entry), filepath.Join(dest, filepath.FromSlash(c.want)); got != want {
				t.Errorf("%s %s: %s goes to %q, want %q", mode, c.archive, c.entry, got, want)
			}
		}
	}
	// Flat, one file of the drive root: the file alone in the destination.
	dest := t.TempDir()
	one := []string{"c.mpxar.didx/wr/data/e2e/one.txt"}
	opts := RestoreOptions{Mode: RestoreModeAlternateFlat, DestPath: dest, IncludePaths: one}
	base, err := buildPathRewriter(opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	rw := archiveRewriterFor(base, opts.Mode, one, "c.mpxar.didx", "", 1)
	if got, want := rw("wr/data/e2e/one.txt"), filepath.Join(dest, "one.txt"); got != want {
		t.Errorf("flat lone file: %q, want %q", got, want)
	}
}

// Two drive roots in one restore are not merged: each goes into a folder
// named after its drive, and a folder of the set already called that keeps
// its name.
func TestTwoRootArchivesKeepTheirDrives(t *testing.T) {
	names := []string{"c.pxar.didx", "d.pxar.didx", "cc.pxar.didx"}
	metas := map[string]*BackupMeta{
		"c.pxar.didx":  {OriginalPath: `C:\`},
		"d.pxar.didx":  {OriginalPath: `D:`},
		"cc.pxar.didx": {OriginalPath: `E:\stuff\C`},
	}
	display := map[string]string{"c.pxar.didx": "c.pxar.didx", "d.pxar.didx": "d.pxar.didx", "cc.pxar.didx": "C"}
	got := diskFolderNames(names, display, metas)
	if want := map[string]string{"c.pxar.didx": "C (2)", "d.pxar.didx": "D", "cc.pxar.didx": "C"}; !reflect.DeepEqual(got, want) {
		t.Errorf("folders %q, want %q", got, want)
	}
	// Without metadata an archive keeps its name in the tree.
	if got := diskFolderNames([]string{"x.pxar.didx"}, map[string]string{"x.pxar.didx": "x.pxar.didx"}, nil); got["x.pxar.didx"] != "x.pxar.didx" {
		t.Errorf("no metadata: %q", got)
	}
	for in, want := range map[string]string{`C:\`: "C", "d:": "D", "/": "", `C:\Data`: "", `\\srv\share\`: ""} {
		if got := driveFolderName(in); got != want {
			t.Errorf("driveFolderName(%q) = %q, want %q", in, got, want)
		}
	}
}
