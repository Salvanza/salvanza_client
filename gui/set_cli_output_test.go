package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// A roll back's record counts the files it left as they were, also for a
// record written before it was counted, and one that changed no file has
// nothing to undo.
func TestRollbackRecordOf(t *testing.T) {
	dir := t.TempDir()
	p := func(name string) string { return filepath.Join(dir, name) }
	// As an earlier version wrote it: no notRestored, linkLeft, moveFailed.
	var old rollbackManifest
	if err := json.Unmarshal([]byte(`{"jobId":"j","policy":"replace","status":"done","moved":null,"restored":null,"safetyRoots":[]}`), &old); err != nil {
		t.Fatal(err)
	}
	if r := rollbackRecordOf(p("rollback.json"), &old); r.NotRestored != 0 || !r.NothingChanged {
		t.Errorf("old record with no changes: %+v", r)
	}
	left := &rollbackManifest{
		NotRestored: []string{p("a.txt") + ": a link"},
		LinkLeft:    []string{p("b.txt") + ": a link"},
		MoveFailed:  []string{p("c.txt") + ": in use"},
	}
	if r := rollbackRecordOf(p("rollback.json"), left); r.NotRestored != 3 || !r.NothingChanged {
		t.Errorf("nothing done, three left: %+v", r)
	}
	for name, m := range map[string]*rollbackManifest{
		"restored": {Restored: []string{p("a.txt")}},
		"moved":    {Moved: []rollbackMove{{From: p("a.txt"), To: p("safety/a.txt"), Kind: "replaced"}}},
		"removed":  {Moved: []rollbackMove{{From: p("a.txt"), To: p("safety/a.txt"), Kind: "removed"}}},
		"dir made": {CreatedDirs: []string{p("new")}},
		"dir gone": {RemovedDirs: []string{p("old")}},
	} {
		if r := rollbackRecordOf(p("rollback.json"), m); r.NothingChanged {
			t.Errorf("%s: counted as nothing changed: %+v", name, r)
		}
	}
}

// One file is "1 file", any other count "files".
func TestPlural(t *testing.T) {
	for n, want := range map[int]string{0: "0 files", 1: "1 file", 2: "2 files", 21: "21 files"} {
		if got := plural(n, "file", "files"); got != want {
			t.Errorf("plural(%d) = %q, want %q", n, got, want)
		}
	}
	m := &rollbackManifest{
		Restored: []string{filepath.Join("x", "a.txt")},
		LinkLeft: []string{filepath.Join("x", "b.txt") + ": a link"},
	}
	got := rollbackSummary(m, filepath.Join("x", "safety", "rollback.json"))
	for _, want := range []string{"Restored 1 file, replaced 0, removed 0", "; 1 left as it is, as a symbolic link"} {
		if !strings.Contains(got, want) {
			t.Errorf("summary %q, want %q in it", got, want)
		}
	}
}

// -verbose goes with every command of the set command line and is off
// without it, so the protocol's trace is not shown.
func TestParseSetFlagsVerbose(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		args []string
		want bool
	}{
		{"undelete", []string{"-undelete", "PC"}, false},
		{"undelete", []string{"-undelete", "PC", "-verbose"}, true},
		{"rollback", []string{"-verbose", "-rollback", "PC", "-dry-run"}, true},
		{"list-rollbacks", []string{"-list-rollbacks", "PC", "-verbose"}, true},
		{"undo-rollback", []string{"-undo-rollback", "PC", "-created", "x"}, false},
	} {
		f, err := parseSetFlags(c.cmd, c.args)
		if err != nil {
			t.Fatalf("%v: %v", c.args, err)
		}
		if *f.verbose != c.want {
			t.Errorf("%v: verbose %v, want %v", c.args, *f.verbose, c.want)
		}
	}
}
