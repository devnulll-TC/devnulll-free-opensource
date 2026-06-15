import { useRef, useState } from 'react';
import { X, Flag, ChevronDown } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { Block, CatalogField, NodeData } from '../../lib/types';
import type { VarInfo } from '../../lib/variables';
import { VariableInsert } from '../../components/VariableInsert';
import { StringListField } from './fields/StringListField';
import { KeyValueField } from './fields/KeyValueField';
import { CodeField } from './fields/CodeField';
import { KeyboardEditor } from './fields/KeyboardEditor';
import { MediaListEditor } from './fields/MediaListEditor';

const CAT_ORDER = ['send', 'logic', 'input', 'users', 'integration', 'payment'];

// Curated "what logically comes next" per source block. Falls back to a common
// set; triggers get a "greet/act" set. The full list stays under "All blocks".
const COMMON_NEXT = ['send_message', 'collect_input', 'condition', 'forced_subscription', 'set_variable', 'dynamic_keyboard', 'send_media', 'http_request'];
const TRIGGER_NEXT = ['send_message', 'forced_subscription', 'collect_input', 'condition', 'dynamic_keyboard', 'send_media'];
const RELEVANT_NEXT: Record<string, string[]> = {
  collect_input: ['condition', 'set_variable', 'send_message', 'list_op', 'http_request', 'collect_input'],
  condition: ['send_message', 'send_media', 'collect_input', 'set_variable', 'dynamic_keyboard', 'goto'],
  random_branch: ['send_message', 'send_media', 'set_variable', 'goto'],
  forced_subscription: ['send_message', 'send_media', 'collect_input', 'condition'],
  set_variable: ['condition', 'send_message', 'set_variable', 'collect_input'],
  list_op: ['condition', 'send_message', 'dynamic_keyboard', 'set_variable'],
  http_request: ['condition', 'set_variable', 'send_message', 'code'],
  code: ['condition', 'set_variable', 'send_message'],
  send_message: ['collect_input', 'condition', 'send_message', 'set_variable', 'forced_subscription', 'dynamic_keyboard'],
  send_media: ['collect_input', 'condition', 'send_message', 'set_variable'],
  answer_callback: ['send_message', 'condition', 'collect_input'],
  stars_invoice: ['send_message', 'set_variable', 'condition'],
  refund_payment: ['send_message', 'send_to_chat'],
  dynamic_keyboard: ['condition', 'send_message', 'collect_input'],
};

interface Props {
  block?: Block;
  nodeType: string;
  fields: NodeData;
  isStart: boolean;
  catalog: Block[];
  variables: VarInfo[];
  onChange: (fields: NodeData) => void;
  onSetStart: () => void;
  onAddNext: (type: string) => void;
  onClose: () => void;
}

