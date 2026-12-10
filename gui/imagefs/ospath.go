package imagefs

// OSPath maps a path the restore writes to into the form to hand to the
// operating system. This module cannot import pbscommon, so the app sets it to
// pbscommon.OSPath: on Windows that is the \\?\ form for a name Windows would
// otherwise change (one ending in a dot or space, or a device name such as
// nul), which a Linux file system image can hold. Elsewhere, and by default,
// it is the path itself.
var OSPath = func(p string) string { return p }
