// Mini App component schema: the single source of truth for the palette, the
// preview defaults and the property editor. The backend stores the design as an
// opaque JSON string, so this schema lives entirely on the frontend.
//
// Labels/groups/field labels are in English (canonical). The dev-only Russian
// overlay lives in lib/miniappLabels.ts. `defaults` are starter content and stay
// English in all languages (like the bundled templates).

import type { MiniComponent, MiniComponentType } from './types';

export type PropFieldType = 'text' | 'textarea' | 'url' | 'select' | 'number' | 'bool' | 'items';

export type ComponentGroup = 'Text' | 'Media' | 'Actions' | 'Lists' | 'Layout';

export interface PropField {
  key: string;
  label: string;
  type: PropFieldType;
  placeholder?: string;
  options?: { value: string; label: string }[];
  help?: string;
}

export interface ComponentDef {
  type: MiniComponentType;
  label: string;
  group: ComponentGroup;
  defaults: Record<string, any>;
  fields: PropField[];
}

// Ordered for the palette (grouped in the UI).
export const COMPONENT_DEFS: ComponentDef[] = [
  {
    type: 'section', label: 'Section header', group: 'Text',
    defaults: { title: 'Section' },
    fields: [{ key: 'title', label: 'Text', type: 'text' }],
  },
  {
    type: 'heading', label: 'Heading', group: 'Text',
    defaults: { text: 'Heading' },
    fields: [{ key: 'text', label: 'Text', type: 'text' }],
  },
  {
    type: 'text', label: 'Paragraph', group: 'Text',
    defaults: { text: 'Description or paragraph text.' },
    fields: [{ key: 'text', label: 'Text', type: 'textarea' }],
  },
  {
    type: 'image', label: 'Image', group: 'Media',
    defaults: { url: '', alt: 'Image' },
    fields: [
      { key: 'url', label: 'Image URL', type: 'url', placeholder: 'https://…' },
      { key: 'alt', label: 'Caption (alt)', type: 'text' },
    ],
  },
  {
    type: 'card', label: 'Card', group: 'Media',
    defaults: { title: 'Title', text: 'Short description', image: '', button: 'Open' },
    fields: [
      { key: 'image', label: 'Image URL', type: 'url', placeholder: 'https://…' },
      { key: 'title', label: 'Title', type: 'text' },
      { key: 'text', label: 'Description', type: 'textarea' },
      { key: 'button', label: 'Button text', type: 'text', help: 'Empty — no button' },
    ],
  },
  {
    type: 'button', label: 'Button', group: 'Actions',
    defaults: { label: 'Submit', action: 'sendData', value: 'ok' },
    fields: [
      { key: 'label', label: 'Button text', type: 'text' },
      {
        key: 'action', label: 'Action', type: 'select',
        options: [
          { value: 'sendData', label: 'Send data to the bot' },
          { value: 'link', label: 'Open a link' },
          { value: 'close', label: 'Close Mini App' },
        ],
      },
      { key: 'value', label: 'Value', type: 'text', help: 'sendData: payload; link: URL' },
    ],
  },
  {
    type: 'input', label: 'Input field', group: 'Actions',
    defaults: { label: 'Your name', placeholder: 'Enter…', kind: 'text', key: 'field1' },
    fields: [
      { key: 'label', label: 'Label', type: 'text' },
      { key: 'placeholder', label: 'Placeholder', type: 'text' },
      {
        key: 'kind', label: 'Type', type: 'select',
        options: [
          { value: 'text', label: 'Text' },
          { value: 'email', label: 'Email' },
          { value: 'number', label: 'Number' },
          { value: 'phone', label: 'Phone' },
        ],
      },
      { key: 'key', label: 'Field key', type: 'text', help: 'Name in the data sent to the bot' },
    ],
  },
  {
    type: 'toggle', label: 'Toggle', group: 'Actions',
    defaults: { label: 'I agree to the terms', on: false },
    fields: [
      { key: 'label', label: 'Label', type: 'text' },
      { key: 'on', label: 'On by default', type: 'bool' },
    ],
  },
  {
    type: 'list', label: 'List', group: 'Lists',
    defaults: { items: [{ title: 'First item', subtitle: 'Description' }, { title: 'Second item', subtitle: '' }] },
    fields: [{ key: 'items', label: 'Items', type: 'items' }],
  },
  {
    type: 'divider', label: 'Divider', group: 'Layout',
    defaults: {},
    fields: [],
  },
  {
    type: 'spacer', label: 'Spacer', group: 'Layout',
    defaults: { size: 16 },
    fields: [{ key: 'size', label: 'Height, px', type: 'number' }],
  },
];

export const DEFS_BY_TYPE: Record<string, ComponentDef> =
  Object.fromEntries(COMPONENT_DEFS.map((d) => [d.type, d]));

export const COMPONENT_GROUPS: ComponentGroup[] = ['Text', 'Media', 'Actions', 'Lists', 'Layout'];

let counter = 0;
function genId(): string {
  counter += 1;
  return `c${Date.now().toString(36)}${counter}`;
}

// newComponent builds a fresh component instance with default props.
export function newComponent(type: MiniComponentType): MiniComponent {
  const def = DEFS_BY_TYPE[type];
  return { id: genId(), type, props: JSON.parse(JSON.stringify(def?.defaults ?? {})) };
}
