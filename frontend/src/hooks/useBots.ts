import { useState, useEffect, useCallback, useRef } from 'react';
import { api, errMessage } from '../lib/api';
import type { BotMeta } from '../lib/types';
import { useToast } from './useToast';

// useBots owns the flat bot list + selection + CRUD. Projects still exist in
// the backend (the Paid control-plane is organized around them), but the UI no
// longer exposes them: bots from every project are listed together, and new
// bots land in an implicit default project created on first use.
export function useBots() {
  const { flash } = useToast();
  const [bots, setBots] = useState<BotMeta[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const defaultProject = useRef<string | null>(null);

  const reload = useCallback(async () => {
    try {
      const projects = await api.listProjects();
      if (!defaultProject.current && projects.length > 0) defaultProject.current = projects[0].id;
      const lists = await Promise.all(projects.map((p) => api.listBots(p.id)));
      setBots(lists.flat());
    } catch (e) {
      flash(errMessage(e));
    }
  }, [flash]);

  useEffect(() => { reload(); }, [reload]);

  // ensureProject returns the implicit project for new bots, creating it on
  // demand (named once, invisible to the user from then on).
  const ensureProject = useCallback(async (defaultName: string): Promise<string | null> => {
    if (defaultProject.current) return defaultProject.current;
    try {
      const existing = await api.listProjects();
      if (existing.length > 0) {
        defaultProject.current = existing[0].id;
        return existing[0].id;
      }
      const p = await api.createProject(defaultName);
      defaultProject.current = p.id;
      return p.id;
    } catch (e) {
      flash(errMessage(e));
      return null;
    }
  }, [flash]);

  const create = useCallback(async (title: string, defaultProjectName: string): Promise<string | null> => {
    const pid = await ensureProject(defaultProjectName);
    if (!pid) return null;
    try {
      const b = await api.createBot(pid, title);
      setBots((prev) => prev.concat({ id: b.id, project_id: pid, title: b.title, username: '', status: 'stopped' }));
      return b.id;
    } catch (e) {
      flash(errMessage(e));
      return null;
    }
  }, [ensureProject, flash]);

  // remove drops the bot optimistically and restores the list if the call fails.
  const remove = useCallback(async (id: string) => {
    const prev = bots;
    setBots((b) => b.filter((x) => x.id !== id));
    try {
      await api.deleteBot(id);
    } catch (e) {
      flash(errMessage(e));
      setBots(prev);
    }
  }, [bots, flash]);

  return { bots, activeId, setActiveId, reload, create, remove, ensureProject };
}
