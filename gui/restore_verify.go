package main

import "pbscommon"

// verifyRestoredFiles re-reads every file the restore wrote and compares it
// with what the snapshot delivered (pbscommon.VerifyRestoredFiles, shared
// with the text window).
var verifyRestoredFiles = pbscommon.VerifyRestoredFiles

// verifyRestored is the same with the encrypted files counted apart, for any
// list of restored files, one kept on disk too (pbscommon.VerifyRestoredOf).
var verifyRestored = pbscommon.VerifyRestoredOf
