import { useTranslation } from '../i18n/i18nContext'

// renamedCountText says how many names a restore changed so that Windows
// accepts them (a backup made on Linux or macOS restored on Windows).
export function renamedCountText(t, language, n) {
  return n === 1 ? t('restoreRenamedOne') : t('restoreRenamedMany', { n: n.toLocaleString(language) })
}

// RenamedList lists the first names a restore changed (the service sends up
// to 20), each as its path in the backup and the path it was restored to,
// and how many more the log has. Nothing when no name was changed.
export default function RenamedList({ count, list }) {
  const { t, language } = useTranslation()
  if (!count) return null
  const items = list || []
  const more = count - items.length
  const code = { fontFamily: 'var(--mono, monospace)', wordBreak: 'break-all' }
  return (
    <div className="restore-renamed" style={{ margin: '8px 0', fontSize: '13px' }}>
      <div style={{ marginBottom: '4px' }}>{t('restoreRenamedTitle')}</div>
      <ul style={{ margin: 0, paddingLeft: '20px', maxHeight: '240px', overflowY: 'auto' }}>
        {items.map((c, i) => (
          <li key={i} style={{ marginBottom: '2px' }}>
            <span style={code}>{c.archive_path}</span> {t('restoreRenamedAs')} <span style={code}>{c.path}</span>
          </li>
        ))}
      </ul>
      {more > 0 && <div style={{ marginTop: '4px' }}>{t('restoreRenamedMore', { n: more.toLocaleString(language) })}</div>}
    </div>
  )
}
