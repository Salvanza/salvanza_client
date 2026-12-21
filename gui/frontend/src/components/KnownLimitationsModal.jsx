import { useTranslation } from '../i18n/i18nContext'
import Icon from './Icon'

// What is known not to work yet, or not to be built out yet, one item each.
const ITEMS = [
  'knownLimitationsOlderBackups',
  'knownLimitationsWebLinux',
  'knownLimitationsWebDirectory',
  'knownLimitationsWebContainer',
  'knownLimitationsSynoArm',
  'knownLimitationsWindowsNames',
]

// What the web page leaves out on purpose, shown only in the web page. The
// same list as "Known limitations, by design" in WEB.md section 10.
const WEB_ITEMS = [
  ['webLimitOwnSettings', "The web interface's own settings (on or off, where it listens, who may reach it, the web password, unblocking an address): the page cannot widen or close its own access. Change them in the app on this computer, the text window or salvanza-cli webui."],
  ['webLimitDesktop', 'The tray, Restart as administrator and Run as Service (starting, stopping, installing and removing the service): they belong to the desktop of the computer, or would stop the service that serves this page. Use the app on the computer; the service also with salvanza-cli or the system\'s own service tools.'],
  ['webLimitDialogs', "The system's own folder and file dialogs: nobody at the browser would see them. The page's own folder browser replaces them, on the computer the service runs on."],
  ['webLimitAdmin', 'Changes from an account that is not an administrator: the service makes them with its own rights, so their buttons are greyed. Sign in with an administrator account.'],
]

const IN_WEB_PAGE = !!window.__SALVANZA_WEB__

export default function KnownLimitationsModal({ onClose }) {
  const { t } = useTranslation()
  // The key itself comes back when a language has no text for it.
  const tl = (key, fallback) => { const s = t(key); return s && s !== key ? s : fallback }
  const listStyle = { margin: 0, paddingLeft: '20px', fontSize: '13px', color: 'var(--fg-4a5568, #4a5568)' }

  return (
    <div
      style={{
        position: 'fixed', inset: 0, background: 'var(--bg-000000-a45, rgba(0,0,0,0.45))',
        display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 1000,
      }}
      onClick={onClose}
    >
      <div
        className="card"
        style={{ maxWidth: '560px', width: '90%', margin: 0, maxHeight: '85vh', overflowY: 'auto' }}
        onClick={(e) => e.stopPropagation()}
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px' }}>
          <h3 style={{ margin: 0 }}>{t('knownLimitations')}</h3>
          <button className="btn btn-secondary" onClick={onClose} style={{ padding: '4px 10px' }} aria-label={t('paperKeyClose')}><Icon name="cross" /></button>
        </div>
        <ul style={listStyle}>
          {ITEMS.map((k) => (
            <li key={k} style={{ marginBottom: '8px' }}>{t(k)}</li>
          ))}
        </ul>
        {IN_WEB_PAGE && (
          <>
            <h4 style={{ margin: '16px 0 6px' }}>{tl('webLimitTitle', 'This web page, by design')}</h4>
            <p style={{ margin: '0 0 8px', fontSize: '13px', color: 'var(--fg-4a5568, #4a5568)' }}>
              {tl('webLimitIntro', 'Everything else the app does, this page does too. These are left out of the web page on purpose, in this version and later ones:')}
            </p>
            <ul style={listStyle}>
              {WEB_ITEMS.map(([k, en]) => (
                <li key={k} style={{ marginBottom: '8px' }}>{tl(k, en)}</li>
              ))}
            </ul>
          </>
        )}
      </div>
    </div>
  )
}
