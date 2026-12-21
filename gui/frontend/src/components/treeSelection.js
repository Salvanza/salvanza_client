// Pure selection-logic for DirectoryTree, kept separate from the React/Fluent
// wiring so it can be unit-tested directly (see treeSelection.test.mjs) — this
// is the trickiest part of the tree picker (the re-include-a-subfolder
// algorithm) and the one most worth verifying without a human clicking
// through the real GUI.

// Windows paths arrive with backslashes; everything here compares on forward
// slashes so "C:\Users" and "C:/Users" (or a trailing slash either way) are
// treated as the same path. Case follows the system being browsed, as the
// backup's exclusion engine does (pbscommon/pxar.go excludeFoldsCase):
// Windows paths (a drive or a share) ignore it, and so does macOS
// (setPosixFoldsCase, from the system information); on Linux "Case" and
// "case" are two folders.
//
// POSIX root ("/") is a special case: stripping its trailing slash would
// otherwise collapse it to '', the same key DirectoryTree.jsx uses for "the
// root listing hasn't been requested yet" (see loadChildren('')). On Linux,
// ListDirectory("") returns "/" itself as a real top-level entry (see
// dirlist_other.go), so that collision made renderNode treat "/"'s
// (never-yet-loaded) children as already being the root listing it's PART
// of, recursing into itself forever on the very first render — no click
// needed. Confirmed live via a real "RangeError: Maximum call stack size
// exceeded" crash the moment the backup form mounted on Linux. Never
// normalize "/" down to ''.
export function normPath(p) {
  let s = p.replace(/\\/g, '/').replace(/\/+$/, '')
  if (foldsCase(p)) s = s.toLowerCase()
  return (s === '' && p.startsWith('/')) ? '/' : s
}

// POSIX paths ignore case only on macOS; set from the system information
// (os === 'darwin') before the tree is drawn.
let posixFoldsCase = false
export function setPosixFoldsCase(on) {
  posixFoldsCase = !!on
}

// A Windows path: a drive ("C:\", also "c:/" once normalized) or a share
// ("\\server\share", "//server/share" once normalized).
function windowsStylePath(p) {
  return /^[A-Za-z]:/.test(p) || p.startsWith('\\\\') || p.startsWith('//')
}

// True when names under `p` ignore case.
export function foldsCase(p) {
  return posixFoldsCase || windowsStylePath(p)
}

// True when `path` IS `root` or sits anywhere under it.
export function isUnder(root, path) {
  const r = normPath(root)
  const p = normPath(path)
  if (r === '/') return true // POSIX root covers every absolute path
  return p === r || p.startsWith(r + '/')
}

// Effective checked state for one path, derived purely from the two lists the
// parent form owns: `roots` (fully-included backup directories — these ARE
// opts.BackupObjects) and `excludes` (absolute paths excluded under one of
// those roots — these get appended to the existing, already-wired
// `excludeList`). A path is checked if some root covers it and neither it nor
// any folder between it and that root has been excluded.
export function isChecked(path, roots, excludes) {
  const p = normPath(path)
  const root = roots.find((r) => isUnder(r, p))
  if (!root) return false
  return !excludes.some((e) => isUnder(e, p))
}

// Tri-state checkbox render value for one path: true (fully included),
// false (not included at all), or 'mixed' (some but not all of its subtree
// is included) — the classic Explorer/BFW convention that was
// missing here (a parent with a selected child looked identically empty to
// a parent with nothing selected under it at all). Two distinct ways a node
// ends up 'mixed':
//   1. It is NOT itself covered by any root, but some independently-checked
//      root lives underneath it (e.g. a child folder was checked directly
//      without ever checking this parent — the actual case in the reported
//      screenshot: "TestData" unchecked, "Backup of Compaq 486 Laptop"
//      checked underneath it).
//   2. It IS covered by a root (isChecked would say true), but at least one
//      exclude sits at or below it — a fully-included folder with a carved-
//      out subfolder isn't ALL selected either, even though isChecked's own
//      binary semantics (deliberately) treat it as checked for backup
//      purposes. See treeSelection.test.mjs's note on this exact case.
//   3. It is a folder above a lone ticked file (`picks`, see "Lone files"
//      below): the file reads true, every folder above it 'mixed'.
// `roots` here are the folders ticked as a whole (realRoots), not the tops
// added only to carry lone files.
export function checkState(path, roots, excludes, picks = []) {
  const p = normPath(path)
  if (isChecked(path, roots, excludes)) {
    return excludes.some((e) => isUnder(p, e)) ? 'mixed' : true
  }
  if (picks.some((pk) => pickCovers(pk, path))) return true
  if (picks.some((pk) => pickUnder(path, pk))) return 'mixed'
  return roots.some((r) => isUnder(p, r) && normPath(r) !== p) ? 'mixed' : false
}