export function PropertyPanel({ block, nodeType, fields, isStart, catalog, variables, onChange, onSetStart, onAddNext, onClose }: Props) {
  const { t } = useTranslation();
  const set = (name: string, value: any) => onChange({ ...fields, [name]: value });

  // "what can come next": non-trigger blocks, grouped — clicking adds + wires.
  const byCat = new Map<string, Block[]>();
  for (const b of catalog) {
    if (b.is_trigger) continue;
    const arr = byCat.get(b.category) ?? [];
    arr.push(b);
    byCat.set(b.category, arr);
  }
  const cats = [...byCat.keys()].sort((a, b) => (CAT_ORDER.indexOf(a) + 1 || 99) - (CAT_ORDER.indexOf(b) + 1 || 99));

  const [showAll, setShowAll] = useState(false);
  const blkByType = new Map(catalog.map((b) => [b.type, b]));
  const relevantTypes = RELEVANT_NEXT[nodeType] ?? (block?.is_trigger ? TRIGGER_NEXT : COMMON_NEXT);
  const relevant = relevantTypes.map((t) => blkByType.get(t)).filter((b): b is Block => !!b && !b.is_trigger);

  return (
    <div className="prop-panel">
      <div className="prop-head">
        <span className="prop-title">{block?.label ?? nodeType}</span>
        <button className="btn-icon" onClick={onClose} title={t('common.close')}><X size={16} /></button>
      </div>

      {block?.is_trigger && !isStart && (
        <button className="btn btn-ghost btn-sm" style={{ marginBottom: 14 }} onClick={onSetStart}>
          <Flag size={14} /> {t('editor.makeStart')}
        </button>
      )}
      {isStart && <div className="field-help" style={{ marginBottom: 14 }}>{t('editor.isStartBlock')}</div>}

      {!block && <p className="empty">{t('editor.noBlockDesc')}</p>}
      {block && block.fields.length === 0 && <p className="empty">{t('editor.noBlockFields')}</p>}

      {block?.fields.map((f) => (
        <div className="field" key={f.name}>
          <label>
            {f.label}
            {f.required && <span style={{ color: 'var(--danger)' }}> *</span>}
          </label>
          <FieldInput field={f} value={fields[f.name]} onChange={(v) => set(f.name, v)} variables={variables} />
          {f.help ? <div className="field-help">{f.help}</div>
            : f.templatable ? <div className="field-help">{t('vars.fieldHint')}</div> : null}
        </div>
      ))}

      <div className="add-next">
        <div className="add-next-title">{t('editor.addNext')}</div>
        <div className="chip-row">
          {relevant.map((b) => (
            <button key={b.type} className="chip" title={b.description} onClick={() => onAddNext(b.type)}>
              {b.label}
            </button>
          ))}
        </div>
        <button className="all-toggle" onClick={() => setShowAll((v) => !v)}>
          <ChevronDown size={14} style={{ transform: showAll ? 'rotate(180deg)' : 'none' }} /> {t('editor.allBlocks')}
        </button>
        {showAll && cats.map((cat) => (
          <div key={cat} className="add-next-cat">
            <div className="cat-label">{t(`catalog.category.${cat}`, cat)}</div>
            <div className="chip-row">
              {byCat.get(cat)!.map((b) => (
                <button key={b.type} className="chip" title={b.description} onClick={() => onAddNext(b.type)}>
                  {b.label}
                </button>
              ))}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

function FieldInput({ field, value, onChange, variables }: { field: CatalogField; value: any; onChange: (v: any) => void; variables: VarInfo[] }) {
  const { t } = useTranslation();
  switch (field.type) {
    case 'text':
      return field.templatable
        ? <TemplatableField multiline value={value} onChange={onChange} variables={variables} />
        : <textarea rows={4} value={value ?? ''} onChange={(e) => onChange(e.target.value)} />;
    case 'number':
      return (
        <input
          type="text" inputMode="numeric"
          value={value ?? ''}
          onChange={(e) => { const t = e.target.value; onChange(t === '' ? undefined : Number(t)); }}
        />
      );
    case 'bool':
      return (
        <label className="switch-inline">
          <input type="checkbox" checked={!!value} onChange={(e) => onChange(e.target.checked)} />
          <span>{value ? t('common.on') : t('common.off')}</span>
        </label>
      );
    case 'select':
      return (
        <select value={value ?? ''} onChange={(e) => onChange(e.target.value)}>
          <option value="">—</option>
          {field.options?.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
      );
    case 'string_list':
      return <StringListField value={value} onChange={onChange} />;
    case 'keyvalue':
      return <KeyValueField value={value} onChange={onChange} />;
    case 'code':
      return <CodeField value={value} onChange={onChange} />;
    case 'keyboard':
      return <KeyboardEditor value={value} onChange={onChange} />;
    case 'media_list':
      return <MediaListEditor value={value} onChange={onChange} />;
    default:
      // Single media references (file_id / URL) use a manual input.
      if (field.name === 'file_ref') {
        return <input type="text" value={value ?? ''} onChange={(e) => onChange(e.target.value)} />;
      }
      return field.templatable
        ? <TemplatableField value={value} onChange={onChange} variables={variables} />
        : <input type="text" value={value ?? ''} onChange={(e) => onChange(e.target.value)} />;
  }
}

// TemplatableField is a text/string input paired with a variable picker. Picking
// a variable splices its `{{…}}` token in at the caret (or appends it).
function TemplatableField({ value, onChange, variables, multiline }: { value: any; onChange: (v: any) => void; variables: VarInfo[]; multiline?: boolean }) {
  const ref = useRef<HTMLTextAreaElement & HTMLInputElement>(null);
  const insert = (token: string) => {
    const cur = (value ?? '') as string;
    const el = ref.current;
    const start = el?.selectionStart ?? cur.length;
    const end = el?.selectionEnd ?? cur.length;
    const next = cur.slice(0, start) + token + cur.slice(end);
    onChange(next);
    requestAnimationFrame(() => {
      if (!el) return;
      el.focus();
      const pos = start + token.length;
      el.setSelectionRange(pos, pos);
    });
  };
  return (
    <div className="templatable-field">
      {multiline
        ? <textarea ref={ref} rows={4} value={value ?? ''} onChange={(e) => onChange(e.target.value)} />
        : <input ref={ref} type="text" value={value ?? ''} onChange={(e) => onChange(e.target.value)} />}
      <VariableInsert variables={variables} onPick={insert} />
    </div>
  );
}
