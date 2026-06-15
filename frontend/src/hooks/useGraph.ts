import { useEffect, useState, useCallback, useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import {
  useNodesState, useEdgesState, MarkerType,
  type Node as RFNode, type Edge as RFEdge,
  type NodeChange, type EdgeChange, type Connection,
} from 'reactflow';
import dagre from '@dagrejs/dagre';
import { api, errMessage } from '../lib/api';
import type { Bot, Block, GraphNode } from '../lib/types';
import { useToast } from './useToast';

const NODE_W = 220;
const NODE_H = 90;

// mkEdge builds an edge with a direction arrow and an outcome label (hidden for
// the implicit "default" path) so the flow reads clearly on the canvas.
function mkEdge(source: string, sourceHandle: string, target: string): RFEdge {
  return {
    id: `${source}:${sourceHandle}->${target}`,
    source,
    sourceHandle,
    target,
    label: sourceHandle && sourceHandle !== 'default' ? sourceHandle : undefined,
    markerEnd: { type: MarkerType.ArrowClosed, width: 18, height: 18 },
  };
}

// layout assigns positions with dagre (top-down) for graphs that carry no
// saved coordinates (e.g. the seeded starter bot, where all positions are 0).
function layout(nodes: RFNode[], edges: RFEdge[]): RFNode[] {
  const g = new dagre.graphlib.Graph();
  g.setGraph({ rankdir: 'TB', nodesep: 50, ranksep: 70 });
  g.setDefaultEdgeLabel(() => ({}));
  nodes.forEach((n) => g.setNode(n.id, { width: NODE_W, height: NODE_H }));
  edges.forEach((e) => g.setEdge(e.source, e.target));
  dagre.layout(g);
  return nodes.map((n) => {
    const p = g.node(n.id);
    return { ...n, position: { x: p.x - NODE_W / 2, y: p.y - NODE_H / 2 } };
  });
}

interface Meta {
  id: string;
  title: string;
  start_node: string;
  settings?: Bot['settings'];
  token_ref?: string; // set when a bot has an attached token (wedge-created) — gates live Run
}

// useGraph is the canvas store: it loads the bot graph, holds React Flow
// nodes/edges, tracks dirty state and serializes back to an engine.Bot on save.
export function useGraph(botId: string, catalog: Block[]) {
  const { t } = useTranslation();
  const { flash } = useToast();

  const blockByType = useMemo(() => {
    const m = new Map<string, Block>();
    catalog.forEach((b) => m.set(b.type, b));
    return m;
  }, [catalog]);

  const [rfNodes, setRfNodes, onNodesChange] = useNodesState([]);
  const [rfEdges, setRfEdges, onEdgesChange] = useEdgesState([]);
  const [meta, setMeta] = useState<Meta | null>(null);
  const [dirty, setDirty] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saveState, setSaveState] = useState<'saved' | 'saving' | 'error'>('saved');
  const errFlashed = useRef(false); // flash a save error once per bad streak, not per keystroke

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const bot = await api.loadGraph(botId);
      setMeta({ id: bot.id, title: bot.title, start_node: bot.start_node, settings: bot.settings, token_ref: bot.token_ref });

      const list = Object.values(bot.nodes ?? {});
      const nodes: RFNode[] = list.map((n) => ({
        id: n.id,
        type: 'flow',
        position: n.position ?? { x: 0, y: 0 },
        data: {
          nodeType: n.type,
          fields: n.data ?? {},
          block: blockByType.get(n.type),
          isStart: n.id === bot.start_node,
        },
      }));
      const edges: RFEdge[] = [];
      list.forEach((n) => {
        Object.entries(n.next ?? {}).forEach(([outcome, target]) => {
          if (target) edges.push(mkEdge(n.id, outcome, target));
        });
      });

      const allZero = nodes.length > 1 && nodes.every((n) => n.position.x === 0 && n.position.y === 0);
      setRfNodes(allZero ? layout(nodes, edges) : nodes);
      setRfEdges(edges);
      setDirty(false);
    } catch (e) {
      flash(errMessage(e));
    } finally {
      setLoading(false);
    }
  }, [botId, blockByType, setRfNodes, setRfEdges, flash]);

  useEffect(() => { load(); }, [load]);

  const onNodes = useCallback((c: NodeChange[]) => { onNodesChange(c); setDirty(true); }, [onNodesChange]);
  const onEdges = useCallback((c: EdgeChange[]) => { onEdgesChange(c); setDirty(true); }, [onEdgesChange]);

  // addNode drops a fresh node of the given type at a canvas position.
  const addNode = useCallback((type: string, position: { x: number; y: number }) => {
    const id = `n_${Math.random().toString(36).slice(2, 8)}`;
    setRfNodes((nds) => nds.concat({
      id,
      type: 'flow',
      position,
      data: { nodeType: type, fields: {}, block: blockByType.get(type), isStart: false },
    }));
    setDirty(true);
  }, [blockByType, setRfNodes]);

  // setStartNode marks a trigger as the graph entry point.
  const setStartNode = useCallback((id: string) => {
    setMeta((m) => (m ? { ...m, start_node: id } : m));
    setRfNodes((nds) => nds.map((n) => ({ ...n, data: { ...n.data, isStart: n.id === id } })));
    setDirty(true);
  }, [setRfNodes]);

  // updateNodeFields replaces the engine data of one node (property editor).
  const updateNodeFields = useCallback((id: string, fields: Record<string, any>) => {
    setRfNodes((nds) => nds.map((n) => (n.id === id ? { ...n, data: { ...n.data, fields } } : n)));
    setDirty(true);
  }, [setRfNodes]);

  // onConnect wires an outcome handle to a target; one target per (source,handle).
  const onConnect = useCallback((conn: Connection) => {
    if (!conn.source || !conn.target) return;
    const handle = conn.sourceHandle ?? 'default';
    setRfEdges((eds) => {
      const filtered = eds.filter((e) => !(e.source === conn.source && e.sourceHandle === handle));
      return [...filtered, mkEdge(conn.source!, handle, conn.target!)];
    });
    setDirty(true);
  }, [setRfEdges]);

  // connectNodes links two nodes via the source's first outcome — used by the
  // "connect selected" action so the user need not drag a wire.
  const connectNodes = useCallback((source: string, target: string) => {
    if (source === target) return;
    const tn = rfNodes.find((n) => n.id === target);
    if (tn?.data.block?.is_trigger) { flash(t('toast.noEdgeToTrigger')); return; }
    const sn = rfNodes.find((n) => n.id === source);
    const outcomes: string[] = sn?.data.block?.outcomes?.length ? sn.data.block.outcomes : ['default'];
    onConnect({ source, target, sourceHandle: outcomes[0], targetHandle: null });
  }, [rfNodes, onConnect, flash, t]);

  // addNextNode creates a block and wires it after `sourceId` via the first free
  // outcome — the engine behind the "what can come next" suggestions. Returns the
  // new node id so the caller can select it.
  const addNextNode = useCallback((sourceId: string, type: string): string => {
    const sn = rfNodes.find((n) => n.id === sourceId);
    const outcomes: string[] = sn?.data.block?.outcomes?.length ? sn.data.block.outcomes : ['default'];
    const used = new Set(rfEdges.filter((e) => e.source === sourceId).map((e) => e.sourceHandle));
    const outcome = outcomes.find((o) => !used.has(o)) ?? outcomes[0];
    const id = `n_${Math.random().toString(36).slice(2, 8)}`;
    const pos = sn ? { x: sn.position.x, y: sn.position.y + 140 } : { x: 0, y: 0 };
    setRfNodes((nds) => nds.concat({
      id, type: 'flow', position: pos,
      data: { nodeType: type, fields: {}, block: blockByType.get(type), isStart: false },
    }));
    setRfEdges((eds) => {
      const filtered = eds.filter((e) => !(e.source === sourceId && e.sourceHandle === outcome));
      return [...filtered, mkEdge(sourceId, outcome, id)];
    });
    setDirty(true);
    return id;
  }, [rfNodes, rfEdges, blockByType, setRfNodes, setRfEdges]);

  const duplicateNode = useCallback((id: string) => {
    setRfNodes((nds) => {
      const n = nds.find((x) => x.id === id);
      if (!n) return nds;
      const nid = `n_${Math.random().toString(36).slice(2, 8)}`;
      return nds.concat({
        ...n, id: nid, selected: false,
        position: { x: n.position.x + 40, y: n.position.y + 40 },
        data: { ...n.data, fields: JSON.parse(JSON.stringify(n.data.fields ?? {})), isStart: false },
      });
    });
    setDirty(true);
  }, [setRfNodes]);

  const removeNode = useCallback((id: string) => {
    setRfNodes((nds) => nds.filter((n) => n.id !== id));
    setRfEdges((eds) => eds.filter((e) => e.source !== id && e.target !== id));
    setDirty(true);
  }, [setRfNodes, setRfEdges]);

  const removeEdge = useCallback((id: string) => {
    setRfEdges((eds) => eds.filter((e) => e.id !== id));
    setDirty(true);
  }, [setRfEdges]);

  // selection helpers (not graph mutations -> no dirty).
  const selectAllNodes = useCallback(() => {
    setRfNodes((nds) => nds.map((n) => ({ ...n, selected: true })));
  }, [setRfNodes]);
  const selectNone = useCallback(() => {
    setRfNodes((nds) => nds.map((n) => ({ ...n, selected: false })));
  }, [setRfNodes]);

  const toBot = useCallback((): Bot => {
    const nodes: Record<string, GraphNode> = {};
    rfNodes.forEach((n) => {
      nodes[n.id] = {
        id: n.id,
        type: n.data.nodeType,
        data: n.data.fields ?? {},
        next: {},
        position: { x: Math.round(n.position.x), y: Math.round(n.position.y) },
      };
    });
    rfEdges.forEach((e) => {
      const src = nodes[e.source];
      if (src && e.sourceHandle) src.next[e.sourceHandle] = e.target;
    });
    return { id: meta!.id, title: meta!.title, start_node: meta!.start_node, settings: meta?.settings, nodes };
  }, [rfNodes, rfEdges, meta]);

  // save flushes the graph immediately (used before run/test/deploy/export).
  // Editing is covered by the autosave below, so success is silent.
  const save = useCallback(async (): Promise<boolean> => {
    if (!meta) return false;
    setSaveState('saving');
    try {
      await api.saveGraph(toBot());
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
  }, [meta, toBot, flash]);

  // Autosave: persist shortly after the last edit. A validation failure shows
  // as a quiet "not saved" state (flashed once), not a modal interruption.
  useEffect(() => {
    if (!dirty || loading || !meta) return;
    const id = window.setTimeout(async () => {
      setSaveState('saving');
      try {
        await api.saveGraph(toBot());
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
  }, [dirty, loading, meta, toBot, flash]);

  return {
    rfNodes, rfEdges, setRfNodes, setRfEdges,
    onNodes, onEdges, onConnect, addNode, updateNodeFields, setStartNode,
    connectNodes, addNextNode, duplicateNode, removeNode, removeEdge, selectAllNodes, selectNone,
    meta, dirty, loading, save, load, saveState,
    markDirty: () => setDirty(true),
  };
}
