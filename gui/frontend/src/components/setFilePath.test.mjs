// node src/components/setFilePath.test.mjs
import test from 'node:test'
import assert from 'node:assert/strict'
import { setFilePath } from './setFilePath.mjs'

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
