import { useEffect, useRef, useState } from 'react'
import { useTranslation } from '../i18n/i18nContext'
import Icon from './Icon'
import { WEB_NEEDS_ADMIN } from '../webAccess'
import { typeShows, joinPath, fileNameProblem, withExt } from './filePick'
import {
  setBrowsedOS, browsedOS, sortEntries, visibleItems, folderNameProblem, sameName, newFolderName,
  typeAhead, TYPE_AHEAD_MS, openErrorKind, renameState,
} from './pickerLogic'

// The web page's folder browser: what the app's system folder dialog is in
// the window, for the computer the service runs on, and made to behave as
// that system's own dialog does (File Explorer's on Windows, the GTK file
// chooser on Linux, the Open panel on macOS). Mount <FolderPickerHost />
// once; anywhere else call
//
//   const dir = await pickFolder({ title, start, purpose })   // the folder, or null
//
// purpose names what the folder is for ('restore-dest', say): with no start
// the picker opens where the last one chosen for it was (kept in the
// browser). It lists the places (the user folders, then the drives, or /
// with the mounted disks and shares), the folders in the one open in
// natural order (dir9 before dir10, case ignored, folders first), goes up,
// opens a path typed in, makes a new folder at once with the system's name
// for it, ready to be renamed (CreateFolder), and renames one (F2,
// RenameFolder; both written to the access log): only a folder it made
// itself (the service marks those "made"), as the service runs as SYSTEM or
// root and could otherwise rename any folder. Hidden items are left out
// until "Show hidden items" (Ctrl+H) is ticked. Keyboard: the arrow keys
// move in the list, letters typed jump to the first row starting with them,
// Enter opens the folder marked, Backspace or Alt+Up goes up, F2 renames,
// Escape cancels (or, while a name is typed, that name); Tab stays inside
// the box, and a click outside it does nothing (it is modal).
//
// Network shares (Windows): the service uses a share only with its server's
// saved network share login. A place whose server has none (the account's
// own mapped drive, say), or a share path refused for want of one, opens a
// small form to save a login there and then (SetShareLogin, which asks the
// password again and tries the login on that share before saving it).
//
// It picks files too, what the app's open and save dialogs are:
//
//   const f = await pickFile({ title, start, types })        // a file, or null
//   const fs = await pickFile({ ..., multiple: true })        // files, or null
//   const to = await pickSaveFile({ title, start, types, name }) // a new file's path, or null
//
// types: [{ label: 'JSON files', exts: ['.json'] }]; the list then shows the
// folders and the files of the type chosen (All files is offered too). In
// Save as, a click on a file takes its name; a name a file in the folder has
// already is refused unless replace is true.

let open = null

// The system of the computer browsed (the service's: GetSystemInfo's os),
// set by the page (pickerLogic.js keeps it, for the trees too); until it is
// known, a path's form tells.
export function setFolderPickerOS(os) { setBrowsedOS(os) }
const osFor = (path) => browsedOS(path)

// The last folder chosen for each purpose, kept in the browser (as the
// systems' dialogs keep it per program).
const LAST_KEY = 'folderPicker.last.'
const purposeOf = (r) => r.purpose || `${r.mode || 'folder'}:${r.title || ''}`
function recall(purpose) {
  try { return localStorage.getItem(LAST_KEY + purpose) || '' } catch (_e) { return '' }
}
function remember(purpose, dir) {
  try { if (dir) localStorage.setItem(LAST_KEY + purpose, dir) } catch (_e) { /* not kept */ }
}
const HIDDEN_KEY = 'folderPicker.showHidden'
function recallShowHidden() {
  try { return localStorage.getItem(HIDDEN_KEY) === '1' } catch (_e) { return false }
}

// sentence is an error from the service as a sentence: its first letter in
// capitals (Go's errors start in lower case).
const sentence = (err) => {
  const s = String(err || '')
  return s.charAt(0).toUpperCase() + s.slice(1)
}

// needLoginServer is the server named by the service's refusal of a share
// whose server has no saved login, or ''.
export function needLoginServer(err) {
  const m = /no network share login is saved for \\\\([^\s:\\/]+)/.exec(String(err || ''))
  return m ? m[1] : ''
}

export function pickFolder(opts = {}) {
  return new Promise((resolve) => {
    if (!open) { resolve(null); return }
    open({ ...opts, mode: 'folder', resolve })
  })
}

export function pickFile(opts = {}) {
  return new Promise((resolve) => {
    if (!open) { resolve(null); return }
    open({ ...opts, mode: 'open', resolve })
  })
}

export function pickSaveFile(opts = {}) {
  return new Promise((resolve) => {
    if (!open) { resolve(null); return }
    open({ ...opts, mode: 'save', resolve })
  })
}

// parentOf is the folder above path, or '' at a drive's or the system's root
// (the places are shown there).
export function parentOf(path) {
  if (!path) return ''
  const win = /^[A-Za-z]:[\\/]?$/.test(path) || path.includes('\\')
  const sep = win ? '\\' : '/'
  let p = path
  while (p.length > 1 && (p.endsWith('/') || p.endsWith('\\')) && !/^[A-Za-z]:[\\/]$/.test(p)) p = p.slice(0, -1)
  if (p === '/' || /^[A-Za-z]:[\\/]?$/.test(p)) return ''
  if (/^\\\\[^\\]+\\[^\\]+$/.test(p)) return '' // \\server\share
  const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'))
  if (i < 0) return ''
  if (i === 0) return '/'
  const up = p.slice(0, i)
  if (/^[A-Za-z]:$/.test(up)) return up + sep
  return up
}

