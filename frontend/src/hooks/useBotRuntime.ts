import { useState, useEffect, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { api, errMessage } from '../lib/api';
import { useToast } from './useToast';

// useBotRuntime drives the live run/stop lifecycle for one bot and polls its
// status (running | stopped | error) while the editor is open. The backend
// (runtime.Manager) supervises the actual Poll loop; this hook is just the UI seam.
export function useBotRuntime(botId: string) {
  const { t } = useTranslation();
  const { flash } = useToast();
  const [status, setStatus] = useState<string>('stopped');
  const [hasToken, setHasToken] = useState(false);
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async () => {
    try {
      const [st, tok] = await Promise.all([api.botStatus(botId), api.botHasToken(botId)]);
      setStatus(st);
      setHasToken(tok);
    } catch {
      /* transient — keep last known state */
    }
  }, [botId]);

  useEffect(() => {
    refresh();
    const id = window.setInterval(refresh, 3000);
    return () => window.clearInterval(id);
  }, [refresh]);

  const run = useCallback(async () => {
    setBusy(true);
    try {
      await api.runBot(botId);
      setStatus('running'); // optimistic — the poller confirms (or corrects to "error")
      flash(t('toast.botStarted'));
    } catch (e) {
      flash(errMessage(e));
    } finally {
      setBusy(false);
    }
  }, [botId, flash, t]);

  const stop = useCallback(async () => {
    setBusy(true);
    try {
      await api.stopBot(botId);
      setStatus('stopped'); // optimistic — the poller confirms
      flash(t('toast.botStopped'));
    } catch (e) {
      flash(errMessage(e));
    } finally {
      setBusy(false);
    }
  }, [botId, flash, t]);

  return { status, hasToken, busy, run, stop, refresh };
}
