import { useState, useRef, useEffect } from 'react';
import { X, RotateCcw, Send as SendIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useSandbox, type ChatMsg } from '../../hooks/useSandbox';
import type { Keyboard } from '../../lib/types';

function KeyboardButtons({ kb, onSend }: { kb: Keyboard; onSend: (input: any, echo: string) => void }) {
  const { t } = useTranslation();
  const inline = kb.kind !== 'reply';
  return (
    <div className={`sb-kb ${inline ? 'inline' : 'reply'}`}>
      {kb.rows.map((row, r) => (
        <div className="sb-kb-row" key={r}>
          {row.map((b, c) => {
            const label = b.text || t('sandbox.button');
            const onClick = () => {
              if (inline) {
                if (b.callback != null) onSend({ kind: 'callback', callback: b.callback }, label);
              } else {
                onSend({ kind: 'text', text: b.text }, label);
              }
            };
            const interactive = inline ? b.callback != null : true;
            return (
              <button key={c} className="sb-kb-btn" disabled={!interactive} onClick={onClick} title={b.url || b.web_app || ''}>
                {label}
              </button>
            );
          })}
        </div>
      ))}
    </div>
  );
}

function Bubble({ msg, onSend }: { msg: ChatMsg; onSend: (input: any, echo: string) => void }) {
  const { t } = useTranslation();
  if (msg.from === 'system') return <div className="sb-system">{msg.text}</div>;
  return (
    <div className={`sb-bubble ${msg.from}`}>
      {msg.text && <div className="sb-text">{msg.text}</div>}
      {msg.invoice && (
        <button
          className="sb-kb-btn sb-pay-btn"
          onClick={() => onSend(
            { kind: 'pay', payload: msg.invoice!.payload, amount: msg.invoice!.amount },
            t('sandbox.paidEcho', { amount: msg.invoice!.amount }),
          )}
        >
          {t('sandbox.payButton', { amount: msg.invoice.amount })}
        </button>
      )}
      {msg.keyboard && <KeyboardButtons kb={msg.keyboard} onSend={onSend} />}
    </div>
  );
}

export function SandboxPanel({ botId, onClose }: { botId: string; onClose: () => void }) {
  const { t } = useTranslation();
  const sb = useSandbox(botId);
  const [input, setInput] = useState('');
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => { endRef.current?.scrollIntoView({ behavior: 'smooth' }); }, [sb.messages]);

  const submit = () => {
    const t = input.trim();
    if (!t) return;
    if (t.startsWith('/')) sb.send({ kind: 'command', command: t }, t);
    else sb.send({ kind: 'text', text: t }, t);
    setInput('');
  };

  return (
    <div className="sandbox-panel">
      <div className="prop-head">
        <span className="prop-title">{t('sandbox.title')}</span>
        <div className="row">
          <button className="btn-icon" onClick={sb.reset} title={t('sandbox.resetDialog')}><RotateCcw size={15} /></button>
          <button className="btn-icon" onClick={onClose} title={t('common.close')}><X size={16} /></button>
        </div>
      </div>

      <div className="sb-log">
        {sb.messages.length === 0 && <div className="sb-system">{t('sandbox.hint')}</div>}
        {sb.messages.map((m) => <Bubble key={m.id} msg={m} onSend={sb.send} />)}
        <div ref={endRef} />
      </div>

      <div className="sb-quick">
        <button className="btn btn-ghost btn-sm" onClick={() => sb.send({ kind: 'command', command: '/start' }, '/start')}>/start</button>
      </div>
      <div className="sb-input">
        <input
          type="text"
          value={input}
          placeholder={t('sandbox.inputPlaceholder')}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') submit(); }}
        />
        <button className="btn btn-primary btn-sm" onClick={submit}><SendIcon size={15} /></button>
      </div>
    </div>
  );
}
