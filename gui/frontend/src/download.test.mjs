// node src/download.test.mjs
import assert from 'node:assert/strict'
import { downloadName, browserDownload } from './download.js'

assert.equal(downloadName('Proxmox-Backup-Client-GUI-manual.md'), 'Proxmox-Backup-Client-GUI-manual.md')
// No folders, from either system.
assert.equal(downloadName('C:\\ProgramData\\Salvanza\\key.json'), 'key.json')
assert.equal(downloadName('/etc/../passwd'), 'passwd')
assert.equal(downloadName('../..'), 'download')
// Characters Windows refuses, control characters, leading and trailing dots.
assert.equal(downloadName('a<b>:c"d|e?f*.log'), 'a_b__c_d_e_f_.log')
assert.equal(downloadName('.hidden'), 'hidden')
assert.equal(downloadName('name. '), 'name')
assert.equal(downloadName('x\u0007y.txt'), 'x_y.txt')
assert.equal(downloadName(''), 'download')
assert.equal(downloadName(undefined, 'manual.md'), 'manual.md')
// Long names keep their extension.
const long = downloadName('a'.repeat(300) + '.md')
assert.equal(long.length, 150)
assert.ok(long.endsWith('.md'))

// The download itself, with a stand-in document.
const made = []
const doc = {
  createElement: (tag) => {
    const el = { tag, style: {}, clicked: false, click() { this.clicked = true }, remove() { this.removed = true } }
    made.push(el)
    return el
  },
  body: { appendChild: (el) => { el.attached = true } },
}
const urls = []
globalThis.URL.createObjectURL = (b) => { urls.push(b); return 'blob:test' }
globalThis.URL.revokeObjectURL = () => {}
const name = browserDownload('../Manual.md', '# Manual', 'text/markdown', doc)
assert.equal(name, 'Manual.md')
assert.equal(made.length, 1)
assert.equal(made[0].download, 'Manual.md')
assert.equal(made[0].href, 'blob:test')
assert.ok(made[0].attached && made[0].clicked && made[0].removed)
assert.equal(urls[0].type, 'text/markdown')
console.log('download: ok')
process.exit(0)
