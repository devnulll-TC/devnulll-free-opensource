import { useTranslation } from 'react-i18next';
import type { Block } from '../../lib/types';

const ORDER = ['trigger', 'send', 'logic', 'input', 'users', 'integration', 'payment'];

// EditorPalette is the drag source: each block can be dragged onto the canvas.
export function EditorPalette({ catalog }: { catalog: Block[] }) {
  const { t } = useTranslation();
  const byCat = new Map<string, Block[]>();
  for (const b of catalog) {
    const arr = byCat.get(b.category) ?? [];
    arr.push(b);
    byCat.set(b.category, arr);
  }
  const cats = [...byCat.keys()].sort((a, b) => (ORDER.indexOf(a) + 1 || 99) - (ORDER.indexOf(b) + 1 || 99));

  return (
    <div className="palette">
      <h2>{t('editor.blocks')}</h2>
      {cats.map((cat) => (
        <div key={cat}>
          <div className="cat-label">{t(`catalog.category.${cat}`, cat)}</div>
          {byCat.get(cat)!.map((b) => (
            <div
              key={b.type}
              className="palette-item"
              draggable
              title={b.description}
              onDragStart={(e) => {
                e.dataTransfer.setData('application/devnulll-block', b.type);
                e.dataTransfer.effectAllowed = 'move';
              }}
            >
              {b.label}
            </div>
          ))}
        </div>
      ))}
    </div>
  );
}
