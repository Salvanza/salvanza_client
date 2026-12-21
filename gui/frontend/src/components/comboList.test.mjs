// Node test of the Backup ID box's keys (comboList.js). Run:
//   node src/components/comboList.test.mjs
import assert from 'node:assert/strict'
import { comboKey } from './comboList.js'

const k = (key, altKey = false) => ({ key, altKey })

// No choices: every key is the text box's.
assert.equal(comboKey(k('ArrowDown'), { open: false, active: -1, count: 0 }), null)

// Closed: Down opens on the first choice, Alt+Down opens without marking one,
// Up opens on the last.
assert.deepEqual(comboKey(k('ArrowDown'), { open: false, active: -1, count: 3 }), { open: true, active: 0 })
assert.deepEqual(comboKey(k('ArrowDown', true), { open: false, active: -1, count: 3 }), { open: true, active: -1 })
assert.deepEqual(comboKey(k('ArrowUp'), { open: false, active: -1, count: 3 }), { open: true, active: 2 })

// Open, with the list opened by the arrow button or Alt+Down (nothing
// marked): Down goes into the list (parity test GAP-17), then moves; it stops
// at the last choice.
let s = { open: true, active: -1, count: 3 }
s = { ...s, ...comboKey(k('ArrowDown'), s) }
assert.equal(s.active, 0)
s = { ...s, ...comboKey(k('ArrowDown'), s) }
s = { ...s, ...comboKey(k('ArrowDown'), s) }
s = { ...s, ...comboKey(k('ArrowDown'), s) }
assert.equal(s.active, 2)

// Up moves back, and above the first choice returns to the box.
s = { ...s, ...comboKey(k('ArrowUp'), s) }
assert.equal(s.active, 1)
assert.equal(comboKey(k('ArrowUp'), { open: true, active: 0, count: 3 }).active, -1)

// Enter takes the marked choice and closes; with none marked it is the box's.
assert.deepEqual(comboKey(k('Enter'), { open: true, active: 1, count: 3 }), { open: false, active: -1, pick: 1 })
assert.equal(comboKey(k('Enter'), { open: true, active: -1, count: 3 }), null)
assert.equal(comboKey(k('Enter'), { open: false, active: -1, count: 3 }), null)

// Escape and Alt+Up close; Tab closes and still moves on.
assert.deepEqual(comboKey(k('Escape'), { open: true, active: 2, count: 3 }), { open: false, active: -1 })
assert.equal(comboKey(k('Escape'), { open: false, active: -1, count: 3 }), null)
assert.deepEqual(comboKey(k('ArrowUp', true), { open: true, active: 2, count: 3 }), { open: false, active: -1 })
assert.equal(comboKey(k('Tab'), { open: true, active: 0, count: 3 }).keepDefault, true)

// Typing is the box's.
assert.equal(comboKey(k('a'), { open: true, active: 0, count: 3 }), null)
assert.equal(comboKey(k('Home'), { open: true, active: 0, count: 3 }), null)

console.log('comboList: all tests passed')