export default function FolderPickerHost() {
  const { t } = useTranslation()
  const tl = (key, fallback, params) => {
    const v = t(key, params)
    if (v && v !== key) return v
    let s = fallback
    for (const [p, x] of Object.entries(params || {})) s = s.split(`{${p}}`).join(String(x))
    return s
  }
  const [req, setReq] = useState(null)
  const [path, setPath] = useState('') // '' shows the places
  const [typed, setTyped] = useState('')
  const [listed, setListed] = useState([]) // what the open folder holds
  const [typeIdx, setTypeIdx] = useState(0) // the type filter chosen (types.length: All files)
  const [picked, setPicked] = useState([]) // the files picked (multiple)
  const [fileName, setFileName] = useState('') // Save as
  const [mark, setMark] = useState(-1) // the highlighted row, -1 for none
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  // A folder's name being typed in its row: { kind: 'new' | 'rename', path,
  // orig, name }. A new folder is made at once with the system's name for it
  // and then renamed so, as File Explorer does.
  const [edit, setEdit] = useState(null)
  const editRef = useRef(null)
  const editInputRef = useRef(null)
  const [showHidden, setShowHidden] = useState(recallShowHidden)
  const showHiddenRef = useRef(showHidden)
  showHiddenRef.current = showHidden
  const [notes, setNotes] = useState([]) // remarks on the places that cannot be used
  const [login, setLogin] = useState(null) // { server, path, user, pass } while saving a share login
  const loginRef = useRef(null)
  const boxRef = useRef(null)
  const listRef = useRef(null)
  const returnFocus = useRef(null)
  const loadGen = useRef(0)
  // The letters typed for the type-ahead jump, and when the last one was.
  const typedAhead = useRef({ text: '', at: 0 })
  // The request and type filter as go() reads them (it runs before the
  // state of a request just opened is set).
  const reqRef = useRef(null)
  const typeIdxRef = useRef(0)
  const mode = req?.mode || 'folder'
  const types = req?.types || []
  const files = mode !== 'folder'
  const os = osFor(path || req?.start || '')

  // shownOf is what the list shows of what a folder holds: its folders, and
  // picking files, the files of the type chosen; hidden items only when
  // they are to be shown.
  function shownOf(list, idx) {
    const r = reqRef.current
    const seen = visibleItems(list, showHiddenRef.current)
    if (!r || (r.mode || 'folder') === 'folder') return seen
    const ts = r.types || []
    const exts = idx < ts.length ? ts[idx].exts : []
    return seen.filter((e) => e.is_dir || typeShows(e.name, exts))
  }
  const items = shownOf(listed, typeIdx)
  const exts = typeIdx < types.length ? types[typeIdx].exts : []

  // rowLabel is what a row shows: a user folder's name (Home, Desktop...),
  // a drive or mount by its path, anything else by its name.
  function rowLabel(e) {
    if (e.place) {
      return {
        home: tl('fpPlaceHome', 'Home'),
        desktop: tl('fpPlaceDesktop', 'Desktop'),
        documents: tl('fpPlaceDocuments', 'Documents'),
        downloads: tl('fpPlaceDownloads', 'Downloads'),
      }[e.place] || e.name
    }
    return path === '' && !e.name.includes(' (') ? e.path : e.name
  }

  useEffect(() => {
    open = (r) => {
      returnFocus.current = document.activeElement
      reqRef.current = r
      typeIdxRef.current = 0
      setReq(r)
      setError('')
      editRef.current = null
      setEdit(null)
      setLogin(null)
      setTypeIdx(0)
      setPicked([])
      setFileName(r.mode === 'save' ? (r.name || '') : '')
      // With no folder given, where the last one chosen for this purpose
      // was (a folder gone since opens the nearest one above it).
      go(r.start || recall(purposeOf(r)) || '', undefined, true, r.mode || 'folder')
    }
    return () => { open = null }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const app = () => window.go?.main?.App || {}

  // Like the system's own dialogs, the open folder follows the disk: every
  // 3 seconds while the picker is open and the page shown, the folder is
  // read again, and its rows change only if what is in it did. The row
  // highlighted stays on the same name. Not while a folder is being opened
  // or named, or a share login is asked for.
  const pathRef = useRef('')
  pathRef.current = path
  const listedRef = useRef([])
  listedRef.current = listed
  const markRef = useRef(-1)
  markRef.current = mark
  const quietRef = useRef(false)
  quietRef.current = !req || busy || !!edit || !!login || !!error
  useEffect(() => {
    if (!req) return undefined
    let reading = false
    const id = setInterval(async () => {
      if (reading || document.hidden || quietRef.current) return
      const dir = pathRef.current
      const gen = loadGen.current
      const withFiles = (reqRef.current?.mode || 'folder') !== 'folder'
      reading = true
      try {
        let list = dir === ''
          ? (app().ListFolderPlaces ? await app().ListFolderPlaces() : await app().ListDirectory(''))
          : (await app().ListDirectory(dir)).filter((e) => e.is_dir || (withFiles && e.path) || (!e.path && e.note))
        if (gen !== loadGen.current || dir !== pathRef.current) return
        list = (list || []).filter((e) => e.path)
        if (dir !== '') list = sortEntries(list, osFor(dir))
        const prev = listedRef.current
        if (prev.length === list.length && prev.every((e, i) => e.path === list[i].path && !!e.is_dir === !!list[i].is_dir && !!e.hidden === !!list[i].hidden && !!e.made === !!list[i].made)) return
        const m = markRef.current
        const was = m >= 0 ? shownOf(prev, typeIdxRef.current)[m] : null
        setListed(list)
        setMark(was ? shownOf(list, typeIdxRef.current).findIndex((e) => e.path === was.path) : -1)
      } catch (_err) {
        // keep what is shown; the next look tries again
      } finally {
        reading = false
      }
    }, 3000)
    return () => clearInterval(id)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [req])

  // go opens dir ('' for the places). When it cannot be opened, the folder
  // above it is tried, so a start folder that is gone still opens near it.
  const go = async (dir, selectName, fallBack, modeNow) => {
    const gen = ++loadGen.current
    const withFiles = (modeNow || mode) !== 'folder'
    // A name being typed in a row of the folder left goes with it.
    if (editRef.current && dir !== pathRef.current) { editRef.current = null; setEdit(null) }
    setBusy(true)
    setError('')
    try {
      let list
      if (dir === '') {
        list = app().ListFolderPlaces ? await app().ListFolderPlaces() : await app().ListDirectory('')
      } else {
        // Folders (and files, picking files), and the notes (a long folder
        // shown in part).
        list = (await app().ListDirectory(dir)).filter((e) => e.is_dir || (withFiles && e.path) || (!e.path && e.note))
      }
      if (gen !== loadGen.current) return
      setPath(dir)
      setTyped(dir)
      setLogin(null)
      typedAhead.current = { text: '', at: 0 }
      setNotes((list || []).filter((e) => !e.path && e.note).map((e) => e.note))
      list = (list || []).filter((e) => e.path)
      // The places keep their order (user folders, then drives); a folder's
      // rows are in the system's order.
      if (dir !== '') list = sortEntries(list, osFor(dir))
      setListed(list)
      // Nothing is highlighted in a folder just opened, so Choose takes the
      // folder itself; going up highlights the folder come from, and a new
      // folder is highlighted once made.
      const i = selectName ? shownOf(list, typeIdxRef.current).findIndex((e) => e.name === selectName) : -1
      setMark(i)
    } catch (err) {
      if (gen !== loadGen.current) return
      const server = needLoginServer(err)
      if (server && dir !== '') {
        // A share whose server has no saved login: offer to save one.
        setError(sentence(err))
        setTyped(dir)
        setLogin({ server, path: dir, user: '', pass: '' })
        return
      }
      if (fallBack && dir !== '') {
        go(parentOf(dir), undefined, true)
        return
      }
      setError(friendlyError(err, dir))
      setTyped(dir)
    } finally {
      if (gen === loadGen.current) setBusy(false)
    }
  }

  useEffect(() => {
    // Keep the marked row in view.
    const row = listRef.current?.querySelector(`[data-row="${mark}"]`)
    if (row && row.scrollIntoView) row.scrollIntoView({ block: 'nearest' })
  }, [mark, items])

  // The list has the focus when the picker opens and when a name typed in a
  // row is done (unless the focus went on to another control of the box).
  const editing = !!edit
  useEffect(() => {
    if (!req || !listRef.current || editing) return
    const a = document.activeElement
    if (!a || a === document.body || !boxRef.current?.contains(a) || listRef.current.contains(a)) listRef.current.focus()
  }, [req, editing])

  // friendlyError is an error from opening (or making, or renaming) a
  // folder in the system's own words: Windows' "can't find", the others'
  // "does not exist", "is not a folder", a name taken; else the service's.
  function friendlyError(err, dir) {
    const kind = openErrorKind(err)
    const p = dir || ''
    if (kind === 'missing' && p) {
      return osFor(p) === 'windows'
        ? tl('fpNotFoundWin', "Windows can't find '{path}'. Check the spelling and try again.", { path: p })
        : tl('fpNotFound', "The folder '{path}' does not exist.", { path: p })
    }
    if (kind === 'notFolder' && p) return tl('fpNotAFolder', "'{path}' is not a folder.", { path: p })
    if (kind === 'exists') return tl('fpNameExists', 'A folder with that name already exists.')
    if (kind === 'notMade') return tl('fpRenameOnlyMade', 'Only a folder made in this folder browser can be renamed here.')
    return sentence(err)
  }

  // nameMessage is a folderNameProblem code in words.
  const nameMessage = (code) => ({
    empty: tl('fpNameEmpty', 'Type a name for the folder.'),
    dots: tl('fpNameDots', 'A folder cannot be named "." or "..".'),
    long: tl('fpNameLong', 'The name is too long.'),
    winChars: tl('fpNameWinChars', 'A file name can\'t contain any of the following characters: \\ / : * ? " < > |'),
    trailing: tl('fpNameTrailing', 'A folder name cannot end with a space or a dot.'),
    device: tl('fpNameDevice', 'The specified device name is invalid.'),
    slash: tl('fpNameSlash', 'The folder name cannot contain "/".'),
    slashColon: tl('fpNameSlashColon', 'The folder name cannot contain "/" or ":".'),
  }[code] || '')

  const close = (value) => {
    if (!req) return
    if (value && (Array.isArray(value) ? value.length > 0 : true)) {
      // Kept for the next picker of this purpose: the folder chosen, or the
      // folder of the file.
      const first = Array.isArray(value) ? value[0] : value
      remember(purposeOf(req), (req.mode || 'folder') === 'folder' ? first : parentOf(first))
    }
    editRef.current = null
    setEdit(null)
    req.resolve(value)
    setReq(null)
    const el = returnFocus.current
    returnFocus.current = null
    setTimeout(() => { if (el && document.contains(el)) el.focus() }, 0)
  }

  // Escape cancels the picker wherever the focus is (on a row, on a button,
  // or lost to the page), as the system's dialogs do; only while a name is
  // typed in a row does it cancel that name, and in the share login form
  // that form. It is caught before the page's own handlers, so nothing under
  // the picker closes with it.
  const closeRef = useRef(close)
  closeRef.current = close
  loginRef.current = login
  const loginFormRef = useRef(null)
  useEffect(() => {
    if (!req) return undefined
    const onKey = (e) => {
      if (e.key !== 'Escape') return
      if (editInputRef.current && e.target === editInputRef.current) return // the row's own handler
      e.preventDefault()
      e.stopPropagation()
      if (loginRef.current && loginFormRef.current && loginFormRef.current.contains(e.target)) { setLogin(null); return }
      closeRef.current(null)
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [req])

  const goUp = () => {
    if (path === '') return
    const parts = path.replace(/[\\/]+$/, '').split(/[\\/]/)
    go(parentOf(path), parts[parts.length - 1])
  }

  const canMakeFolders = !!app().CreateFolder && !WEB_NEEDS_ADMIN
  const canRename = !!app().RenameFolder && !WEB_NEEDS_ADMIN

  const startEdit = (ed) => {
    editRef.current = { ...ed, name: ed.orig }
    setEdit(editRef.current)
    setError('')
  }
  const endEdit = () => {
    editRef.current = null
    setEdit(null)
  }
  const refocusEdit = () => setTimeout(() => {
    const el = editInputRef.current
    if (el) { el.focus(); el.select() }
  }, 0)

  // newFolder makes a folder at once with the system's name for a new one
  // ("New folder", "New folder (2)" when taken, and so on), then opens its
  // name for typing, as File Explorer does.
  const newFolder = async () => {
    if (!path || busy || editRef.current || !canMakeFolders) return
    setBusy(true)
    setError('')
    const base = os === 'darwin' ? tl('fpDefaultFolderMac', 'untitled folder') : tl('fpDefaultFolder', 'New folder')
    const taken = listed.map((e) => e.name)
    try {
      let made = null
      for (let i = 0; i < 25 && !made; i++) {
        const name = newFolderName(base, taken, os)
        try {
          const e = await app().CreateFolder(path, name)
          made = { name: e?.name || name, path: e?.path || joinPath(path, name) }
        } catch (err) {
          // A file of that name, or a folder made meanwhile: the next number.
          if (openErrorKind(err) !== 'exists') throw err
          taken.push(name)
        }
      }
      if (!made) throw new Error('already exists')
      await go(path, made.name)
      startEdit({ kind: 'new', path: made.path, orig: made.name })
    } catch (err) {
      setError(friendlyError(err, path))
      setBusy(false)
    }
  }

  // startRename opens the marked folder's name for typing (F2): only a
  // folder this browser made; on any other F2 does nothing (the Rename
  // button, disabled, says why).
  const startRename = () => {
    const m = mark >= 0 ? items[mark] : null
    if (renameState(m, path) !== 'ok' || busy || editRef.current || !canRename) return
    startEdit({ kind: 'rename', path: m.path, orig: m.name })
  }

  // commitEdit gives the folder the name typed (Enter, or the focus moving
  // on). A name the system refuses, or one taken, is said and stays to be
  // put right; Escape keeps the name it had.
  const commitEdit = async () => {
    const ed = editRef.current
    if (!ed || ed.saving) return
    const name = ed.name
    if (name === ed.orig) { endEdit(); return }
    const code = folderNameProblem(name, os)
    if (code) { setError(nameMessage(code)); refocusEdit(); return }
    if (listed.some((x) => x.path !== ed.path && sameName(x.name, name, os))) {
      setError(tl('fpNameExists', 'A folder with that name already exists.'))
      refocusEdit()
      return
    }
    ed.saving = true
    try {
      const r = await app().RenameFolder(ed.path, name)
      endEdit()
      setError('')
      await go(path, r?.name || name)
    } catch (err) {
      ed.saving = false
      setError(friendlyError(err, ed.path))
      refocusEdit()
    }
  }

  const onEditKey = (e) => {
    if (e.key === 'Tab') return // the box moves the focus on; the blur names it
    e.stopPropagation()
    if (e.key === 'Enter') { e.preventDefault(); commitEdit() }
    else if (e.key === 'Escape') { e.preventDefault(); setError(''); endEdit() }
  }

  const toggleHidden = () => {
    const was = mark >= 0 ? items[mark] : null
    const next = !showHidden
    showHiddenRef.current = next
    setShowHidden(next)
    try { localStorage.setItem(HIDDEN_KEY, next ? '1' : '0') } catch (_e) { /* not kept */ }
    setMark(was ? shownOf(listed, typeIdx).findIndex((x) => x.path === was.path) : -1)
  }

  // open is go for a row: a share whose server has no saved login asks for
  // one first.
  const togglePicked = (p) => setPicked((was) => (was.includes(p) ? was.filter((x) => x !== p) : [...was, p]))

  // pickRow is a click on a row: it is marked; a file is also picked
  // (several), or its name taken (Save as).
  const pickRow = (e, i) => {
    dropTyped()
    setMark(i)
    if (e.is_dir) return
    if (mode === 'save') { setFileName(e.name); setError('') }
    else if (req?.multiple) togglePicked(e.path)
  }

  const openRow = (e) => {
    if (!e.is_dir) {
      // A file: chosen (one), picked or dropped (several), its name taken
      // (Save as, where Choose then saves).
      if (mode === 'open' && !req?.multiple) close(e.path)
      else if (mode === 'open') togglePicked(e.path)
      else if (mode === 'save') { setFileName(e.name); setError('') }
      return
    }
    if (e.need_login) {
      setError('')
      setLogin({ server: e.need_login, path: e.path, user: '', pass: '' })
      return
    }
    go(e.path)
  }

  // saveLogin saves the network share login typed (the service tries it on
  // the share first, after the password typed again), then opens the share.
  const saveLogin = async () => {
    if (!login || !login.user.trim() || !login.pass) return
    setBusy(true)
    setError('')
    try {
      await app().SetShareLogin(login.server, login.user.trim(), login.pass, login.path)
      const to = login.path
      setLogin(null)
      await go(to)
    } catch (err) {
      setError(sentence(err))
      setBusy(false)
    }
  }

  // Picking in the list drops a path typed but not opened (one that could
  // not be opened, say), so Choose takes the list's folder again.
  const dropTyped = () => {
    if (typed.trim() !== path) { setTyped(path); setError('') }
  }

  // onTypeAhead moves the mark to the first row starting with the letters
  // typed in quick succession (a pause of TYPE_AHEAD_MS starts again; a key
  // that moves the mark starts again too). It reports whether it took the key.
  const onTypeAhead = (e) => {
    const ta = typedAhead.current
    const now = Date.now()
    const fresh = now - ta.at > TYPE_AHEAD_MS
    const letter = e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey
    if (!letter || (e.key === ' ' && (fresh || ta.text === ''))) {
      typedAhead.current = { text: '', at: 0 }
      return false
    }
    const text = (fresh ? '' : ta.text) + e.key
    typedAhead.current = { text, at: now }
    e.preventDefault()
    const i = typeAhead(items.map(rowLabel), text, mark)
    if (i >= 0) { dropTyped(); setMark(i) }
    return true
  }

  const onListKey = (e) => {
    if (busy) return
    if (e.altKey && e.key === 'ArrowUp') { e.preventDefault(); typedAhead.current = { text: '', at: 0 }; goUp(); return }
    if (e.key === 'F2') { e.preventDefault(); startRename(); return }
    if (onTypeAhead(e)) return
    if (items.length === 0 && e.key !== 'Backspace' && e.key !== 'ArrowLeft') return
    if (['ArrowDown', 'ArrowUp', 'Home', 'End', 'PageDown', 'PageUp', ' '].includes(e.key)) dropTyped()
    if (e.key === 'ArrowDown') { e.preventDefault(); setMark((m) => Math.min(items.length - 1, m + 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setMark((m) => Math.max(0, m - 1)) }
    else if (e.key === 'Home') { e.preventDefault(); setMark(0) }
    else if (e.key === 'End') { e.preventDefault(); setMark(Math.max(0, items.length - 1)) }
    else if (e.key === 'PageDown') { e.preventDefault(); setMark((m) => Math.min(items.length - 1, m + 10)) }
    else if (e.key === 'PageUp') { e.preventDefault(); setMark((m) => Math.max(0, m - 10)) }
    else if (e.key === ' ' && mark >= 0 && items[mark] && !items[mark].is_dir && files) { e.preventDefault(); pickRow(items[mark], mark) } // Space on a file: pick it
    else if (e.key === ' ' && mark >= 0) { e.preventDefault(); setMark(-1) } // Space: back to the open folder itself
    else if (e.key === 'Enter' || e.key === 'ArrowRight') { e.preventDefault(); if (items[mark]) openRow(items[mark]) }
    else if (e.key === 'Backspace' || e.key === 'ArrowLeft') { e.preventDefault(); goUp() }
  }

  const onBoxKey = (e) => {
    // Ctrl+H (the GTK file chooser's key; Cmd+Shift+. on macOS) shows or
    // hides the hidden items.
    if (((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && (e.key === 'h' || e.key === 'H')) ||
      (e.metaKey && e.shiftKey && e.code === 'Period')) {
      e.preventDefault()
      toggleHidden()
      return
    }
    if (e.key !== 'Tab') return
    const all = [...boxRef.current.querySelectorAll('button:not([disabled]), input:not([tabindex="-1"]), select, [tabindex="0"]')]
    if (all.length === 0) return
    const i = all.indexOf(document.activeElement)
    const next = e.shiftKey ? (i <= 0 ? all.length - 1 : i - 1) : (i === all.length - 1 ? 0 : i + 1)
    e.preventDefault()
    all[next].focus()
  }

  if (!req) return null

  const title = req.title || (mode === 'save' ? tl('fpSaveTitle', 'Save as')
    : mode === 'open' ? (req.multiple ? tl('fpFilesTitle', 'Choose files') : tl('fpFileTitle', 'Choose a file'))
      : tl('fpTitle', 'Choose a folder'))
  const where = path === '' ? tl('fpPlaces', 'Drives and mounted folders') : path
  const typedPending = typed.trim() !== path
  const marked = mark >= 0 ? items[mark] : null
  // A share whose server has no saved login cannot be chosen until one is.
  const markNeedsLogin = !!(marked && marked.need_login)
  // What Choose returns. A folder: the highlighted folder, or else the one
  // open. A file: the highlighted file. Several files: those picked. Save as:
  // the name typed in the folder open. Not while the path box holds a path
  // not opened yet (it may not exist).
  let target = ''
  let nameProblem = ''
  if (mode === 'folder') target = marked ? marked.path : path
  else if (mode === 'open' && !req.multiple) target = marked && !marked.is_dir ? marked.path : ''
  else if (mode === 'save' && path !== '') {
    const name = withExt(fileName.trim(), exts)
    nameProblem = fileNameProblem(fileName.trim())
    if (!nameProblem && !req.replace && listed.some((e) => !e.is_dir && e.name.toLowerCase() === name.toLowerCase())) {
      nameProblem = tl('fpNameTaken', 'A file of that name is here already: type another name.')
    }
    if (!nameProblem) target = joinPath(path, name)
  }
  // Picking files (or saving), a folder marked: the button opens it, as the
  // systems' Open and Save buttons do.
  const opensMarked = files && !!marked && marked.is_dir
  const canChoose = !busy && !typedPending && !login && (opensMarked ||
    (!markNeedsLogin && (mode === 'open' && req.multiple ? picked.length > 0 : target !== '')))
  const choose = () => {
    if (opensMarked) { openRow(marked); return }
    close(mode === 'open' && req.multiple ? picked : target)
  }
  const chooseLabel = opensMarked ? tl('fpGo', 'Open') : req.chooseLabel || (mode === 'save' ? tl('fpSave', 'Save')
    : mode === 'open' ? (req.multiple ? tl('fpChooseFiles', 'Choose the files picked') : tl('fpChooseFile', 'Choose this file'))
      : tl('fpChoose', 'Choose this folder'))
  // Rename: only a folder this browser made; any other folder marked leaves
  // the button disabled with the reason on it.
  const markedRename = renameState(marked, path)
  const renameTitle = WEB_NEEDS_ADMIN ||
    (markedRename === 'notMade' ? tl('fpRenameOnlyMade', 'Only a folder made in this folder browser can be renamed here.') : 'F2')

  return (
    <div
      style={{
        position: 'fixed', inset: 0, background: 'var(--bg-000000-a50, rgba(0,0,0,0.5))',
        // Held near the top, so the box does not jump as a message comes and goes.
        display: 'flex', alignItems: 'flex-start', justifyContent: 'center', zIndex: 1275, padding: '8vh 16px 16px',
      }}
      // Modal, as the system's dialogs are: a click outside the box does
      // nothing (and does not take the focus out of it).
      onMouseDown={(e) => { if (e.target === e.currentTarget) e.preventDefault() }}
      onKeyDown={onBoxKey}
    >
      <div
        ref={boxRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="folder-picker-title"
        style={{
          maxWidth: '640px', width: '100%', background: 'var(--bg-ffffff, #fff)', borderRadius: '8px',
          overflow: 'hidden', boxShadow: '0 12px 44px var(--sh-000000-a35, rgba(0,0,0,.35))',
          display: 'flex', flexDirection: 'column', maxHeight: '86vh',
        }}
      >
        <div
          id="folder-picker-title"
          style={{
            background: 'var(--accent)', color: 'var(--fg-ffffff, #fff)', padding: '12px 18px',
            fontSize: '16px', fontWeight: 600, display: 'flex', alignItems: 'center', gap: '10px',
          }}
        >
          <Icon name="folder" size="20px" />
          <span>{title}</span>
        </div>
        <div style={{ padding: '14px 18px 0', display: 'flex', gap: '8px', alignItems: 'center', flexWrap: 'wrap' }}>
          <button className="btn btn-secondary" style={{ margin: 0 }} onClick={() => go('')} disabled={busy || path === ''}>
            {tl('fpPlacesBtn', 'Places')}
          </button>
          <button className="btn btn-secondary" style={{ margin: 0 }} onClick={goUp} disabled={busy || path === ''} aria-label={tl('fpUp', 'Up one folder')}>
            {tl('fpUpBtn', 'Up')}
          </button>
          <form style={{ display: 'flex', gap: '6px', flex: '1 1 240px', margin: 0 }} onSubmit={(e) => { e.preventDefault(); go(typed.trim()) }}>
            <input
              type="text"
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              aria-label={tl('fpPathLabel', 'Folder path')}
              placeholder={tl('fpPathPlaceholder', 'Type a folder path and press Enter')}
              spellCheck={false}
              style={{ flex: 1, minWidth: 0 }}
            />
            <button type="submit" className="btn btn-secondary" style={{ margin: 0 }} disabled={busy}>
              {tl('fpGo', 'Open')}
            </button>
          </form>
        </div>
        <div style={{ padding: '8px 18px 0', fontSize: '13px', color: 'var(--fg-64748b, #64748b)', overflowWrap: 'anywhere' }} aria-live="polite">
          {busy ? tl('fpLoading', 'Loading...') : where}
        </div>
        {notes.length > 0 && path === '' && (
          <div data-testid="fp-notes" style={{ margin: '8px 18px 0', padding: '8px 10px', borderRadius: '6px', background: 'var(--bg-fffbeb, #fffbeb)', color: 'var(--fg-92400e, #92400e)', fontSize: '13px', overflowWrap: 'anywhere' }}>
            {notes.map((n) => <div key={n}>{n}</div>)}
          </div>
        )}
        {error && (
          <div role="alert" style={{ margin: '8px 18px 0', padding: '8px 10px', borderRadius: '6px', background: 'var(--bg-fff5f5, #fff5f5)', color: 'var(--fg-c53030, #c53030)', fontSize: '13px', overflowWrap: 'anywhere' }}>
            {error}
          </div>
        )}
        <div
          ref={listRef}
          role="listbox"
          tabIndex={0}
          aria-label={where}
          aria-activedescendant={mark >= 0 && items[mark] ? `fp-row-${mark}` : undefined}
          onKeyDown={onListKey}
          style={{
            margin: '10px 18px 0', border: '1px solid var(--bd-e2e8f0, #e2e8f0)', borderRadius: '6px',
            minHeight: '220px', maxHeight: '44vh', overflowY: 'auto', outlineOffset: '2px',
          }}
        >
          {items.length === 0 && !busy && (
            <div style={{ padding: '12px', color: 'var(--fg-64748b, #64748b)', fontSize: '14px' }}>
              {files ? tl('fpEmptyFiles', 'No folders or files of this type here.') : tl('fpEmpty', 'No folders here.')}
            </div>
          )}
          {items.map((e, i) => (
            <div
              key={e.path}
              id={`fp-row-${i}`}
              data-row={i}
              role="option"
              aria-selected={i === mark || picked.includes(e.path)}
              onClick={() => pickRow(e, i)}
              onDoubleClick={() => openRow(e)}
              style={{
                padding: '6px 10px', cursor: 'pointer', display: 'flex', alignItems: 'center', gap: '8px', fontSize: '14px',
                background: i === mark ? 'var(--bg-ebf4ff, #ebf4ff)' : 'transparent', minWidth: 0,
                // A hidden item shown is paler, as File Explorer and Finder draw it.
                opacity: e.hidden ? 0.6 : 1,
              }}
            >
              {req.multiple && !e.is_dir && (
                <input type="checkbox" tabIndex={-1} readOnly checked={picked.includes(e.path)} aria-hidden="true" style={{ margin: 0 }} />
              )}
              <Icon name={e.place === 'home' ? 'user' : e.is_dir ? 'folder' : 'file'} size="16px" />
              {edit && edit.path === e.path ? (
                <input
                  ref={editInputRef}
                  type="text"
                  autoFocus
                  value={edit.name}
                  onChange={(ev) => { editRef.current = { ...editRef.current, name: ev.target.value }; setEdit(editRef.current); setError('') }}
                  onFocus={(ev) => ev.target.select()}
                  onKeyDown={onEditKey}
                  onBlur={() => { if (editRef.current && !editRef.current.saving) commitEdit() }}
                  onClick={(ev) => ev.stopPropagation()}
                  onDoubleClick={(ev) => ev.stopPropagation()}
                  aria-label={edit.kind === 'new' ? tl('fpNewName', 'Name of the new folder') : tl('fpRenameLabel', 'New name of the folder')}
                  maxLength={255}
                  spellCheck={false}
                  style={{ flex: '1 1 auto', minWidth: 0, margin: 0, padding: '1px 4px', fontSize: '14px' }}
                />
              ) : (
                // One line, cut with an ellipsis; the whole name as its tooltip.
                <span title={e.place ? e.path : rowLabel(e)} style={{ flex: '1 1 auto', minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {rowLabel(e)}
                  {e.place && <span style={{ marginLeft: '8px', fontSize: '12px', color: 'var(--fg-64748b, #64748b)' }}>{e.path}</span>}
                </span>
              )}
              {e.need_login && (
                <span style={{ fontSize: '12px', color: 'var(--fg-64748b, #64748b)', flex: '0 0 auto' }}>{tl('fpNeedsLogin', 'needs a network share login')}</span>
              )}
            </div>
          ))}
        </div>
        <div style={{ padding: '8px 18px 0', display: 'flex', alignItems: 'center', gap: '6px', fontSize: '13px' }}>
          <input
            id="fp-hidden"
            type="checkbox"
            checked={showHidden}
            onChange={toggleHidden}
            aria-keyshortcuts="Control+H"
            style={{ margin: 0 }}
          />
          <label htmlFor="fp-hidden" title="Ctrl+H">{tl('fpShowHidden', 'Show hidden items')}</label>
        </div>
        <div style={{ padding: '8px 18px 0', fontSize: '12px', color: 'var(--fg-64748b, #64748b)' }}>
          {mode === 'folder' ? tl('fpKeysHint', 'Enter or a double click opens a folder; Backspace goes up.')
            : req.multiple ? tl('fpKeysHintMulti', 'A click or Space picks or drops a file; Enter or a double click opens a folder; Backspace goes up.')
              : mode === 'save' ? tl('fpKeysHintSave', 'A click on a file takes its name; Enter or a double click opens a folder; Backspace goes up.')
                : tl('fpKeysHintFile', 'Enter or a double click opens a folder or chooses a file; Backspace goes up.')}
        </div>
        {types.length > 0 && (
          <div style={{ padding: '8px 18px 0', display: 'flex', gap: '8px', alignItems: 'center', fontSize: '13px' }}>
            <label htmlFor="fp-type">{tl('fpType', 'Show:')}</label>
            <select
              id="fp-type"
              value={typeIdx}
              onChange={(ev) => { const i = Number(ev.target.value); typeIdxRef.current = i; setTypeIdx(i); setMark(-1) }}
            >
              {types.map((ty, i) => <option key={ty.label} value={i}>{ty.label}</option>)}
              <option value={types.length}>{tl('fpAllFiles', 'All files')}</option>
            </select>
          </div>
        )}
        {mode === 'save' && (
          <div style={{ padding: '8px 18px 0', display: 'flex', gap: '8px', alignItems: 'center', fontSize: '13px' }}>
            <label htmlFor="fp-name">{tl('fpFileName', 'File name:')}</label>
            <input
              id="fp-name"
              type="text"
              value={fileName}
              // Typing a name puts the button back to Save (a folder marked
              // made it Open).
              onChange={(ev) => { setFileName(ev.target.value); if (marked && marked.is_dir) setMark(-1) }}
              onKeyDown={(ev) => { if (ev.key === 'Enter' && canChoose) { ev.preventDefault(); choose() } }}
              maxLength={255}
              spellCheck={false}
              style={{ flex: 1, minWidth: 0 }}
            />
          </div>
        )}
        <div style={{ padding: '6px 18px 0', fontSize: '13px', overflowWrap: 'anywhere' }} aria-live="polite" data-testid="fp-target">
          {typedPending
            ? tl('fpOpenTypedFirst', 'Open the path typed first (Enter or Open), or pick a folder in the list.')
            : mode === 'save' && path === ''
              ? tl('fpSaveOpenFolder', 'Open the folder to save in.')
              : mode === 'save' && nameProblem
                ? nameProblem
                : mode === 'open' && req.multiple
                  ? (picked.length > 0
                    ? <>{tl('fpPickedFiles', 'Files picked:')} {picked.length} <span style={{ fontFamily: 'var(--mono, monospace)' }}>{picked.join(', ')}</span></>
                    : tl('fpPickSome', 'Pick one or more files.'))
                  : target
                    ? <>{mode === 'save' ? tl('fpSaveTarget', 'Save as:') : mode === 'open' ? tl('fpFileTarget', 'File to use:') : tl('fpTarget', 'Folder to use:')} <span style={{ fontFamily: 'var(--mono, monospace)' }}>{target}</span></>
                    : mode === 'open' ? tl('fpPickFile', 'Pick a file.') : null}
        </div>
        {login && (
          <form
            ref={loginFormRef}
            data-testid="fp-login"
            style={{ display: 'flex', flexDirection: 'column', gap: '8px', margin: '10px 18px 0', padding: '10px', border: '1px solid var(--bd-e2e8f0, #e2e8f0)', borderRadius: '6px' }}
            onSubmit={(ev) => { ev.preventDefault(); saveLogin() }}
          >
            <div style={{ fontSize: '13px', overflowWrap: 'anywhere' }}>
              {tl('fpLoginIntro', 'No network share login is saved for this server. The service uses a share only with its server\'s saved login: save one to use it. It is tried on the share before it is saved.')}
              {' '}<span style={{ fontFamily: 'var(--mono, monospace)' }}>{'\\\\' + login.server}</span>
            </div>
            <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
              <input
                type="text"
                autoFocus
                value={login.user}
                onChange={(ev) => setLogin({ ...login, user: ev.target.value })}
                aria-label={tl('fpLoginUser', 'User name on the server')}
                placeholder={tl('fpLoginUser', 'User name on the server')}
                autoComplete="off"
                spellCheck={false}
                style={{ flex: '1 1 160px', minWidth: 0 }}
              />
              <input
                type="password"
                value={login.pass}
                onChange={(ev) => setLogin({ ...login, pass: ev.target.value })}
                aria-label={tl('fpLoginPassword', 'Its password')}
                placeholder={tl('fpLoginPassword', 'Its password')}
                autoComplete="new-password"
                style={{ flex: '1 1 160px', minWidth: 0 }}
              />
            </div>
            <div style={{ display: 'flex', gap: '8px' }}>
              <button type="submit" className="btn" style={{ margin: 0 }} disabled={busy || !login.user.trim() || !login.pass || !app().SetShareLogin || !!WEB_NEEDS_ADMIN} title={WEB_NEEDS_ADMIN || undefined}>
                {tl('fpLoginSave', 'Save the login and open the share')}
              </button>
              <button type="button" className="btn btn-secondary" style={{ margin: 0 }} onClick={() => setLogin(null)}>
                {tl('cancel', 'Cancel')}
              </button>
            </div>
          </form>
        )}
        <div style={{ display: 'flex', justifyContent: 'space-between', gap: '10px', padding: '14px 18px 18px', flexWrap: 'wrap' }}>
          <div style={{ display: 'flex', gap: '10px' }}>
            <button
              className="btn btn-secondary"
              style={{ margin: 0 }}
              onClick={newFolder}
              disabled={busy || path === '' || editing || !canMakeFolders}
              title={WEB_NEEDS_ADMIN || undefined}
            >
              {tl('fpNewFolder', 'New folder')}
            </button>
            <button
              className="btn btn-secondary"
              style={{ margin: 0 }}
              onClick={startRename}
              disabled={busy || markedRename !== 'ok' || editing || !canRename}
              title={renameTitle}
              aria-keyshortcuts="F2"
            >
              {tl('fpRenameBtn', 'Rename')}
            </button>
          </div>
          <div style={{ display: 'flex', gap: '10px' }}>
            <button className="btn btn-secondary" style={{ margin: 0 }} onClick={() => close(null)}>
              {tl('cancel', 'Cancel')}
            </button>
            <button className="btn" style={{ margin: 0 }} onClick={choose} disabled={!canChoose}>
              {chooseLabel}
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
