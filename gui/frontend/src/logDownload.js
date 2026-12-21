// A log downloaded from the web page's Logs page (LogsPage.jsx).

// At most this many lines: ReadLog's own limit (maxLogLines in
// gui/log_viewer.go).
export const LOG_DOWNLOAD_LINES = 200000

// The name a downloaded log is offered under: the log's own, as plain text
// (ReadLog gives a .gz log's lines unpacked, so the .gz goes).
export function logDownloadName(name) {
  const n = String(name ?? '').replace(/\.gz$/i, '')
  return n || 'salvanza.log'
}
