import { Send, Check, LogOut, BookOpen } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { setLang } from '../lib/i18n';
import { api } from '../lib/api';

interface Props {
  authAvailable: boolean;
  loggedIn: boolean;
  onLogin: () => void;
  onLogout: () => void;
}

// Dark-only app. The titlebar carries the persistent Telegram-login entry, so the
// wedge stays reachable after the onboarding gate, plus a docs link. Language
// switch is dev-only.
export function Titlebar({ authAvailable, loggedIn, onLogin, onLogout }: Props) {
  const { t, i18n } = useTranslation();

  return (
    <div className="titlebar">
      <div className="wordmark">dev<span>&gt;nulll</span></div>
      <div className="titlebar-actions">
        <button className="btn btn-ghost btn-sm" onClick={() => api.openDocs()} title={t('titlebar.docsHint')}>
          <BookOpen size={14} /> {t('titlebar.docs')}
        </button>

        {loggedIn ? (
          <span className="tb-connected">
            <Check size={13} /> {t('titlebar.connected')}
            <button className="btn-icon" onClick={onLogout} title={t('titlebar.disconnect')}>
              <LogOut size={13} />
            </button>
          </span>
        ) : (
          <button
            className="btn btn-primary btn-sm"
            onClick={onLogin}
            disabled={!authAvailable}
            title={authAvailable ? '' : t('common.credsMissing')}
          >
            <Send size={14} /> {t('titlebar.login')}
          </button>
        )}

        {import.meta.env.DEV && (
          <select
            className="lang-switch"
            value={i18n.language}
            onChange={(e) => setLang(e.target.value)}
            title="UI language (dev only)"
          >
            <option value="en">EN</option>
            <option value="ru">RU</option>
          </select>
        )}
      </div>
    </div>
  );
}
