// Pure selection-logic for DirectoryTree, kept separate from the React/Fluent
// wiring so it can be unit-tested directly (see treeSelection.test.mjs) — this
// is the trickiest part of the tree picker (the re-include-a-subfolder
// algorithm) and the one most worth verifying without a human clicking
// through the real GUI.

// Windows paths arrive with backslashes; everything here compares
// case-insensitively on forward slashes so "C:\Users" and "c:/users" (or a
// trailing slash either way) are treated as the same path.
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
  const s = p.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase()
  return (s === '' && p.startsWith('/')) ? '/' : s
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
// A name with * ? [ or ] in it would be read as a wildcard, so each such
// character is written as ? (any one character) in the rules: the file and
// folders are still matched, and at most an extra empty folder entry with a
// name of the same shape comes along.

const sepOf = (p) => (pathTop(p) === '/' ? '/' : '\\')

// True for a full path this program can root at a top (drive, share or /).
export function isAbsolutePath(p) {
  return /^[A-Za-z]:[\\/]/.test(p) || p.startsWith('/') || /^\\\\[^\\/]+\\[^\\/]+/.test(p)
}

// A saved set keeps the tree's unticked folders in its exclusion list. When
// the set is opened again, the plain full paths under one of its folders go
// back to the tree (so they show unticked and can be ticked again); patterns,
// "!" lines and anything outside the folders stay in the text list.
export function splitTreeExcludes(lines, roots) {
  const tree = []
  const rest = []
  for (const raw of lines) {
    const l = raw.trim()
    const plain = l !== '' && !l.startsWith('!') && !/[*?[\]]/.test(l) && isAbsolutePath(l)
    if (plain && roots.some((r) => normPath(r) !== normPath(l) && isUnder(r, l))) tree.push(l)
    else rest.push(raw)
  }
  return { tree, rest }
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

const ruleName = (name) => name.replace(/[*?[\]]/g, '?')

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

// One part of a pick (which may hold ? for any one character) against one
// part of a real path.
function segMatch(pat, s) {
  if (!pat.includes('?')) return pat === s
  if (pat.length !== s.length) return false
  for (let i = 0; i < pat.length; i++) {
    if (pat[i] !== '?' && pat[i] !== s[i]) return false
  }
  return true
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

// Tick a lone file. Returns { roots, picks }.
export function addFilePick(roots, picks, path) {
  if (!isAbsolutePath(path) || picks.some((pk) => pickCovers(pk, path))) return { roots, picks }
  const next = [...picks, path]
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
// line, each line only once.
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
    !picks.some((other, j) => j !== i && (pickUnder(other, pk) || (j < i && samePick(other, pk)))))
  for (const pk of kept) {
    const top = pathTop(pk)
    const sep = sepOf(pk)
    const parts = partsBelowTop(pk)
    if (parts.length === 0) continue
    add(joinUnder(top, '*', sep))
    let cur = top
    parts.forEach((name, i) => {
      cur = joinUnder(cur, ruleName(name), sep)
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
// path of another file). Returns { picks, isRule } where isRule(line) tells the
// lines that belong to them.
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
    if (picks.some((pk) => samePick(pk, target))) continue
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
