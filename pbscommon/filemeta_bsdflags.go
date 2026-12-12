package pbscommon

import (
	"fmt"
	"strings"
)

// FreeBSD and NetBSD file flags (chflags(2), <sys/stat.h>), recorded in
// FileMetaEntry.Flags with FlagsOS naming the system. No system calls here,
// so the lists are built and tested on every platform; the reading and
// setting is in filemeta_bsd.go.
//
// The two systems give the flags they share the same bits, which are also
// macOS's for those flags (UFNodump and the others in filemeta_mac.go). A
// FreeBSD backup restored on NetBSD, or the other way round, puts back what
// the restoring system has; macOS flags and these are kept apart (FlagsOS),
// since the rest of the numbering differs.

// Values of FileMetaEntry.FlagsOS.
const (
	FlagsOSFreeBSD = "freebsd"
	FlagsOSNetBSD  = "netbsd"
)

// FreeBSD's flags beyond the ones macOS has under the same bits.
const (
	UFNoUnlink  = 0x00000010 // UF_NOUNLINK: "uunlnk", no removing or renaming
	UFSystem    = 0x00000080 // UF_SYSTEM: Windows system bit (SMB)
	UFSparse    = 0x00000100 // UF_SPARSE: sparse file (SMB)
	UFOffline   = 0x00000200 // UF_OFFLINE: file is offline (SMB)
	UFReparse   = 0x00000400 // UF_REPARSE: Windows reparse point (read only on ZFS)
	UFArchive   = 0x00000800 // UF_ARCHIVE: Windows archive bit
	UFReadonly  = 0x00001000 // UF_READONLY: Windows read-only bit
	SFNoUnlink  = 0x00100000 // SF_NOUNLINK: "sunlnk" (root only)
	SFSnapshot  = 0x00200000 // SF_SNAPSHOT: a UFS snapshot file (set by the system)
	bsdProtects = UFImmutable | UFAppend | UFNoUnlink | SFImmutable | SFAppend | SFNoUnlink
)

// bsdUserFlags are, per system, the recorded flags any owner may set again;
// bsdRootFlags those only root may. SF_SNAPSHOT (and NetBSD's SF_LOG and
// SF_SNAPINVAL) belong to the file system and are never set; UF_REPARSE
// cannot be set on ZFS and says nothing without the reparse data.
var (
	bsdUserFlags = map[string]uint32{
		FlagsOSFreeBSD: UFNodump | UFImmutable | UFAppend | UFOpaque | UFNoUnlink | UFSystem | UFSparse | UFOffline | UFArchive | UFReadonly | UFHidden,
		FlagsOSNetBSD:  UFNodump | UFImmutable | UFAppend | UFOpaque,
	}
	bsdRootFlags = map[string]uint32{
		FlagsOSFreeBSD: SFArchived | SFImmutable | SFAppend | SFNoUnlink,
		FlagsOSNetBSD:  SFArchived | SFImmutable | SFAppend,
	}
)

// BSDRestorableFlags returns the part of recorded flags (from a FreeBSD or
// NetBSD backup) a restore on here ("freebsd" or "netbsd") puts back, and the
// part it leaves out: flags the system sets itself, flags here does not
// have, and root's flags when the restore is not run as root.
func BSDRestorableFlags(here string, recorded uint32, root bool) (apply, left uint32) {
	mask := bsdUserFlags[here]
	if root {
		mask |= bsdRootFlags[here]
	}
	return recorded & mask, recorded &^ mask
}

// bsdFlagsAnyRestorable is every flag a restore on either system may put
// back, for telling whether a record holds anything worth a note.
func bsdFlagsAnyRestorable(recorded uint32) uint32 {
	var mask uint32
	for _, m := range bsdUserFlags {
		mask |= m
	}
	for _, m := range bsdRootFlags {
		mask |= m
	}
	return recorded & mask
}

// BSDFlagNames names flags the way FreeBSD's ls -lo and chflags do
// ("uchg,nodump").
func BSDFlagNames(flags uint32) string {
	names := []struct {
		bit  uint32
		name string
	}{
		{SFArchived, "arch"}, {UFNodump, "nodump"}, {UFOpaque, "opaque"}, {SFAppend, "sappnd"},
		{SFImmutable, "schg"}, {SFSnapshot, "snapshot"}, {SFNoUnlink, "sunlnk"}, {UFAppend, "uappnd"},
		{UFArchive, "uarch"}, {UFImmutable, "uchg"}, {UFHidden, "uhidden"}, {UFOffline, "uoffline"},
		{UFReadonly, "urdonly"}, {UFReparse, "ureparse"}, {UFSparse, "usparse"}, {UFSystem, "usystem"},
		{UFNoUnlink, "uunlnk"},
	}
	var out []string
	for _, n := range names {
		if flags&n.bit != 0 {
			out = append(out, n.name)
			flags &^= n.bit
		}
	}
	if flags != 0 {
		out = append(out, fmt.Sprintf("0x%x", flags))
	}
	return strings.Join(out, ",")
}

// bsdSystemName is how notes name a FlagsOS value.
func bsdSystemName(fos string) string {
	switch fos {
	case FlagsOSFreeBSD:
		return "FreeBSD"
	case FlagsOSNetBSD:
		return "NetBSD"
	}
	return fos
}

// OtherSystemDetails names what of entry only a restore on another kind of
// system puts back, for the note a restore on goos writes: the file flags of
// a FreeBSD or NetBSD backup off those two systems, and the system
// attributes of a Solaris or illumos backup off Solaris. system is the
// system that can ("FreeBSD", "Solaris"); both are "" when there is nothing.
// The archive bit (uarch, archive), which ZFS sets on every change, is no
// reason for a note on its own. macOS details have MacOnlyDetails.
func OtherSystemDetails(e FileMetaEntry, goos string) (system, details string) {
	var parts []string
	if e.FlagsOS != "" && goos != FlagsOSFreeBSD && goos != FlagsOSNetBSD {
		if f := bsdFlagsAnyRestorable(e.Flags) &^ UFArchive; f != 0 {
			system = bsdSystemName(e.FlagsOS)
			parts = append(parts, "file flags "+BSDFlagNames(f))
		}
	}
	if goos != "solaris" && len(e.SolAttrs) > 0 {
		var a []string
		for _, n := range solRestorableNames(e.SolAttrs) {
			if n != "archive" {
				a = append(a, n)
			}
		}
		if len(a) > 0 {
			if system != "" {
				system += ", "
			}
			system += "Solaris"
			parts = append(parts, "system attributes "+strings.Join(a, ","))
		}
	}
	return system, strings.Join(parts, ", ")
}
