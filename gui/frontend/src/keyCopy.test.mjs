// node src/keyCopy.test.mjs
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { keyCopyName, bytesFromBase64 } from './keyCopy.js'

assert.equal(keyCopyName('ab:cd:ef:01:23:45:67:89:aa'), 'encryption-key-abcdef01.json')
assert.equal(keyCopyName('ab:cd'), 'encryption-key.json')
assert.equal(keyCopyName(undefined), 'encryption-key.json')

// The same name as the app's save dialog (gui/crypt_key_export.go).
const goSrc = readFileSync(fileURLToPath(new URL('../../crypt_key_export.go', import.meta.url)), 'utf8')
assert.ok(goSrc.includes('"encryption-key-" + short[:8] + ".json"') && goSrc.includes('name := "encryption-key.json"'))

// Bytes come back exactly, a BOM and a non-ASCII hint included.
const text = '﻿{"kdf":null,"hint":"café"}\n'
const raw = new TextEncoder().encode(text)
const b64 = Buffer.from(raw).toString('base64')
assert.deepEqual(Array.from(bytesFromBase64(b64)), Array.from(raw))
assert.equal(bytesFromBase64('').length, 0)
console.log('keyCopy: ok')
