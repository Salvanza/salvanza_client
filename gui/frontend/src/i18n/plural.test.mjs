// node src/i18n/plural.test.mjs
import test from 'node:test'
import assert from 'node:assert/strict'
import { pluralKey } from './plural.js'
import translations from './translations.js'

const t = (lang, key, n) => translations[lang][pluralKey(lang, key, n)].replace('{n}', n)

test('English: 1 file, 0 and 2 files', () => {
  assert.equal(t('en', 'rollbackFiles', 1), '1 file')
  assert.equal(t('en', 'rollbackFiles', 0), '0 files')
  assert.equal(t('en', 'rollbackFiles', 2), '2 files')
  assert.equal(t('en', 'undeleteStart', 1).replace('{size}', '2 KB'), 'Undelete 1 file (2 KB)')
})

test('a language with no form of its own keeps its text, never English', () => {
  // Polish writes "Pliki: {n}", right for any count: no _one of its own.
  assert.equal(pluralKey('pl', 'rollbackFiles', 1), 'rollbackFiles')
  assert.equal(t('pl', 'rollbackFiles', 1), 'Pliki: 1')
  assert.equal(pluralKey('zh', 'rollbackFiles', 1), 'rollbackFiles')
  assert.equal(pluralKey('xx', 'rollbackFiles', 1, { xx: {} }), 'rollbackFiles')
})

test('the language plural rules pick the form', () => {
  assert.equal(t('de', 'rollbackFiles', 1), '1 Datei')
  assert.equal(t('de', 'rollbackFiles', 3), '3 Dateien')
  // French takes the singular for 0 too.
  assert.equal(t('fr', 'rollbackFiles', 0), '0 fichier')
  // European Portuguese does not.
  assert.equal(t('pt', 'rollbackFiles', 0), '0 ficheiros')
  assert.equal(t('pt', 'rollbackFiles', 1), '1 ficheiro')
  // Latvian: 21 is "one", 11 is not.
  assert.equal(pluralKey('lv', 'undeleteFound', 21), 'undeleteFound_one')
  assert.equal(pluralKey('lv', 'undeleteFound', 11), 'undeleteFound')
})

test('every _one form has the placeholders of its text for other counts', () => {
  const names = (s) => (s.match(/\{\w+\}/g) || []).filter((v, i, a) => a.indexOf(v) === i).sort()
  for (const [lang, texts] of Object.entries(translations)) {
    for (const [key, v] of Object.entries(texts)) {
      if (!key.endsWith('_one') || typeof v !== 'string') continue
      const base = texts[key.slice(0, -4)]
      if (typeof base !== 'string') continue // a family with _other (schedules.js, timeAgo.js)
      assert.deepEqual(names(v).filter(p => p !== '{n}'), names(base).filter(p => p !== '{n}'), `${lang}.${key}`)
    }
  }
})
