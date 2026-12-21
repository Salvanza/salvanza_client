// node src/components/filePick.test.mjs
import assert from 'node:assert/strict'
import { typeShows, joinPath, fileNameProblem, withExt } from './filePick.js'

assert.equal(typeShows('key.JSON', ['.json']), true)
assert.equal(typeShows('key.json.bak', ['.json']), false)
assert.equal(typeShows('anything', []), true)
assert.equal(typeShows('anything', undefined), true)
assert.equal(typeShows('a.pem', ['.json', '.pem']), true)

assert.equal(joinPath('C:\\', 'k.json'), 'C:\\k.json')
assert.equal(joinPath('C:', 'k.json'), 'C:\\k.json')
assert.equal(joinPath('C:\\Keys', 'k.json'), 'C:\\Keys\\k.json')
assert.equal(joinPath('\\\\nas\\share', 'k.json'), '\\\\nas\\share\\k.json')
assert.equal(joinPath('/', 'k.json'), '/k.json')
assert.equal(joinPath('/etc/salvanza', 'k.json'), '/etc/salvanza/k.json')

assert.equal(fileNameProblem('encryption-key.json'), '')
assert.notEqual(fileNameProblem(''), '')
assert.notEqual(fileNameProblem('   '), '')
assert.notEqual(fileNameProblem('..'), '')
assert.notEqual(fileNameProblem('a/b'), '')
assert.notEqual(fileNameProblem('a\\b'), '')
assert.notEqual(fileNameProblem('C:x'), '')
assert.notEqual(fileNameProblem('a?'), '')
assert.notEqual(fileNameProblem('a\u0007b'), '')
assert.notEqual(fileNameProblem('key.'), '')
assert.notEqual(fileNameProblem('key '), '')
assert.notEqual(fileNameProblem('x'.repeat(256)), '')

assert.equal(withExt('mykey', ['.json']), 'mykey.json')
assert.equal(withExt('mykey.JSON', ['.json']), 'mykey.JSON')
assert.equal(withExt('mykey', []), 'mykey')
console.log('filePick: ok')
