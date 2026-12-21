// Node test of the restore tree's rows (restoreTree.js). Run:
//   node src/components/restoreTree.test.mjs
import assert from 'node:assert/strict'
import { isClientMeta, visibleEntries } from './restoreTree.js'

// The client's own record is hidden at a folder's top only.
assert.equal(isClientMeta('q/.proxmox_backup_client_meta.json'), true)
assert.equal(isClientMeta('q/sub/.proxmox_backup_client_meta.json'), false)
assert.equal(isClientMeta('.proxmox_backup_client_meta.json'), false)
assert.deepEqual(
  visibleEntries([{ path: 'q/.proxmox_backup_client_meta.json' }, { path: 'q/a', is_dir: true }, { path: 'q/b.txt' }]).map((e) => e.path),
  ['q/a', 'q/b.txt'],
)
assert.deepEqual(visibleEntries(null), [])

console.log('restoreTree: all tests passed')
