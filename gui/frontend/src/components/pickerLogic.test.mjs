// node src/components/pickerLogic.test.mjs
import assert from 'node:assert/strict'
import {
  osOfPath, compareNames, sortEntries, visibleItems, folderNameProblem, sameName,
  newFolderName, typeAhead, openErrorKind, nameOf, renameState,
} from './pickerLogic.js'

assert.equal(osOfPath('C:\\x'), 'windows')
assert.equal(osOfPath('\\\\nas\\s'), 'windows')
assert.equal(osOfPath('/srv'), 'linux')

// Natural order, case ignored, folders first.
const names = (l) => l.map((e) => e.name)
const rows = [
  { name: 'dir10', path: '/q/dir10', is_dir: true },
  { name: '10b.txt', path: '/q/10b.txt' },
  { name: 'dir9', path: '/q/dir9', is_dir: true },
  { name: '9a.txt', path: '/q/9a.txt' },
  { name: 'Beta', path: '/q/Beta', is_dir: true },
  { name: 'alpha', path: '/q/alpha', is_dir: true },
  { name: '.config', path: '/q/.config', is_dir: true },
  { name: 'Showing the first 2 of 3 entries' },
]
assert.deepEqual(names(sortEntries(rows, 'linux')), ['alpha', 'Beta', '.config', 'dir9', 'dir10', '9a.txt', '10b.txt', 'Showing the first 2 of 3 entries'])
assert.deepEqual(names(sortEntries(rows, 'windows')).slice(0, 5), ['.config', 'alpha', 'Beta', 'dir9', 'dir10'])
assert.ok(compareNames('file2', 'file10', 'windows') < 0)
assert.ok(compareNames('m09', 'm10', 'linux') < 0)
assert.ok(compareNames('Case', 'case', 'linux') !== 0) // one order for both
assert.equal(sortEntries(undefined, 'linux').length, 0)
assert.equal(rows[0].name, 'dir10') // the list given is not changed
assert.equal(nameOf('C:\\a\\b\\'), 'b')

assert.deepEqual(names(visibleItems([{ name: 'a' }, { name: '.h', hidden: true }], false)), ['a'])
assert.equal(visibleItems([{ name: 'a' }, { name: '.h', hidden: true }], true).length, 2)

// Names: the rules of the system browsed.
for (const n of ['', '.', '..', 'a/b']) {
  for (const os of ['windows', 'linux', 'darwin']) assert.notEqual(folderNameProblem(n, os), '', `${os} ${n}`)
}
for (const n of [' ', 'a\\b', 'a:b', 'a*b', 'q?', 'a"b', 'a<b', 'a>b', 'a|b', 'trail.', 'trail ', 'con', 'NUL.txt', 'com1', 'LPT9.log', 'a\u0001b']) {
  assert.notEqual(folderNameProblem(n, 'windows'), '', `windows ${n}`)
  assert.equal(folderNameProblem(n, 'linux'), '', `linux ${n}`)
}
assert.equal(folderNameProblem('a:b', 'windows'), 'winChars')
assert.equal(folderNameProblem('trail.', 'windows'), 'trailing')
assert.equal(folderNameProblem('con', 'windows'), 'device')
assert.equal(folderNameProblem('a/b', 'linux'), 'slash')
assert.equal(folderNameProblem('a:b', 'darwin'), 'slashColon')
assert.equal(folderNameProblem('x'.repeat(256), 'linux'), 'long')
assert.equal(folderNameProblem('\u00e9'.repeat(128), 'linux'), 'long') // 256 bytes
for (const n of ['COM10', 'console', 'a.b', 'x y', '.hidden', 'New folder (2)']) {
  for (const os of ['windows', 'linux', 'darwin']) assert.equal(folderNameProblem(n, os), '', `${os} ${n}`)
}

assert.equal(sameName('A', 'a', 'windows'), true)
assert.equal(sameName('A', 'a', 'darwin'), true)
assert.equal(sameName('A', 'a', 'linux'), false)

// New folder names.
assert.equal(newFolderName('New folder', ['f1'], 'windows'), 'New folder')
assert.equal(newFolderName('New folder', ['new FOLDER'], 'windows'), 'New folder (2)')
assert.equal(newFolderName('New folder', ['New folder', 'New folder (2)'], 'windows'), 'New folder (3)')
assert.equal(newFolderName('untitled folder', ['untitled folder'], 'darwin'), 'untitled folder 2')
assert.equal(newFolderName('New folder', ['New folder'], 'linux'), 'New folder 2')
assert.equal(newFolderName('New folder', ['new folder'], 'linux'), 'New folder')

// Type-ahead.
const list = ['m01', 'm02', 'm30', 'Zeta', 'zz-last']
assert.equal(typeAhead(list, 'z', 0), 3)
assert.equal(typeAhead(list, 'z', 3), 4)
assert.equal(typeAhead(list, 'z', 4), 3) // round to the top
assert.equal(typeAhead(list, 'zz', 3), 4)
assert.equal(typeAhead(list, 'm', 0), 1)
assert.equal(typeAhead(list, 'm3', 1), 2)
assert.equal(typeAhead(list, 'm30', 2), 2)
assert.equal(typeAhead(list, 'M30', -1), 2)
assert.equal(typeAhead(list, 'q', 0), -1)
assert.equal(typeAhead(list, 'mm', 0), 1) // the same letter again: the next m
assert.equal(typeAhead([], 'a', -1), -1)
assert.equal(typeAhead(list, 'm', -1), 0)

// Errors.
assert.equal(openErrorKind('the folder /srv/x does not exist'), 'missing')
assert.equal(openErrorKind('open /srv/x: no such file or directory'), 'missing')
assert.equal(openErrorKind('Open C:\\x: The system cannot find the file specified.'), 'missing')
assert.equal(openErrorKind('/srv/x.txt is not a folder'), 'notFolder')
assert.equal(openErrorKind('C:\\wr\\f1 already exists'), 'exists')
assert.equal(openErrorKind('access is denied'), '')
assert.equal(openErrorKind('Only a folder made in this folder browser can be renamed here.'), 'notMade')
assert.equal(openErrorKind(new Error('Only a folder made in this folder browser can be renamed here.')), 'notMade')

// Rename: only a folder this browser made.
assert.equal(renameState({ name: 'New folder', path: 'C:\\x\\New folder', is_dir: true, made: true }, 'C:\\x'), 'ok')
assert.equal(renameState({ name: 'Windows', path: 'C:\\Windows', is_dir: true }, 'C:\\'), 'notMade')
assert.equal(renameState({ name: 'f.txt', path: '/q/f.txt', made: true }, '/q'), 'none') // a file
assert.equal(renameState(null, '/q'), 'none')
assert.equal(renameState({ name: 'Home', path: '/home/a', is_dir: true, made: true }, ''), 'none') // the places
console.log('pickerLogic: ok')
