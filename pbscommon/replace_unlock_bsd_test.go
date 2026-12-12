//go:build darwin || freebsd || netbsd

package pbscommon

import (
	"os/exec"

	"golang.org/x/sys/unix"
)

// The macOS, FreeBSD and NetBSD side of TestFolderProtectionRelock
// (restore_relock_unix_test.go): a folder protected with uchg, and uappnd for
// the backup's own protection.

const ffProtectName, ffBackupProtectName = "uchg", "uappnd"

func ffProtect(path string) ([]byte, error) {
	return exec.Command("chflags", ffProtectName, path).CombinedOutput()
}

func ffBackupProtect(path string) ([]byte, error) {
	return exec.Command("chflags", ffBackupProtectName, path).CombinedOutput()
}

// ffProtection names path's protective flags, "" when it has none.
func ffProtection(path string) (string, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return "", err
	}
	return BSDFlagNames(uint32(st.Flags) & bsdProtects), nil
}
