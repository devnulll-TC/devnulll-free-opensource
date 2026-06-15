import { memo } from 'react';
import { Handle, Position, type NodeProps } from 'reactflow';
import { useTranslation } from 'react-i18next';
import type { Block, NodeData } from '../../lib/types';

// Node types that pause the flow waiting for the user (engine isWaiting).
const WAITING = new Set(['collect_input', 'forced_subscription', 'stars_invoice']);

const CATEGORY_COLOR: Record<string, string> = {
  trigger: '#7C3AED',
  send: '#2563EB',
  logic: '#D97706',
  input: '#0891B2',
  users: '#DB2777',
  integration: '#059669',
  payment: '#CA8A04',
};

interface FlowData {
  nodeType: string;
  fields: NodeData;
  block?: Block;
  isStart?: boolean;
}

// preview picks a representative field to show under the node title.
function preview(fields: NodeData): string {
  const v = fields.text ?? fields.command ?? fields.match ?? fields.data ?? fields.prompt ?? fields.list ?? '';
  const s = typeof v === 'string' ? v : '';
  return s.length > 48 ? s.slice(0, 47) + '…' : s;
}

function FlowNodeImpl({ data, selected }: NodeProps<FlowData>) {
  const { t } = useTranslation();
  const { block, isStart } = data;
  const outcomes = block?.outcomes?.length ? block.outcomes : ['default'];
  const color = CATEGORY_COLOR[block?.category ?? ''] ?? 'var(--text-muted)';
  const isTrigger = block?.is_trigger;
  const pv = preview(data.fields);

  return (
    <div className={`flow-node ${selected ? 'selected' : ''} ${isTrigger ? 'trigger' : ''}`} style={{ borderTopColor: color }}>
      {!isTrigger && <Handle type="target" position={Position.Top} />}

      <div className="fn-head">
        <span className="fn-dot" style={{ background: color }} />
        <span className="fn-title">{block?.label ?? data.nodeType}</span>
        {isStart && <span className="fn-start">{t('editor.start')}</span>}
      </div>
      {pv && <div className="fn-preview">{pv}</div>}
      {WAITING.has(data.nodeType) && <div className="fn-wait">{t('editor.waitsForReply')}</div>}

      {outcomes.map((o, i) => (
        <Handle
          key={o}
          id={o}
          type="source"
          position={Position.Bottom}
          style={{ left: `${((i + 1) / (outcomes.length + 1)) * 100}%` }}
        >
        </Handle>
      ))}
      {outcomes.length > 1 && (
        <div className="fn-outcomes">
          {outcomes.map((o) => <span key={o} className="fn-out-label">{o}</span>)}
        </div>
      )}
    </div>
  );
}

export const FlowNode = memo(FlowNodeImpl);
