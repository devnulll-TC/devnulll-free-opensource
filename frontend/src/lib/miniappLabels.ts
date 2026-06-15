// Dev-only Russian overlay for the Mini App component schema (lib/miniapp.ts).
// Mirrors lib/catalogLabels.ts: in production (lng === 'en') nothing here is
// touched; in dev with lng === 'ru' we overlay component labels, groups and
// field labels/help/options. `defaults` (starter content) stay English.
import type { ComponentDef, ComponentGroup, PropField } from './miniapp';

interface FieldOverlay {
  label?: string;
  help?: string;
  options?: Record<string, string>;
}
interface CompOverlay {
  label?: string;
  fields?: Record<string, FieldOverlay>;
}

const RU_GROUP: Record<ComponentGroup, string> = {
  Text: 'Текст',
  Media: 'Медиа',
  Actions: 'Действия',
  Lists: 'Списки',
  Layout: 'Разметка',
};

const RU_COMP: Record<string, CompOverlay> = {
  section: { label: 'Заголовок секции', fields: { title: { label: 'Текст' } } },
  heading: { label: 'Заголовок', fields: { text: { label: 'Текст' } } },
  text: { label: 'Абзац', fields: { text: { label: 'Текст' } } },
  image: {
    label: 'Картинка',
    fields: { url: { label: 'URL картинки' }, alt: { label: 'Подпись (alt)' } },
  },
  card: {
    label: 'Карточка',
    fields: {
      image: { label: 'URL картинки' },
      title: { label: 'Заголовок' },
      text: { label: 'Описание' },
      button: { label: 'Текст кнопки', help: 'Пусто — без кнопки' },
    },
  },
  button: {
    label: 'Кнопка',
    fields: {
      label: { label: 'Текст кнопки' },
      action: { label: 'Действие', options: { sendData: 'Отправить данные боту', link: 'Открыть ссылку', close: 'Закрыть Mini App' } },
      value: { label: 'Значение', help: 'sendData: payload; ссылка: URL' },
    },
  },
  input: {
    label: 'Поле ввода',
    fields: {
      label: { label: 'Подпись' },
      placeholder: { label: 'Плейсхолдер' },
      kind: { label: 'Тип', options: { text: 'Текст', email: 'Email', number: 'Число', phone: 'Телефон' } },
      key: { label: 'Ключ поля', help: 'Имя в данных при отправке боту' },
    },
  },
  toggle: {
    label: 'Переключатель',
    fields: { label: { label: 'Подпись' }, on: { label: 'Включён по умолчанию' } },
  },
  list: { label: 'Список', fields: { items: { label: 'Пункты' } } },
  divider: { label: 'Разделитель' },
  spacer: { label: 'Отступ', fields: { size: { label: 'Высота, px' } } },
};

// localizeGroup returns the Russian group name in dev/ru, else the English one.
export function localizeGroup(group: ComponentGroup, lng: string): string {
  return lng === 'ru' ? RU_GROUP[group] ?? group : group;
}

// localizeComponentDef overlays Russian labels onto a component def when lng === 'ru'.
export function localizeComponentDef(def: ComponentDef, lng: string): ComponentDef {
  if (lng !== 'ru') return def;
  const o = RU_COMP[def.type];
  if (!o) return def;
  const fields: PropField[] = def.fields.map((f) => {
    const fo = o.fields?.[f.key];
    if (!fo) return f;
    return {
      ...f,
      label: fo.label ?? f.label,
      help: fo.help ?? f.help,
      options: f.options?.map((opt) => ({ ...opt, label: fo.options?.[opt.value] ?? opt.label })),
    };
  });
  return { ...def, label: o.label ?? def.label, fields };
}
