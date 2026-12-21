// Standalone Node test for the tricky part of DirectoryTree's selection logic
// (no React/DOM/Wails needed — pure functions only). Run with:
//   node src/components/treeSelection.test.mjs
import assert from 'node:assert/strict'
import {
  isChecked, checkState, computeReincludeExcludes, normPath, isUnder,
  addFilePick, removeFilePick, foldPicksInto, realRoots, withPickRoots,
  buildFilePickRules, parseFilePicks, replaceFilePickRules, samePicks, pathTop, splitTreeExcludes,
} from './treeSelection.js'

// Fixture:
//   C:\Data
//   ├── A
//   │   ├── x.txt
//   │   └── B
//   │       ├── y.txt
//   │       └── C
//   │           └── z.txt
//   └── D
// Field names deliberately match the real Go DirEntry JSON shape (is_dir,
// snake_case — see gui/dirlist.go) rather than a JS-idiomatic isDir. A prior
// version of this fixture used isDir and never caught that DirectoryTree.jsx
// was reading node.isDir while the real backend sends is_dir — the mismatch
// only showed up when the real GUI was run, since this test's own fixture
// and the mock used for browser-based verification both used the wrong
// (consistent with each other, but wrong) field name. Lesson: a hand-written
// mock/fixture can hide a serialization-boundary bug precisely because it
// never crosses the real boundary.
const childrenByPath = {
  'c:/data': [
    { name: 'A', path: 'C:\\Data\\A', is_dir: true },
    { name: 'D', path: 'C:\\Data\\D', is_dir: true },
  ],
  'c:/data/a': [
    { name: 'x.txt', path: 'C:\\Data\\A\\x.txt', is_dir: false },
    { name: 'B', path: 'C:\\Data\\A\\B', is_dir: true },
  ],
  'c:/data/a/b': [
    { name: 'y.txt', path: 'C:\\Data\\A\\B\\y.txt', is_dir: false },
    { name: 'C', path: 'C:\\Data\\A\\B\\C', is_dir: true },
  ],
}

let passed = 0
function check(label, actual, expected) {
  assert.deepEqual(actual, expected, label)
  passed++
  console.log(`ok - ${label}`)
}

// Whole tree included, nothing excluded yet.
check('root included, nothing excluded -> D checked', isChecked('C:\\Data\\D', ['C:\\Data'], []), true)
check('root included, nothing excluded -> A/B/C checked', isChecked('C:\\Data\\A\\B\\C', ['C:\\Data'], []), true)
check('no covering root -> unchecked', isChecked('C:\\Other', ['C:\\Data'], []), false)

// Whole folder A excluded.
const afterExcludeA = ['C:\\Data\\A']
check('A excluded -> A unchecked', isChecked('C:\\Data\\A', ['C:\\Data'], afterExcludeA), false)
check('A excluded -> A\\B (descendant) unchecked', isChecked('C:\\Data\\A\\B', ['C:\\Data'], afterExcludeA), false)
check('A excluded -> D (sibling) still checked', isChecked('C:\\Data\\D', ['C:\\Data'], afterExcludeA), true)

// Re-include the grandchild C two levels down inside excluded A — this is the
// actual algorithm under test: it must punch a hole down through B without
// re-including A's or B's OTHER contents.
const afterReinclude = computeReincludeExcludes(childrenByPath, afterExcludeA, 'C:\\Data\\A\\B\\C', 'C:\\Data\\A')
check(
  'reinclude A\\B\\C: excludes A\\x.txt and A\\B\\y.txt, drops the A exclude',
  [...afterReinclude].sort(),
  ['C:\\Data\\A\\B\\y.txt', 'C:\\Data\\A\\x.txt'].sort()
)
check('reinclude A\\B\\C: C itself is checked again', isChecked('C:\\Data\\A\\B\\C', ['C:\\Data'], afterReinclude), true)
check('reinclude A\\B\\C: A itself reads checked (parent shown solid; carve-out is deeper)', isChecked('C:\\Data\\A', ['C:\\Data'], afterReinclude), true)
check('reinclude A\\B\\C: A\\x.txt stays excluded', isChecked('C:\\Data\\A\\x.txt', ['C:\\Data'], afterReinclude), false)
check('reinclude A\\B\\C: A\\B\\y.txt stays excluded', isChecked('C:\\Data\\A\\B\\y.txt', ['C:\\Data'], afterReinclude), false)
check('reinclude A\\B\\C: D untouched', isChecked('C:\\Data\\D', ['C:\\Data'], afterReinclude), true)

