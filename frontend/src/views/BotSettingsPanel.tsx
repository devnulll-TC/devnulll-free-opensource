import { useEffect, useState } from 'react';
import { Save, Send, Plus, X, Image as ImageIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api, errMessage } from '../lib/api';
import { useToast } from '../hooks/useToast';
import type { BotProfile } from '../lib/types';

// BotSettingsPanel edits a bot's public identity (name / descriptions / commands)
// via the Bot API. It needs an attached token, so for a tokenless draft it points
// the user at "Connect to Telegram". The avatar lives here too (set via BotFather).
export function BotSettingsPanel({ botId, onConnectBot }: { botId: string; onConnectBot: (botId: string) => void }) {
  const { t } = useTranslation();
  const { flash } = useToast();
  const [hasToken, setHasToken] = useState<boolean | null>(null);
  const [profile, setProfile] = useState<BotProfile | null>(null);
  const [saving, setSaving] = useState(false);
  const [avatarBusy, setAvatarBusy] = useState(false);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const tok = await api.botHasToken(botId);
        if (!alive) return;
        setHasToken(tok);
        if (tok) {
          const p = await api.getBotProfile(botId);
          if (alive) setProfile(p);
        }
      } catch (e) {
        if (alive) flash(errMessage(e));
      }
    })();
    return () => { alive = false; };
  }, [botId, flash]);

  if (hasToken === null) return <div className="main"><div className="empty-state">{t('common.loading')}</div></div>;

  if (!hasToken) {
    return (
      <div className="main">
        <h1>{t('settings.tab')}</h1>
        <p className="lead">{t('settings.needToken')}</p>
        <button className="btn btn-primary" onClick={() => onConnectBot(botId)}>
          <Send size={15} /> {t('editor.connect')}
        </button>
      </div>
    );
  }

  if (!profile) return <div className="main"><div className="empty-state">{t('common.loading')}</div></div>;

  const set = (patch: Partial<BotProfile>) => setProfile({ ...profile, ...patch });
  const setCmd = (i: number, patch: Partial<{ command: string; description: string }>) =>
    set({ commands: profile.commands.map((c, j) => (j === i ? { ...c, ...patch } : c)) });
  const addCmd = () => set({ commands: [...profile.commands, { command: '', description: '' }] });
  const delCmd = (i: number) => set({ commands: profile.commands.filter((_, j) => j !== i) });

  // setAvatar opens the native file picker (in Go) and sets the bot's photo via
  // @BotFather. Blocks for a few seconds while it talks to Telegram.
  const setAvatar = async () => {
    setAvatarBusy(true);
    try {
      await api.setBotAvatar(botId);
      flash(t('settings.avatarSet'));
    } catch (e) {
      flash(errMessage(e));
    } finally {
      setAvatarBusy(false);
    }
  };

  const save = async () => {
    setSaving(true);
    try {
      // Drop empty command rows; commands must have no leading slash.
      const clean: BotProfile = {
        ...profile,
        commands: profile.commands
          .map((c) => ({ command: c.command.trim().replace(/^\//, ''), description: c.description.trim() }))
          .filter((c) => c.command && c.description),
      };
      await api.setBotProfile(botId, clean);
      flash(t('settings.saved'));
    } catch (e) {
      flash(errMessage(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="main">
      <div className="row" style={{ justifyContent: 'space-between', alignItems: 'center' }}>
        <h1>{t('settings.tab')}</h1>
        <button className="btn btn-primary btn-sm" onClick={save} disabled={saving}>
          <Save size={15} /> {t('common.save')}
        </button>
      </div>
      <p className="lead">{t('settings.lead')}</p>

      <div className="field">
        <label>{t('settings.avatar')}</label>
        <div>
          <button className="btn btn-ghost btn-sm" onClick={setAvatar} disabled={avatarBusy}>
            <ImageIcon size={15} /> {avatarBusy ? t('settings.avatarBusy') : t('settings.avatarBtn')}
          </button>
        </div>
        <div className="field-help">{t('settings.avatarHelp')}</div>
      </div>

      <div className="field">
        <label>{t('settings.name')}</label>
        <input type="text" value={profile.name} onChange={(e) => set({ name: e.target.value })} />
      </div>
      <div className="field">
        <label>{t('settings.shortDescription')}</label>
        <input type="text" value={profile.short_description} onChange={(e) => set({ short_description: e.target.value })} />
        <div className="field-help">{t('settings.shortHelp')}</div>
      </div>
      <div className="field">
        <label>{t('settings.description')}</label>
        <textarea rows={3} value={profile.description} onChange={(e) => set({ description: e.target.value })} />
        <div className="field-help">{t('settings.descHelp')}</div>
      </div>

      <div className="field">
        <label>{t('settings.commands')}</label>
        <div className="list-field">
          {profile.commands.map((c, i) => (
            <div className="cmd-row" key={i}>
              <input type="text" placeholder={t('settings.commandPlaceholder')} value={c.command} onChange={(e) => setCmd(i, { command: e.target.value })} />
              <input type="text" placeholder={t('settings.commandDescPlaceholder')} value={c.description} onChange={(e) => setCmd(i, { description: e.target.value })} />
              <button className="btn-icon danger" onClick={() => delCmd(i)} title={t('common.delete')}><X size={14} /></button>
            </div>
          ))}
          <button className="btn btn-ghost btn-sm" onClick={addCmd}><Plus size={14} /> {t('settings.addCommand')}</button>
        </div>
        <div className="field-help">{t('settings.commandsHelp')}</div>
      </div>
    </div>
  );
}
