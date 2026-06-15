import { useEffect, useLayoutEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

// A step points at an existing element (by CSS selector) and explains it.
export interface TourStep { selector: string; titleKey: string; bodyKey: string; }

// Tour is a lightweight, dependency-free guided overlay: it spotlights the
// current step's target element and shows a tooltip with Next/Skip. Missing
// targets are skipped automatically.
export function Tour({ steps, onClose }: { steps: TourStep[]; onClose: () => void }) {
  const { t } = useTranslation();
  const [i, setI] = useState(0);
  const [rect, setRect] = useState<DOMRect | null>(null);

  useLayoutEffect(() => {
    let idx = i;
    let el: Element | null = null;
    while (idx < steps.length) {
      el = document.querySelector(steps[idx].selector);
      if (el) break;
      idx++;
    }
    if (idx >= steps.length) { onClose(); return; }
    if (idx !== i) { setI(idx); return; }
    setRect(el!.getBoundingClientRect());
  }, [i, steps]);

  useEffect(() => {
    const reposition = () => {
      const el = document.querySelector(steps[i]?.selector);
      if (el) setRect(el.getBoundingClientRect());
    };
    window.addEventListener('resize', reposition);
    return () => window.removeEventListener('resize', reposition);
  }, [i, steps]);

  if (!rect) return null;
  const step = steps[i];
  const pad = 6;
  const below = rect.bottom + 170 < window.innerHeight;
  const tipLeft = Math.min(Math.max(12, rect.left), window.innerWidth - 332);
  const last = i === steps.length - 1;

  return (
    <div className="tour-overlay">
      <div
        className="tour-spot"
        style={{ top: rect.top - pad, left: rect.left - pad, width: rect.width + pad * 2, height: rect.height + pad * 2 }}
      />
      <div
        className="tour-tip"
        style={below
          ? { top: rect.bottom + 14, left: tipLeft }
          : { bottom: window.innerHeight - rect.top + 14, left: tipLeft }}
      >
        <div className="tour-tip-title">{t(step.titleKey)}</div>
        <div className="tour-tip-body">{t(step.bodyKey)}</div>
        <div className="tour-tip-foot">
          <span className="tour-progress">{i + 1} / {steps.length}</span>
          <span className="spacer" />
          <button className="btn btn-ghost btn-sm" onClick={onClose}>{t('tour.skip')}</button>
          <button className="btn btn-primary btn-sm" onClick={() => (last ? onClose() : setI(i + 1))}>
            {last ? t('tour.done') : t('tour.next')}
          </button>
        </div>
      </div>
    </div>
  );
}