// Safety: a missing intermediate listing must stop the walk rather than guess.
const partial = computeReincludeExcludes({ 'c:/data/a': childrenByPath['c:/data/a'] }, afterExcludeA, 'C:\\Data\\A\\B\\C', 'C:\\Data\\A')
check('missing listing for B -> walk stops after A, only excludes x.txt', [...partial].sort(), ['C:\\Data\\A\\x.txt'])

// Tri-state checkbox display (checkState) — added after comparing our
// tree picker against BFW's own showed that a checked child folder gave
// its unchecked parent no visual indication anything under it was selected
// (BFW shows a partial/mixed checkbox for exactly this case).
check('no root at all -> unchecked (not mixed)', checkState('C:\\Other', ['C:\\Data'], []), false)
check('fully covered by a root, no excludes -> true (not mixed)', checkState('C:\\Data\\D', ['C:\\Data'], []), true)
check(
  'child independently checked, parent never checked -> parent reads mixed',
  checkState('C:\\Data\\A', ['C:\\Data\\A\\B'], []),
  'mixed'
)
check(
  'child independently checked, parent never checked -> the child itself still reads true',
  checkState('C:\\Data\\A\\B', ['C:\\Data\\A\\B'], []),
  true
)
check(
  'root with a nested exclude -> the root itself reads mixed, not solid true',
  checkState('C:\\Data\\A', ['C:\\Data'], ['C:\\Data\\A\\B']),
  'mixed'
)
check(
  'root with a nested exclude -> a sibling with nothing excluded under it still reads true',
  checkState('C:\\Data\\D', ['C:\\Data'], ['C:\\Data\\A\\B']),
  true
)
check(
  'excluded folder itself (not just a descendant) -> false, not mixed',
  checkState('C:\\Data\\A', ['C:\\Data'], afterExcludeA),
  false
)

// POSIX root ("/") regression — see normPath's doc comment. On Linux,
// ListDirectory("") returns "/" itself as a top-level entry; normPath must
// never collapse "/" down to the same '' key used for "root not yet
// requested", or DirectoryTree.jsx's renderNode recurses into "/"'s own
// (never-loaded) children forever on first render. This crashed a real GUI
// build with "RangeError: Maximum call stack size exceeded" the moment the
// backup form mounted, no click needed.
check("normPath('/') is not the empty-string sentinel", normPath('/') === '', false)
check("normPath('/') is stable/idempotent", normPath(normPath('/')), normPath('/'))
check('POSIX root covers a nested absolute path', isUnder('/', '/home/user/file'), true)
check('POSIX root covers itself', isUnder('/', '/'), true)
check(
  'a Linux path tree behaves the same as the Windows fixture above',
  isChecked('/home/user/docs/file.txt', ['/'], ['/home/user/private']),
  true
)
check(
  'excluded folder under POSIX root is correctly unchecked',
  isChecked('/home/user/private/secret.txt', ['/'], ['/home/user/private']),
  false
)

// Lone files: a file ticked with no ticked folder above it.
const F1 = 'C:\\wr\\data\\Empty folder\\dropped-test.txt'
{
  const s = addFilePick([], [], F1)
  check('lone file: the drive root becomes a backup folder', s.roots, ['C:\\'])
  check('lone file: the rules, one pair per level', buildFilePickRules(s.picks), [
    'C:\\*', '!C:\\wr', 'C:\\wr\\*', '!C:\\wr\\data', 'C:\\wr\\data\\*',
    '!C:\\wr\\data\\Empty folder', 'C:\\wr\\data\\Empty folder\\*', '!C:\\wr\\data\\Empty folder\\dropped-test.txt',
  ])
  const real = realRoots(s.roots, s.picks)
  check('lone file: the drive root is not a ticked folder', real, [])
  check('lone file: the file reads ticked', checkState(F1, real, [], s.picks), true)
  check('lone file: its folder reads mixed', checkState('C:\\wr\\data\\Empty folder', real, [], s.picks), 'mixed')
  check('lone file: the drive reads mixed', checkState('C:\\', real, [], s.picks), 'mixed')
  check('lone file: a sibling file reads unticked', checkState('C:\\wr\\data\\Empty folder\\other.txt', real, [], s.picks), false)
  check('lone file: a sibling folder reads unticked', checkState('C:\\wr\\logs', real, [], s.picks), false)
  check('lone file: case and slashes do not matter', checkState('c:/WR/data/empty folder/DROPPED-test.txt', real, [], s.picks), true)

  const u = removeFilePick(s.roots, s.picks, F1)
  check('untick lone file: no picks left', u.picks, [])
  check('untick lone file: the drive root goes', u.roots, [])
  check('untick lone file: no rules left', buildFilePickRules(u.picks), [])
}

