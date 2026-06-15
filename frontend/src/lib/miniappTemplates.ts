// Bundled mini-app presets. Each is a full MiniDesign; applying one creates a new
// mini app via service.CreateMiniApp. Component ids are static (unique within the
// design is enough — the stack is positional). Content is English (canonical).

import type { MiniDesign } from './types';

export interface MiniTemplate {
  id: string;
  name: string;
  description: string;
  design: MiniDesign;
}

export const MINIAPP_TEMPLATES: MiniTemplate[] = [
  {
    id: 'form',
    name: 'Application form',
    description: 'Input fields + consent + a button that sends data to the bot.',
    design: {
      title: 'Application',
      components: [
        { id: 't1', type: 'section', props: { title: 'Leave a request' } },
        { id: 't2', type: 'text', props: { text: 'Fill in the form — we’ll get back to you on Telegram.' } },
        { id: 't3', type: 'input', props: { label: 'Name', placeholder: 'Your name', kind: 'text', key: 'name' } },
        { id: 't4', type: 'input', props: { label: 'Phone', placeholder: '+1…', kind: 'phone', key: 'phone' } },
        { id: 't5', type: 'input', props: { label: 'Comment', placeholder: 'Briefly about your task', kind: 'text', key: 'comment' } },
        { id: 't6', type: 'toggle', props: { label: 'I agree to data processing', on: false } },
        { id: 't7', type: 'button', props: { label: 'Submit request', action: 'sendData', value: 'submit' } },
      ],
    },
  },
  {
    id: 'catalog',
    name: 'Catalog / menu',
    description: 'A section, product cards and a cart button.',
    design: {
      title: 'Catalog',
      components: [
        { id: 't1', type: 'section', props: { title: 'Our menu' } },
        { id: 't2', type: 'card', props: { title: 'Cappuccino', text: '$3.50 · a milk classic', image: '', button: 'Add to cart' } },
        { id: 't3', type: 'card', props: { title: 'Latte', text: '$3.90 · smooth taste', image: '', button: 'Add to cart' } },
        { id: 't4', type: 'card', props: { title: 'Raf', text: '$4.20 · creamy', image: '', button: 'Add to cart' } },
        { id: 't5', type: 'divider', props: {} },
        { id: 't6', type: 'button', props: { label: 'Go to checkout', action: 'sendData', value: 'checkout' } },
      ],
    },
  },
  {
    id: 'quiz',
    name: 'Survey / quiz',
    description: 'A question and answer buttons that send the answer to the bot.',
    design: {
      title: 'Survey',
      components: [
        { id: 't1', type: 'section', props: { title: 'Quick survey' } },
        { id: 't2', type: 'heading', props: { text: 'How do you like our service?' } },
        { id: 't3', type: 'text', props: { text: 'Pick one option below.' } },
        { id: 't4', type: 'button', props: { label: 'Great', action: 'sendData', value: 'rating:5' } },
        { id: 't5', type: 'button', props: { label: 'Okay', action: 'sendData', value: 'rating:3' } },
        { id: 't6', type: 'button', props: { label: 'Poor', action: 'sendData', value: 'rating:1' } },
      ],
    },
  },
];
