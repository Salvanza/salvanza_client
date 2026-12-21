// Node test of the restore file chooser's ticks (restoreSelection.js). Run:
//   node src/components/restoreSelection.test.mjs
import assert from 'node:assert/strict'
import { coveringPath, rowState, toggleRow } from './restoreSelection.js'

// Snapshot:
//   docs/            a.txt  b.txt  sub/ (c.txt  d.txt)
//   keep/            e.txt
//   top.txt
const children = new Map([
  ['', [{ path: 'docs' }, { path: 'keep' }, { path: 'top.txt' }]],
  ['docs', [{ path: 'docs/a.txt' }, { path: 'docs/b.txt' }, { path: 'docs/sub' }]],
  ['docs/sub', [{ path: 'docs/sub/c.txt' }, { path: 'docs/sub/d.txt' }]],
  ['keep', [{ path: 'keep/e.txt' }]],
])
const set = (...a) => new Set(a)
const sorted = (s) => [...s].sort()

// A ticked folder shows every row under it ticked (Mick's report, 21/12).
let sel = toggleRow('docs', set(), children)
assert.deepEqual(sorted(sel), ['docs'])
for (const p of ['docs', 'docs/a.txt', 'docs/sub', 'docs/sub/c.txt']) assert.equal(rowState(p, sel), true, p)
assert.equal(rowState('keep', sel), false)
assert.equal(rowState('keep/e.txt', sel), false)

// Untick, tick again: the whole tree is back.
sel = toggleRow('docs', sel, children)
assert.deepEqual(sorted(sel), [])
assert.equal(rowState('docs/a.txt', sel), false)
sel = toggleRow('docs', sel, children)
assert.equal(rowState('docs/sub/d.txt', sel), true)

// Untick one file under the ticked folder: its siblings stay ticked, the
// folder shows part-ticked, nothing outside it changes.
sel = toggleRow('docs/sub/c.txt', sel, children)
assert.deepEqual(sorted(sel), ['docs/a.txt', 'docs/b.txt', 'docs/sub/d.txt'])
assert.equal(rowState('docs', sel), 'mixed')
assert.equal(rowState('docs/sub', sel), 'mixed')
assert.equal(rowState('docs/sub/c.txt', sel), false)
assert.equal(rowState('docs/b.txt', sel), true)

// Ticking the part-ticked folder ticks all of it again, as one path.
sel = toggleRow('docs', sel, children)
assert.deepEqual(sorted(sel), ['docs'])

// A file ticked alone, then its folder: folded into the folder.
sel = toggleRow('keep/e.txt', set(), children)
assert.equal(rowState('keep', sel), 'mixed')
sel = toggleRow('keep', sel, children)
assert.deepEqual(sorted(sel), ['keep'])

// Select all (every top row) then untick one deep file.
sel = set('docs', 'keep', 'top.txt')
sel = toggleRow('docs/sub/d.txt', sel, children)
assert.deepEqual(sorted(sel), ['docs/a.txt', 'docs/b.txt', 'docs/sub/c.txt', 'keep', 'top.txt'])
assert.equal(coveringPath('keep/e.txt', sel), 'keep')

// The snapshot's top ('') covers everything.
assert.equal(rowState('docs/sub/c.txt', set('')), true)

// A folder not yet listed below the ticked one: the walk stops there and
// only drops the tick (never ticks more than before).
sel = toggleRow('docs/sub/c.txt', set('docs'), new Map([['', children.get('')]]))
assert.deepEqual(sorted(sel), [])

// A name that only starts like a ticked folder is not under it.
assert.equal(rowState('docs2/x.txt', set('docs')), false)

console.log('restoreSelection: all tests passed')
