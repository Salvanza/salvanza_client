//go:build unix

package pbscommon

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// applyModeOwner sets ownership (when owner is true and the process is root)
// and then the permission bits, in that order because chown clears setuid and
// setgid. With owner false only the plain 0777 bits are applied, which is what
// restores have always done.
func applyModeOwner(path string, mode, uid, gid uint32, owner bool) {
	if !owner {
		_ = os.Chmod(path, os.FileMode(mode&0o777))
		return
	}
	if os.Geteuid() == 0 {
		_ = os.Lchown(path, int(uid), int(gid))
	}
	_ = os.Chmod(path, posixFileMode(mode))
}

// posixFileMode converts st_mode permission, setuid, setgid and sticky bits
// into an os.FileMode.
func posixFileMode(mode uint32) os.FileMode {
	m := os.FileMode(mode & 0o777)
	if mode&uint32(ISUID) != 0 {
		m |= os.ModeSetuid
	}
	if mode&uint32(ISGID) != 0 {
		m |= os.ModeSetgid
	}
	if mode&uint32(ISVTX) != 0 {
		m |= os.ModeSticky
	}
	return m
}

// chownLink sets a symlink's own owner without following it.
func chownLink(path string, uid, gid uint32) {
	if os.Geteuid() == 0 {
		_ = os.Lchown(path, int(uid), int(gid))
	}
}

// setLinkTime sets a symlink's own mtime without following it. utimensat
// with AT_SYMLINK_NOFOLLOW exists on every Unix, but its flag value differs
// (0x100 on Linux, 0x200 on FreeBSD, ...), so it goes through x/sys.
// TimeToTimespec, because Timespec's fields are 32-bit on 32-bit Linux; a
// time that does not fit there (after 2038) is left as it is.
func setLinkTime(path string, secs int64, nanos uint32) {
	t, err := unix.TimeToTimespec(time.Unix(secs, int64(nanos)))
	if err != nil {
		return
	}
	ts := []unix.Timespec{t, t}
	_ = unix.UtimesNanoAt(unix.AT_FDCWD, path, ts, unix.AT_SYMLINK_NOFOLLOW)
}

// ApplyDirMetadata applies a restored folder's recorded owner and full mode
// bits. Run after the folder's contents are written, because a restrictive
// mode would otherwise block the restore itself.
func ApplyDirMetadata(path string, mode, uid, gid uint32) {
	applyModeOwner(path, mode, uid, gid, true)
}

// ApplyDirMode applies a folder's recorded permission bits for a restore that
// does not run as root, to a folder that was there before the restore: the
// bits the archive removed are removed, none is added (the folder is never
// more open than it was), and setuid, setgid and sticky are not applied (the
// folder keeps the ones it has).
func ApplyDirMode(path string, mode uint32) {
	applyDirMode(path, mode, 0, false, false)
}

// applyDirMode is ApplyDirMode for a folder the restore opened
// (openDirForRestore) when unlocked is true: the recorded bits are then taken
// from prev, its mode before the restore, not from its opened mode.
//
// A folder the restore created (created true) gets its recorded permission
// bits as they are, as a restored file does, with setgid and sticky: the
// mode it was made with (0755) says nothing about the backup, and taking
// bits away from it only brought a 0775 folder back 0755. Setgid on a folder
// passes its group on to what is made in it and grants nothing; sticky only
// protects. Setuid is left out, as for files. A folder that inherited setgid
// from its parent at creation loses it when the backup records none.
func applyDirMode(path string, mode uint32, prev os.FileMode, unlocked, created bool) {
	fi, err := os.Lstat(path)
	if err != nil || !fi.IsDir() {
		return
	}
	if created {
		want := os.FileMode(mode & 0o777)
		if mode&uint32(ISGID) != 0 {
			want |= os.ModeSetgid
		}
		if mode&uint32(ISVTX) != 0 {
			want |= os.ModeSticky
		}
		if fi.Mode()&(os.ModePerm|os.ModeSetuid|os.ModeSetgid|os.ModeSticky) == want {
			return
		}
		if os.Chmod(path, want) != nil && want&os.ModeSetgid != 0 {
			// macOS and the BSDs refuse setgid to a user who is not in the
			// folder's group (a new folder takes its parent's group there):
			// the rest of the mode still goes on.
			_ = os.Chmod(path, want&^os.ModeSetgid)
		}
		return
	}
	cur := fi.Mode().Perm()
	base := cur
	if unlocked {
		base = prev.Perm()
	}
	if want := base & os.FileMode(mode&0o777); want != cur {
		_ = os.Chmod(path, want|fi.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky))
	}
}

// dirUnlockApplies: only a restore that does not run as root can be stopped
// by a folder's permissions.
func dirUnlockApplies() bool { return os.Geteuid() != 0 }

// openDirForRestore gives the owner write and search permission (u+wx) on a
// folder the restoring user owns and lacks them on, and returns its mode
// before, special bits included. It does nothing to a folder of another
// account, which the user could not change anyway.
func openDirForRestore(dir string) (os.FileMode, bool) {
	euid := os.Geteuid()
	if euid == 0 {
		return 0, false
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0o300 == 0o300 {
		return 0, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || uint64(st.Uid) != uint64(euid) {
		return 0, false
	}
	prev := fi.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
	if os.Chmod(dir, prev|0o300) != nil {
		return 0, false
	}
	return prev, true
}
