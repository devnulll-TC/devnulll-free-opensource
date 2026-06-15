// Thin typed bridge over the Wails-injected backend. We call the runtime-injected
// `window.go.main.App.*` directly instead of importing the generated wailsjs
// wrappers, so the frontend never depends on binding codegen (which is circular
// with the //go:embed of frontend/dist).

import type { Project, BotMeta, Block, Bot, Effect, SandboxInput, MiniAppMeta, MiniApp, MiniDesign, BotProfile, AnalyticsSummary } from './types';
export type { Project, BotMeta, Block, Bot, GraphNode, NodeData, Effect, Keyboard, Button, SandboxInput, MiniAppMeta, MiniApp, MiniDesign, MiniComponent, MiniComponentType, MiniTheme, AnalyticsSummary } from './types';

type AppBinding = {
  CreateProject(name: string): Promise<Project>;
  ListProjects(): Promise<Project[] | null>;
  RenameProject(id: string, name: string): Promise<void>;
  DeleteProject(id: string): Promise<void>;
  CreateBot(projectID: string, title: string): Promise<Bot>;
  ListBots(projectID: string): Promise<BotMeta[] | null>;
  DeleteBot(id: string): Promise<void>;
  ExportBot(id: string): Promise<string>;
  ExportBotToFile(id: string): Promise<string>;
  OpenDocs(): Promise<void>;
  ImportBot(projectID: string, raw: string): Promise<Bot>;
  GetCatalog(): Promise<Block[] | null>;
  LoadGraph(id: string): Promise<string>;
  SaveGraph(raw: string): Promise<void>;
  BotStatus(botID: string): Promise<string>;
  BotHasToken(botID: string): Promise<boolean>;
  BotAnalytics(botID: string, days: number): Promise<AnalyticsSummary>;
  GetBotProfile(botID: string): Promise<string>;
  SetBotProfile(botID: string, profileJSON: string): Promise<void>;
  SetBotAvatar(botID: string): Promise<void>;
  RunBot(botID: string): Promise<void>;
  StopBot(botID: string): Promise<void>;
  SandboxStart(botID: string): Promise<string>;
  SandboxSend(sid: string, kind: string, command: string, text: string, callback: string, webapp: string, payload: string, amount: number): Promise<string>;
  SandboxReset(sid: string): Promise<void>;
  SandboxStop(sid: string): Promise<void>;
  CreateMiniApp(botID: string, name: string, design: string): Promise<RawMiniApp>;
  ListMiniApps(botID: string): Promise<MiniAppMeta[] | null>;
  GetMiniApp(id: string): Promise<RawMiniApp>;
  SaveMiniApp(id: string, name: string, design: string): Promise<void>;
  DeleteMiniApp(id: string): Promise<void>;
  AuthAvailable(): Promise<boolean>;
  LoggedIn(): Promise<boolean>;
  StartCreateBot(projectID: string, phone: string, password: string, name: string, username: string): Promise<void>;
  ConnectBot(botID: string, phone: string, password: string, name: string, username: string): Promise<void>;
  SubmitLoginCode(code: string): Promise<void>;
  Logout(): Promise<void>;
};

// RawMiniApp mirrors service.MiniApp: design is a JSON string over the wire.
type RawMiniApp = { id: string; bot_id: string; name: string; design: string };

type WailsRuntime = {
  EventsOn(event: string, cb: (...data: any[]) => void): () => void;
  EventsEmit(event: string, ...data: any[]): void;
  BrowserOpenURL(url: string): void;
  ClipboardSetText(text: string): Promise<boolean>;
};

declare global {
  interface Window {
    go: { main: { App: AppBinding } };
    runtime: WailsRuntime;
  }
}

const app = () => window.go.main.App;

// parseMiniApp converts the wire shape (design as a JSON string) into MiniApp
// (design parsed into MiniDesign). A blank/invalid design degrades to empty.
function parseMiniApp(r: RawMiniApp): MiniApp {
  let design: MiniDesign = { components: [] };
  try {
    const d = JSON.parse(r.design || '{}');
    design = { title: d.title, components: Array.isArray(d.components) ? d.components : [] };
  } catch { /* keep empty */ }
  return { id: r.id, bot_id: r.bot_id, name: r.name, design };
}

