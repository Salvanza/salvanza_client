// The folder browser's (FolderPicker.jsx) and the trees' rules, as the
// system's own file dialogs have them: the sort order, which names a folder
// may have, the name a new folder gets, the type-ahead jump, and the
// system's words for a folder that cannot be opened. os is the system
// browsed ('windows', 'darwin', 'linux'), the computer the service runs on.

// osOfPath guesses the system from a path when it is not known: a drive or
// a backslash is Windows.
export function osOfPath(path) {
  const p = String(path || '')
  return /^[A-Za-z]:/.test(p) || p.includes('\\') ? 'windows' : 'linux'
}

// The system browsed, once the page knows it (GetSystemInfo's os).
let browsed = ''
export function setBrowsedOS(os) { browsed = os || '' }

// browsedOS is the system browsed, or until it is known the one path's form
// tells.
export function browsedOS(path) {
  return browsed || osOfPath(path)
}

// Natural order, case ignored: dir9 before dir10, 9a.txt before 10b.txt,
// as File Explorer, the GTK file chooser and Finder sort.
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

// sortKey: on Linux and macOS a dot that starts a name does not move it to
// the top (GTK and Finder sort ".config" with the c names).
function sortKey(name, os) {
  const n = String(name || '')
  return os !== 'windows' && n.length > 1 && n.startsWith('.') ? n.slice(1) : n
}

// compareNames orders two names naturally, case ignored; names equal so
// keep one order still (the raw text decides).
export function compareNames(a, b, os) {
  const c = collator.compare(sortKey(a, os), sortKey(b, os))
  if (c !== 0) return c
  const x = String(a || '')
  const y = String(b || '')
  return x < y ? -1 : x > y ? 1 : 0
}

// nameOf is the last part of a path (an entry without a name).
export function nameOf(path) {
  const p = String(path || '').replace(/[\\/]+$/, '')
  const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'))
  return i >= 0 ? p.slice(i + 1) : p
}

// sortEntries is a copy of list (entries with name, path, is_dir) with the
// folders first, each part in natural order. Rows without a path (notes)
// stay at the end, in their order.
export function sortEntries(list, os) {
  const rows = (list || []).filter((e) => e && e.path)
  const notes = (list || []).filter((e) => e && !e.path)
  const name = (e) => e.name || nameOf(e.path)
  rows.sort((a, b) => {
    if (!!a.is_dir !== !!b.is_dir) return a.is_dir ? -1 : 1
    return compareNames(name(a), name(b), os)
  })
  return rows.concat(notes)
}

// visibleItems leaves out the hidden entries unless they are to be shown.
export function visibleItems(list, showHidden) {
  return showHidden ? (list || []) : (list || []).filter((e) => !e.hidden)
}

// Windows' device names, which no file or folder may have (with or without
// an extension).
const DEVICE = /^(CON|PRN|AUX|NUL|CONIN\$|CONOUT\$|COM[0-9]|LPT[0-9])$/i

// folderNameProblem is why name cannot be a folder's name on os, as a code
// ('' when it can):
//   empty       nothing typed
//   dots        "." or ".."
//   long        over 255 bytes
//   winChars    Windows: one of \ / : * ? " < > | or a control character
//   trailing    Windows: a space or a dot at the end
//   device      Windows: CON, NUL, COM1 and the rest
//   slash       Linux: a "/" (or a NUL)
//   slashColon  macOS: a "/" or a ":"
export function folderNameProblem(name, os) {
  const n = String(name ?? '')
  const win = os === 'windows'
  if (n === '' || (win && n.trim() === '')) return 'empty'
  if (n === '.' || n === '..') return 'dots'
  if (new TextEncoder().encode(n).length > 255) return 'long'
  if (!win) {
    if (n.includes('/') || n.includes('\u0000')) return os === 'darwin' ? 'slashColon' : 'slash'
    if (os === 'darwin' && n.includes(':')) return 'slashColon'
    return ''
  }
  // eslint-disable-next-line no-control-regex
  if (/[\\/:*?"<>|\u0000-\u001f\u007f]/.test(n)) return 'winChars'
  if (/[ .]$/.test(n)) return 'trailing'
  let base = n
  const dot = base.indexOf('.')
  if (dot >= 0) base = base.slice(0, dot)
  if (DEVICE.test(base.replace(/ +$/, ''))) return 'device'
  return ''
}

// sameName reports two names the system takes as one: Windows and macOS
// ignore case, Linux does not.
export function sameName(a, b, os) {
  if (os === 'linux') return a === b
  return String(a).toLowerCase() === String(b).toLowerCase()
}

// newFolderName is the name a new folder gets at once, as the system's
// browser names it: Windows "New folder", "New folder (2)"; macOS
// "untitled folder", "untitled folder 2"; Linux (the GTK file chooser offers
// none; the file managers do so) "New folder", "New folder 2". base is that
// first name in the page's language; taken the names in the folder.
export function newFolderName(base, taken, os) {
  const has = (n) => (taken || []).some((t) => sameName(t, n, os))
  if (!has(base)) return base
  for (let i = 2; i < 10000; i++) {
    const n = os === 'windows' ? `${base} (${i})` : `${base} ${i}`
    if (!has(n)) return n
  }
  return base
}

// typeAhead is the row the letters typed so far (typed) move the mark to,
// from the row marked now (from, -1 for none), or -1 when none fits: as in
// the system's lists, one letter (or the same letter again and again) goes
// to the next row starting with it, round to the top; more letters go to
// the first row from the mark on that starts with them all. Case is
// ignored.
export function typeAhead(names, typed, from) {
  const list = names || []
  const n = list.length
  const t = String(typed || '').toLowerCase()
  if (n === 0 || t === '') return -1
  const starts = (i, s) => String(list[i] || '').toLowerCase().startsWith(s)
  const scan = (s, first) => {
    for (let k = 0; k < n; k++) {
      const i = (first + k + n) % n
      if (starts(i, s)) return i
    }
    return -1
  }
  const begin = from < 0 ? 0 : from
  if (t.length === 1) return scan(t, from < 0 ? 0 : from + 1)
  const whole = scan(t, begin)
  if (whole >= 0) return whole
  if ([...t].every((c) => c === t[0])) return scan(t[0], from < 0 ? 0 : from + 1)
  return -1
}

// TYPE_AHEAD_MS: a pause this long starts the letters typed again.
export const TYPE_AHEAD_MS = 1000

// openErrorKind sorts an error from opening a folder (ListDirectory) or
// making or renaming one: 'missing' (nothing there), 'notFolder' (a file
// there), 'exists' (the name is taken), 'notMade' (a rename of a folder
// this browser did not make), or ''.
export function openErrorKind(err) {
  const s = String(err || '')
  if (/^(Error: )?Only a folder made in this folder browser can be renamed here\.?$/.test(s)) return 'notMade'
  if (/does not exist$|no such file or directory|cannot find the (file|path) specified/i.test(s)) return 'missing'
  if (/is not a folder$|not a directory/i.test(s)) return 'notFolder'
  if (/already exists$/i.test(s)) return 'exists'
  return ''
}

// renameState says whether the folder browser may rename entry, a row of the
// folder open at path: 'ok' for a folder it made itself (entry.made, set by
// the service: the only kind it renames, as the service runs as SYSTEM or
// root), 'notMade' for any other folder (the Rename button is shown disabled,
// with the reason), 'none' when no folder is marked or the places are shown.
export function renameState(entry, path) {
  if (!entry || !entry.is_dir || !path) return 'none'
  return entry.made ? 'ok' : 'notMade'
}
