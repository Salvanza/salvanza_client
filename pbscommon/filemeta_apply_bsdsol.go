//go:build freebsd || netbsd || solaris

package pbscommon

import (
	"fmt"
	"sort"
	"strings"
)

// The side-car's details on FreeBSD, NetBSD and Solaris: the extended
// attributes the archive could not carry, NFSv4 ACLs, and the file flags
// (BSD) or system attributes and creation time (Solaris) (see
// filemeta_xattr_bsdsol.go). Windows and macOS details have no meaning here,
// apart from a creation time on Solaris (ApplyCreationTime there).

func ApplyFileAttributes(string, uint32) {}

func ApplyLinkAttributes(string, uint32) {}

// ApplySidecarSecurity puts back the recorded attributes (opt.Xattrs), the
// NFSv4 ACL (opt.ACLs) and, last, the file flags or system attributes
// (opt.Attrs): the ACL may take away the right to change the rest, and
// immutable stops every change. An NFSv4 ACL recorded by another kind of
// system is left out with a note, and so are a Linux backup's side-car
// attributes; flags of another kind of system are noted once for the
// restore (OtherSystemDetails, MacOnlyDetails).
func ApplySidecarSecurity(destPath string, entry FileMetaEntry, sddls []string, opt FileMetaApplyOptions) error {
	if entry.Link != nil {
		return nil
	}
	var errs []string
	if opt.Xattrs && len(entry.OSXattrs) > 0 {
		names := make([]string, 0, len(entry.OSXattrs))
		for n := range entry.OSXattrs {
			names = append(names, n)
		}
		sort.Strings(names)
		errs = append(errs, applyOSSidecarXattrs(destPath, names, entry.OSXattrs)...)
	}
	if (opt.ACLs || opt.Xattrs) && len(entry.Xattrs) > 0 {
		errs = append(errs, fmt.Sprintf("%d Linux extended attributes of the metadata file not restored here", len(entry.Xattrs)))
	}
	if opt.ACLs && entry.NFS4ACL != nil {
		if entry.NFS4ACL.Kind != nfs4KindHere {
			errs = append(errs, fmt.Sprintf("NFSv4 ACL not restored: recorded on another kind of system (%s)", entry.NFS4ACL.Kind))
		} else if err := applyNFS4ACL(destPath, entry.NFS4ACL); err != nil {
			errs = append(errs, "NFSv4 ACL not restored: "+err.Error())
		}
	}
	if opt.Attrs {
		errs = append(errs, applyOSFlags(destPath, entry)...)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}