// Lone files.
//
// A file can be ticked on its own, with no ticked folder above it. The backup
// then takes the TOP of its path as a backup folder (the drive root "C:\" on
// Windows, "\\server\share\" for a share, "/" elsewhere) and leaves out
// everything there but the path down to the file, with exclusion rules, one
// pair per level:
//   C:\*  !C:\wr  C:\wr\*  !C:\wr\data  C:\wr\data\*  !C:\wr\data\f.txt
// The engine (pbscommon/pxar.go isExcluded) takes the LAST rule that matches,
// ! brings an entry back, a rule with a separator is anchored to the backup
// folder and * stays within one level, so this keeps the folders on the path
// as real folder entries (their own owner, rights and dates) and the file, and
// nothing else, also nothing added to those folders later.
//
// The ticked files (`picks`) are not stored anywhere else: the rules are plain
// lines of the set's exclusion list, so they are saved with a Backup Set, shown
// in its exclusion box and read back into ticks by parseFilePicks.
//
// A name with [ * or ? in it would be read as a wildcard, so each such
// character is written in a class of its own, "[[]", "[*]" and "[?]", which
// both engines (pxar.go and the official client's pxar_patterns.go) match
// only to that character: the rule for x[1].txt is x[[]1].txt and matches
// x[1].txt alone. "]" is plain outside a class. A backslash cannot be used,
// as it is the separator on Windows. The picks are kept in that written form
// (encodePick), so a pick is matched by the same pattern the rule holds;
// pickRealPath reads it back to the real name. Sets saved before wrote each
// such character as ? (any one character); those rules are still read, with
// the ? as a wildcard, as the engine reads them.
//
// The ticks shown follow what the backup holds (shownState): the whole list,
// the user's own lines included, is read the way the engine reads it, so a
// pattern typed after the rules, or a rule line taken out by hand, shows in
// the tree as it will be backed up.

const sepOf = (p) => (pathTop(p) === '/' ? '/' : '\\')

// True for a full path this program can root at a top (drive, share or /).
export function isAbsolutePath(p) {
  return /^[A-Za-z]:[\\/]/.test(p) || p.startsWith('/') || /^\\\\[^\\/]+\\[^\\/]+/.test(p)
}

// A saved set keeps the tree's unticked folders in its exclusion list. When
// the set is opened again, the plain full paths under one of its folders go
// back to the tree (so they show unticked and can be ticked again); patterns,
// "!" lines and anything outside the folders stay in the text list.
// A path written twice goes to the tree once (the same exclusion either way).
export function splitTreeExcludes(lines, roots) {
  const tree = []
  const rest = []
  const seen = new Set()
  for (const raw of lines) {
    const l = raw.trim()
    const plain = l !== '' && !l.startsWith('!') && !/[*?[\]]/.test(l) && isAbsolutePath(l)
    if (plain && roots.some((r) => normPath(r) !== normPath(l) && isUnder(r, l))) {
      if (!seen.has(normPath(l))) {
        seen.add(normPath(l))
        tree.push(l)
      }
    } else rest.push(raw)
  }
  return { tree, rest }
}

// The exclusion list that is saved and sent to the backup: the lines typed in
// the Exclusions box (trimmed, blank lines dropped), then the tree's unticked
// items, each once. The tree's items are kept in one place only (the tree's
// own list, shown under the box as "Left out by the folder tree"), never in
// the box's text, so splitTreeExcludes on the saved list gives back the same
// two lists and a save after a reopen writes the same lines again.
export function mergeTreeExcludes(typed, tree) {
  const own = typed.split('\n').map((l) => l.trim()).filter(Boolean)
  const out = [...own]
  const seen = new Set()
  for (const e of tree) {
    const k = normPath(e)
    if (!seen.has(k)) {
      seen.add(k)
      out.push(e)
    }
  }
  return out
}

// The tree's unticked items without `path`: that item is ticked again.
export function removeTreeExclude(excludes, path) {
  const k = normPath(path)
  return excludes.filter((e) => normPath(e) !== k)
}

