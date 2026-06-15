import { useState, useRef, useEffect } from 'react';
import { Braces } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { VarInfo } from '../lib/variables';

// VariableInsert renders a small "{x}" button that opens a menu of the bot's
// known variables; picking one inserts its `{{var.x}}` / `{{user.x}}` token into
// the field — so users don't have to remember or type the template syntax.
export function VariableInsert({ variables, onPick }: { variables: VarInfo[]; onPick: (token: string) => void }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDoc = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onDoc);
    return () => document.removeEventListener('mousedown', onDoc);
  }, [open]);

  const vars = variables.filter((v) => v.kind === 'var');
  const users = variables.filter((v) => v.kind === 'user');
  const pick = (token: string) => { onPick(token); setOpen(false); };

  return (
    <div className="var-insert" ref={ref}>
      <button type="button" className="var-insert-btn" title={t('vars.insertHint')} onClick={() => setOpen((v) => !v)}>
        <Braces size={12} /> {t('vars.insert')}
      </button>
      {open && (
        <div className="var-menu">
          <div className="var-menu-group">{t('vars.saved')}</div>
          {vars.length === 0 ? (
            <div className="var-menu-empty">{t('vars.none')}</div>
          ) : (
            vars.map((v) => (
              <button type="button" key={v.token} className="var-menu-item" onClick={() => pick(v.token)}>{v.label}</button>
            ))
          )}
          <div className="var-menu-group">{t('vars.user')}</div>
          {users.map((v) => (
            <button type="button" key={v.token} className="var-menu-item" onClick={() => pick(v.token)}>{v.label}</button>
          ))}
        </div>
      )}
    </div>
  );
}
