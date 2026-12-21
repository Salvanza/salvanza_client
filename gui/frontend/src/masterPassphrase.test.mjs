// node src/masterPassphrase.test.mjs
// (gui/master_passphrase_page_test.go checks the hint and the common list
// against pbscommon's.)
import assert from 'node:assert/strict'
import { masterPassphraseProblem } from './masterPassphrase.js'

// The cases of pbscommon/master_passphrase_test.go.
for (const p of ['copper lantern river moss', 'bookkeeper12', 'Mississippi1!', 'Ab3$efghij', 'Zx9 pq Rt7k', 'ÄbcdéfgH1!', '1234567890ab']) {
  assert.equal(masterPassphraseProblem(p), null, p)
}
for (const p of ['', 'Ab3$efghi', 'abcdefgh1!', 'ABCDEFGH1!', 'Abcdefghi!', 'Abcdefghi1', 'aaaaaaaaaaaa', '111111111111',
  'abcdefghijkl', 'LKJIHGFEDCBA', '0123456789:;', 'Password1234', 'QWERTYUIOP12']) {
  const got = masterPassphraseProblem(p)
  assert.ok(got && got.key && got.text, p)
}
console.log('masterPassphrase tests passed')
