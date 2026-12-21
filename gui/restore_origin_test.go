package main

import (
	"encoding/json"
	"testing"
)

// Each folder's top row carries the folder it was made from, under the name
// the page reads ("origin"; restoreTree.js originOf, rowLabel), so in a set of
// several folders each row's original location is built on its own folder,
// and a drive root shows as C:\ (parity test of 21/12/2026, BUG-7). Rows
// below the top carry none.
func TestSnapshotEntryOrigin(t *testing.T) {
	top := SnapshotEntry{Path: "c.mpxar.didx", IsDir: true, Origin: archiveOrigin(&BackupMeta{OriginalPath: `C:\`})}
	b, err := json.Marshal(top)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != `{"path":"c.mpxar.didx","is_dir":true,"size":0,"mtime":0,"origin":"C:\\"}` {
		t.Errorf("top row %s", got)
	}
	b, _ = json.Marshal(SnapshotEntry{Path: "c.mpxar.didx/wr"})
	if got := string(b); got != `{"path":"c.mpxar.didx/wr","is_dir":false,"size":0,"mtime":0}` {
		t.Errorf("row below %s", got)
	}
	if archiveOrigin(nil) != "" {
		t.Error("no metadata gives an origin")
	}
}
