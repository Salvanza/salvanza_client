import { useTranslation } from '../i18n/i18nContext'

// TreeLeftOutList shows, as text, the folders and files unticked in the
// folder tree under a ticked folder (the tree's own exclusions). They are
// kept in one list only (treeExcludes in App.jsx), never in the Exclusions
// box's text: getEffectiveExcludeList adds them after the box's lines when the
// set is saved or run (mergeTreeExcludes), and splitTreeExcludes takes them
// out again when it is opened, so nothing is lost or doubled. "Include again"
// takes one out of the list, which ticks it in the tree once more. The list
// is always shown, with a note when it is empty.
export default function TreeLeftOutList({ excludes, onInclude, id }) {
  const { t } = useTranslation()
  const headingId = id + '-title'
  return (
    <div id={id} style={{ marginTop: '10px' }}>
      <div id={headingId} style={{ fontWeight: 600, fontSize: '13px' }}>{t('treeLeftOutTitle')}</div>
      <div style={{ fontSize: '12px', color: 'var(--fg-64748b, #64748b)', margin: '2px 0 6px', maxWidth: '560px' }}>
        {t('treeLeftOutHint')}
      </div>
      {excludes.length === 0 ? (
        <div style={{ fontSize: '13px', color: 'var(--fg-64748b, #64748b)' }}>{t('treeLeftOutNone')}</div>
      ) : (
        <ul aria-labelledby={headingId} style={{ listStyle: 'none', margin: 0, padding: 0, border: '1px solid var(--bd-d0d0d0, #d0d0d0)', borderRadius: 4, maxHeight: 180, overflow: 'auto' }}>
          {excludes.map((path) => (
            <li key={path} style={{ display: 'flex', alignItems: 'center', gap: '8px', padding: '3px 8px', borderBottom: '1px solid var(--bd-eeeeee, #eee)' }}>
              <span style={{ flex: 1, fontFamily: 'monospace', fontSize: '13px', wordBreak: 'break-all' }}>{path}</span>
              <button
                type="button"
                className="btn btn-secondary"
                style={{ padding: '2px 8px', fontSize: '12px' }}
                aria-label={t('treeLeftOutIncludeAria').replace('{path}', path)}
                onClick={() => onInclude(path)}
              >
                {t('treeLeftOutInclude')}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
