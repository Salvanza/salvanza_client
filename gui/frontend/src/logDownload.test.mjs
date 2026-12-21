// node src/logDownload.test.mjs
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { logDownloadName, LOG_DOWNLOAD_LINES } from './logDownload.js'

assert.equal(logDownloadName('backup-2026-12-20.log'), 'backup-2026-12-20.log')
assert.equal(logDownloadName('run-20261220-221500-Data.log.gz'), 'run-20261220-221500-Data.log')
assert.equal(logDownloadName('backup.log.1'), 'backup.log.1')
assert.equal(logDownloadName(''), 'salvanza.log')

// The same limit as ReadLog's (gui/log_viewer.go).
const goSrc = readFileSync(fileURLToPath(new URL('../../log_viewer.go', import.meta.url)), 'utf8')
assert.match(goSrc, new RegExp(`maxLogLines\\s*=\\s*${LOG_DOWNLOAD_LINES}\\b`))
console.log('logDownload: ok')
