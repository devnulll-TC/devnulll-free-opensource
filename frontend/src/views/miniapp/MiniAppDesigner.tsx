import { useState, type DragEvent } from 'react';
import { Sun, Moon, ArrowLeft } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { MiniComponentType, MiniTheme } from '../../lib/types';
import { useMiniApp } from '../../hooks/useMiniApp';
import { ComponentPalette } from './ComponentPalette';
import { PhonePreview } from './PhonePreview';
import { ComponentProps } from './ComponentProps';

interface Props {
  m: ReturnType<typeof useMiniApp>;
  onBack: () => void;
}

// MiniAppDesigner is the no-code editor for one mini app: palette (left), phone
// preview that doubles as the editing surface (center) and the property panel
// (right). Design + preview run fully locally.
export function MiniAppDesigner({ m, onBack }: Props) {
  const { t } = useTranslation();
  const [theme, setTheme] = useState<MiniTheme>('light');
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const app = m.app;
  if (!app) return <div className="empty-state">{t('common.loading')}</div>;

  const components = app.design.components;
  const selected = components.find((c) => c.id === selectedId) ?? null;

  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    const type = e.dataTransfer.getData('application/devnulll-mini') as MiniComponentType;
    if (!type) return;
    const id = m.addComponent(type);
    setSelectedId(id);
  };

  return (
    <div className="editor">
      <div className="editor-toolbar">
        <button className="btn-icon" onClick={onBack} title={t('miniapp.backToList')}><ArrowLeft size={17} /></button>
        <span className="editor-title">{app.name}</span>
        {m.saveState === 'saving' && <span className="save-state">{t('common.saving')}</span>}
        {m.saveState === 'error' && <span className="save-state error">{t('common.saveError')}</span>}
        <span className="spacer" />
        <button
          className="btn btn-ghost btn-sm"
          onClick={() => setTheme((th) => th === 'light' ? 'dark' : 'light')}
          title={t('miniapp.previewTheme')}
        >
          {theme === 'light' ? <Moon size={15} /> : <Sun size={15} />} {theme === 'light' ? t('common.dark') : t('common.light')}
        </button>
      </div>

      <div className="editor-canvas">
        <ComponentPalette onAdd={(t) => setSelectedId(m.addComponent(t))} />

        <div
          className="mini-stage"
          onDrop={onDrop}
          onDragOver={(e) => { e.preventDefault(); e.dataTransfer.dropEffect = 'move'; }}
          onClick={() => setSelectedId(null)}
        >
          <PhonePreview
            components={components}
            theme={theme}
            selectedId={selectedId}
            onSelect={setSelectedId}
            onMove={m.moveComponent}
            onRemove={(id) => { m.removeComponent(id); if (selectedId === id) setSelectedId(null); }}
          />
        </div>

        {selected ? (
          <ComponentProps
            component={selected}
            onChange={(props) => m.updateComponent(selected.id, props)}
            onClose={() => setSelectedId(null)}
          />
        ) : (
          <div className="prop-panel">
            <div className="prop-head"><span className="prop-title">{t('editor.properties')}</span></div>
            <div className="field-soon">{t('miniapp.pickComponent')}</div>
          </div>
        )}
      </div>
    </div>
  );
}
