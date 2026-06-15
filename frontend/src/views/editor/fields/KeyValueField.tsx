import { Plus, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';

type KV = Record<string, string>;

// KeyValueField edits a string→string map. Internally it works on ordered pairs
// so editing a key doesn't drop the row; it rebuilds the object on change.
export function KeyValueField({ value, onChange }: { value: KV; onChange: (v: KV) => void }) {
  const { t } = useTranslation();
  const pairs = Object.entries(value && typeof value === 'object' ? value : {});

  const rebuild = (next: [string, string][]) => {
    const obj: KV = {};
    for (const [k, v] of next) if (k) obj[k] = v;
    onChange(obj);
  };
  const setKey = (i: number, k: string) => rebuild(pairs.map((p, j) => (j === i ? [k, p[1]] : p)));
  const setVal = (i: number, v: string) => rebuild(pairs.map((p, j) => (j === i ? [p[0], v] : p)));
  const add = () => onChange({ ...value, '': '' });
  const remove = (i: number) => rebuild(pairs.filter((_, j) => j !== i));

  return (
    <div className="list-field">
      {pairs.map(([k, v], i) => (
        <div className="kv-row" key={i}>
          <input type="text" placeholder={t('kv.key')} value={k} onChange={(e) => setKey(i, e.target.value)} />
          <input type="text" placeholder={t('kv.value')} value={v} onChange={(e) => setVal(i, e.target.value)} />
          <button className="btn-icon danger" onClick={() => remove(i)} title={t('common.delete')}><X size={14} /></button>
        </div>
      ))}
      <button className="btn btn-ghost btn-sm" onClick={add}><Plus size={14} /> {t('common.add')}</button>
    </div>
  );
}
