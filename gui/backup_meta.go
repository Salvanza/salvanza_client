package main

import (
	"pbscommon"
)

const (
	BackupMetaFilename = pbscommon.BackupMetaFilename
	BackupAclsFilename = pbscommon.FileMetaBlobName
	FileMetaFormatVers = pbscommon.FileMetaVersion
)

type (
	FileMetaEntry          = pbscommon.FileMetaEntry
	BackupFileMeta         = pbscommon.BackupFileMeta
	CombinedBackupFileMeta = pbscommon.CombinedBackupFileMeta
)

// SerializeFileMeta gzips a single archive's metadata.
func SerializeFileMeta(meta *BackupFileMeta) ([]byte, error) {
	return pbscommon.SerializeFileMeta(meta)
}

// downloadCombinedBackupFileMeta fetches and decodes the NTFS ACL/attributes
// blob (BackupAclsFilename) for the snapshot the given client is currently
// connected to. Returns (nil, nil) — not an error — when the blob is simply
// absent, which is the normal case for a snapshot backed up before this
// feature existed, or one from a non-Windows source with nothing to capture:
// restore must proceed without ACL/attribute application either way, never
// fail because of it. Only the entries sel selects are kept (all with nil).
func downloadCombinedBackupFileMeta(client *pbscommon.PBSClient, sel pbscommon.FileMetaSelection) (*CombinedBackupFileMeta, error) {
	// The blob, or the store of a snapshot whose details were too large for
	// one; streams too large for either are in stream stores of the snapshot,
	// read through this session: keep it open while the restore runs.
	meta, err := client.DownloadFileMetaFor(sel)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		writeBackupLog("NTFS ACL/attributes details not available for this snapshot (restoring without them)")
	}
	return meta, nil
}

// BackupMeta stores metadata about the backup, injected as a virtual file
// at the root of the PXAR archive. Allows restore tools to recover the
// original path (with spaces, accents) from the sanitized backup-id.
type BackupMeta = pbscommon.BackupMeta

func GenerateBackupMeta(backupID, originalPath, hostname string, vssUsed bool) ([]byte, error) {
	return pbscommon.GenerateBackupMeta(backupID, originalPath, hostname, appVersion, vssUsed)
}
