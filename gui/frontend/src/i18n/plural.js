// pluralKey picks the form of a counted text for n in a language: key_one,
// key_few, key_many (the language's plural category for n, as
// Intl.PluralRules gives it) when that language has a text of that name,
// otherwise key itself, the form for any other count. Only the language's
// own texts are looked at, so a language whose text reads right for any
// count ("Pliki: {n}") needs no forms, and never shows English's key_one.
// Portuguese is the European one ("ficheiros"), where 0 takes the plural.
import translations from './translations.js'

export function pluralKey(language, key, n, table = translations) {
  let cat = 'other'
  const rules = language === 'pt' ? 'pt-PT' : language
  try { cat = new Intl.PluralRules(rules).select(Number(n)) } catch { /* unknown language: other */ }
  const own = table[language]
  if (cat !== 'other' && own && typeof own[`${key}_${cat}`] === 'string') return `${key}_${cat}`
  return key
}
