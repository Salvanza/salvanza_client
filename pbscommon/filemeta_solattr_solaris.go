//go:build solaris

package pbscommon

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
)

// Reading and writing the Solaris system attributes (filemeta_solattr.go):
// the file's read-write view, SUNWattr_rw, opened with O_XATTR, as libc's
// getattrat(3C) and setattrat(3C) do, holds them as a packed list.

const solAttrRW = "SUNWattr_rw"

func init() { unlockOS, relockOS = solUnlock, solRelock }

// solSysAttrOpen opens path's SUNWattr_rw, not following a link.
func solSysAttrOpen(path string, write bool) (*os.File, error) {
	base, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer unix.Close(base)
	mode := unix.O_RDONLY
	if write {
		mode = unix.O_WRONLY
	}
	fd, err := unix.Openat(base, solAttrRW, mode|unix.O_XATTR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path+"/@/"+solAttrRW), nil
}

// solSysAttrsUnsupported: the file system has no system attributes (tmpfs,
// UFS, NFS).
func solSysAttrsUnsupported(err error) bool {
	return errors.Is(err, unix.ENOENT) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTSUP) ||
		errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOSYS)
}

// solReadSysAttrs reads path's system attributes. ok is false, without an
// error, on a file system that has none.
func solReadSysAttrs(path string) (a SolSysAttrs, ok bool, err error) {
	f, err := solSysAttrOpen(path, false)
	if err != nil {
		if solSysAttrsUnsupported(err) {
			return a, false, nil
		}
		return a, false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<16))
	if err != nil {
		return a, false, err
	}
	a, err = DecodeSolSysAttrs(b)
	return a, err == nil, err
}

// solWriteSysAttrs sets the given boolean attributes of path, and its
// creation time when crtime is given (seconds, nanoseconds), in one write:
// the system applies the whole list at once.
func solWriteSysAttrs(path string, bools map[string]bool, crtime []uint64) error {
	f, err := solSysAttrOpen(path, true)
	if err != nil {
		return err
	}
	_, werr := f.Write(EncodeSolSysAttrs(bools, crtime))
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// collectOSFlags records path's system attributes, by name, and its
// creation time. FlagsOS "solaris" says they were read, so a restore here
// also clears what writing the file set (ZFS sets archive and av_modified on
// every change). keep reports whether they are worth an entry.
func collectOSFlags(e *FileMetaEntry, path string, info os.FileInfo) (keep, failed bool) {
	a, ok, err := solReadSysAttrs(path)
	if err != nil {
		return false, true
	}
	if !ok {
		return false, false
	}
	e.FlagsOS, e.SolAttrs = FlagsOSSolaris, a.Set()
	if len(a.Crtime) == 2 {
		e.Created, e.CreatedNs = UnixNanoToCreated(int64(a.Crtime[0])*1e9 + int64(a.Crtime[1]))
	}
	return true, false
}

// applyOSFlags puts back the recorded system attributes that differ from
// the restored file's (SolAttrChanges: the owner's, and root's when running
// as root), in one write after everything else of the entry.
func applyOSFlags(path string, e FileMetaEntry) []string {
	if e.FlagsOS != FlagsOSSolaris {
		return nil
	}
	cur, ok, err := solReadSysAttrs(path)
	switch {
	case err != nil:
		return []string{"system attributes not restored: " + err.Error()}
	case !ok:
		if a := solRestorableNames(e.SolAttrs); len(a) > 0 {
			return []string{fmt.Sprintf("system attributes %s not restored: the file system does not support them", strings.Join(a, ","))}
		}
		return nil
	}
	root := os.Geteuid() == 0
	set, left := SolAttrChanges(e.SolAttrs, cur.Bools, root)
	var notes []string
	if len(set) > 0 {
		if err := solWriteSysAttrs(path, set, nil); err != nil {
			notes = append(notes, fmt.Sprintf("system attributes %s not restored: %v", solChangeNames(set), err))
		}
	}
	if len(left) > 0 {
		notes = append(notes, fmt.Sprintf("system attributes %s need a restore run as root", strings.Join(left, ",")))
	}
	return notes
}

// solChangeNames lists changes as chmod(1) writes them ("hidden,noreadonly").
func solChangeNames(set map[string]bool) string {
	var out []string
	for _, n := range solSortedKeys(set) {
		if set[n] {
			out = append(out, n)
		} else {
			out = append(out, "no"+n)
		}
	}
	return strings.Join(out, ",")
}

func solSortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ApplyCreationTime sets the creation time (crtime) from a FILETIME: a
// Windows backup's creation time.
func ApplyCreationTime(destPath string, created int64) error {
	return applyEntryCreationTime(destPath, FileMetaEntry{Created: created})
}

// applyEntryCreationTime puts back the recorded creation time: a Solaris
// backup's crtime, a macOS birth time or a Windows creation time. A file
// system without one (tmpfs, UFS) is left as it is.
func applyEntryCreationTime(destPath string, e FileMetaEntry) error {
	if e.Created <= 0 {
		return nil
	}
	ns := CreatedToUnixNano(e.Created, e.CreatedNs)
	sec, nsec := ns/1e9, ns%1e9
	if nsec < 0 {
		sec, nsec = sec-1, nsec+1e9
	}
	if sec < 0 {
		return nil // before 1970: crtime holds no such time
	}
	err := solWriteSysAttrs(destPath, nil, []uint64{uint64(sec), uint64(nsec)})
	if err != nil && solSysAttrsUnsupported(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("creation time: %w", err)
	}
	return nil
}

// solUnlock clears immutable, appendonly and nounlink on path and returns
// those it cleared (solProtectMask; see unlockOS).
func solUnlock(path string) (uint64, bool) {
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return 0, false
	}
	cur, ok, err := solReadSysAttrs(path)
	if err != nil || !ok {
		return 0, false
	}
	was := solProtectMask(cur.Bools)
	if was == 0 {
		return 0, false
	}
	clear := map[string]bool{}
	for _, n := range solProtectNames(was) {
		clear[n] = false
	}
	if solWriteSysAttrs(path, clear, nil) != nil {
		return 0, false
	}
	return was, true
}

// solRelock sets the attributes solUnlock cleared again (see relockOS).
func solRelock(path string, cleared uint64) string {
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return ""
	}
	cur, ok, err := solReadSysAttrs(path)
	if err != nil || !ok {
		return ""
	}
	all := uint64(1)<<len(solProtectAttrs) - 1
	now := solProtectMask(cur.Bools)
	if _, ok := relockFlags(now, cleared&all, all); !ok {
		return ""
	}
	back := map[string]bool{}
	names := solProtectNames(cleared)
	for _, n := range names {
		back[n] = true
	}
	if solWriteSysAttrs(path, back, nil) != nil {
		return ""
	}
	return strings.Join(names, ",")
}