// Two files in the same folder share every rule but the last.
{
  let s = addFilePick([], [], 'C:\\wr\\a.txt')
  s = addFilePick(s.roots, s.picks, 'C:\\wr\\b.txt')
  check('two files same folder: one root', s.roots, ['C:\\'])
  check('two files same folder: rules deduped', buildFilePickRules(s.picks), [
    'C:\\*', '!C:\\wr', 'C:\\wr\\*', '!C:\\wr\\a.txt', '!C:\\wr\\b.txt',
  ])
  const u = removeFilePick(s.roots, s.picks, 'C:\\wr\\a.txt')
  check('untick one of two: the root stays', u.roots, ['C:\\'])
  check('untick one of two: the other file stays ticked', checkState('C:\\wr\\b.txt', [], [], u.picks), true)
  check('untick one of two: the unticked file reads unticked', checkState('C:\\wr\\a.txt', [], [], u.picks), false)
}

// Two files in different folders of the same drive: every "!dir" line comes
// before its "dir\*" line, so the last match is always the right one.
{
  let s = addFilePick([], [], 'C:\\a\\x\\f1.txt')
  s = addFilePick(s.roots, s.picks, 'C:\\b\\f2.txt')
  s = addFilePick(s.roots, s.picks, 'C:\\a\\y\\f3.txt')
  const rules = buildFilePickRules(s.picks)
  check('different folders: rules', rules, [
    'C:\\*', '!C:\\a', 'C:\\a\\*', '!C:\\a\\x', 'C:\\a\\x\\*', '!C:\\a\\x\\f1.txt',
    '!C:\\b', 'C:\\b\\*', '!C:\\b\\f2.txt',
    '!C:\\a\\y', 'C:\\a\\y\\*', '!C:\\a\\y\\f3.txt',
  ])
  for (const line of rules.filter((l) => l.startsWith('!'))) {
    const glob = line.slice(1) + '\\*'
    const gi = rules.indexOf(glob)
    if (gi >= 0) check(`order: ${line} before ${glob}`, rules.indexOf(line) < gi, true)
  }
  check('different folders: folder a reads mixed', checkState('C:\\a', [], [], s.picks), 'mixed')
  check('different folders: folder b reads mixed', checkState('C:\\b', [], [], s.picks), 'mixed')
}

// A deep file on POSIX: "/" is the top, rules written with /.
{
  const s = addFilePick(['/home/mick'], [], '/srv/a/b/c/deep.txt')
  check('posix deep: "/" added after the ticked folder', s.roots, ['/home/mick', '/'])
  check('posix deep: rules', buildFilePickRules(s.picks), [
    '/*', '!/srv', '/srv/*', '!/srv/a', '/srv/a/*', '!/srv/a/b', '/srv/a/b/*', '!/srv/a/b/c', '/srv/a/b/c/*', '!/srv/a/b/c/deep.txt',
  ])
  const real = realRoots(s.roots, s.picks)
  check('posix deep: the ticked folder stays a real root', real, ['/home/mick'])
  check('posix deep: the ticked folder still reads ticked', checkState('/home/mick/docs', real, [], s.picks), true)
  check('posix deep: the file reads ticked', checkState('/srv/a/b/c/deep.txt', real, [], s.picks), true)
  check('posix deep: / reads mixed', checkState('/', real, [], s.picks), 'mixed')
  check('posix deep: /srv/a/b reads mixed', checkState('/srv/a/b', real, [], s.picks), 'mixed')
}

// Ticking a folder that holds lone files folds them in.
{
  let s = addFilePick([], [], 'C:\\wr\\data\\x.txt')
  s = addFilePick(s.roots, s.picks, 'D:\\keep\\y.txt')
  const picks = foldPicksInto(s.picks, 'C:\\wr')
  check('fold: the file under the folder is folded in', picks, ['D:\\keep\\y.txt'])
  const roots = withPickRoots([...realRoots(s.roots, s.picks), 'C:\\wr'], picks)
  check('fold: C:\\ goes, the folder and D:\\ stay', roots, ['C:\\wr', 'D:\\'])
  check('fold: the file reads ticked through its folder', checkState('C:\\wr\\data\\x.txt', realRoots(roots, picks), [], picks), true)
  check('fold: ticking the drive folds everything on it', foldPicksInto(s.picks, 'C:\\'), ['D:\\keep\\y.txt'])
}

