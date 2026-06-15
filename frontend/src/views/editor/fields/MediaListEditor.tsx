import { Plus, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';

interface MediaItem {
  kind?: string;
  file_ref?: string;
  caption?: string;
}

const KINDS = ['photo', 'video', 'animation', 'document', 'audio', 'voice'];

// MediaListEditor edits an album (2–10 items; engine.Validate enforces the range).
export function MediaListEditor({ value, onChange }: { value: MediaItem[] | undefined; onChange: (v: MediaItem[]) => void }) {
  const { t } = useTranslation();
  const items = Array.isArray(value) ? value : [];
  const set = (i: number, it: MediaItem) => onChange(items.map((v, j) => (j === i ? it : v)));
  const add = () => onChange([...items, { kind: 'photo', file_ref: '', caption: '' }]);
  const remove = (i: number) => onChange(items.filter((_, j) => j !== i));

  return (
    <div className="media-editor">
      {items.map((it, i) => (
        <div className="media-item" key={i}>
          <div className="media-item-head">
            <select value={it.kind ?? 'photo'} onChange={(e) => set(i, { ...it, kind: e.target.value })}>
              {KINDS.map((k) => <option key={k} value={k}>{k}</option>)}
            </select>
            <button className="btn-icon danger" onClick={() => remove(i)} title={t('common.delete')}><X size={13} /></button>
          </div>
          <input type="text" placeholder="file_id / URL" value={it.file_ref ?? ''} onChange={(e) => set(i, { ...it, file_ref: e.target.value })} />
          <input type="text" placeholder={t('media.captionPlaceholder')} value={it.caption ?? ''} onChange={(e) => set(i, { ...it, caption: e.target.value })} />
        </div>
      ))}
      <div className="field-help">{t('media.albumHint')}</div>
      <button className="btn btn-ghost btn-sm" onClick={add}><Plus size={14} /> {t('media.add')}</button>
    </div>
  );
}
