// Node test of the restore tree's rows (restoreTree.js). Run:
//   node src/components/restoreTree.test.mjs
import assert from 'node:assert/strict'
import { isClientMeta, visibleEntries, folderNameOf, rowLabel, originOf } from './restoreTree.js'

// The client's own record is hidden at a folder's top only.
assert.equal(isClientMeta('q/.proxmox_backup_client_meta.json'), true)
assert.equal(isClientMeta('q/sub/.proxmox_backup_client_meta.json'), false)
assert.equal(isClientMeta('.proxmox_backup_client_meta.json'), false)
assert.deepEqual(
  visibleEntries([{ path: 'q/.proxmox_backup_client_meta.json' }, { path: 'q/a', is_dir: true }, { path: 'q/b.txt' }]).map((e) => e.path),
  ['q/a', 'q/b.txt'],
)
assert.deepEqual(visibleEntries(null), [])

assert.equal(folderNameOf('C:\\wr\\data\\q'), 'q')
assert.equal(folderNameOf('/srv/wr/data/q/'), 'q')
assert.equal(folderNameOf('C:\\'), '')
assert.equal(folderNameOf('C:'), '')
assert.equal(folderNameOf('/'), '')

// A drive-root folder shows its drive, not its archive's name (BUG-7 b).
assert.equal(rowLabel({ path: 'c.mpxar.didx', origin: 'C:\\' }), 'C:\\')
assert.equal(rowLabel({ path: 'archive.pxar.didx', origin: '/' }), '/')
assert.equal(rowLabel({ path: 'q', origin: 'C:\\wr\\data\\q' }), 'q')
assert.equal(rowLabel({ path: 'q/a/x.txt' }), 'x.txt')
assert.equal(rowLabel({ path: 'c.mpxar.didx' }), 'c.mpxar.didx')

// One folder (a one-off of q): the top folder is not doubled (BUG-7 a).
const one = [{ path: 'q', origin: '/srv/wr/data/q' }]
assert.equal(originOf('q', one), '/srv/wr/data/q')
assert.equal(originOf('q/a/x.txt', one), '/srv/wr/data/q/a/x.txt')
const oneWin = [{ path: 'q', origin: 'C:\\wr\\data\\q' }]
assert.equal(originOf('q/a/x.txt', oneWin), 'C:\\wr\\data\\q\\a\\x.txt')

// A set of f2, f1 and a lone file: each folder on its own root.
const set = [
  { path: 'f2', origin: 'C:\\wr\\data\\q\\f2' },
  { path: 'f1', origin: 'C:\\wr\\data\\q\\f1' },
  { path: 'c.mpxar.didx', origin: 'C:\\' },
]
assert.equal(originOf('f1/y.txt', set), 'C:\\wr\\data\\q\\f1\\y.txt')
assert.equal(originOf('f2', set), 'C:\\wr\\data\\q\\f2')
assert.equal(originOf('c.mpxar.didx', set), 'C:\\')
assert.equal(originOf('c.mpxar.didx/wr/data/e2e/one.txt', set), 'C:\\wr\\data\\e2e\\one.txt')
// Linux root.
assert.equal(originOf('archive.pxar.didx/srv/wr/a.txt', [{ path: 'archive.pxar.didx', origin: '/' }]), '/srv/wr/a.txt')

// A listing without origins (made before they were listed): the snapshot's
// metadata, for its own folder only.
const meta = { original_path: 'C:\\wr\\data\\q', os: 'windows' }
assert.equal(originOf('q/a.txt', [{ path: 'q' }], meta), 'C:\\wr\\data\\q\\a.txt')
assert.equal(originOf('f1/a.txt', [{ path: 'f2' }, { path: 'f1' }], { original_path: 'C:\\wr\\data\\q\\f2' }), null)
assert.equal(originOf('c.mpxar.didx/wr/a.txt', [{ path: 'c.mpxar.didx' }], { original_path: 'C:\\' }), 'C:\\wr\\a.txt')
assert.equal(originOf('q/a.txt', [{ path: 'q' }], null), null)

console.log('restoreTree: all tests passed')
