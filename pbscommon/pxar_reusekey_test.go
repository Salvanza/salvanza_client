package pbscommon

import (
	"bytes"
	"testing"
)

func TestReuseKeyIgnoresFATAttributes(t *testing.T) {
	a := &EntryMeta{Flags: FlagHidden | FlagArchive}
	b := &EntryMeta{Flags: FlagHidden}
	if !bytes.Equal(a.ReuseKey(), b.ReuseKey()) {
		t.Error("the archive bit must not change the reuse key")
	}
	if bytes.Equal(a.Key(), b.Key()) {
		t.Error("Key still tells them apart")
	}
	// A snapshot made before 2.1 recorded no FAT attributes at all: a hidden
	// or system file must still be reused against it.
	for _, f := range []uint64{FlagArchive, FlagHidden, FlagSystem, FlagHidden | FlagSystem | FlagArchive} {
		if (&EntryMeta{Flags: f}).ReuseKey() != nil {
			t.Errorf("flags %#x alone must be the same as no details", f)
		}
	}
	if (*EntryMeta)(nil).ReuseKey() != nil {
		t.Error("no details must give no key")
	}
	// Other flags (the Linux file attributes) and records still count.
	if bytes.Equal((&EntryMeta{Flags: FlagHidden}).ReuseKey(), (&EntryMeta{Flags: FlagNoDump}).ReuseKey()) {
		t.Error("a Linux file attribute must still count")
	}
	x := &EntryMeta{Flags: FlagHidden, Xattrs: []Xattr{{Name: "user.a", Value: []byte("1")}}}
	y := &EntryMeta{Xattrs: []Xattr{{Name: "user.a", Value: []byte("2")}}}
	if bytes.Equal(x.ReuseKey(), y.ReuseKey()) {
		t.Error("an extended attribute must still count")
	}
}
