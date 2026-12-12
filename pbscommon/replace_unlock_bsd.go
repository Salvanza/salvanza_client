//go:build darwin || freebsd || netbsd

package pbscommon

import "golang.org/x/sys/unix"

func init() { unlockOS = bsdUnlock }

// bsdUnlock clears the file flags that stop path being replaced, removed or
// written into (uchg, uappnd, uunlnk and, as root, schg, sappnd, sunlnk),
// keeping its others (see unlockOS).
func bsdUnlock(path string) (func(), bool) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil || st.Mode&unix.S_IFMT == unix.S_IFLNK {
		return nil, false
	}
	was := uint32(st.Flags)
	if was&bsdProtects == 0 {
		return nil, false
	}
	if err := unix.Chflags(path, int(was&^bsdProtects)); err != nil {
		return nil, false
	}
	return func() { _ = unix.Chflags(path, int(was)) }, true
}
