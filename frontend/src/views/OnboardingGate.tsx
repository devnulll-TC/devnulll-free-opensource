import { Send, Compass } from 'lucide-react';
import { useTranslation } from 'react-i18next';

interface Props {
  authAvailable: boolean;
  onLogin: () => void;
  onExplore: () => void;
}

// OnboardingGate is the soft gate: the wedge front door with an escape hatch so
// curiosity-driven users can still look around and build a local draft.
export function OnboardingGate({ authAvailable, onLogin, onExplore }: Props) {
  const { t } = useTranslation();
  return (
    <div className="shell" style={{ gridTemplateColumns: '1fr' }}>
      <div className="main">
        <div className="empty-state" style={{ gap: 20 }}>
          <div className="wordmark" style={{ fontSize: 30 }}>dev<span>&gt;nulll</span></div>
          <div style={{ maxWidth: 420, color: 'var(--text)', fontSize: 16, fontWeight: 600 }}>
            {t('onboarding.headline')}
          </div>
          <p className="lead" style={{ maxWidth: 420, marginBottom: 4 }}>
            {t('onboarding.subtitle')}
          </p>
          <div className="row">
            <button
              className="btn btn-primary"
              onClick={onLogin}
              disabled={!authAvailable}
              title={authAvailable ? '' : t('common.credsMissing')}
            >
              <Send size={16} /> {t('onboarding.createFirst')}
            </button>
            <button className="btn btn-ghost" onClick={onExplore}>
              <Compass size={16} /> {t('onboarding.explore')}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
