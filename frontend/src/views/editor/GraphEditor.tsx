import { useCallback, useEffect, useState, type DragEvent, type MouseEvent } from 'react';
import ReactFlow, {
  Background, Controls, MiniMap, Panel, ReactFlowProvider, useReactFlow,
  type NodeTypes, type Node as RFNode, type Edge as RFEdge,
} from 'reactflow';
import { FlaskConical, HelpCircle, Play, Square, Send, MoreHorizontal } from 'lucide-react';
import { useTranslation, Trans } from 'react-i18next';
import type { Block } from '../../lib/types';
import { api, errMessage } from '../../lib/api';
import { useToast } from '../../hooks/useToast';
import { useGraph } from '../../hooks/useGraph';
import { collectVariables } from '../../lib/variables';
import { useBotRuntime } from '../../hooks/useBotRuntime';
import { StatusBadge } from '../../components/Badge';
import { Tour, type TourStep } from '../../components/Tour';
import { useTour } from '../../hooks/useTour';
import { FlowNode } from './FlowNode';
import { EditorPalette } from './EditorPalette';
import { PropertyPanel } from './PropertyPanel';
import { SandboxPanel } from './SandboxPanel';
import { ContextMenu, type MenuState, type MenuItem } from './ContextMenu';

const nodeTypes: NodeTypes = { flow: FlowNode };

// First-run guided tour: spotlights the palette, canvas and action toolbar so a
// newcomer understands the three moving parts. Targets are existing CSS classes.
const TOUR_STEPS: TourStep[] = [
  { selector: '.palette', titleKey: 'tour.palette.title', bodyKey: 'tour.palette.body' },
  { selector: '.rf-wrap', titleKey: 'tour.canvas.title', bodyKey: 'tour.canvas.body' },
  { selector: '.editor-toolbar', titleKey: 'tour.actions.title', bodyKey: 'tour.actions.body' },
];

