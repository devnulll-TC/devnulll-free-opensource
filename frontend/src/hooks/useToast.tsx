import { createContext, useContext, useState, useCallback, useRef, type ReactNode } from 'react';

interface ToastCtx {
  message: string;
  flash: (msg: string) => void;
}

const Ctx = createContext<ToastCtx>({ message: '', flash: () => {} });

// ToastProvider exposes flash() app-wide (deep trees in M2 need it without
// prop-drilling) and renders the single transient toast.
export function ToastProvider({ children }: { children: ReactNode }) {
  const [message, setMessage] = useState('');
  const timer = useRef<number>();

  const flash = useCallback((msg: string) => {
    setMessage(msg);
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setMessage(''), 2600);
  }, []);

  return (
    <Ctx.Provider value={{ message, flash }}>
      {children}
      {message && <div className="toast">{message}</div>}
    </Ctx.Provider>
  );
}

export const useToast = () => useContext(Ctx);
