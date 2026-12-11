//go:build !unix

package pbscommon

// DefaultModes: Windows has no permission bits (the file attributes are left
// out with RestoreChoices.IgnorePermissions instead).
func DefaultModes([]PXARExtractedFile) {}

// DefaultModesOf is DefaultModes for any list.
func DefaultModesOf(RestoredFiles) error { return nil }