function Editor({ botId, catalog, onConnectBot }: { botId: string; catalog: Block[]; onConnectBot: (botId: string) => void }) {
  const { t } = useTranslation();
  const { flash } = useToast();
  const g = useGraph(botId, catalog);
  const rt = useBotRuntime(botId);
  const { screenToFlowPosition } = useReactFlow();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [menu, setMenu] = useState<MenuState | null>(null);
  const [testOpen, setTestOpen] = useState(false);
  const [helpOpen, setHelpOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);
  const tour = useTour();
  const selected = g.rfNodes.find((n) => n.id === selectedId) ?? null;

  // auto-start the tour once, on the first time a user lands in the editor
  // (a short delay lets React Flow fit the view first).
  useEffect(() => {
    if (tour.seen()) return;
    const id = setTimeout(tour.start, 700);
    return () => clearTimeout(id);
  }, []);

  // The "more" dropdown closes on any outside click.
  useEffect(() => {
    if (!moreOpen) return;
    const close = () => setMoreOpen(false);
    window.addEventListener('click', close);
    return () => window.removeEventListener('click', close);
  }, [moreOpen]);

  const openTest = async () => {
    const ok = g.dirty ? await g.save() : true;
    if (ok) setTestOpen(true);
  };

  // runLive saves pending edits (the runtime runs the persisted graph) then starts the bot.
  const runLive = async () => {
    const ok = g.dirty ? await g.save() : true;
    if (ok) rt.run();
  };

  // exportFile saves pending edits (export reads the persisted bot), then writes
  // the bot's config to a user-chosen .json file — the visible Free "export source".
  const exportFile = async () => {
    const ok = g.dirty ? await g.save() : true;
    if (!ok) return;
    try {
      const path = await api.exportBotToFile(botId);
      if (path) flash(t('toast.exported'));
    } catch (e) {
      flash(errMessage(e));
    }
  };

  const labelOf = (id: string) => {
    const n = g.rfNodes.find((x) => x.id === id);
    return n?.data.block?.label ?? n?.data.nodeType ?? id;
  };

  // link/unlink action derived from React Flow's actual 2-node selection
  // (ctrl-click, box-select or Ctrl+A of two). Direction: top node = source.
  const linkItems = (): MenuItem[] => {
    const sel = g.rfNodes.filter((n) => n.selected);
    if (sel.length !== 2) return [];
    let [a, b] = [...sel].sort((x, y) => x.position.y - y.position.y); // top = source
    const aTrig = !!a.data.block?.is_trigger;
    const bTrig = !!b.data.block?.is_trigger;
    if (aTrig && bTrig) return []; // two triggers can't be linked
    if (bTrig && !aTrig) [a, b] = [b, a]; // a trigger can only be the source
    const edge = g.rfEdges.find(
      (e) => (e.source === a.id && e.target === b.id) || (e.source === b.id && e.target === a.id),
    );
    if (edge) return [{ label: t('editor.unlink', { from: labelOf(edge.source), to: labelOf(edge.target) }), danger: true, onClick: () => g.removeEdge(edge.id) }];
    return [{ label: t('editor.link', { from: labelOf(a.id), to: labelOf(b.id) }), onClick: () => g.connectNodes(a.id, b.id) }];
  };

  const isValidConnection = useCallback((conn: any) => {
    if (conn.source === conn.target) return false;
    const target = g.rfNodes.find((n) => n.id === conn.target);
    return !target?.data.block?.is_trigger; // triggers have no inbound
  }, [g.rfNodes]);

  const onNodeClick = useCallback((_: MouseEvent, node: RFNode) => setSelectedId(node.id), []);

  // Ctrl/Cmd+A selects all nodes (not page text) — unless typing in a field.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && (e.key === 'a' || e.key === 'A')) {
        const t = e.target as HTMLElement;
        if (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable) return;
        e.preventDefault();
        g.selectAllNodes();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [g]);

  const onNodeContextMenu = useCallback((e: MouseEvent, node: RFNode) => {
    e.preventDefault();
    setSelectedId(node.id);
    const block = node.data.block;
    const items: MenuItem[] = [
      { label: t('editor.properties'), onClick: () => setSelectedId(node.id) },
      ...linkItems(),
    ];
    if (block?.is_trigger && !node.data.isStart) items.push({ label: t('editor.makeStart'), onClick: () => g.setStartNode(node.id) });
    items.push({ label: t('editor.duplicate'), onClick: () => g.duplicateNode(node.id) });
    items.push({ label: t('common.delete'), danger: true, onClick: () => { g.removeNode(node.id); if (selectedId === node.id) setSelectedId(null); } });
    setMenu({ x: e.clientX, y: e.clientY, items });
  }, [g, selectedId]);

  const onEdgeContextMenu = useCallback((e: MouseEvent, edge: RFEdge) => {
    e.preventDefault();
    setMenu({ x: e.clientX, y: e.clientY, items: [{ label: t('editor.deleteEdge'), danger: true, onClick: () => g.removeEdge(edge.id) }] });
  }, [g]);

  const onPaneContextMenu = useCallback((e: any) => {
    e.preventDefault();
    const items: MenuItem[] = [...linkItems(), { label: t('editor.deselect'), onClick: () => g.selectNone() }];
    setMenu({ x: e.clientX, y: e.clientY, items });
  }, [g]);

  const onDrop = useCallback((e: DragEvent) => {
    e.preventDefault();
    const type = e.dataTransfer.getData('application/devnulll-block');
    if (!type) return;
    const position = screenToFlowPosition({ x: e.clientX, y: e.clientY });
    g.addNode(type, position);
  }, [screenToFlowPosition, g]);

  const onDragOver = useCallback((e: DragEvent) => {
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
  }, []);

  return (
    <div className="editor">
      <div className="editor-toolbar">
        <span className="editor-title">{g.meta?.title ?? '…'}</span>
        {g.saveState === 'saving' && <span className="save-state">{t('common.saving')}</span>}
        {g.saveState === 'error' && <span className="save-state error">{t('common.saveError')}</span>}
        <span className="spacer" />
        {rt.hasToken ? (
          <>
            <StatusBadge status={rt.status} />
            {rt.status === 'running' ? (
              <button className="btn btn-ghost btn-sm" onClick={rt.stop} disabled={rt.busy} title={t('editor.runHint')}>
                <Square size={14} /> {t('editor.stop')}
              </button>
            ) : (
              <button className="btn btn-ghost btn-sm" onClick={runLive} disabled={rt.busy} title={t('editor.runHint')}>
                <Play size={14} /> {t('editor.run')}
              </button>
            )}
            <button className="btn btn-ghost btn-sm" onClick={openTest}>
              <FlaskConical size={15} /> {t('editor.test')}
            </button>
          </>
        ) : (
          <>
            <button className="btn btn-ghost btn-sm" onClick={openTest}>
              <FlaskConical size={15} /> {t('editor.test')}
            </button>
            <button className="btn btn-primary btn-sm" onClick={() => onConnectBot(botId)} title={t('editor.connectHint')}>
              <Send size={14} /> {t('editor.connect')}
            </button>
          </>
        )}
        <div className="tb-menu-wrap">
          <button className={`btn-icon ${moreOpen ? 'active' : ''}`} onClick={(e) => { e.stopPropagation(); setMoreOpen((v) => !v); }} title={t('editor.more')}>
            <MoreHorizontal size={17} />
          </button>
          {moreOpen && (
            <div className="ctx-menu anchored" onClick={(e) => e.stopPropagation()}>
              <button className="ctx-item" onClick={() => { setMoreOpen(false); exportFile(); }}>{t('editor.export')}</button>
              <button className="ctx-item" onClick={() => { setMoreOpen(false); setHelpOpen((v) => !v); }}>{t('editor.howToRead')}</button>
              <button className="ctx-item" onClick={() => { setMoreOpen(false); tour.start(); }}>{t('tour.take')}</button>
            </div>
          )}
        </div>
      </div>
      <div className="editor-canvas">
        <EditorPalette catalog={catalog} />
        <div className="rf-wrap" onDrop={onDrop} onDragOver={onDragOver}>
          <ReactFlow
            nodes={g.rfNodes}
            edges={g.rfEdges}
            onNodesChange={g.onNodes}
            onEdgesChange={g.onEdges}
            onConnect={g.onConnect}
            isValidConnection={isValidConnection}
            onNodeClick={onNodeClick}
            onNodeContextMenu={onNodeContextMenu}
            onEdgeContextMenu={onEdgeContextMenu}
            onPaneContextMenu={onPaneContextMenu}
            onPaneClick={() => setSelectedId(null)}
            multiSelectionKeyCode="Control"
            selectionKeyCode="Shift"
            nodeTypes={nodeTypes}
            deleteKeyCode={['Delete', 'Backspace']}
            fitView
          >
            <Background gap={16} />
            <Controls />
            <MiniMap pannable zoomable />
            {helpOpen && (
              <Panel position="bottom-left">
                <div className="canvas-legend">
                  <div className="legend-title">{t('editor.howToRead')}</div>
                  <div><Trans i18nKey="editor.legend.start" components={{ b: <b /> }} /></div>
                  <div><Trans i18nKey="editor.legend.arrow" components={{ b: <b /> }} /></div>
                  <div><Trans i18nKey="editor.legend.wait" components={{ b: <b /> }} /></div>
                  <div><Trans i18nKey="editor.legend.outcomes" components={{ b: <b /> }} /></div>
                  <div className="legend-tip">{t('editor.legend.tip')}</div>
                  <button className="btn btn-ghost btn-sm" style={{ marginTop: 10 }} onClick={() => { setHelpOpen(false); tour.start(); }}>
                    <HelpCircle size={14} /> {t('tour.take')}
                  </button>
                </div>
              </Panel>
            )}
            {g.rfNodes.length === 0 && (
              <Panel position="top-center">
                <div className="canvas-empty-hint">{t('editor.emptyCanvas')}</div>
              </Panel>
            )}
          </ReactFlow>
          <ContextMenu menu={menu} onClose={() => setMenu(null)} />
        </div>
        {testOpen ? (
          <SandboxPanel botId={botId} onClose={() => setTestOpen(false)} />
        ) : selected ? (
          <PropertyPanel
            block={selected.data.block}
            nodeType={selected.data.nodeType}
            fields={selected.data.fields}
            isStart={!!selected.data.isStart}
            catalog={catalog}
            variables={collectVariables(g.rfNodes)}
            onChange={(fields) => g.updateNodeFields(selected.id, fields)}
            onSetStart={() => g.setStartNode(selected.id)}
            onAddNext={(type) => { const id = g.addNextNode(selected.id, type); setSelectedId(id); }}
            onClose={() => setSelectedId(null)}
          />
        ) : null}
      </div>
      {tour.open && <Tour steps={TOUR_STEPS} onClose={tour.close} />}
    </div>
  );
}

export function GraphEditor({ botId, catalog, onConnectBot }: { botId: string; catalog: Block[]; onConnectBot: (botId: string) => void }) {
  return (
    <ReactFlowProvider>
      <Editor botId={botId} catalog={catalog} onConnectBot={onConnectBot} />
    </ReactFlowProvider>
  );
}
