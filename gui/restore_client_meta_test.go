package main

import (
	"reflect"
	"testing"
)

// The client's own record at the top of each archive is not listed, and a
// selection holding it does not make the archive's list empty (which would
// restore the whole archive) nor count as a path of the archive. Ticked alone
// it made "restore matched no files" (parity test of 21/12/2026, BUG-5).
func TestClientMetaNotListedNorSelected(t *testing.T) {
	entries := []SnapshotEntry{
		{Path: "c.mpxar.didx", IsDir: true},
		{Path: "c.mpxar.didx/" + BackupMetaFilename},
		{Path: "c.mpxar.didx/wr", IsDir: true},
		{Path: "c.mpxar.didx/wr/" + BackupMetaFilename}, // a user's file of that name, deeper
		{Path: "q", IsDir: true},
		{Path: "q/" + BackupMetaFilename},
		{Path: "q/a.txt"},
	}
	var got []string
	for _, e := range withoutClientMeta(append([]SnapshotEntry(nil), entries...), true) {
		got = append(got, e.Path)
	}
	want := []string{"c.mpxar.didx", "c.mpxar.didx/wr", "c.mpxar.didx/wr/" + BackupMetaFilename, "q", "q/a.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
	raw := withoutClientMeta([]SnapshotEntry{{Path: BackupMetaFilename}, {Path: "a.txt"}, {Path: "d/" + BackupMetaFilename}}, false)
	if len(raw) != 2 || raw[0].Path != "a.txt" {
		t.Errorf("one archive: %+v", raw)
	}

	if own, ref := archiveSelection(RestoreOptions{}, "c.mpxar.didx", "c.mpxar.didx", []string{"c.mpxar.didx/" + BackupMetaFilename}); ref || len(own) != 0 {
		t.Errorf("the record alone: %q, %v; want nothing", own, ref)
	}
	own, ref := archiveSelection(RestoreOptions{}, "q", "q.pxar.didx", []string{"q/" + BackupMetaFilename, "q/a.txt"})
	if !ref || !reflect.DeepEqual(own, []string{"a.txt"}) {
		t.Errorf("record and a file: %q, %v", own, ref)
	}
}
