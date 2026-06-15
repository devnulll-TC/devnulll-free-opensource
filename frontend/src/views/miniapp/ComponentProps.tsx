import { X, Plus, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { MiniComponent } from '../../lib/types';
import { DEFS_BY_TYPE, type PropField } from '../../lib/miniapp';
import { localizeComponentDef } from '../../lib/miniappLabels';

interface Props {
  component: MiniComponent;
  onChange: (props: Record<string, any>) => void;
  onClose: () => void;
}

// ComponentProps renders the property editor for the selected component, driven
// by its schema (lib/miniapp.ts). Edits write back the full props object.
export function ComponentProps({ component, onChange, onClose }: Props) {
  const { t, i18n } = useTranslation();
  const rawDef = DEFS_BY_TYPE[component.type];
  const def = rawDef ? localizeComponentDef(rawDef, i18n.language) : undefined;
  const set = (key: string, value: any) => onChange({ ...component.props, [key]: value });

  return (
    <div className="prop-panel">
      <div className="prop-head">
        <span className="prop-title">{def?.label ?? component.type}</span>
        <button className="btn-icon" onClick={onClose} title={t('common.close')}><X size={16} /></button>
      </div>

      {def?.fields.length === 0 && <div className="field-soon">{t('miniapp.noComponentFields')}</div>}

      {def?.fields.map((f) => (
        <div className="field" key={f.key}>
          <Field field={f} value={component.props[f.key]} onChange={(v) => set(f.key, v)} />
          {f.help && <div className="field-help">{f.help}</div>}
        </div>
      ))}
    </div>
  );
}

function Field({ field, value, onChange }: { field: PropField; value: any; onChange: (v: any) => void }) {
  // field.label is already localized by the parent (localizeComponentDef).
  if (field.type === 'bool') {
    return (
      <label className="switch-inline">
        <input type="checkbox" checked={!!value} onChange={(e) => onChange(e.target.checked)} />
        {field.label}
      </label>
    );
  }
  if (field.type === 'items') {
    return <ItemsEditor label={field.label} items={Array.isArray(value) ? value : []} onChange={onChange} />;
  }

  const labelEl = <label>{field.label}</label>;
  if (field.type === 'textarea') {
    return <>{labelEl}<textarea rows={3} value={value ?? ''} onChange={(e) => onChange(e.target.value)} placeholder={field.placeholder} /></>;
  }
  if (field.type === 'select') {
    return (
      <>{labelEl}
        <select value={value ?? ''} onChange={(e) => onChange(e.target.value)}>
          {field.options?.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
      </>
    );
  }
  if (field.type === 'number') {
    return <>{labelEl}<input type="text" inputMode="numeric" value={value ?? ''} onChange={(e) => onChange(Number(e.target.value.replace(/[^0-9]/g, '')) || 0)} /></>;
  }
  if (field.type === 'url') {
    return (
      <>{labelEl}
        <input type="text" value={value ?? ''} onChange={(e) => onChange(e.target.value)} placeholder={field.placeholder} />
      </>
    );
  }
  // text
  return <>{labelEl}<input type="text" value={value ?? ''} onChange={(e) => onChange(e.target.value)} placeholder={field.placeholder} /></>;
}

// ItemsEditor edits a list of {title, subtitle} rows for the `list` component.
function ItemsEditor({ label, items, onChange }: { label: string; items: any[]; onChange: (v: any[]) => void }) {
  const { t } = useTranslation();
  const upd = (i: number, key: string, v: string) =>
    onChange(items.map((it, j) => j === i ? { ...it, [key]: v } : it));
  const add = () => onChange([...items, { title: t('miniapp.newItem'), subtitle: '' }]);
  const del = (i: number) => onChange(items.filter((_, j) => j !== i));
  return (
    <>
      <label>{label}</label>
      <div className="list-field">
        {items.map((it, i) => (
          <div className="mini-item" key={i}>
            <div className="mini-item-head">
              <input value={it.title ?? ''} onChange={(e) => upd(i, 'title', e.target.value)} placeholder={t('miniapp.itemTitlePlaceholder')} />
              <button className="btn-icon danger" onClick={() => del(i)} title={t('common.delete')}><Trash2 size={14} /></button>
            </div>
            <input value={it.subtitle ?? ''} onChange={(e) => upd(i, 'subtitle', e.target.value)} placeholder={t('miniapp.itemSubtitlePlaceholder')} />
          </div>
        ))}
        <button className="btn btn-ghost btn-sm" onClick={add}><Plus size={14} /> {t('miniapp.addItem')}</button>
      </div>
    </>
  );
}