export const api = {
  createProject: (name: string) => app().CreateProject(name),
  listProjects: () => app().ListProjects().then((p) => p ?? []),
  renameProject: (id: string, name: string) => app().RenameProject(id, name),
  deleteProject: (id: string) => app().DeleteProject(id),

  createBot: (projectID: string, title: string) => app().CreateBot(projectID, title),
  listBots: (projectID: string) => app().ListBots(projectID).then((b) => b ?? []),
  deleteBot: (id: string) => app().DeleteBot(id),
  exportBot: (id: string) => app().ExportBot(id),
  exportBotToFile: (id: string) => app().ExportBotToFile(id),
  openDocs: () => app().OpenDocs(),
  importBot: (projectID: string, raw: string) => app().ImportBot(projectID, raw),

  getCatalog: () => app().GetCatalog().then((c) => c ?? []),
  loadGraph: (id: string) => app().LoadGraph(id).then((s) => JSON.parse(s) as Bot),
  saveGraph: (bot: Bot) => app().SaveGraph(JSON.stringify(bot)),
  botStatus: (botID: string) => app().BotStatus(botID),
  botHasToken: (botID: string) => app().BotHasToken(botID),
  botAnalytics: (botID: string, days: number) => app().BotAnalytics(botID, days),
  getBotProfile: (botID: string): Promise<BotProfile> =>
    app().GetBotProfile(botID).then((s) => {
      const p = JSON.parse(s);
      return {
        name: p.name ?? '',
        description: p.description ?? '',
        short_description: p.short_description ?? '',
        commands: Array.isArray(p.commands) ? p.commands : [],
      } as BotProfile;
    }),
  setBotProfile: (botID: string, p: BotProfile) => app().SetBotProfile(botID, JSON.stringify(p)),
  setBotAvatar: (botID: string) => app().SetBotAvatar(botID),
  runBot: (botID: string) => app().RunBot(botID),
  stopBot: (botID: string) => app().StopBot(botID),

  sandboxStart: (botID: string) => app().SandboxStart(botID),
  sandboxSend: (sid: string, i: SandboxInput) =>
    app().SandboxSend(sid, i.kind, i.command ?? '', i.text ?? '', i.callback ?? '', i.webapp ?? '', i.payload ?? '', i.amount ?? 0)
      .then((s) => JSON.parse(s) as Effect[]),
  sandboxReset: (sid: string) => app().SandboxReset(sid),
  sandboxStop: (sid: string) => app().SandboxStop(sid),

  listMiniApps: (botID: string) => app().ListMiniApps(botID).then((m) => m ?? []),
  createMiniApp: (botID: string, name: string, design: MiniDesign) =>
    app().CreateMiniApp(botID, name, JSON.stringify(design)).then(parseMiniApp),
  getMiniApp: (id: string) => app().GetMiniApp(id).then(parseMiniApp),
  saveMiniApp: (id: string, name: string, design: MiniDesign) =>
    app().SaveMiniApp(id, name, JSON.stringify(design)),
  deleteMiniApp: (id: string) => app().DeleteMiniApp(id),

  authAvailable: () => app().AuthAvailable(),
  loggedIn: () => app().LoggedIn(),
  startCreateBot: (projectID: string, phone: string, password: string, name: string, username: string) =>
    app().StartCreateBot(projectID, phone, password, name, username),
  connectBot: (botID: string, phone: string, password: string, name: string, username: string) =>
    app().ConnectBot(botID, phone, password, name, username),
  submitLoginCode: (code: string) => app().SubmitLoginCode(code),
  logout: () => app().Logout(),
};

export const events = {
  on: (event: string, cb: (...data: any[]) => void) => window.runtime.EventsOn(event, cb),
  emit: (event: string, ...data: any[]) => window.runtime.EventsEmit(event, ...data),
};

// openExternal opens a URL in the user's default browser (not the webview).
export function openExternal(url: string) {
  window.runtime.BrowserOpenURL(url);
}

// copyText puts text on the clipboard, preferring the Wails runtime (always
// allowed in the webview) over the browser clipboard API.
export async function copyText(text: string): Promise<void> {
  try {
    await window.runtime.ClipboardSetText(text);
  } catch {
    await navigator.clipboard.writeText(text);
  }
}

// errMessage normalizes a rejected binding error (string or Error) to text the
// UI can show. ErrFreeLimit etc. arrive as plain strings from Go.
export function errMessage(e: unknown): string {
  if (typeof e === 'string') return e;
  if (e instanceof Error) return e.message;
  return String(e);
}
