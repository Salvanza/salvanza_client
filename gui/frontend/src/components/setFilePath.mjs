// setFilePath is the full path of rel, a path under a set's folder with
// forward slashes as the backup stores it, as the system writes it:
// G:\Projects\Alpha\file1.txt for the folder G:\Projects or G:\Projects\,
// G:\Third\file4.txt for G:\, /home/ann/a.txt for /home/ann and /a.txt for /.
// A folder that starts with a drive letter or \\ is a Windows one. The same
// rule as setFilePath in gui/set_file_path.go.
export function setFilePath(folder, rel) {
  const f = String(folder || '')
  const r = String(rel || '').replace(/^\/+/, '')
  if (r === '') return f
  if (isWindowsFolder(f)) {
    return f.replace(/[\\/]+$/, '').replace(/\//g, '\\') + '\\' + r.replace(/\//g, '\\')
  }
  return f.replace(/\/+$/, '') + '/' + r
}

// isWindowsFolder: folder starts with a drive letter (C:) or \\ (a share,
// or the \\?\ form).
export function isWindowsFolder(folder) {
  return /^([A-Za-z]:|\\\\)/.test(String(folder || ''))
}
