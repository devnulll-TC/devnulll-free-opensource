import { useState, useEffect, useCallback, useRef } from 'react';
import { api, errMessage } from '../lib/api';
import type { MiniAppMeta, MiniApp, MiniComponentType, MiniDesign } from '../lib/types';
import { newComponent } from '../lib/miniapp';
import { useToast } from './useToast';

// useMiniApp owns a bot's mini-app list + the currently edited mini app and its
// component stack. The edited design is a local copy; edits autosave shortly
// after the last change (mirroring the graph editor).
export function useMiniApp(botId: string) {
  const { flash } = useToast();
  const [apps, setApps] = useState<MiniAppMeta[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [app, setApp] = useState<MiniApp | null>(null);
  const [dirty, setDirty] = useState(false);
  const [saveState, setSaveState] = useState<'saved' | 'saving' | 'error'>('saved');
  const loadedFor = useRef<string | null>(null);
  const errFlashed = useRef(false);

  const reload = useCallback(async () => {
    try { setApps(await api.listMiniApps(botId)); }
    catch (e) { flash(errMessage(e)); }
  }, [botId, flash]);

  useEffect(() => { reload(); }, [reload]);

  // Load the active mini app's design when selection changes.
  useEffect(() => {
    if (!activeId) { setApp(null); loadedFor.current = null; return; }
    if (loadedFor.current === activeId) return;
    (async () => {
      try {
        const m = await api.getMiniApp(activeId);
        setApp(m);
        setDirty(false);
        loadedFor.current = activeId;
      } catch (e) { flash(errMessage(e)); }
    })();
  }, [activeId, flash]);

  const create = useCallback(async (name: string, design?: MiniDesign): Promise<string | null> => {
    try {
      const m = await api.createMiniApp(botId, name, design ?? { components: [] });
      await reload();
      return m.id;
    } catch (e) { flash(errMessage(e)); return null; }
  }, [botId, reload, flash]);

  const rename = useCallback(async (id: string, name: string) => {
    try {
      const m = await api.getMiniApp(id);
      await api.saveMiniApp(id, name, m.design);
      await reload();
      if (app && app.id === id) setApp({ ...app, name });
    } catch (e) { flash(errMessage(e)); }
  }, [reload, flash, app]);

  const remove = useCallback(async (id: string) => {
    try {
      await api.deleteMiniApp(id);
      if (activeId === id) { setActiveId(null); loadedFor.current = null; }
      await reload();
    } catch (e) { flash(errMessage(e)); }
  }, [activeId, reload, flash]);

  const save = useCallback(async (): Promise<boolean> => {
    if (!app) return false;
    setSaveState('saving');
    try {
      await api.saveMiniApp(app.id, app.name, app.design);
      setDirty(false);
      setSaveState('saved');
      errFlashed.current = false;
      return true;
    } catch (e) {
      setSaveState('error');
      flash(errMessage(e));
      errFlashed.current = true;
      return false;
    }
  }, [app, flash]);

  // Autosave: persist the design shortly after the last edit (same quiet model
  // as the graph editor).
  useEffect(() => {
    if (!dirty || !app) return;
    const id = window.setTimeout(async () => {
      setSaveState('saving');
      try {
        await api.saveMiniApp(app.id, app.name, app.design);
        setDirty(false);
        setSaveState('saved');
        errFlashed.current = false;
      } catch (e) {
        setSaveState('error');
        if (!errFlashed.current) {
          flash(errMessage(e));
          errFlashed.current = true;
        }
      }
    }, 900);
    return () => window.clearTimeout(id);
  }, [dirty, app, flash]);

  // --- component-stack mutations (operate on the local design copy) ---

  const mutate = useCallback((fn: (d: MiniDesign) => MiniDesign) => {
    setApp((prev) => prev ? { ...prev, design: fn(prev.design) } : prev);
    setDirty(true);
  }, []);

  const addComponent = useCallback((type: MiniComponentType, at?: number): string => {
    const c = newComponent(type);
    mutate((d) => {
      const comps = [...d.components];
      comps.splice(at ?? comps.length, 0, c);
      return { ...d, components: comps };
    });
    return c.id;
  }, [mutate]);

  const updateComponent = useCallback((id: string, props: Record<string, any>) => {
    mutate((d) => ({ ...d, components: d.components.map((c) => c.id === id ? { ...c, props } : c) }));
  }, [mutate]);

  const removeComponent = useCallback((id: string) => {
    mutate((d) => ({ ...d, components: d.components.filter((c) => c.id !== id) }));
  }, [mutate]);

  const moveComponent = useCallback((id: string, dir: -1 | 1) => {
    mutate((d) => {
      const comps = [...d.components];
      const i = comps.findIndex((c) => c.id === id);
      const j = i + dir;
      if (i < 0 || j < 0 || j >= comps.length) return d;
      [comps[i], comps[j]] = [comps[j], comps[i]];
      return { ...d, components: comps };
    });
  }, [mutate]);

  return {
    apps, activeId, setActiveId, app, dirty, saveState,
    reload, create, rename, remove, save,
    addComponent, updateComponent, removeComponent, moveComponent,
  };
}
