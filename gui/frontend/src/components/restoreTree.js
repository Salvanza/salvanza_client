// The restore file chooser's rows: which entries are shown.

// This program's own record at the top of each folder of a backup. It is not
// one of the user's files, is never restored, and must not be ticked alone.
export const CLIENT_META = '.proxmox_backup_client_meta.json'

// Whether a path is that record ('q/.proxmox_backup_client_meta.json'); a
// file of the same name deeper down is the user's own.
export function isClientMeta(path) {
  const i = path.indexOf('/')
  return i > 0 && path.slice(i + 1) === CLIENT_META
}

// The entries a folder shows: without the record.
export function visibleEntries(list) {
  return (list || []).filter((e) => e.is_dir || !isClientMeta(e.path))
}
