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
		Status:      "failed",
		NotRestored: []string{p("a.txt") + ": a link"},
		LinkLeft:    []string{p("b.txt") + ": a link"},
		MoveFailed:  []string{p("c.txt") + ": in use"},
	}
	if r := rollbackRecordOf(p("rollback.json"), left); r.NotRestored != 3 || !r.NothingChanged {
		t.Errorf("nothing done, three left: %+v", r)
	}
	for name, m := range map[string]*rollbackManifest{
		"restored": {Status: "done", Restored: []string{p("a.txt")}},
		"moved":    {Status: "done", Moved: []rollbackMove{{From: p("a.txt"), To: p("safety/a.txt"), Kind: "replaced"}}},
		"removed":  {Status: "done", Moved: []rollbackMove{{From: p("a.txt"), To: p("safety/a.txt"), Kind: "removed"}}},
		"dir made": {Status: "done", CreatedDirs: []string{p("new")}},
		"dir gone": {Status: "done", RemovedDirs: []string{p("old")}},
		// Not finished: the files it restored are only recorded at the end.
		"moving":    {Status: "moving"},
		"restoring": {Status: "restoring"},
		"undone":    {Status: "undone"},
	} {
		if r := rollbackRecordOf(p("rollback.json"), m); r.NothingChanged {
			t.Errorf("%s: counted as nothing changed: %+v", name, r)
		}
	}
}

// The record's counts agree with the roll back's summary: 3 missing files
// restored and 2 changed ones set aside whose restore failed are "restored
// 3, replaced 0, not restored 2", not "restored 1, replaced 2".
func TestRollbackRecordCountsAgreeWithSummary(t *testing.T) {
	dir := t.TempDir()
	p := func(name string) string { return filepath.Join(dir, name) }
	m := &rollbackManifest{
		Status: "failed",
		Moved: []rollbackMove{
			{From: p("c1.txt"), To: p("safety/c1.txt"), Kind: "replaced"},
			{From: p("c2.txt"), To: p("safety/c2.txt"), Kind: "replaced"},
			{From: p("c3.txt"), To: p("safety/c3.txt"), Kind: "replaced"},
			{From: p("new.txt"), To: p("safety/new.txt"), Kind: "removed"},
		},
		Restored: []string{p("m1.txt"), p("m2.txt"), p("m3.txt"), p("c3.txt")},
	}
	r := rollbackRecordOf(p("rollback.json"), m)
	if r.RestoredMissing != 3 || r.Replaced != 1 || r.Removed != 1 || r.NotRestored != 2 || r.NothingChanged {
		t.Errorf("record: %+v", r)
	}
	if s := rollbackSummary(m, p("rollback.json")); !strings.Contains(s, "Restored 3 files, replaced 1, removed 1; 2 set aside") {
		t.Errorf("summary %q", s)
	}
	// The ROLLBACK line keeps its 8 fields (earlier text windows read only
	// those), the new counts follow on a ROLLBACKINFO line.
	r.Created = "2026-11-08T14:30:00Z"
	lines := strings.Split(strings.TrimSuffix(rollbackRecordLines(r), "\n"), "\n")
	if len(lines) != 2 || len(strings.Split(lines[0], "\t")) != 8 || !strings.HasPrefix(lines[0], "ROLLBACK\t2026-11-08T14:30:00Z\tfailed\t") {
		t.Fatalf("lines %q", lines)
	}
	if lines[1] != "ROLLBACKINFO\t2026-11-08T14:30:00Z\t3\t1\t2\t0" {
		t.Errorf("info line %q", lines[1])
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
