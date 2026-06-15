import { Plus, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';

export function StringListField({ value, onChange }: { value: string[]; onChange: (v: string[]) => void }) {
  const { t } = useTranslation();
  const list = Array.isArray(value) ? value : [];
  const set = (i: number, s: string) => onChange(list.map((v, j) => (j === i ? s : v)));
  const add = () => onChange([...list, '']);
  const remove = (i: number) => onChange(list.filter((_, j) => j !== i));

  return (
    <div className="list-field">
      {list.map((v, i) => (
        <div className="list-row" key={i}>
          <input type="text" value={v} onChange={(e) => set(i, e.target.value)} />
          <button className="btn-icon danger" onClick={() => remove(i)} title={t('common.delete')}><X size={14} /></button>
        </div>
      ))}
      <button className="btn btn-ghost btn-sm" onClick={add}><Plus size={14} /> {t('common.add')}</button>
    </div>
  );
}
