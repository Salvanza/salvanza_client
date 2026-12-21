// The restore file chooser's rows: which entries are shown, the name each
// row shows and the "Original location" in its tooltip. A row's path starts
// with its folder's name as the tree shows it ('q/a/x.txt'); the backend
// gives each folder's top row the folder it was made from (origin), so in a
// set of several folders every row is placed on its own folder.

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

// The last element of a folder's path on either system; '' for a drive or
// file system root ('C:\', 'C:', '/'), which has no folder name (as
// pbscommon.OriginalFolderName).
export function folderNameOf(p) {
  const s = (p || '').replace(/[\\/]+$/, '')
  const name = s.slice(Math.max(s.lastIndexOf('/'), s.lastIndexOf('\\')) + 1)
  if (name === '' || name === '.' || name === '..' || name.endsWith(':')) return ''
  return name
}

// The name a row shows: a folder made from a drive or file system root shows
// that root ('C:\', '/') rather than its archive's name ('c.mpxar.didx').
export function rowLabel(entry) {
  if (entry.origin && folderNameOf(entry.origin) === '') return entry.origin
  return entry.path.split('/').pop() || entry.path
}

// Where a row was on the computer backed up, or null when that is not known.
// roots are the tree's top rows; meta is the snapshot's own metadata, used
// only for a listing made before the rows carried their origin, and only for
// the folder it describes.
export function originOf(path, roots, meta) {
  const top = path.split('/')[0]
  const rest = path === top ? '' : path.slice(top.length + 1)
  const list = roots || []
  const own = list.find((e) => e.path === top)
  let origin = own && own.origin
  if (!origin) {
    const o = meta && meta.original_path
    if (!o) return null
    const name = folderNameOf(o)
    if (name ? name !== top : list.length > 1) return null
    origin = o
  }
  if (!rest) return origin
  const sep = origin.includes('\\') || /^[A-Za-z]:/.test(origin) ? '\\' : '/'
  return origin.replace(/[\\/]+$/, '') + sep + rest.split('/').join(sep)
}
