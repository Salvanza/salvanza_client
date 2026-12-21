// Save a copy of the encryption key from the web page (EncryptionKeyField.jsx):
// the service's EncryptionKeyFileData gives the key file's bytes (base64 in
// JSON), which become the browser's own download.

// The name the copy is offered under, as the app's save dialog gives it
// (SaveEncryptionKeyCopy in gui/crypt_key_export.go).
export function keyCopyName(fingerprint) {
  const short = String(fingerprint ?? '').replaceAll(':', '')
  return short.length >= 8 ? `encryption-key-${short.slice(0, 8)}.json` : 'encryption-key.json'
}

// bytesFromBase64 turns Go's JSON form of []byte back into bytes.
export function bytesFromBase64(s) {
  const bin = atob(String(s ?? ''))
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}
