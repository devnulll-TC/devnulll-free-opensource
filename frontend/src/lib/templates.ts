// Bundled starter scenarios. Each is a full engine.Config (schema_version 1, one
// bot) inserted via service.ImportBot (which assigns a fresh id and validates).
// Positions are 0 so the editor lays them out with dagre on first open.
// Content is English (the product's canonical language); the user edits it after.

export interface Template {
  id: string;
  name: string;
  description: string;
  config: any;
}

const pos = { x: 0, y: 0 };

function bot(id: string, title: string, start: string, nodes: Record<string, any>) {
  return { schema_version: 1, bots: [{ id, title, start_node: start, nodes }] };
}

export const TEMPLATES: Template[] = [
  {
    id: 'welcome',
    name: 'Welcome',
    description: 'A simple /start with a welcome message.',
    config: bot('tpl', 'Welcome bot', 'n_start', {
      n_start: { id: 'n_start', type: 'trigger_command', data: { command: '/start' }, next: { default: 'n_hi' }, position: pos },
      n_hi: { id: 'n_hi', type: 'send_message', data: { text: 'Hi! I’m a bot built with dev>nulll.' }, next: {}, position: pos },
    }),
  },
  {
    id: 'form',
    name: 'Application form',
    description: 'Asks for a name and confirms.',
    config: bot('tpl', 'Form bot', 'n_start', {
      n_start: { id: 'n_start', type: 'trigger_command', data: { command: '/start' }, next: { default: 'n_ask' }, position: pos },
      n_ask: { id: 'n_ask', type: 'collect_input', data: { prompt: 'What’s your name?', var_name: 'name', input_type: 'text' }, next: { ok: 'n_thanks' }, position: pos },
      n_thanks: { id: 'n_thanks', type: 'send_message', data: { text: 'Thanks, {{var.name}}!' }, next: {}, position: pos },
    }),
  },
  {
    id: 'menu',
    name: 'Menu with buttons',
    description: 'An inline menu of two buttons and replies to taps.',
    config: bot('tpl', 'Menu bot', 'n_start', {
      n_start: { id: 'n_start', type: 'trigger_command', data: { command: '/start' }, next: { default: 'n_menu' }, position: pos },
      n_menu: {
        id: 'n_menu', type: 'send_message',
        data: { text: 'Pick an option:', keyboard: { kind: 'inline', rows: [[{ text: 'First', callback: 'a' }, { text: 'Second', callback: 'b' }]] } },
        next: {}, position: pos,
      },
      n_a: { id: 'n_a', type: 'trigger_callback', data: { data: 'a', mode: 'exact' }, next: { default: 'n_ra' }, position: pos },
      n_b: { id: 'n_b', type: 'trigger_callback', data: { data: 'b', mode: 'exact' }, next: { default: 'n_rb' }, position: pos },
      n_ra: { id: 'n_ra', type: 'send_message', data: { text: 'You picked the first.' }, next: {}, position: pos },
      n_rb: { id: 'n_rb', type: 'send_message', data: { text: 'You picked the second.' }, next: {}, position: pos },
    }),
  },
  {
    id: 'shop',
    name: 'Stars shop',
    description: 'Sells a digital item for Telegram Stars, with /paysupport and /refund (required for digital goods).',
    config: bot('tpl', 'Stars shop', 'n_start', {
      n_start: { id: 'n_start', type: 'trigger_command', data: { command: '/start' }, next: { default: 'n_menu' }, position: pos },
      n_menu: {
        id: 'n_menu', type: 'send_message',
        data: { text: 'Welcome to the shop! One digital item available:', keyboard: { kind: 'inline', rows: [[{ text: 'Buy the guide — 50 Stars', callback: 'buy' }]] } },
        next: {}, position: pos,
      },
      n_buy: { id: 'n_buy', type: 'trigger_callback', data: { data: 'buy', mode: 'exact' }, next: { default: 'n_invoice' }, position: pos },
      n_invoice: {
        id: 'n_invoice', type: 'stars_invoice',
        data: { title: 'The Guide', description: 'A digital guide delivered right in this chat.', amount_xtr: 50, payload: 'guide' },
        next: { paid: 'n_deliver' }, position: pos,
      },
      n_deliver: { id: 'n_deliver', type: 'send_message', data: { text: 'Thank you! Here is your guide: https://example.com/guide\n\nIf anything is wrong, use /paysupport.' }, next: {}, position: pos },
      n_support: { id: 'n_support', type: 'trigger_command', data: { command: '/paysupport' }, next: { default: 'n_support_msg' }, position: pos },
      n_support_msg: { id: 'n_support_msg', type: 'send_message', data: { text: 'Problems with your purchase? Send /refund to get your Stars back, or describe the issue here.' }, next: {}, position: pos },
      n_refund: { id: 'n_refund', type: 'trigger_command', data: { command: '/refund' }, next: { default: 'n_do_refund' }, position: pos },
      n_do_refund: { id: 'n_do_refund', type: 'refund_payment', data: { charge_id: '' }, next: { ok: 'n_refunded', error: 'n_refund_fail' }, position: pos },
      n_refunded: { id: 'n_refunded', type: 'send_message', data: { text: 'Your payment has been refunded. The Stars are back in your balance.' }, next: {}, position: pos },
      n_refund_fail: { id: 'n_refund_fail', type: 'send_message', data: { text: 'No refundable payment found. If you believe this is an error, reply here and we’ll sort it out.' }, next: {}, position: pos },
    }),
  },
];
