import { useState } from 'react';
import { ShieldCheck } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { AuthPhase } from '../hooks/useAuth';

interface Props {
  phase: AuthPhase;
  loggedIn: boolean; // already logged in => skip phone/2FA (login is reused)
  connect: boolean;  // attach to an existing draft vs. mint a new bot (copy only)
  codeChannel: string; // how Telegram delivered the code: app | sms | call | email
  onStart: (phone: string, password: string, name: string, username: string) => void;
  onSubmitCode: (code: string) => void;
  onClose: () => void;
}

// LoginModal is presentational: the wedge state machine lives in useAuth, this
// only collects input and renders the current phase. When already logged in, the
// phone/2FA fields are hidden — only the new bot's name/username are needed.
export function LoginModal({ phase, loggedIn, connect, codeChannel, onStart, onSubmitCode, onClose }: Props) {
  const { t } = useTranslation();
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [name, setName] = useState('');
  const [username, setUsername] = useState('');
  const [code, setCode] = useState('');

  const start = () => {
    if (!name.trim() || !username.trim()) return;
    if (!loggedIn && !phone.trim()) return;
    onStart(phone.trim(), password, name.trim(), username.trim());
  };

  const submit = () => {
    if (code.trim()) onSubmitCode(code.trim());
  };

  return (
    <div className="modal-backdrop" onMouseDown={phase === 'working' ? undefined : onClose}>
      <div className="modal" onMouseDown={(e) => e.stopPropagation()}>
        <h1>{connect ? t('login.connectTitle') : t('login.title')}</h1>

        {phase === 'form' && (
          <>
            <p className="lead" style={{ fontSize: 13, marginBottom: 14 }}>
              {connect ? t('login.connectIntro') : t('login.intro')}
            </p>
            {!loggedIn && (
              <>
                <div className="login-safety">
                  <div className="login-safety-head"><ShieldCheck size={14} /> {t('login.safetyTitle')}</div>
                  <ul>
                    <li>{t('login.safety1')}</li>
                    <li>{t('login.safety2')}</li>
                    <li>{t('login.safety3')}</li>
                  </ul>
                </div>
                <div className="field">
                  <label>{t('login.phone')}</label>
                  <input type="tel" autoFocus value={phone} placeholder="+X (XXX) XXX-XX-XX" onChange={(e) => setPhone(e.target.value)} />
                </div>
                <div className="field">
                  <label>{t('login.password')}</label>
                  <input type="password" value={password} placeholder={t('login.optional')} onChange={(e) => setPassword(e.target.value)} />
                </div>
              </>
            )}
            <div className="field">
              <label>{t('login.botName')}</label>
              <input type="text" autoFocus={loggedIn} value={name} placeholder={t('login.botNamePlaceholder')} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="field">
              <label>{t('login.botUsername')}</label>
              <input type="text" value={username} placeholder="my_cool_bot" onChange={(e) => setUsername(e.target.value)} />
            </div>
            <div className="row">
              <span className="spacer" />
              <button className="btn btn-ghost btn-sm" onClick={onClose}>{t('common.cancel')}</button>
              <button className="btn btn-primary btn-sm" onClick={start}>{t('common.create')}</button>
            </div>
          </>
        )}

        {phase === 'code' && (
          <>
            <p className="lead" style={{ fontSize: 13, marginBottom: 18 }}>
              {t('login.codeIntro')}
            </p>
            {codeChannel && (
              <div className="login-safety" style={{ marginBottom: 16 }}>
                {t('login.sentVia', { where: t(`login.via.${codeChannel}`, t('login.via.unknown')) })}
              </div>
            )}
            <div className="field">
              <label>{t('login.codeLabel')}</label>
              <input
                type="text"
                autoFocus
                value={code}
                placeholder="12345"
                onChange={(e) => setCode(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Enter') submit(); }}
              />
            </div>
            <div className="row">
              <span className="spacer" />
              <button className="btn btn-primary btn-sm" onClick={submit}>{t('common.confirm')}</button>
            </div>
          </>
        )}

        {phase === 'working' && (
          <p className="lead" style={{ fontSize: 13 }}>{t('login.working')}</p>
        )}
      </div>
    </div>
  );
}
