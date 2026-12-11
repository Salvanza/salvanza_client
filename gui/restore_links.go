package main

import (
	"fmt"
	"os"

	"pbscommon"
)

// linkInfoFor returns the lookup a restore uses to make each Windows link
// again as the kind it was, from one archive's metadata record (nil when the
// record has no links: older backups, other systems).
func linkInfoFor(meta *BackupFileMeta) func(string) *pbscommon.LinkMeta {
	return pbscommon.LinkInfoFor(meta)
}

// linkNoteLimit is how many links a restore to another place names in its
// log; the count covers all of them.
const linkNoteLimit = 50

// logLinksKeptTargets notes, for a restore to another place, that links keep
// the targets they were recorded with: an absolute one still points where it
// pointed on the original computer, not into the restored copy.
func logLinksKeptTargets(files pbscommon.RestoredFiles) {
	n := 0
	_ = files.Each(func(_ int, f *pbscommon.PXARExtractedFile) bool {
		if f.Skipped || f.Mode&os.ModeSymlink == 0 {
			return true
		}
		n++
		if n <= linkNoteLimit {
			kind := "link"
			if f.LinkKind() == pbscommon.LinkKindJunction {
				kind = "junction"
			}
			writeBackupLog(fmt.Sprintf("Note: %s %s restored pointing to %s, as recorded", kind, f.Path, f.LinkTarget()))
		}
		return true
	})
	if n > 0 {
		writeBackupLog(fmt.Sprintf("Note: %d link(s) restored to a new place keep their recorded targets; a target given as a full path still points to the original place, not into the restored copy", n))
	}
}
