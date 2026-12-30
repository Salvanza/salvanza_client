package main

import (
	"path/filepath"
	"strings"
	"testing"
)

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
