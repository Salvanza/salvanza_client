package pbscommon

import (
	"bytes"
	"testing"
)

func TestReuseKeyIgnoresArchiveFlagOnly(t *testing.T) {
	a := &EntryMeta{Flags: FlagHidden | FlagArchive}
	b := &EntryMeta{Flags: FlagHidden}
	if !bytes.Equal(a.ReuseKey(), b.ReuseKey()) {
		t.Error("the archive bit must not change the reuse key")
	}
	if bytes.Equal(a.Key(), b.Key()) {
		t.Error("Key still tells them apart")
	}
	if (&EntryMeta{Flags: FlagArchive}).ReuseKey() != nil || (*EntryMeta)(nil).ReuseKey() != nil {
		t.Error("only the archive bit and nothing else is the same as no details")
	}
	if bytes.Equal((&EntryMeta{Flags: FlagHidden}).ReuseKey(), (&EntryMeta{Flags: FlagSystem}).ReuseKey()) {
		t.Error("another flag must still count")
	}
}
