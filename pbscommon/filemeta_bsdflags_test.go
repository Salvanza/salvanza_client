package pbscommon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBSDRestorableFlags(t *testing.T) {
	rec := uint32(UFNodump | UFImmutable | UFHidden | UFNoUnlink | UFReparse | SFImmutable | SFNoUnlink | SFSnapshot)
	a, l := BSDRestorableFlags(FlagsOSFreeBSD, rec, false)
	if a != UFNodump|UFImmutable|UFHidden|UFNoUnlink || l != UFReparse|SFImmutable|SFNoUnlink|SFSnapshot {
		t.Errorf("FreeBSD user: apply %s, left %s", BSDFlagNames(a), BSDFlagNames(l))
	}
	a, l = BSDRestorableFlags(FlagsOSFreeBSD, rec, true)
	if a != UFNodump|UFImmutable|UFHidden|UFNoUnlink|SFImmutable|SFNoUnlink || l != UFReparse|SFSnapshot {
		t.Errorf("FreeBSD root: apply %s, left %s", BSDFlagNames(a), BSDFlagNames(l))
	}
	// NetBSD has neither hidden nor the no-unlink flags.
	a, l = BSDRestorableFlags(FlagsOSNetBSD, rec, true)
	if a != UFNodump|UFImmutable|SFImmutable || l != UFHidden|UFNoUnlink|UFReparse|SFNoUnlink|SFSnapshot {
		t.Errorf("NetBSD root: apply %s, left %s", BSDFlagNames(a), BSDFlagNames(l))
	}
	if a, _ := BSDRestorableFlags("linux", rec, true); a != 0 {
		t.Errorf("another system: apply %s", BSDFlagNames(a))
	}
	if n := BSDFlagNames(UFImmutable | UFNodump | SFAppend | 0x40000000); n != "nodump,sappnd,uchg,0x40000000" {
		t.Errorf("names = %q", n)
	}
}

func TestOtherSystemDetails(t *testing.T) {
	fb := FileMetaEntry{Flags: UFImmutable | UFHidden, FlagsOS: FlagsOSFreeBSD}
	for _, c := range []struct {
		goos, sys, d string
	}{
		{"linux", "FreeBSD", "file flags uchg,uhidden"},
		{"darwin", "FreeBSD", "file flags uchg,uhidden"},
		{"solaris", "FreeBSD", "file flags uchg,uhidden"},
		{"freebsd", "", ""},
		{"netbsd", "", ""}, // NetBSD puts back what it has, and notes the rest itself
	} {
		if sys, d := OtherSystemDetails(fb, c.goos); sys != c.sys || d != c.d {
			t.Errorf("FreeBSD flags on %s: %q %q, want %q %q", c.goos, sys, d, c.sys, c.d)
		}
	}
	// Only flags the system sets itself: nothing to say.
	if _, d := OtherSystemDetails(FileMetaEntry{Flags: SFSnapshot, FlagsOS: FlagsOSFreeBSD}, "linux"); d != "" {
		t.Errorf("snapshot flag: %q", d)
	}
	// macOS flags are MacOnlyDetails', BSD flags are not.
	if _, d := OtherSystemDetails(FileMetaEntry{Flags: UFHidden}, "linux"); d != "" {
		t.Errorf("macOS flags: %q", d)
	}
	if d := MacOnlyDetails(fb); d != "" {
		t.Errorf("MacOnlyDetails of FreeBSD flags: %q", d)
	}
	sol := FileMetaEntry{FlagsOS: FlagsOSSolaris, SolAttrs: []string{"archive", "av_modified", "hidden", "immutable"}}
	if sys, d := OtherSystemDetails(sol, "freebsd"); sys != "Solaris" || d != "system attributes hidden,immutable" {
		t.Errorf("Solaris on FreeBSD: %q %q", sys, d)
	}
	if _, d := OtherSystemDetails(sol, "solaris"); d != "" {
		t.Errorf("Solaris on Solaris: %q", d)
	}
	// What ZFS sets on every file is no reason for a note.
	if _, d := OtherSystemDetails(FileMetaEntry{FlagsOS: FlagsOSSolaris, SolAttrs: []string{"archive", "av_modified"}}, "linux"); d != "" {
		t.Errorf("archive and av_modified alone: %q", d)
	}
	if _, d := OtherSystemDetails(FileMetaEntry{Flags: UFArchive, FlagsOS: FlagsOSFreeBSD}, "linux"); d != "" {
		t.Errorf("uarch alone: %q", d)
	}
}

// Entries without the new fields serialize as before; with them they round
// trip.
func TestFileMetaEntryFlagsJSON(t *testing.T) {
	b, err := json.Marshal(FileMetaEntry{Path: "a", Flags: UFImmutable})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"p":"a","s":0,"a":0,"fl":2}` {
		t.Errorf("macOS entry = %s", b)
	}
	in := FileMetaEntry{Path: "a", Flags: UFNodump, FlagsOS: FlagsOSNetBSD, SolAttrs: []string{"hidden"}}
	if b, err = json.Marshal(in); err != nil {
		t.Fatal(err)
	}
	var out FileMetaEntry
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.Flags != in.Flags || out.FlagsOS != in.FlagsOS || len(out.SolAttrs) != 1 || out.SolAttrs[0] != "hidden" {
		t.Errorf("round trip %s: %+v", b, out)
	}
}

// A restore elsewhere puts nothing back and says once per file what only
// the recording system restores.
func TestApplyFileMetaOtherSystemFlags(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var logged []string
	// nodump: on FreeBSD and NetBSD it is set, and nothing stops the clean-up.
	items := []FileMetaItem{
		{Path: p, Entry: FileMetaEntry{Path: "f", Flags: UFNodump, FlagsOS: FlagsOSFreeBSD}},
		{Path: p, Entry: FileMetaEntry{Path: "f", FlagsOS: FlagsOSSolaris, SolAttrs: []string{"hidden"}}},
	}
	res, err := ApplyFileMetaItems(items, FileMetaApplyOptions{Attrs: true, Log: func(s string) { logged = append(logged, s) }})
	if err != nil {
		t.Fatal(err)
	}
	want := 2
	switch runtime.GOOS {
	case "freebsd", "netbsd", "solaris":
		want = 1
	}
	if res.OtherSystemOnly != want {
		t.Errorf("OtherSystemOnly = %d, want %d; log %q", res.OtherSystemOnly, want, logged)
	}
	if !strings.Contains(strings.Join(logged, "\n"), "only a restore on") {
		t.Errorf("no summary line: %q", logged)
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() != 1 {
		t.Fatalf("file: %v %v", fi, err)
	}
}
