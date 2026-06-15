import type { DragEvent } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Heading, Type, Pilcrow, Image, CreditCard, MousePointerClick,
  TextCursorInput, ToggleLeft, List, Minus, MoveVertical,
} from 'lucide-react';
import { COMPONENT_DEFS, COMPONENT_GROUPS } from '../../lib/miniapp';
import { localizeComponentDef, localizeGroup } from '../../lib/miniappLabels';
import type { MiniComponentType } from '../../lib/types';

const ICONS: Record<MiniComponentType, any> = {
  section: Heading, heading: Type, text: Pilcrow, image: Image, card: CreditCard,
  button: MousePointerClick, input: TextCursorInput, toggle: ToggleLeft,
  list: List, divider: Minus, spacer: MoveVertical,
};

// ComponentPalette lists draggable/clickable component types grouped by category.
// Click appends to the stack; drag drops at a position handled by the designer.
export function ComponentPalette({ onAdd }: { onAdd: (t: MiniComponentType) => void }) {
  const { t, i18n } = useTranslation();
  const lng = i18n.language;
  const onDragStart = (e: DragEvent, type: string) => {
    e.dataTransfer.setData('application/devnulll-mini', type);
    e.dataTransfer.effectAllowed = 'move';
  };
  return (
    <div className="palette">
      <h2>{t('miniapp.components')}</h2>
      {COMPONENT_GROUPS.map((group) => (
        <div key={group}>
          <div className="cat-label">{localizeGroup(group, lng)}</div>
          {COMPONENT_DEFS.filter((d) => d.group === group).map((raw) => {
            const d = localizeComponentDef(raw, lng);
            const Icon = ICONS[d.type];
            return (
              <div
                key={d.type}
                className="palette-item"
                draggable
                onDragStart={(e) => onDragStart(e, d.type)}
                onClick={() => onAdd(d.type)}
                title={t('miniapp.paletteItemHint')}
              >
                <Icon size={14} /> {d.label}
              </div>
            );
          })}
        </div>
      ))}
    </div>
  );
}
