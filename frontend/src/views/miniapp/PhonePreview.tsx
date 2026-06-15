import { ChevronUp, ChevronDown, Trash2, ImageOff } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { MiniComponent, MiniTheme } from '../../lib/types';

interface Props {
  components: MiniComponent[];
  theme: MiniTheme;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onMove: (id: string, dir: -1 | 1) => void;
  onRemove: (id: string) => void;
}

// PhonePreview renders the component stack inside a phone frame styled with the
// Telegram WebApp theme. It doubles as the editing surface: each component is
// selectable and carries reorder/delete chrome when active (WYSIWYG).
export function PhonePreview(p: Props) {
  const { t } = useTranslation();
  return (
    <div className="phone-frame">
      <div className={`phone-screen tg-${p.theme}`}>
        <div className="tg-statusbar">
          <span>Mini App</span>
          <span className="tg-close">✕</span>
        </div>
        <div className="tg-body">
          {p.components.length === 0 && (
            <div className="tg-empty">{t('miniapp.previewEmpty')}</div>
          )}
          {p.components.map((c, i) => (
            <div
              key={c.id}
              className={`mini-comp ${p.selectedId === c.id ? 'selected' : ''}`}
              onClick={(e) => { e.stopPropagation(); p.onSelect(c.id); }}
            >
              {p.selectedId === c.id && (
                <div className="mini-comp-tools" onClick={(e) => e.stopPropagation()}>
                  <button className="mc-tool" disabled={i === 0} onClick={() => p.onMove(c.id, -1)} title={t('miniapp.moveUp')}><ChevronUp size={13} /></button>
                  <button className="mc-tool" disabled={i === p.components.length - 1} onClick={() => p.onMove(c.id, 1)} title={t('miniapp.moveDown')}><ChevronDown size={13} /></button>
                  <button className="mc-tool danger" onClick={() => p.onRemove(c.id)} title={t('common.delete')}><Trash2 size={13} /></button>
                </div>
              )}
              <Render c={c} />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function Render({ c }: { c: MiniComponent }) {
  const { t } = useTranslation();
  const x = c.props;
  switch (c.type) {
    case 'section':
      return <div className="tg-section">{x.title || t('preview.section')}</div>;
    case 'heading':
      return <div className="tg-heading">{x.text || t('preview.heading')}</div>;
    case 'text':
      return <div className="tg-text">{x.text || t('preview.text')}</div>;
    case 'image':
      return x.url
        ? <img className="tg-image" src={x.url} alt={x.alt || ''} />
        : <div className="tg-image placeholder"><ImageOff size={20} /><span>{x.alt || t('preview.image')}</span></div>;
    case 'card':
      return (
        <div className="tg-card">
          {x.image
            ? <img className="tg-card-img" src={x.image} alt={x.title || ''} />
            : <div className="tg-card-img placeholder"><ImageOff size={18} /></div>}
          <div className="tg-card-body">
            {x.title && <div className="tg-card-title">{x.title}</div>}
            {x.text && <div className="tg-card-text">{x.text}</div>}
            {x.button && <button className="tg-btn small">{x.button}</button>}
          </div>
        </div>
      );
    case 'button':
      return <button className="tg-btn">{x.label || t('preview.button')}</button>;
    case 'input':
      return (
        <div className="tg-field">
          {x.label && <label className="tg-label">{x.label}</label>}
          <div className="tg-input">{x.placeholder || t('preview.input')}</div>
        </div>
      );
    case 'toggle':
      return (
        <div className="tg-toggle">
          <span>{x.label || t('preview.toggle')}</span>
          <span className={`tg-switch ${x.on ? 'on' : ''}`}><span className="knob" /></span>
        </div>
      );
    case 'list':
      return (
        <div className="tg-list">
          {(Array.isArray(x.items) ? x.items : []).map((it: any, i: number) => (
            <div className="tg-list-row" key={i}>
              <div className="tg-list-title">{it.title || t('preview.listItem')}</div>
              {it.subtitle && <div className="tg-list-sub">{it.subtitle}</div>}
            </div>
          ))}
        </div>
      );
    case 'divider':
      return <div className="tg-divider" />;
    case 'spacer':
      return <div style={{ height: Number(x.size) || 16 }} />;
    default:
      return null;
  }
}
