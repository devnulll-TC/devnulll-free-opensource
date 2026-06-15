import { useEffect, useState, useCallback } from 'react';
import { BarChart3, RefreshCw } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api, errMessage } from '../lib/api';
import { useToast } from '../hooks/useToast';
import type { AnalyticsSummary } from '../lib/types';

const EMPTY: AnalyticsSummary = {
  total_users: 0, new_users: 0, active_users: 0, messages: 0,
  commands: 0, callbacks: 0, payments: 0, revenue_xtr: 0,
  top_commands: [], daily: [],
};

// AnalyticsPanel shows usage stats for a locally-run bot over the last 30 days.
export function AnalyticsPanel({ botId }: { botId: string }) {
  const { t } = useTranslation();
  const { flash } = useToast();
  const [data, setData] = useState<AnalyticsSummary | null>(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setData(await api.botAnalytics(botId, 30));
    } catch (e) {
      flash(errMessage(e));
      setData(EMPTY);
    } finally {
      setLoading(false);
    }
  }, [botId, flash]);

  useEffect(() => { load(); }, [load]);

  const d = data ?? EMPTY;
  const totalEvents = d.messages + d.commands + d.callbacks + d.payments;
  const cards = [
    { label: t('analytics.totalUsers'), value: d.total_users },
    { label: t('analytics.activeUsers'), value: d.active_users },
    { label: t('analytics.newUsers'), value: d.new_users },
    { label: t('analytics.messages'), value: d.messages },
    { label: t('analytics.commands'), value: d.commands },
    { label: t('analytics.callbacks'), value: d.callbacks },
    { label: t('analytics.payments'), value: d.payments },
    { label: t('analytics.revenue'), value: d.revenue_xtr },
  ];
  const daily = d.daily ?? [];
  const maxDay = daily.reduce((m, x) => Math.max(m, x.count), 0) || 1;
  const top = d.top_commands ?? [];

  return (
    <div className="main analytics">
      <div className="row" style={{ justifyContent: 'space-between', alignItems: 'flex-start' }}>
        <div>
          <h1 style={{ display: 'flex', alignItems: 'center', gap: 8 }}><BarChart3 size={18} /> {t('analytics.tab')}</h1>
          <p className="lead">{t('analytics.lead')} · {t('analytics.range30')}</p>
        </div>
        <button className="btn btn-ghost" onClick={load} disabled={loading}>
          <RefreshCw size={14} /> {t('analytics.refresh')}
        </button>
      </div>

      <p className="analytics-note">{t('analytics.localNote')}</p>

      {loading && !data ? (
        <div className="empty-state">{t('common.loading')}</div>
      ) : totalEvents === 0 ? (
        <div className="empty-state">{t('analytics.empty')}</div>
      ) : (
        <>
          <div className="stat-grid">
            {cards.map((c) => (
              <div className="stat-card" key={c.label}>
                <div className="stat-value">{c.value}</div>
                <div className="stat-label">{c.label}</div>
              </div>
            ))}
          </div>

          <h2 className="analytics-h2">{t('analytics.activity')}</h2>
          <div className="bar-chart">
            {daily.map((x) => (
              <div className="bar-col" key={x.day} title={`${x.day}: ${x.count}`}>
                <div className="bar" style={{ height: `${Math.max(4, Math.round((x.count / maxDay) * 100))}%` }} />
                <div className="bar-x">{x.day.slice(5)}</div>
              </div>
            ))}
          </div>

          <h2 className="analytics-h2">{t('analytics.topCommands')}</h2>
          {top.length === 0 ? (
            <p className="lead">{t('analytics.noCommands')}</p>
          ) : (
            <ul className="top-list">
              {top.map((c) => (
                <li key={c.name}><span className="top-name">{c.name}</span><span className="top-count">{c.count}</span></li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  );
}
