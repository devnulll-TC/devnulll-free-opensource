// collectVariables scans the bot graph for variables the user has defined, so
// templatable fields can offer them for one-click insertion instead of making
// the user remember and type `{{var.x}}` by hand.
//
// Sources match the catalog (internal/catalog/catalog.go): blocks that save a
// value under a variable NAME. We also expose the always-available user.* fields
// resolved by the engine (internal/transport/botapi/botapi.go userCtx).
import type { NodeData } from './types';

export type VarKind = 'var' | 'user';

export interface VarInfo {
  token: string; // what gets inserted, e.g. "{{var.score}}"
  label: string; // what the picker shows, e.g. "score"
  kind: VarKind;
}

// nodeType -> field name(s) that hold a single variable name (string fields).
const VAR_NAME_FIELDS: Record<string, string[]> = {
  set_variable: ['name'],
  collect_input: ['var_name'],
  list_op: ['save_to'],
  trigger_command: ['payload_var'],
  trigger_callback: ['save_var'],
  trigger_web_app_data: ['save_var'],
};

// user.* fields the engine always provides (botapi userCtx).
const USER_FIELDS = ['first_name', 'last_name', 'username', 'id'];

type GraphNodeLike = { data: { nodeType: string; fields: NodeData } };

export function collectVariables(nodes: GraphNodeLike[]): VarInfo[] {
  const names = new Set<string>();
  const addName = (v: unknown) => {
    if (typeof v === 'string' && v.trim()) names.add(v.trim());
  };

  for (const n of nodes) {
    const fields = n.data?.fields ?? {};
    for (const key of VAR_NAME_FIELDS[n.data?.nodeType] ?? []) addName(fields[key]);
    // http_request stores JSON-path -> variable as a keyvalue map; the values
    // (right-hand side) are variable names.
    if (n.data?.nodeType === 'http_request') {
      const kv = fields['save_to'];
      if (kv && typeof kv === 'object') for (const val of Object.values(kv)) addName(val);
    }
  }

  const out: VarInfo[] = [];
  for (const name of [...names].sort()) out.push({ token: `{{var.${name}}}`, label: name, kind: 'var' });
  for (const u of USER_FIELDS) out.push({ token: `{{user.${u}}}`, label: `user.${u}`, kind: 'user' });
  return out;
}
