// node src/components/setFilePath.test.mjs
import test from 'node:test'
import assert from 'node:assert/strict'
import { setFilePath, setFileMatches } from './setFilePath.mjs'

// The Undelete filter: either separator, case ignored.
test('the filter finds a file whichever separator is typed', () => {
  for (const q of ['Alpha/file1', 'alpha\\FILE1', 'G:\\Projects\\Alpha', 'g:/projects/alpha/file1.txt', 'file1', '']) {
    assert.ok(setFileMatches('G:\\Projects', 'Alpha/file1.txt', q), q)
  }
  for (const q of ['Docs/a', 'ann\\Docs\\a.txt', '/home/ann/docs']) {
    assert.ok(setFileMatches('/home/ann', 'Docs/a.txt', q), q)
  }
  for (const q of ['Beta/file1', 'Alpha/file2']) {
    assert.ok(!setFileMatches('G:\\Projects', 'Alpha/file1.txt', q), q)
  }
})

// The same cases as TestSetFilePath in gui/set_file_path_test.go.
test('a file under a set folder has one kind of separator and one after a root', () => {
  const cases = [
    ['G:\\Projects', 'Alpha/file1.txt', 'G:\\Projects\\Alpha\\file1.txt'],
    ['G:\\Projects\\', 'Alpha/file1.txt', 'G:\\Projects\\Alpha\\file1.txt'],
    ['G:\\', 'Third/file4.txt', 'G:\\Third\\file4.txt'],
    ['G:', 'Third/file4.txt', 'G:\\Third\\file4.txt'],
    ['g:/Data', 'a.txt', 'g:\\Data\\a.txt'],
    ['\\\\srv\\share', 'Docs/a.txt', '\\\\srv\\share\\Docs\\a.txt'],
    ['\\\\srv\\share\\', 'a.txt', '\\\\srv\\share\\a.txt'],
    ['\\\\?\\C:\\', 'x/y.txt', '\\\\?\\C:\\x\\y.txt'],
    ['/home/ann', 'Docs/a.txt', '/home/ann/Docs/a.txt'],
    ['/home/ann/', 'Docs/a.txt', '/home/ann/Docs/a.txt'],
    ['/', 'etc/hosts', '/etc/hosts'],
    ['/data', '/b.txt', '/data/b.txt'],
    ['/home/ann/odd\\name', 'a.txt', '/home/ann/odd\\name/a.txt'],
    ['G:\\Projects', '', 'G:\\Projects'],
    ['/', '', '/'],
  ]
  for (const [folder, rel, want] of cases) {
    assert.equal(setFilePath(folder, rel), want, `${folder} + ${rel}`)
  }
})
