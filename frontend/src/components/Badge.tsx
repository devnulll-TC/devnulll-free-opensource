import { useTranslation } from 'react-i18next';

export function StatusBadge({ status }: { status: string }) {
  const { t } = useTranslation();
  const cls = status === 'running' ? 'running' : status === 'error' ? 'error' : '';
  const label = status === 'running' ? t('status.running') : status === 'error' ? t('status.error') : t('status.stopped');
  return <span className={`badge ${cls}`}>{label}</span>;
}

export function TierBadge({ tier }: { tier: string }) {
  if (tier !== 'paid') return null;
  return <span className="badge paid" style={{ marginLeft: 'auto' }}>Paid</span>;
}
