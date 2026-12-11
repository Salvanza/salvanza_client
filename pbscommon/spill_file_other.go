//go:build !windows

package pbscommon

import "os"

// createSpillFile makes a temporary file in dir ("" for the system's) and
// removes its name at once: the open file stays usable and is freed when it
// is closed, or when the process ends however it ends.
func createSpillFile(dir string) (*os.File, error) {
	f, err := os.CreateTemp(dir, "salvanza-restore-*.tmp")
	if err != nil {
		return nil, err
	}
	if err := os.Remove(f.Name()); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, err
	}
	return f, nil
}
