import { useState, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { api, errMessage } from './lib/api';
import { ToastProvider, useToast } from './hooks/useToast';
import { useBots } from './hooks/useBots';
import { useCatalog } from './hooks/useCatalog';
import { useAuth } from './hooks/useAuth';
import { Titlebar } from './components/Titlebar';
import { ErrorBoundary } from './components/ErrorBoundary';
import { Modal, type ModalSpec } from './components/Modal';
import { Sidebar } from './views/Sidebar';
import { MainPanel } from './views/MainPanel';
import { OnboardingGate } from './views/OnboardingGate';
import { LoginModal } from './views/LoginModal';
import type { BotMeta } from './lib/types';

// App only wires the ToastProvider; AppInner composes the hooks (which need the
// toast context) and decides between the onboarding gate and the main shell.
export default function App() {
  return (
    <ToastProvider>
      <ErrorBoundary>
        <AppInner />
      </ErrorBoundary>
    </ToastProvider>
  );
}

function AppInner() {
  const { t } = useTranslation();
  const { flash } = useToast();
  const bots = useBots();
  const { catalog } = useCatalog();

  const [modal, setModal] = useState<ModalSpec | null>(null);
  const [loginOpen, setLoginOpen] = useState(false);
  const [wedgeProjectId, setWedgeProjectId] = useState<string | null>(null);
  const [connectBotId, setConnectBotId] = useState<string | null>(null); // set => login modal connects this draft instead of minting a new bot
  const [explored, setExplored] = useState(() => localStorage.getItem('explore') === '1');

  const { reload: reloadBots, setActiveId: setActiveBot, ensureProject } = bots;
  const onCreated = useCallback(async (botID: string) => {
    await reloadBots();
    setActiveBot(botID);
    setLoginOpen(false);
    setConnectBotId(null);
    flash(t('toast.botCreated'));
  }, [reloadBots, setActiveBot, flash, t]);
  const auth = useAuth(onCreated);

  // --- wedge entry: ensure the implicit project exists, then open the login modal ---
  const openWedge = useCallback(async () => {
    const id = await ensureProject(t('project.defaultName'));
    if (!id) return;
    setConnectBotId(null);
    setWedgeProjectId(id);
    setLoginOpen(true);
  }, [ensureProject, t]);

  // --- connect entry: attach a Telegram bot (token) to an existing draft ---
  const openConnect = useCallback((botId: string) => {
    setConnectBotId(botId);
    setLoginOpen(true);
  }, []);

  const explore = () => {
    localStorage.setItem('explore', '1');
    setExplored(true);
  };

  // disconnectTelegram drops the local MTProto session (confirm first) — user control = trust.
  const disconnectTelegram = () =>
    setModal({
      title: t('titlebar.disconnectConfirm'), confirmText: t('titlebar.disconnect'), danger: true,
      onConfirm: async () => { await auth.logout(); flash(t('toast.tgDisconnected')); },
    });

  // --- bot actions ---
  const newBot = () =>
    setModal({
      title: t('bot.newTitle'), label: t('common.name'), placeholder: t('bot.newPlaceholder'), confirmText: t('common.create'),
      onConfirm: async (title) => { const id = await bots.create(title, t('project.defaultName')); if (id) setActiveBot(id); },
    });
  const deleteBot = (b: BotMeta) =>
    setModal({
      title: t('bot.deleteConfirm', { name: b.title }), confirmText: t('common.delete'), danger: true,
      onConfirm: async () => { await bots.remove(b.id); if (bots.activeId === b.id) setActiveBot(null); },
    });

  const createFromTemplate = async (config: unknown) => {
    const pid = await ensureProject(t('project.defaultName'));
    if (!pid) return;
    try {
      const b = await api.importBot(pid, JSON.stringify(config));
      await reloadBots();
      setActiveBot(b.id);
      flash(t('toast.botFromTemplate'));
    } catch (e) { flash(errMessage(e)); }
  };

  const activeBot = bots.bots.find((b) => b.id === bots.activeId) ?? null;
  const showGate = !auth.loggedIn && !explored;

  return (
    <div className="app">
      <Titlebar
        authAvailable={auth.authAvailable}
        loggedIn={auth.loggedIn}
        onLogin={openWedge}
        onLogout={disconnectTelegram}
      />

      {showGate ? (
        <OnboardingGate
          authAvailable={auth.authAvailable}
          onLogin={openWedge}
          onExplore={explore}
        />
      ) : (
        <div className="shell">
          <Sidebar
            bots={bots.bots}
            activeBotId={bots.activeId}
            onNewBot={newBot}
            onSelectBot={setActiveBot}
            onDeleteBot={deleteBot}
          />
          <MainPanel
            bots={bots.bots}
            activeBot={activeBot}
            catalog={catalog}
            authAvailable={auth.authAvailable}
            onCreateViaTelegram={openWedge}
            onCreateFromTemplate={createFromTemplate}
            onConnectBot={openConnect}
          />
        </div>
      )}

      <Modal spec={modal} onClose={() => setModal(null)} />
      {loginOpen && (
        <LoginModal
          phase={auth.phase}
          loggedIn={auth.loggedIn}
          connect={!!connectBotId}
          codeChannel={auth.codeChannel}
          onStart={(phone, password, name, username) =>
            connectBotId
              ? auth.connect(connectBotId, phone, password, name, username)
              : wedgeProjectId && auth.start(wedgeProjectId, phone, password, name, username)}
          onSubmitCode={auth.submitCode}
          onClose={() => { setLoginOpen(false); setConnectBotId(null); auth.resetPhase(); }}
        />
      )}
    </div>
  );
}
