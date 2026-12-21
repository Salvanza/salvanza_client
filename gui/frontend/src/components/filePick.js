// The folder browser's file modes (FolderPicker.jsx): which files a type
// filter shows, a file's path in a folder, and the names a file may have.

// typeShows reports whether a file called name shows under a filter's
// extensions (none: every file), in any case.
export function typeShows(name, exts) {
  if (!exts || exts.length === 0) return true
  const n = String(name || '').toLowerCase()
  return exts.some((x) => n.endsWith(String(x).toLowerCase()))
}

// joinPath is the path of name in the folder dir, with the folder's own
// separator (Windows: a drive, or a path with a \).
export function joinPath(dir, name) {
  const d = String(dir || '')
  if (d.endsWith('/') || d.endsWith('\\')) return d + name
  const win = /^[A-Za-z]:$/.test(d) || d.includes('\\')
  return d + (win ? '\\' : '/') + name
}

// fileNameProblem is why name cannot be a file's name in Save as ('' if it
// can): none, only dots, a folder separator or a character Windows refuses,
// a control character, or ending in a space or a dot.
export function fileNameProblem(name) {
  const n = String(name || '')
  if (n.trim() === '') return 'Type a file name.'
  if (/^\.+$/.test(n)) return 'A file name cannot be only dots.'
  if (/[\\/:*?"<>|]/.test(n)) return 'A file name cannot contain \\ / : * ? " < > |.'
  if (/[\u0000-\u001f]/.test(n)) return 'A file name cannot contain control characters.'
  if (/[ .]$/.test(n)) return 'A file name cannot end with a space or a dot.'
  if (n.length > 255) return 'A file name can be 255 characters at most.'
  return ''
}

// withExt adds the filter's first extension to a name typed without one.
export function withExt(name, exts) {
  const n = String(name || '')
  if (!exts || exts.length === 0 || typeShows(n, exts)) return n
  return n + exts[0]
}
