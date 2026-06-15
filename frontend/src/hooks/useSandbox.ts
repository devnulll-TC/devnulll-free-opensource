import { useState, useEffect, useCallback, useRef } from 'react';
import { api, errMessage } from '../lib/api';
import type { Effect, Keyboard, SandboxInput } from '../lib/types';
import { useToast } from './useToast';
import i18n from '../lib/i18n';

export interface ChatMsg {
  id: number;
  from: 'user' | 'bot' | 'system';
  text: string;
  keyboard?: Keyboard;
  invoice?: { title: string; amount: number; payload: string };
}

// effectToMsgs renders engine effects as chat bubbles (offline Telegram emulator).
function effectToMsgs(effs: Effect[], nextId: () => number): ChatMsg[] {
  const out: ChatMsg[] = [];
  for (const e of effs) {
    switch (e.Kind) {
      case 'send_message':
        out.push({ id: nextId(), from: 'bot', text: e.Text ?? '', keyboard: e.Keyboard ?? undefined });
        break;
      case 'answer_callback':
        if (e.Text) out.push({ id: nextId(), from: 'system', text: `${e.Alert ? i18n.t('sandbox.alert') : i18n.t('sandbox.toast')}: ${e.Text}` });
        break;
      case 'send_album': out.push({ id: nextId(), from: 'bot', text: i18n.t('sandbox.album') }); break;
      case 'send_media': out.push({ id: nextId(), from: 'bot', text: e.Text ? i18n.t('sandbox.mediaWith', { text: e.Text }) : i18n.t('sandbox.media') }); break;
      case 'send_dice': out.push({ id: nextId(), from: 'bot', text: i18n.t('sandbox.dice') }); break;
      case 'send_poll': out.push({ id: nextId(), from: 'bot', text: i18n.t('sandbox.poll') }); break;
      case 'send_location': out.push({ id: nextId(), from: 'bot', text: i18n.t('sandbox.location') }); break;
      case 'send_contact': out.push({ id: nextId(), from: 'bot', text: i18n.t('sandbox.contact') }); break;
      case 'send_invoice':
        out.push({
          id: nextId(), from: 'bot',
          text: e.Invoice ? `${e.Invoice.title}${e.Invoice.description ? ' — ' + e.Invoice.description : ''}` : i18n.t('sandbox.invoice'),
          invoice: e.Invoice ? { title: e.Invoice.title, amount: e.Invoice.amount_xtr, payload: e.Invoice.payload ?? '' } : undefined,
        });
        break;
      case 'chat_action': break; // transient typing indicator — skip
      default: out.push({ id: nextId(), from: 'system', text: `[${e.Kind}]` });
    }
  }
  return out;
}

// useSandbox runs an offline test session against the bot's saved graph.
export function useSandbox(botId: string) {
  const { flash } = useToast();
  const [sid, setSid] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatMsg[]>([]);
  const counter = useRef(0);
  const nextId = () => ++counter.current;

  const start = useCallback(async () => {
    try {
      const id = await api.sandboxStart(botId);
      setSid(id);
      setMessages([]);
    } catch (e) {
      flash(errMessage(e));
    }
  }, [botId, flash]);

  useEffect(() => {
    start();
    return () => { setSid((cur) => { if (cur) api.sandboxStop(cur); return null; }); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [botId]);

  const send = useCallback(async (input: SandboxInput, echo: string) => {
    if (!sid) return;
    setMessages((m) => [...m, { id: nextId(), from: 'user', text: echo }]);
    try {
      const effs = await api.sandboxSend(sid, input);
      const msgs = effectToMsgs(effs, nextId);
      setMessages((m) => [...m, ...msgs]);
    } catch (e) {
      flash(errMessage(e));
    }
  }, [sid, flash]);

  const reset = useCallback(async () => {
    if (!sid) return;
    try {
      await api.sandboxReset(sid);
      setMessages([]);
    } catch (e) {
      flash(errMessage(e));
    }
  }, [sid, flash]);

  return { messages, send, reset, ready: !!sid };
}
