// Domain types mirroring the Go JSON shapes (database.Project/BotMeta,
// catalog.Block/Field, engine.Bot). M2 will extend this with the graph
// types (Node/edges) for the canvas editor.

export interface Project {
  id: string;
  name: string;
  created_at: string;
}

export interface BotMeta {
  id: string;
  project_id: string;
  title: string;
  username: string;
  status: string;
}

// Bot identity editable via the Bot API (mirrors service.Profile / botapi.Profile).
// The avatar is set separately via @BotFather, not part of this shape.
export interface BotCommand {
  command: string;
  description: string;
}
export interface BotProfile {
  name: string;
  description: string;
  short_description: string;
  commands: BotCommand[];
}

// Mirrors service.AnalyticsSummary (database). Go marshals empty slices as null.
export interface NameCount { name: string; count: number; }
export interface DayCount { day: string; count: number; }
export interface AnalyticsSummary {
  total_users: number;
  new_users: number;
  active_users: number;
  messages: number;
  commands: number;
  callbacks: number;
  payments: number;
  revenue_xtr: number;
  top_commands: NameCount[] | null;
  daily: DayCount[] | null;
}

export interface CatalogOption {
  value: string;
  label: string;
}

export interface CatalogField {
  name: string;
  label: string;
  type: string;
  required?: boolean;
  templatable?: boolean;
  options?: CatalogOption[];
  help?: string;
}

export interface Block {
  type: string;
  category: string;
  label: string;
  description: string;
  is_trigger: boolean;
  tier: string;
  fields: CatalogField[];
  outcomes: string[];
  dynamic_outcomes?: boolean;
}

// --- graph (engine.Bot) ---

export interface Position {
  x: number;
  y: number;
}

export type NodeData = Record<string, any>;

export interface GraphNode {
  id: string;
  type: string;
  data: NodeData;
  next: Record<string, string>; // outcome -> target node id
  position: Position;
}

export interface BotSettings {
  rate_limit?: { rps: number; burst: number };
  cancel_command?: string;
}

export interface Bot {
  id: string;
  title: string;
  username?: string;
  token_ref?: string;
  start_node: string;
  settings?: BotSettings;
  nodes: Record<string, GraphNode>;
}

// --- sandbox (engine.Button/Keyboard have json tags; engine.Effect does not,
// so its JSON keys are PascalCase) ---

export interface Button {
  text?: string;
  callback?: string;
  url?: string;
  web_app?: string;
  login_url?: string;
  switch_inline?: string;
  switch_inline_current?: string;
  request_contact?: boolean;
  request_location?: boolean;
  pay?: boolean;
}

export interface Keyboard {
  kind: string;
  rows: Button[][];
}

export interface InvoiceData {
  title: string;
  description?: string;
  amount_xtr: number;
  payload?: string;
}

export interface Effect {
  Kind: string;
  Text?: string;
  ParseMode?: string;
  Alert?: boolean;
  Action?: string;
  Keyboard?: Keyboard | null;
  ToChat?: string;
  ReactionEmoji?: string;
  Invoice?: InvoiceData | null;
}

export interface SandboxInput {
  kind: 'command' | 'text' | 'callback' | 'webapp' | 'pay';
  command?: string;
  text?: string;
  callback?: string;
  webapp?: string;
  payload?: string;
  amount?: number;
}

// --- mini app (Telegram WebApp designer) ---
// Backend stores `design` as an opaque JSON string; the shape below is owned by
// the frontend (the engine never renders it). Free tier = design + preview only.

export interface MiniAppMeta {
  id: string;
  bot_id: string;
  name: string;
}

// MiniComponent.type drives both the preview renderer and the property editor
// (schema in lib/miniapp.ts). props are loosely typed per component type.
export type MiniComponentType =
  | 'heading' | 'text' | 'image' | 'button' | 'input'
  | 'divider' | 'spacer' | 'list' | 'card' | 'toggle' | 'section';

export interface MiniComponent {
  id: string;
  type: MiniComponentType;
  props: Record<string, any>;
}

export type MiniTheme = 'light' | 'dark';

export interface MiniDesign {
  title?: string;
  components: MiniComponent[];
}

// MiniApp mirrors service.MiniApp but with design parsed into MiniDesign.
export interface MiniApp {
  id: string;
  bot_id: string;
  name: string;
  design: MiniDesign;
}
