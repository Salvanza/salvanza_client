package main

import "testing"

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
