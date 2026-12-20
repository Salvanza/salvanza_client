// Saving a file from the web page: the browser's own download, as the
// computer's save dialog cannot be shown to someone at another computer.
// The content comes from a call the page may already make (the allow list
// and its rights apply there); this only hands it to the browser.

// A file name that is safe to offer for any system: no folders, no
// characters Windows refuses, no leading dots, not empty, at most 150
// characters (the extension kept).
export function downloadName(name, fallback = 'download') {
  let n = String(name ?? '').split(/[\\/]/).pop()
  n = n.replace(/[\u0000-\u001f<>:"|?*]/g, '_').replace(/^[.\s]+/, '').replace(/[.\s]+$/, '')
  if (!n) n = fallback
  if (n.length > 150) {
    const dot = n.lastIndexOf('.')
    const ext = dot > 0 && n.length - dot <= 10 ? n.slice(dot) : ''
    n = n.slice(0, 150 - ext.length) + ext
  }
  return n
}

// browserDownload offers content (a string or bytes) as a file named name.
// doc is the page's document (a parameter so the name rule can be tested
// without a browser).
export function browserDownload(name, content, type = 'application/octet-stream', doc = globalThis.document) {
  const blob = new Blob([content], { type })
  const url = URL.createObjectURL(blob)
  try {
    const a = doc.createElement('a')
    a.href = url
    a.download = downloadName(name)
    a.rel = 'noopener'
    a.style.display = 'none'
    doc.body.appendChild(a)
    a.click()
    a.remove()
  } finally {
    // Let the click start the download before the address is let go.
    setTimeout(() => URL.revokeObjectURL(url), 30000)
  }
  return downloadName(name)
}
