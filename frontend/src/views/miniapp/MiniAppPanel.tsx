import { useState } from 'react';
import { Plus, Smartphone, Pencil, Trash2, LayoutTemplate } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useMiniApp } from '../../hooks/useMiniApp';
import { Modal, type ModalSpec } from '../../components/Modal';
import { MINIAPP_TEMPLATES } from '../../lib/miniappTemplates';
import { MiniAppDesigner } from './MiniAppDesigner';

// MiniAppPanel is the bot-level "Mini App" tab: it lists the bot's mini apps,
// creates blank ones or from templates, and opens the no-code designer.
export function MiniAppPanel({ botId }: { botId: string }) {
  const { t } = useTranslation();
  const m = useMiniApp(botId);
  const [modal, setModal] = useState<ModalSpec | null>(null);

  if (m.activeId && m.app) {
    return <MiniAppDesigner m={m} onBack={() => m.setActiveId(null)} />;
  }

  const create = () =>
    setModal({
      title: t('miniapp.newTitle'), label: t('common.name'), placeholder: t('miniapp.newPlaceholder'), confirmText: t('common.create'),
      onConfirm: async (name) => { const id = await m.create(name || 'Mini App'); if (id) m.setActiveId(id); },
    });
  const rename = (id: string, name: string) =>
    setModal({
      title: t('common.rename'), label: t('common.name'), initial: name, confirmText: t('common.save'),
      onConfirm: (v) => m.rename(id, v),
    });
  const del = (id: string, name: string) =>
    setModal({
      title: t('miniapp.deleteConfirm', { name }), confirmText: t('common.delete'), danger: true,
      onConfirm: () => m.remove(id),
    });
  const fromTemplate = async (tplId: string) => {
    const tpl = MINIAPP_TEMPLATES.find((tt) => tt.id === tplId);
    if (!tpl) return;
    const id = await m.create(tpl.name, tpl.design);
    if (id) m.setActiveId(id);
  };

  return (
    <div className="main">
      <h1>Mini App</h1>
      <p className="lead">{t('miniapp.lead')}</p>

      <div className="row" style={{ marginBottom: 24 }}>
        <button className="btn btn-primary" onClick={create}><Plus size={15} /> {t('miniapp.create')}</button>
      </div>

      {m.apps.length > 0 && (
        <div className="section">
          <h2><Smartphone size={13} /> {t('miniapp.mine')}</h2>
          {m.apps.map((a) => (
            <div key={a.id} className="list-item" onClick={() => m.setActiveId(a.id)}>
              <Smartphone size={15} />
              <span className="grow">{a.name}</span>
              <button className="btn-icon" onClick={(e) => { e.stopPropagation(); rename(a.id, a.name); }} title={t('common.rename')}><Pencil size={14} /></button>
              <button className="btn-icon danger" onClick={(e) => { e.stopPropagation(); del(a.id, a.name); }} title={t('common.delete')}><Trash2 size={14} /></button>
            </div>
          ))}
        </div>
      )}

      <h2 style={{ display: 'flex', alignItems: 'center', gap: 8 }}><LayoutTemplate size={14} /> {t('common.templates')}</h2>
      <p className="lead" style={{ marginBottom: 14 }}>{t('miniapp.templatesLead')}</p>
      <div className="template-grid">
        {MINIAPP_TEMPLATES.map((tpl) => (
          <button key={tpl.id} className="template-card" onClick={() => fromTemplate(tpl.id)}>
            <div className="tpl-name">{tpl.name}</div>
            <div className="tpl-desc">{tpl.description}</div>
          </button>
        ))}
      </div>

      <Modal spec={modal} onClose={() => setModal(null)} />
    </div>
  );
}
