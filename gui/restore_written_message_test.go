package main

import (
	"strings"
	"testing"
)

// The progress under a folder restore's bar: no archive name, the bytes
// written on one line and the chunks downloaded on the next, the counts with
// thousands separators.
func TestRestoreWrittenMessage(t *testing.T) {
	if got, want := restoreWrittenMessage(1_200_000_000, 4_800_000_000, 312, 1240), "1.2 GB of 4.8 GB written\n312 of 1,240 chunks downloaded"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got, want := restoreWrittenMessage(0, 512, 0, 1234567), "0 B of 512 B written\n0 of 1,234,567 chunks downloaded"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := restoreWrittenMessage(999_960, 1_000_000_000_000, 7, 7); !strings.HasPrefix(got, "1.0 MB of 1.0 TB written\n") {
		t.Fatalf("got %q", got)
	}
}
