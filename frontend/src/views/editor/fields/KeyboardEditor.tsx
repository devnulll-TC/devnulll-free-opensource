import { Plus, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';

interface Button {
  text?: string;
  callback?: string;
  url?: string;
  web_app?: string;
  login_url?: string;
  switch_inline?: string;
  request_contact?: boolean;
  request_location?: boolean;
  pay?: boolean;
}
interface Keyboard {
  kind: string;
  rows: Button[][];
}

const TYPES = [
  { v: 'callback', label: 'Callback', valued: true },
  { v: 'url', label: 'URL', valued: true },
  { v: 'web_app', label: 'Mini App', valued: true },
  { v: 'login_url', label: 'Login URL', valued: true },
  { v: 'switch_inline', label: 'Switch inline', valued: true },
  { v: 'pay', label: 'Payment', valued: false },
  { v: 'request_contact', label: 'Request contact', valued: false },
  { v: 'request_location', label: 'Request location', valued: false },
];

// i18n keys for the non-technical button types (technical names stay literal).
const TYPE_LABEL_KEY: Record<string, string> = {
  pay: 'kb.pay', request_contact: 'kb.requestContact', request_location: 'kb.requestLocation',
};

function btnType(b: Button): string {
  if (b.url) return 'url';
  if (b.web_app) return 'web_app';
  if (b.login_url) return 'login_url';
  if (b.switch_inline != null) return 'switch_inline';
  if (b.pay) return 'pay';
  if (b.request_contact) return 'request_contact';
  if (b.request_location) return 'request_location';
  return 'callback';
}

function valueOf(b: Button, t: string): string {
  return (b as any)[t] ?? '';
}

// retype rebuilds a button keeping its text but switching the active field.
function retype(b: Button, t: string): Button {
  const nb: Button = { text: b.text };
  const def = TYPES.find((x) => x.v === t);
  if (!def) return nb;
  if (def.valued) (nb as any)[t] = '';
  else (nb as any)[t] = true;
  return nb;
}

export function KeyboardEditor({ value, onChange }: { value: Keyboard | undefined; onChange: (v: Keyboard) => void }) {
  const { t } = useTranslation();
  const typeLabel = (x: { v: string; label: string }) => (TYPE_LABEL_KEY[x.v] ? t(TYPE_LABEL_KEY[x.v]) : x.label);
  const kb: Keyboard = value && Array.isArray(value.rows) ? value : { kind: 'inline', rows: [] };

  const update = (rows: Button[][]) => onChange({ ...kb, rows });
  const setBtn = (r: number, c: number, nb: Button) =>
    update(kb.rows.map((row, ri) => (ri === r ? row.map((b, ci) => (ci === c ? nb : b)) : row)));
  const addRow = () => update([...kb.rows, [{ text: '', callback: '' }]]);
  const addBtn = (r: number) => update(kb.rows.map((row, ri) => (ri === r ? [...row, { text: '', callback: '' }] : row)));
  const delBtn = (r: number, c: number) =>
    update(kb.rows.map((row, ri) => (ri === r ? row.filter((_, ci) => ci !== c) : row)).filter((row) => row.length));

  return (
    <div className="kb-editor">
      <div className="row" style={{ marginBottom: 8 }}>
        <select value={kb.kind} onChange={(e) => onChange({ ...kb, kind: e.target.value })}>
          <option value="inline">{t('kb.inline')}</option>
          <option value="reply">{t('kb.reply')}</option>
        </select>
      </div>

      {kb.rows.map((row, r) => (
        <div className="kb-row" key={r}>
          {row.map((b, c) => {
            const bt = btnType(b);
            const def = TYPES.find((x) => x.v === bt);
            return (
              <div className="kb-btn" key={c}>
                <div className="kb-btn-head">
                  <input type="text" placeholder={t('kb.buttonTextPlaceholder')} value={b.text ?? ''} onChange={(e) => setBtn(r, c, { ...b, text: e.target.value })} />
                  <button className="btn-icon danger" onClick={() => delBtn(r, c)} title={t('common.delete')}><X size={13} /></button>
                </div>
                <select value={bt} onChange={(e) => setBtn(r, c, retype(b, e.target.value))}>
                  {TYPES.map((x) => <option key={x.v} value={x.v}>{typeLabel(x)}</option>)}
                </select>
                {def?.valued && (
                  <input type="text" placeholder={bt} value={valueOf(b, bt)} onChange={(e) => setBtn(r, c, { ...b, [bt]: e.target.value })} />
                )}
              </div>
            );
          })}
          <button className="btn btn-ghost btn-sm" onClick={() => addBtn(r)}><Plus size={13} /> {t('kb.button')}</button>
        </div>
      ))}
      <button className="btn btn-ghost btn-sm" onClick={addRow}><Plus size={14} /> {t('kb.buttonRow')}</button>
    </div>
  );
}
