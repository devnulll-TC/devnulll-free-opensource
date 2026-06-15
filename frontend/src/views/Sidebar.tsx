import { Plus, Trash2, Bot as BotIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { BotMeta } from '../lib/types';

interface Props {
  bots: BotMeta[];
  activeBotId: string | null;
  onNewBot: () => void;
  onSelectBot: (id: string) => void;
  onDeleteBot: (b: BotMeta) => void;
}

// Sidebar is a flat bot list. Projects exist only in the backend; the user
// just sees their bots.
export function Sidebar(p: Props) {
  const { t } = useTranslation();
  return (
    <div className="sidebar">
      <div className="section">
        <div className="section-head">
          <h2>{t('sidebar.bots')}</h2>
          <button className="btn-icon" title={t('sidebar.newBot')} onClick={p.onNewBot}>
            <Plus size={16} />
          </button>
        </div>
        {p.bots.length === 0 && <div className="empty">{t('sidebar.noBots')}</div>}
        {p.bots.map((b) => (
          <div
            key={b.id}
            className={`list-item ${b.id === p.activeBotId ? 'active' : ''}`}
            onClick={() => p.onSelectBot(b.id)}
          >
            <BotIcon size={15} />
            <span className="grow">{b.title || t('sidebar.untitled')}</span>
            <button
              className="btn-icon danger row-action"
              title={t('common.delete')}
              onClick={(e) => { e.stopPropagation(); p.onDeleteBot(b); }}
            >
              <Trash2 size={14} />
            </button>
          </div>
        ))}
      </div>
    </div>
  );
}