// Saved and loaded again: the rules are read back into ticks.
{
  let s = addFilePick([], [], F1)
  s = addFilePick(s.roots, s.picks, 'C:\\wr\\other.txt')
  const saved = ['*.tmp', ...buildFilePickRules(s.picks), 'C:\\Data\\Temp']
  const back = parseFilePicks(saved, s.roots)
  check('reload: both files read back', back.picks, [F1, 'C:\\wr\\other.txt'])
  check('reload: user lines are not rules', [back.isRule('*.tmp'), back.isRule('C:\\Data\\Temp')], [false, false])
  check('reload: a path folder is not read as a file', back.picks.includes('C:\\wr'), false)
  check('reload: without the root in the set nothing is read', parseFilePicks(saved, []).picks, [])
  const broken = saved.filter((l) => l !== 'C:\\wr\\data\\*')
  // Without "C:\wr\data\*" the engine keeps all of C:\wr\data, so the tree
  // shows that folder ticked as a whole and the file below it not on its own.
  check('reload: a missing level reads as the engine backs it up', parseFilePicks(broken, s.roots).picks, ['C:\\wr\\data', 'C:\\wr\\other.txt'])
  check('reload: user typed rules like "!C:\\keep" alone are left alone', parseFilePicks(['C:\\x\\*', '!C:\\x\\keep'], ['C:\\x']).picks, [])
  const replaced = replaceFilePickRules(saved, s.roots, [F1])
  check('replace: user lines kept, rules rewritten at the end', replaced, [
    '*.tmp', 'C:\\Data\\Temp',
    'C:\\*', '!C:\\wr', 'C:\\wr\\*', '!C:\\wr\\data', 'C:\\wr\\data\\*',
    '!C:\\wr\\data\\Empty folder', 'C:\\wr\\data\\Empty folder\\*', '!C:\\wr\\data\\Empty folder\\dropped-test.txt',
  ])
  check('replace: no picks leaves only the user lines', replaceFilePickRules(saved, s.roots, []), ['*.tmp', 'C:\\Data\\Temp'])
  check('samePicks ignores order and case', samePicks(['C:\\A\\x', '/b'], ['/b', 'c:/a/x']), true)
}

// Names with wildcard characters are written with ? and still read as ticked.
{
  const s = addFilePick([], [], 'C:\\Photos [2020]\\a*b.jpg')
  const rules = buildFilePickRules(s.picks)
  check('wildcards: written as ?', rules, ['C:\\*', '!C:\\Photos ?2020?', 'C:\\Photos ?2020?\\*', '!C:\\Photos ?2020?\\a?b.jpg'])
  const back = parseFilePicks(rules, s.roots).picks
  check('wildcards: read back', back, ['C:\\Photos ?2020?\\a?b.jpg'])
  check('wildcards: the real file reads ticked', checkState('C:\\Photos [2020]\\a*b.jpg', [], [], back), true)
  check('wildcards: its folder reads mixed', checkState('C:\\Photos [2020]', [], [], back), 'mixed')
  check('wildcards: untick by the real path', removeFilePick(s.roots, back, 'C:\\Photos [2020]\\a*b.jpg').picks, [])
}

// A share: its top is \\server\share\.
check('share top', pathTop('\\\\nas\\music\\a\\b.flac'), '\\\\nas\\music\\')
check('share rules', buildFilePickRules(['\\\\nas\\music\\a\\b.flac']), [
  '\\\\nas\\music\\*', '!\\\\nas\\music\\a', '\\\\nas\\music\\a\\*', '!\\\\nas\\music\\a\\b.flac',
])

// A saved set opened again: its unticked folders go back to the tree.
{
  const lines = ['*.tmp', 'C:\\wr\\data\\skip', '!C:\\wr\\data\\keep', 'D:\\other', 'C:\\wr\\data', 'C:\\wr\\data\\x*']
  const sp = splitTreeExcludes(lines, ['C:\\wr\\data'])
  check('reload: plain folder under a root goes to the tree', sp.tree, ['C:\\wr\\data\\skip'])
  check('reload: patterns, ! lines, other places and the root stay', sp.rest, ['*.tmp', '!C:\\wr\\data\\keep', 'D:\\other', 'C:\\wr\\data', 'C:\\wr\\data\\x*'])
  check('reload: the folder reads unticked', checkState('C:\\wr\\data\\skip', ['C:\\wr\\data'], sp.tree), false)
  check('reload: its parent reads mixed', checkState('C:\\wr\\data', ['C:\\wr\\data'], sp.tree), 'mixed')
  const lin = splitTreeExcludes(['/home/a/cache', '/var/tmp'], ['/home/a'])
  check('reload: Linux', [lin.tree, lin.rest], [['/home/a/cache'], ['/var/tmp']])
}

console.log(`\n${passed} checks passed`)