// The top of a path, written as the user would type it: "C:\", "\\srv\share\"
// or "/".
export function pathTop(p) {
  const drive = /^([A-Za-z]:)/.exec(p)
  if (drive) return drive[1] + '\\'
  const unc = /^[\\/]{2}([^\\/]+)[\\/]([^\\/]+)/.exec(p)
  if (unc && p.startsWith('\\\\')) return '\\\\' + unc[1] + '\\' + unc[2] + '\\'
  return '/'
}

// The names of the path below its top.
function partsBelowTop(p) {
  const top = pathTop(p)
  let rest
  if (top === '/') return p.split('/').filter(Boolean)
  if (/^[A-Za-z]:\\$/.test(top)) rest = p.slice(2)
  else rest = p.slice(top.length - 1)
  return rest.split(/[\\/]+/).filter(Boolean)
}

function joinUnder(dir, name, sep) {
  return dir.endsWith(sep) ? dir + name : dir + sep + name
}

// A real path in the written form of the rules: [ * and ? each in a class.
export function encodePick(path) {
  return path.replace(/[[*?]/g, '[$&]')
}

// The real path of a pick in written form ("x[[]1].txt" is "x[1].txt"). A ?
// of a set saved before stays a ?.
export function pickRealPath(pick) {
  return pick.replace(/\[([[*?])\]/g, '$1')
}

// The comparison key of one exclusion line (the ! kept, the path normalized).
function ruleKey(line) {
  const l = line.trim()
  return l.startsWith('!') ? '!' + normPath(l.slice(1)) : normPath(l)
}

// A path's normalized parts, "/" counted as one empty part so the POSIX root
// is a prefix of every absolute path.
function segs(p) {
  const n = normPath(p)
  return n === '/' ? [''] : n.split('/')
}

// One part of a pick, in written form (a class such as [[] for one character
// of the name, or a ? for any one character from a set saved before),
// against one part of a real path.
function segMatch(pat, s) {
  if (!/[*?[]/.test(pat)) return pat === s
  const re = globSegRegExp(pat)
  return re !== null && re.test(s)
}

// True when `path` IS the pick or sits under it.
export function pickCovers(pick, path) {
  const a = segs(pick)
  const b = segs(path)
  if (b.length < a.length) return false
  return a.every((s, i) => segMatch(s, b[i]))
}

// True when `folder` is a folder strictly above the pick.
export function pickUnder(folder, pick) {
  const a = segs(folder)
  const b = segs(pick)
  if (a.length >= b.length) return false
  return a.every((s, i) => segMatch(b[i], s))
}

const samePick = (pick, path) => segs(pick).length === segs(path).length && pickCovers(pick, path)

// Two picks, both in written form, compared as written.
const sameWritten = (a, b) => normPath(a) === normPath(b)
function writtenUnder(folder, pick) {
  const a = segs(folder)
  const b = segs(pick)
  return a.length < b.length && a.every((s, i) => s === b[i])
}

// The tops that are backup folders only because a lone file needs them.
function pickTops(picks) {
  return new Set(picks.map((pk) => normPath(pathTop(pk))))
}

// The roots ticked as a whole: `roots` without the tops of lone files.
export function realRoots(roots, picks) {
  const tops = pickTops(picks)
  return roots.filter((r) => !tops.has(normPath(r)))
}

// `real` with the top of every lone file added once.
export function withPickRoots(real, picks) {
  const out = [...real]
  const have = new Set(real.map(normPath))
  for (const pk of picks) {
    const top = pathTop(pk)
    if (!have.has(normPath(top))) {
      have.add(normPath(top))
      out.push(top)
    }
  }
  return out
}

// Tick a lone file (its real path). Returns { roots, picks }, the picks in
// written form.
export function addFilePick(roots, picks, path) {
  if (!isAbsolutePath(path) || picks.some((pk) => pickCovers(pk, path))) return { roots, picks }
  const next = [...picks, encodePick(path)]
  return { roots: withPickRoots(realRoots(roots, picks), next), picks: next }
}

// Untick a lone file; its top goes when no other lone file needs it.
export function removeFilePick(roots, picks, path) {
  const next = picks.filter((pk) => !samePick(pk, path))
  return { roots: withPickRoots(realRoots(roots, picks), next), picks: next }
}

// Lone files covered by `folder` (ticked as a whole) are folded into it.
export function foldPicksInto(picks, folder) {
  return picks.filter((pk) => !pickUnder(folder, pk) && !samePick(pk, folder))
}

// The exclusion lines for the lone files, in an order that works with "last
// match wins": each top's "*" first, each folder's "!" line before its "*"
// line, each line only once. The picks are in written form (encodePick).
export function buildFilePickRules(picks) {
  const lines = []
  const seen = new Set()
  const add = (l) => {
    const k = ruleKey(l)
    if (!seen.has(k)) {
      seen.add(k)
      lines.push(l)
    }
  }
  const kept = picks.filter((pk, i) => isAbsolutePath(pk) &&
    !picks.some((other, j) => j !== i && (writtenUnder(other, pk) || (j < i && sameWritten(other, pk)))))
  for (const pk of kept) {
    const top = pathTop(pk)
    const sep = sepOf(pk)
    const parts = partsBelowTop(pk)
    if (parts.length === 0) continue
    add(joinUnder(top, '*', sep))
    let cur = top
    parts.forEach((name, i) => {
      cur = joinUnder(cur, name, sep)
      if (i < parts.length - 1) {
        add('!' + cur)
        add(joinUnder(cur, '*', sep))
      } else {
        add('!' + cur)
      }
    })
  }
  return lines
}

// Reads the lone files back out of an exclusion list (a saved Backup Set, or
// the box edited by hand). A line "!P" is a lone file when its top is one of
// `roots`, the top's "*" line is there, every folder between has its "!" and
// "*" lines, and P itself has no "*" line (that would make it a folder on the
// path of another file). Only such complete groups are lone files: lines left
// over from one (a line taken out by hand) stay the user's own lines, and the
// tree shows what they keep (shownState). Returns { picks, isRule } where
// isRule(line) tells the lines that belong to them. The picks are in written
// form: "x[[]1].txt" is the file x[1].txt only (pickRealPath), a ? of a set
// saved before any one character.
export function parseFilePicks(lines, roots) {
  const keys = new Set(lines.map(ruleKey))
  const rootKeys = new Set(roots.map(normPath))
  const picks = []
  const ruleKeys = new Set()
  for (const raw of lines) {
    const l = raw.trim()
    if (!l.startsWith('!')) continue
    const target = l.slice(1)
    if (!isAbsolutePath(target)) continue
    const top = pathTop(target)
    if (!rootKeys.has(normPath(top))) continue
    const sep = sepOf(target)
    const parts = partsBelowTop(target)
    if (parts.length === 0) continue
    const need = [ruleKey(joinUnder(top, '*', sep))]
    let cur = top
    for (let i = 0; i < parts.length - 1; i++) {
      cur = joinUnder(cur, parts[i], sep)
      need.push(ruleKey('!' + cur), ruleKey(joinUnder(cur, '*', sep)))
    }
    if (!need.every((k) => keys.has(k))) continue
    if (keys.has(ruleKey(joinUnder(target, '*', sep)))) continue
    if (picks.some((pk) => sameWritten(pk, target))) continue
    picks.push(target)
    need.forEach((k) => ruleKeys.add(k))
    ruleKeys.add(ruleKey(l))
  }
  return { picks, isRule: (line) => ruleKeys.has(ruleKey(line)) }
}

// The exclusion list with the lone-file rules replaced by those for `picks`:
// every other line is kept as it was, the new rules go at the end. `roots`
// are the backup folders the list was written for (to find its old rules).
export function replaceFilePickRules(lines, roots, picks) {
  const { isRule } = parseFilePicks(lines, roots)
  const kept = lines.filter((l) => !l.trim() || !isRule(l))
  while (kept.length > 0 && !kept[kept.length - 1].trim()) kept.pop()
  return [...kept, ...buildFilePickRules(picks)]
}

// Same lone files, in any order.
export function samePicks(a, b) {
  if (a.length !== b.length) return false
  const ka = a.map(normPath).sort()
  const kb = b.map(normPath).sort()
  return ka.every((k, i) => k === kb[i])
}

// The exclusion list as the backup reads it.
//
// A copy of pbscommon/pxar.go isExcluded (this program's own pattern style,
// not the official client's), so the tree can show what the backup holds:
// the patterns are taken in order, the LAST one that matches an entry
// decides, ! brings it back; one without a separator matches the name at any
// depth, one with a separator is anchored to the backup folder; * ? and
// [...] work within one name, ** as a whole part spans folders; a trailing /
// is for folders only. A folder left out is not looked into.

// One name pattern (Go's path.Match on one part) as a RegExp, or null when
// the pattern is malformed (Go then matches nothing).
const regexpCache = new Map()
function globSegRegExp(pat) {
  if (regexpCache.has(pat)) return regexpCache.get(pat)
  let src = '^'
  let ok = true
  for (let i = 0; i < pat.length && ok; i++) {
    const c = pat[i]
    if (c === '*') src += '[^/]*'
    else if (c === '?') src += '[^/]'
    else if (c === '[') {
      let j = i + 1
      let neg = false
      if (pat[j] === '^') { neg = true; j++ }
      let cls = ''
      let n = 0
      for (;;) {
        if (j >= pat.length) { ok = false; break }
        if (pat[j] === ']' && n > 0) break
        let lo = pat[j]
        if (lo === ']' || lo === '-') { ok = false; break }
        j++
        let item = escapeClassChar(lo)
        if (pat[j] === '-' && j + 1 < pat.length && pat[j + 1] !== ']') {
          const hi = pat[j + 1]
          if (hi < lo) { ok = false; break }
          item += '-' + escapeClassChar(hi)
          j += 2
        }
        cls += item
        n++
      }
      if (!ok) break
      src += (neg ? '[^/' : '[') + cls + ']'
      i = j
    } else src += c.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&')
  }
  const re = ok ? new RegExp(src + '$') : null
  regexpCache.set(pat, re)
  return re
}

function escapeClassChar(c) {
  return /[\\\]^-]/.test(c) ? '\\' + c : c
}

// Go's normExcludePath: forward slashes, no trailing slash, lower case when
// the names ignore case.
function normRule(s, fold) {
  const n = s.replace(/\\/g, '/').replace(/\/$/, '')
  return fold ? n.toLowerCase() : n
}

// Go's relExcludePath: `full` relative to `root`, or `full` normalized when
// it is not under it.
function relRule(root, full, fold) {
  const r = normRule(root, fold)
  const f = normRule(full, fold)
  if (r === '' && root.replace(/\\/g, '/').startsWith('/')) return f.replace(/^\//, '')
  if (r !== '' && f.startsWith(r + '/')) return f.slice(r.length + 1)
  if (f === r) return ''
  return f
}

// Go's matchPathGlob: part by part, ** for any number of folders.
function matchPathGlob(pat, p) {
  while (pat.length > 0) {
    if (pat[0] === '**') {
      while (pat.length > 0 && pat[0] === '**') pat = pat.slice(1)
      if (pat.length === 0) return true
      for (let i = 0; i <= p.length; i++) {
        if (matchPathGlob(pat, p.slice(i))) return true
      }
      return false
    }
    if (p.length === 0) return false
    const re = globSegRegExp(pat[0])
    if (re === null || !re.test(p[0])) return false
    pat = pat.slice(1)
    p = p.slice(1)
  }
  return p.length === 0
}

// One pattern line split into its parts: null for a blank line.
function parseRule(raw) {
  let pat = raw.trim()
  const include = pat.startsWith('!')
  if (include) pat = pat.slice(1)
  if (pat === '') return null
  const dirsOnly = pat.endsWith('/') || pat.endsWith('\\')
  return { pat, include, dirsOnly }
}

function ruleMatches(rule, rel, name, root, fold) {
  const { pat } = rule
  const hasGlob = /[*?[]/.test(pat)
  if (!/[/\\]/.test(pat)) {
    const bn = normRule(pat, fold)
    if (hasGlob) {
      const re = globSegRegExp(bn)
      return re !== null && re.test(name)
    }
    return name === bn
  }
  const p = relRule(root, pat, fold)
  if (p === '') return false
  if (hasGlob) return matchPathGlob(p.split('/'), rel.split('/'))
  return rel === p || rel.startsWith(p + '/')
}

// Go's isExcluded: whether the entry at `rel` (from the backup folder
// `root`, / separated) is left out by `lines`.
export function ruleExcludes(rel, name, root, lines, isDir) {
  const fold = foldsCase(root)
  const relN = normRule(rel, fold)
  const nameN = fold ? name.toLowerCase() : name
  let excluded = false
  for (const raw of lines) {
    const rule = parseRule(raw)
    if (!rule || (rule.dirsOnly && !isDir)) continue
    if (ruleMatches(rule, relN, nameN, root, fold)) excluded = !rule.include
  }
  return excluded
}

// The names of `path` below `root` (which holds it), as written.
function namesBelow(root, path) {
  const raw = (p) => {
    const s = p.replace(/\\/g, '/').replace(/\/+$/, '')
    return s === '' ? [''] : s.split('/')
  }
  return raw(path).slice(raw(root).length)
}

// True when the backup of folder `root` holds `path` with `lines`: neither
// it nor a folder between is left out. `isDir` tells a folder.
export function rootHolds(root, path, isDir, lines) {
  if (!isUnder(root, path)) return false
  const names = namesBelow(root, path)
  for (let i = 1; i <= names.length; i++) {
    const rel = names.slice(0, i).join('/')
    if (ruleExcludes(rel, names[i - 1], root, lines, i < names.length || isDir)) return false
  }
  return true
}

// True when a pattern line could leave out something below `folder` in the
// backup of `root`. Only lines with a separator count (they are anchored);
// a name pattern such as "*.tmp" marks the rows it matches, not every
// folder.
function ruleReachesBelow(root, folder, lines) {
  const fold = foldsCase(root)
  const names = namesBelow(root, folder).map((n) => (fold ? n.toLowerCase() : n))
  for (const raw of lines) {
    const rule = parseRule(raw)
    if (!rule || rule.include || !/[/\\]/.test(rule.pat)) continue
    const p = relRule(root, rule.pat, fold)
    if (p === '' || p.startsWith('/') || /^[a-z]:/i.test(p)) continue // not under this folder's backup
    const parts = p.split('/')
    if (parts.length <= names.length && !parts.includes('**')) continue
    let could = true
    for (let i = 0; i < names.length; i++) {
      if (parts[i] === '**') break
      const re = /[*?[]/.test(parts[i]) ? globSegRegExp(parts[i]) : null
      if (re ? !re.test(names[i]) : parts[i] !== names[i]) { could = false; break }
    }
    if (could) return true
  }
  return false
}

// The tick a row shows: what the backup holds, read from the whole exclusion
// list (`lines`: the user's lines, the lone-file rules and the tree's own
// unticked folders) for every backup folder (`allRoots`, the tops of lone
// files included). It starts from checkState (the folders and files ticked)
// and never shows ticked what no backup folder holds:
//   - a row no backup folder holds reads unticked (or part-ticked when a
//     backup folder lies below it);
//   - a row held although nothing ticks it (a "!" line typed by hand, or the
//     lines left over from a lone file's rules) reads ticked;
//   - a folder held as a whole but with a pattern line reaching below it
//     reads part-ticked.
// DirectoryTree also reads a ticked folder part-ticked when one of its rows
// shown is not ticked. With `lines` null (the official client's pattern
// style), checkState alone.
export function shownState(path, isDir, ctx) {
  const { roots, excludes, picks = [], allRoots = roots, lines = null } = ctx
  const s = checkState(path, roots, excludes, picks)
  if (!lines) return s
  const holding = allRoots.filter((r) => rootHolds(r, path, isDir, lines))
  if (holding.length === 0) {
    const p = normPath(path)
    return allRoots.some((r) => isUnder(p, r) && normPath(r) !== p) ? 'mixed' : false
  }
  if (s === 'mixed') return s
  if (isDir && holding.every((r) => ruleReachesBelow(r, path, lines))) return 'mixed'
  return true
}

// Re-include `path`, which is currently excluded only because an ANCESTOR of
// it (`ancestorExclude`) is in `excludes` — a whole-folder exclude covering
// it. Returns the new excludes array: the one ancestor-level exclude is
// replaced by excluding every SIBLING along the path down to `path` instead,
// so only `path` (and its subtree) comes back — everything else the ancestor
// exclude used to cover stays excluded.
//
// `childrenByPath` must already hold the DirEntry[] listing for every
// directory level between `ancestorExclude` and `path` (keyed by normPath) —
// true by construction in the real component, since the tree has to be
// expanded that far for this checkbox to be clickable in the first place.
// If a level is missing here (should not happen), the walk just stops early
// rather than guessing, leaving the excludes below that point as they were —
// safe (under-inclusive), never silently wrong (over-inclusive).
export function computeReincludeExcludes(childrenByPath, excludes, path, ancestorExclude) {
  const target = normPath(path)
  const next = excludes.filter((e) => e !== ancestorExclude)
  let current = ancestorExclude
  while (normPath(current) !== target) {
    const kids = childrenByPath[normPath(current)]
    if (!Array.isArray(kids)) break
    const step = kids.find((k) => isUnder(k.path, path))
    if (!step) break
    for (const sib of kids) {
      if (sib.path !== step.path) next.push(sib.path)
    }
    current = step.path
  }
  return next
}
