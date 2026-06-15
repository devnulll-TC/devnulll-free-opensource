import { useState, useEffect, useCallback } from 'react';
import { api, events, errMessage } from '../lib/api';
import { useToast } from './useToast';

export type AuthPhase = 'form' | 'code' | 'working';

// useAuth owns the Telegram-login / auto-BotFather wedge: capability flags, the
// blocking code-prompt bridge (Wails events), and the create flow. It's the
// single subscriber to the auth:* events. onCreated fires once a bot is minted.
export function useAuth(onCreated?: (botID: string) => void) {
  const { flash } = useToast();
  const [authAvailable, setAuthAvailable] = useState(false);
  const [loggedIn, setLoggedIn] = useState(false);
  const [phase, setPhase] = useState<AuthPhase>('form');
  const [codeChannel, setCodeChannel] = useState(''); // how Telegram delivered the code: app | sms | call | email

  useEffect(() => {
    api.authAvailable().then(setAuthAvailable).catch(() => setAuthAvailable(false));
    api.loggedIn().then(setLoggedIn).catch(() => setLoggedIn(false));
  }, []);

  useEffect(() => {
    const offNeed = events.on('auth:need-code', (channel: string) => { setCodeChannel(channel || ''); setPhase('code'); });
    const offDone = events.on('auth:done', (botID: string) => {
      setPhase('form');
      setLoggedIn(true);
      onCreated?.(botID);
    });
    const offErr = events.on('auth:error', (msg: string) => {
      flash(errMessage(msg));
      setPhase('form');
    });
    return () => { offNeed(); offDone(); offErr(); };
  }, [onCreated, flash]);

  const start = useCallback(
    async (projectID: string, phone: string, password: string, name: string, username: string) => {
      setPhase('working');
      try {
        await api.startCreateBot(projectID, phone, password, name, username);
      } catch (e) {
        flash(errMessage(e));
        setPhase('form');
      }
    },
    [flash],
  );

  const submitCode = useCallback(async (code: string) => {
    setPhase('working');
    try {
      await api.submitLoginCode(code);
    } catch (e) {
      flash(errMessage(e));
    }
  }, [flash]);

  // connect attaches a fresh @BotFather bot to an EXISTING draft (same flow/events
  // as start, but the token lands on botID instead of a new record).
  const connect = useCallback(
    async (botID: string, phone: string, password: string, name: string, username: string) => {
      setPhase('working');
      try {
        await api.connectBot(botID, phone, password, name, username);
      } catch (e) {
        flash(errMessage(e));
        setPhase('form');
      }
    },
    [flash],
  );

  const resetPhase = useCallback(() => setPhase('form'), []);

  // logout drops the local MTProto session (re-login needed to create more bots).
  const logout = useCallback(async () => {
    try {
      await api.logout();
      setLoggedIn(false);
    } catch (e) {
      flash(errMessage(e));
    }
  }, [flash]);

  return { authAvailable, loggedIn, phase, codeChannel, start, connect, submitCode, resetPhase, logout };
}
