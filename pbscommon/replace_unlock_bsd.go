//go:build darwin || freebsd || netbsd

package pbscommon

import "golang.org/x/sys/unix"

func init() { unlockOS, relockOS = bsdUnlock, bsdRelock }

// bsdUnlock clears the file flags that stop path being replaced, removed or
// written into (uchg, uappnd, uunlnk and, as root, schg, sappnd, sunlnk),
// keeping its others, and returns those it cleared (see unlockOS).
func bsdUnlock(path string) (uint64, bool) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil || st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return 0, false
	}
	was := uint32(st.Flags)
	if was&bsdProtects == 0 {
		return 0, false
	}
	if err := unix.Chflags(path, int(was&^bsdProtects)); err != nil {
		return 0, false
	}
	return uint64(was & bsdProtects), true
}

// bsdRelock sets the flags bsdUnlock cleared again (see relockOS).
func bsdRelock(path string, cleared uint64) string {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil || st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return ""
	}
	want, ok := relockFlags(uint64(st.Flags), cleared&bsdProtects, bsdProtects)
	if !ok || unix.Chflags(path, int(want)) != nil {
		return ""
	}
	return BSDFlagNames(uint32(cleared & bsdProtects))
}
