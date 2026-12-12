//go:build !windows

package pbscommon

import (
	"errors"
	"io/fs"
	"os"
)

// unlockOS, where the system has such flags, clears those of path that stop
// it being replaced or removed, or a folder being written into: the BSD file
// flags uchg, schg, uappnd, sappnd, uunlnk and sunlnk (macOS, FreeBSD,
// NetBSD) and the Solaris attributes immutable, appendonly and nounlink. It
// returns how to set them again; ok is false when there was nothing to clear
// or it could not be cleared (schg needs root, and a raised securelevel
// keeps it).
var unlockOS func(path string) (relock func(), ok bool)

// replaceFile moves the finished temporary file over the restore target. On
// Unix a rename replaces a read-only file (only the folder's permission
// matters). A target that is immutable, append only or may not be removed
// refuses the rename: its flags are cleared and the rename tried once more;
// if that still fails they are put back, so the old file is left as it was.
// The flags recorded in the backup are applied to the new file afterwards,
// as for any other file. See replace_file_windows.go.
func replaceFile(tmp, dst string) error {
	err := os.Rename(tmp, dst)
	if err == nil || unlockOS == nil || !errors.Is(err, fs.ErrPermission) {
		return err
	}
	relock, ok := unlockOS(dst)
	if !ok {
		return err
	}
	if rerr := os.Rename(tmp, dst); rerr != nil {
		relock()
		return rerr
	}
	return nil
}

// createPartFile makes the temporary file a restored file's content goes to,
// in dir. A folder whose flags stop anything being written into it (an
// immutable folder from an earlier restore, a protected one restored over)
// has them cleared and the file made again. The flags the backup recorded
// for the folder are put back with its other details, at the end of the
// restore.
func createPartFile(dir, pattern string) (*os.File, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err == nil || unlockOS == nil || !errors.Is(err, fs.ErrPermission) {
		return f, err
	}
	relock, ok := unlockOS(dir)
	if !ok {
		return nil, err
	}
	f, rerr := os.CreateTemp(dir, pattern)
	if rerr != nil {
		relock()
		return nil, rerr
	}
	return f, nil
}
