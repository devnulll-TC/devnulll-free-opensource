import { useState } from 'react';

// useTour tracks whether the first-run interactive tour has been seen (persisted
// in localStorage) and exposes start/close. Closing marks it seen so it won't
// auto-open again; "Take the tour" can re-open it any time.
const KEY = 'devnulll_tour_done';

export function useTour() {
  const [open, setOpen] = useState(false);
  return {
    open,
    seen: () => localStorage.getItem(KEY) === '1',
    start: () => setOpen(true),
    close: () => { localStorage.setItem(KEY, '1'); setOpen(false); },
  };
}
