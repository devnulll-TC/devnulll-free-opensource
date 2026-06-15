import { useState } from 'react';
import { Send, LayoutTemplate, Workflow, Smartphone, Settings, BarChart3 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { BotMeta, Block } from '../lib/types';
import { GraphEditor } from './editor/GraphEditor';
import { MiniAppPanel } from './miniapp/MiniAppPanel';
import { BotSettingsPanel } from './BotSettingsPanel';
import { AnalyticsPanel } from './AnalyticsPanel';
import { TEMPLATES } from '../lib/templates';

interface Props {
  bots: BotMeta[];
  activeBot: BotMeta | null;
  catalog: Block[];
  authAvailable: boolean;
  onCreateViaTelegram: () => void;
  onCreateFromTemplate: (config: unknown) => void;
  onConnectBot: (botId: string) => void;
}

export function MainPanel(p: Props) {
  const { t } = useTranslation();

  if (!p.activeBot) {
    return (
      <div className="main">
        <h1>{t('main.heading')}</h1>
        <p className="lead">{t('main.lead')}</p>
        <div className="row" style={{ marginBottom: 24 }}>
          <button
            className="btn btn-primary"
            onClick={p.onCreateViaTelegram}
            disabled={!p.authAvailable}
            title={p.authAvailable ? '' : t('common.credsMissing')}
          >
            <Send size={15} /> {t('main.createViaTelegram')}
          </button>
        </div>

        <h2 style={{ display: 'flex', alignItems: 'center', gap: 8 }}><LayoutTemplate size={14} /> {t('common.templates')}</h2>
        <p className="lead" style={{ marginBottom: 14 }}>{t('main.templatesLead')}</p>
        <div className="template-grid">
          {TEMPLATES.map((tpl) => (
            <button key={tpl.id} className="template-card" onClick={() => p.onCreateFromTemplate(tpl.config)}>
              <div className="tpl-name">{tpl.name}</div>
              <div className="tpl-desc">{tpl.description}</div>
            </button>
          ))}
        </div>
      </div>
    );
  }

  return <BotWorkspace key={p.activeBot.id} botId={p.activeBot.id} catalog={p.catalog} onConnectBot={p.onConnectBot} />;
}

// BotWorkspace switches a bot between its flow graph and its Mini App designer.
function BotWorkspace({ botId, catalog, onConnectBot }: { botId: string; catalog: Block[]; onConnectBot: (botId: string) => void }) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<'flow' | 'miniapp' | 'settings' | 'analytics'>('flow');
  return (
    <div className="workspace">
      <div className="workspace-tabs">
        <button className={`ws-tab ${tab === 'flow' ? 'active' : ''}`} onClick={() => setTab('flow')}>
          <Workflow size={15} /> {t('main.tabFlow')}
        </button>
        <button className={`ws-tab ${tab === 'miniapp' ? 'active' : ''}`} onClick={() => setTab('miniapp')}>
          <Smartphone size={15} /> Mini App
        </button>
        <button className={`ws-tab ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')}>
          <Settings size={15} /> {t('settings.tab')}
        </button>
        <button className={`ws-tab ${tab === 'analytics' ? 'active' : ''}`} onClick={() => setTab('analytics')}>
          <BarChart3 size={15} /> {t('analytics.tab')}
        </button>
      </div>
      <div className="workspace-body">
        {tab === 'flow' && <GraphEditor botId={botId} catalog={catalog} onConnectBot={onConnectBot} />}
        {tab === 'miniapp' && <MiniAppPanel botId={botId} />}
        {tab === 'settings' && <BotSettingsPanel botId={botId} onConnectBot={onConnectBot} />}
        {tab === 'analytics' && <AnalyticsPanel botId={botId} />}
      </div>
    </div>
  );
}
