// Standalone Node test for the tricky part of DirectoryTree's selection logic
// (no React/DOM/Wails needed — pure functions only). Run with:
//   node src/components/treeSelection.test.mjs
import assert from 'node:assert/strict'
import {
  isChecked, checkState, computeReincludeExcludes, normPath, isUnder,
  addFilePick, removeFilePick, foldPicksInto, realRoots, withPickRoots,
  buildFilePickRules, parseFilePicks, replaceFilePickRules, samePicks, pathTop, splitTreeExcludes,
  mergeTreeExcludes, removeTreeExclude,
  encodePick, pickRealPath, shownState, ruleExcludes, rootHolds, setPosixFoldsCase,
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

// Names with wildcard characters (BUG-2): [ * and ? are written each in a
// class of its own, so the rule matches that one file only.
{
  const s = addFilePick([], [], 'C:\\Photos [2020]\\a*b.jpg')
  const rules = buildFilePickRules(s.picks)
  check('wildcards: written as classes', rules, ['C:\\*', '!C:\\Photos [[]2020]', 'C:\\Photos [[]2020]\\*', '!C:\\Photos [[]2020]\\a[*]b.jpg'])
  const back = parseFilePicks(rules, s.roots).picks
  check('wildcards: read back to the real name', back.map(pickRealPath), ['C:\\Photos [2020]\\a*b.jpg'])
  check('wildcards: the real file reads ticked', checkState('C:\\Photos [2020]\\a*b.jpg', [], [], back), true)
  check('wildcards: a name of the same shape reads unticked', checkState('C:\\Photos [2020]\\aXb.jpg', [], [], back), false)
  check('wildcards: its folder reads mixed', checkState('C:\\Photos [2020]', [], [], back), 'mixed')
  check('wildcards: a folder of the same shape is not on the path', checkState('C:\\Photos _2020_', [], [], back), false)
  check('wildcards: untick by the real path', removeFilePick(s.roots, back, 'C:\\Photos [2020]\\a*b.jpg').picks, [])
  check('encodePick and pickRealPath', [encodePick('/q/x[1]?*.txt'), pickRealPath(encodePick('/q/x[1]?*.txt'))], ['/q/x[[]1][?][*].txt', '/q/x[1]?*.txt'])
}

// The PARITY case: x[1].txt ticked alone with x_1_.txt beside it, on Linux.
{
  const s = addFilePick([], [], '/srv/wr/data/q/wild/x[1].txt')
  const rules = buildFilePickRules(s.picks)
  check('x[1].txt: the rule', rules[rules.length - 1], '!/srv/wr/data/q/wild/x[[]1].txt')
  const back = parseFilePicks(rules, s.roots).picks
  check('x[1].txt: read back as itself', back.map(pickRealPath), ['/srv/wr/data/q/wild/x[1].txt'])
  check('x[1].txt: ticked', checkState('/srv/wr/data/q/wild/x[1].txt', [], [], back), true)
  check('x[1].txt: x_1_.txt not ticked', checkState('/srv/wr/data/q/wild/x_1_.txt', [], [], back), false)
  const ctx = { roots: [], excludes: [], picks: back, allRoots: s.roots, lines: rules }
  check('x[1].txt: the engine keeps it', shownState('/srv/wr/data/q/wild/x[1].txt', false, ctx), true)
  check('x[1].txt: the engine leaves x_1_.txt out', shownState('/srv/wr/data/q/wild/x_1_.txt', false, ctx), false)
  check('x[1].txt: plain.txt left out', shownState('/srv/wr/data/q/wild/plain.txt', false, ctx), false)
  // A set saved before wrote ? for each such character: still read, the ?
  // as any one character, as the engine reads it (both files are backed up).
  const old = ['/*', '!/srv', '/srv/*', '!/srv/wild', '/srv/wild/*', '!/srv/wild/x?1?.txt']
  const oldPicks = parseFilePicks(old, ['/']).picks
  check('old ? form: read', oldPicks, ['/srv/wild/x?1?.txt'])
  check('old ? form: x[1].txt ticked', checkState('/srv/wild/x[1].txt', [], [], oldPicks), true)
  check('old ? form: x_1_.txt ticked too, as backed up', checkState('/srv/wild/x_1_.txt', [], [], oldPicks), true)
  check('old ? form: rewritten unchanged', replaceFilePickRules(old, ['/'], oldPicks), old)
  const relaid = addFilePick(['/'], removeFilePick(['/'], oldPicks, '/srv/wild/x[1].txt').picks, '/srv/wild/x[1].txt')
  check('old ? form: ticked again, written in the new form', buildFilePickRules(relaid.picks).pop(), '!/srv/wild/x[[]1].txt')
}

// Linux names are case sensitive (BUG-1, BUG-8); Windows and macOS not.
{
  check('linux: Case and case are two paths', normPath('/q/Case') === normPath('/q/case'), false)
  check('linux: Case does not cover case', isUnder('/q/Case', '/q/case/l.txt'), false)
  check('linux: case stays ticked when Case is unticked', checkState('/q/case', ['/q'], ['/q/Case']), true)
  check('linux: Case reads unticked', checkState('/q/Case', ['/q'], ['/q/Case']), false)
  check('linux: q reads mixed', checkState('/q', ['/q'], ['/q/Case']), 'mixed')
  check('windows: case ignored', normPath('C:\\Q\\Case') === normPath('c:/q/case'), true)
  check('share: case ignored', normPath('\\\\NAS\\Music') === normPath('\\\\nas\\music'), true)
  const ctx = { roots: ['/q'], excludes: ['/q/Case'], allRoots: ['/q'], lines: ['/q/Case'] }
  check('linux engine: case held', shownState('/q/case', true, ctx), true)
  check('linux engine: case/l.txt held', shownState('/q/case/l.txt', false, ctx), true)
  check('linux engine: Case/U.txt left out', shownState('/q/Case/U.txt', false, ctx), false)
  check('linux engine: *.TXT does not match a.txt', ruleExcludes('a.txt', 'a.txt', '/q', ['*.TXT'], false), false)
  check('windows engine: *.TXT matches a.txt', ruleExcludes('a.txt', 'a.txt', 'C:\\q', ['*.TXT'], false), true)
  setPosixFoldsCase(true)
  check('macOS: Case and case are one path', normPath('/q/Case') === normPath('/q/case'), true)
  check('macOS engine: *.TXT matches a.txt', ruleExcludes('a.txt', 'a.txt', '/q', ['*.TXT'], false), true)
  setPosixFoldsCase(false)
}

// The tree shows what the backup holds (BUG-3, BUG-4).
{
  const deep = '/srv/wr/data/q/a/b/c/d/deep.txt'
  const s = addFilePick([], [], deep)
  const rules = buildFilePickRules(s.picks)
  const view = (lines) => {
    const picks = parseFilePicks(lines, s.roots).picks
    return (p, isDir) => shownState(p, isDir, { roots: realRoots(s.roots, picks), excludes: [], picks, allRoots: s.roots, lines })
  }
  // The rules as written: the file ticked, its folders part-ticked.
  let v = view(rules)
  check('rules: deep.txt ticked', v(deep, false), true)
  check('rules: d part-ticked', v('/srv/wr/data/q/a/b/c/d', true), 'mixed')
  check('rules: / part-ticked', v('/', true), 'mixed')
  check('rules: a sibling left out', v('/srv/wr/data/q/a/b/c/d/new.txt', false), false)
  check('rules: /etc left out', v('/etc', true), false)

  // BUG-3: *.txt typed after the rules wins (last match), so deep.txt is
  // not backed up and must not read ticked.
  v = view([...rules, '*.txt'])
  check('BUG-3: deep.txt reads unticked', v(deep, false), false)
  check('BUG-3: d still part-ticked (backed up, empty)', v('/srv/wr/data/q/a/b/c/d', true), 'mixed')
  // Typed before the rules, the rules win: deep.txt is backed up.
  v = view(['*.txt', ...rules])
  check('*.txt before the rules: deep.txt ticked', v(deep, false), true)
  // A replace (any tree change) keeps the user's line where it is and puts
  // the rules after it: the file is backed up again, and the tree says so.
  const replaced = replaceFilePickRules([...rules, '*.txt'], s.roots, s.picks)
  check('replace: rules after the user line', replaced[0], '*.txt')

  // BUG-4: the !deep.txt line deleted by hand. The rest is no lone file
  // (no complete group), so / is an ordinary backup folder, but what it
  // holds is only the empty path folders: nothing may read ticked.
  const broken = rules.filter((l) => l !== '!' + deep)
  check('BUG-4: no pick left', parseFilePicks(broken, s.roots).picks, [])
  v = view(broken)
  check('BUG-4: / reads part-ticked, not ticked', v('/', true), 'mixed')
  check('BUG-4: /etc reads unticked', v('/etc', true), false)
  check('BUG-4: /srv part-ticked', v('/srv', true), 'mixed')
  check('BUG-4: d part-ticked', v('/srv/wr/data/q/a/b/c/d', true), 'mixed')
  check('BUG-4: deep.txt reads unticked', v(deep, false), false)
  check('BUG-4: a sibling of d reads unticked', v('/srv/wr/data/q/a/b/c/e', true), false)

  // A ticked folder with a tree carve-out still reads as before.
  const f = { roots: ['/data'], excludes: ['/data/skip'], allRoots: ['/data'], lines: ['/data/skip'] }
  check('carve-out: /data part-ticked', shownState('/data', true, f), 'mixed')
  check('carve-out: /data/keep ticked', shownState('/data/keep', true, f), true)
  check('carve-out: /data/skip unticked', shownState('/data/skip', true, f), false)
  check('carve-out: above /data part-ticked', shownState('/', true, f), 'mixed')
  // A name pattern marks the rows it matches, not every folder.
  const n = { roots: ['/data'], excludes: [], allRoots: ['/data'], lines: ['*.tmp'] }
  check('name pattern: the folder stays ticked', shownState('/data/sub', true, n), true)
  check('name pattern: a matching file reads unticked', shownState('/data/sub/x.tmp', false, n), false)
  // A whole folder and a lone file on the same drive (A11).
  const both = addFilePick(['/srv/q/f1'], [], '/srv/q/a/t.txt')
  const bl = buildFilePickRules(both.picks)
  const bctx = { roots: realRoots(both.roots, both.picks), excludes: [], picks: both.picks, allRoots: both.roots, lines: bl }
  check('A11: f1 ticked as a whole', shownState('/srv/q/f1', true, bctx), true)
  check('A11: a file in f1 ticked', shownState('/srv/q/f1/x.txt', false, bctx), true)
  check('A11: the lone file ticked', shownState('/srv/q/a/t.txt', false, bctx), true)
  check('A11: q part-ticked', shownState('/srv/q', true, bctx), 'mixed')
  // The official client's style is not read here: checkState alone.
  check('official style: checkState', shownState('/x', true, { roots: ['/x'], excludes: [], lines: null }), true)
}

// The copy of the engine agrees with pbscommon/pxar.go on its own cases.
{
  const r = 'C:\\Users\\Alice'
  check('engine: basename glob', ruleExcludes('docs/x.tmp', 'x.tmp', r, ['*.tmp'], false), true)
  check('engine: anchored not anywhere', ruleExcludes('projects/Temp', 'Temp', r, ['C:\\Users\\Alice\\Temp'], false), false)
  check('engine: anchored subtree', ruleExcludes('Temp/cache/f', 'f', r, ['C:\\Users\\Alice\\Temp'], false), true)
  check('engine: path glob one level', ruleExcludes('logs/sub/a.tmp', 'a.tmp', r, ['logs/*.tmp'], false), false)
  check('engine: last match wins', ruleExcludes('a/keep.log', 'keep.log', r, ['*.log', '!keep.log'], false), false)
  check('engine: folders only', ruleExcludes('cache', 'cache', '/data', ['cache/'], false), false)
  check('engine: ** spans folders', ruleExcludes('logs/x/y/a.tmp', 'a.tmp', '/data', ['logs/**/*.tmp'], false), true)
  check('engine: root /', rootHolds('/', '/var/cache/x', false, ['/var/cache']), false)
  check('engine: class escape', ruleExcludes('x[1].txt', 'x[1].txt', '/q', ['x[[]1].txt'], false), true)
  check('engine: class escape not x_1_', ruleExcludes('x_1_.txt', 'x_1_.txt', '/q', ['x[[]1].txt'], false), false)
  check('engine: malformed class matches nothing', ruleExcludes('a', 'a', '/q', ['[a'], false), false)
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

// The tree's unticked items are shown as text in their own list (not in the
// Exclusions box): save (mergeTreeExcludes) and reopen (splitTreeExcludes)
// give the same lines back, with none lost and none doubled.
{
  const roots = ['C:\\wr\\data\\f1', 'C:\\wr\\data\\f2', 'C:\\']
  const picks = ['C:\\wr\\data\\deep.txt']
  const typed = ['*.tmp', '', '  D:\\other  ', ...buildFilePickRules(picks)].join('\n')
  const tree = ['C:\\wr\\data\\f1\\y.txt', 'C:\\wr\\data\\f2\\sub']
  const saved = mergeTreeExcludes(typed, tree)
  check('save: typed lines (trimmed, no blanks) then the tree items', saved, [
    '*.tmp', 'D:\\other', ...buildFilePickRules(picks), ...tree,
  ])
  const sp = splitTreeExcludes(saved, roots)
  check('reopen: the tree items come back to the tree', sp.tree, tree)
  check('reopen: the box gets the typed lines', sp.rest, ['*.tmp', 'D:\\other', ...buildFilePickRules(picks)])
  check('reopen: lone file still read', parseFilePicks(sp.rest, roots).picks, picks)
  const again = mergeTreeExcludes(sp.rest.join('\n'), sp.tree)
  check('save after reopen: same lines', again, saved)
  const twice = splitTreeExcludes(again, roots)
  check('reopen twice: same lists', [twice.tree, twice.rest], [sp.tree, sp.rest])

  // An item in the tree's list twice, or typed in the box as well, is saved
  // once from the tree and read back once.
  check('save: tree item twice kept once', mergeTreeExcludes('', ['C:\\a\\b', 'c:/a/b/']), ['C:\\a\\b'])
  const dup = splitTreeExcludes(mergeTreeExcludes('C:\\a\\b', ['C:\\a\\b']), ['C:\\a'])
  check('reopen: typed and tree copy of one path read as one tree item', [dup.tree, dup.rest], [['C:\\a\\b'], []])

  // Include again: the item leaves the list and reads ticked.
  const left = removeTreeExclude(tree, 'c:/wr/data/f2/sub')
  check('include again: removed from the list', left, ['C:\\wr\\data\\f1\\y.txt'])
  check('include again: the folder reads ticked', checkState('C:\\wr\\data\\f2\\sub', roots, left), true)
  check('include again: the others stay', checkState('C:\\wr\\data\\f1\\y.txt', roots, left), false)
}

console.log(`\n${passed} checks passed`)
