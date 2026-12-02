// Azure resource tree, loaded eagerly in parallel and kept in memory keyed by
// node id. Expansion is display only. Ids:
//   s|<subscriptionId>   n|<namespaceId>   t|<namespaceId>|<topic>

import * as api from "./api";
import { toast } from "./state.svelte";
import type { AzSubscription, Entities, EntityNode, NamespaceInfo } from "./types";

const STORE_KEY = "ja-service-bus-ui.expanded";

function loadExpanded(): Record<string, true> {
  try {
    const raw = localStorage.getItem(STORE_KEY);
    const ids: string[] = raw ? JSON.parse(raw) : [];
    return Object.fromEntries(ids.map((id) => [id, true as const]));
  } catch {
    return {};
  }
}

function saveExpanded(): void {
  try {
    localStorage.setItem(STORE_KEY, JSON.stringify(Object.keys(tree.expanded)));
  } catch {
    /* storage unavailable: tree just starts collapsed next time */
  }
}

export const tree = $state({
  subs: null as AzSubscription[] | null,
  namespaces: {} as Record<string, NamespaceInfo[]>,
  entities: {} as Record<string, Entities>,
  topicSubs: {} as Record<string, EntityNode[]>,
  /** Namespace short names that have an audit database (one listing per session). */
  audited: {} as Record<string, true>,
  loading: {} as Record<string, boolean>,
  errors: {} as Record<string, string>,
  expanded: loadExpanded(),
  progress: { done: 0, total: 0 },
});

const ROOT = "root";

export function isLoaded(id: string): boolean {
  const [kind, a, b] = id.split("|");
  if (kind === "s") return a in tree.namespaces;
  if (kind === "n") return a in tree.entities;
  return `${a}|${b}` in tree.topicSubs;
}

export async function loadNode(id: string): Promise<void> {
  tree.loading[id] = true;
  delete tree.errors[id];
  try {
    const [kind, a, b] = id.split("|");
    if (id === ROOT) tree.subs = await api.listSubscriptions();
    else if (kind === "s") tree.namespaces[a] = await api.listNamespaces(a);
    else if (kind === "n") tree.entities[a] = await api.listEntities(a);
    else tree.topicSubs[`${a}|${b}`] = await api.listTopicSubscriptions(a, b);
  } catch (err) {
    tree.errors[id] = api.errorText(err);
  } finally {
    delete tree.loading[id];
  }
}

export const loadRoot = () => loadNode(ROOT);

export function toggle(id: string): void {
  if (tree.expanded[id]) {
    delete tree.expanded[id];
  } else {
    tree.expanded[id] = true;
    if (!isLoaded(id) && !tree.loading[id]) loadNode(id);
  }
  saveExpanded();
}

const CONCURRENCY = 8;
let slots = CONCURRENCY;
const waiting: (() => void)[] = [];

async function limited(id: string): Promise<void> {
  if (slots === 0) await new Promise<void>((r) => waiting.push(r));
  else slots--;
  try {
    await loadNode(id);
  } finally {
    tree.progress.done++;
    const next = waiting.shift();
    if (next) next();
    else slots++;
  }
}

/** load fetches a node, then all its descendants in parallel. Parents load
    before children because the backend needs a namespace listed first. */
async function load(id: string): Promise<void> {
  tree.progress.total++;
  await limited(id);
  await Promise.all(children(id).map(load));
}

function children(id: string): string[] {
  const [kind, a] = id.split("|");
  if (id === ROOT) return (tree.subs ?? []).map((s) => `s|${s.id}`);
  if (kind === "s") return (tree.namespaces[a] ?? []).map((n) => `n|${n.id}`);
  if (kind === "n") return (tree.entities[a]?.topics ?? []).map((t) => `t|${a}|${t.name}`);
  return [];
}

/** restore eagerly loads the whole tree so the filter can search everything.
    Cache hits make repeat launches near instant. */
export async function restore(): Promise<void> {
  tree.progress = { done: 0, total: 0 };
  const start = performance.now();
  await Promise.all([load(ROOT), loadAudited()]);
  console.info(`tree loaded: ${tree.progress.done} lists in ${Math.round(performance.now() - start)}ms`);
}

async function loadAudited(): Promise<void> {
  try {
    tree.audited = Object.fromEntries((await api.auditDatabases()).map((db) => [db, true as const]));
  } catch (err) {
    console.warn("audit database listing failed", err);
    toast("warn", "Audit history unavailable", api.errorText(err));
  }
}

export const treeLoading = () => tree.progress.done < tree.progress.total;

export async function reload(): Promise<void> {
  await api.clearCache();
  tree.namespaces = {};
  tree.entities = {};
  tree.topicSubs = {};
  tree.audited = {};
  await restore();
}

export const rootError = () => tree.errors[ROOT] ?? "";
export const rootLoading = () => !!tree.loading[ROOT];

export function findNamespace(nsId: string): NamespaceInfo | undefined {
  for (const list of Object.values(tree.namespaces)) {
    const hit = list.find((n) => n.id === nsId);
    if (hit) return hit;
  }
}

/** targetOptions lists what accepts messages in a namespace: queues and topics. */
export function targetOptions(nsId: string): { value: string; label: string }[] {
  const e = tree.entities[nsId];
  return [
    ...(e?.topics ?? []).map((t) => ({ value: t.name, label: `${t.name} (topic)` })),
    ...(e?.queues ?? []).map((q) => ({ value: q.name, label: `${q.name} (queue)` })),
  ];
}

export interface Selection {
  subId: string;
  nsId: string;
  kind: "queue" | "subscription" | "history";
  topic: string;
  name: string;
}

/** A selectable queue or topic subscription. `path` is the one display string
    used by the palette, breadcrumb, titlebar and sidebar filter. */
export interface Entry {
  parts: string[];
  path: string;
  sel: Selection;
  /** Sidebar row id, for scrolling into view. */
  rowId: string;
  /** Ancestor node ids to open so the row is visible. */
  expand: string[];
}

export const PATH_SEP = " / ";

/** Label of a topic's audit-history leaf. */
export const HISTORY = "History";

/** entries lists every loaded queue and topic subscription. */
export function entries(): Entry[] {
  const out: Entry[] = [];
  for (const s of tree.subs ?? []) {
    for (const ns of tree.namespaces[s.id] ?? []) {
      const nsOpen = [`s|${s.id}`, `n|${ns.id}`];
      const add = (kind: Selection["kind"], topic: string, name: string, rowId: string, expand: string[]) => {
        const parts = [s.name, ns.name, ...(topic ? [topic] : []), name];
        out.push({
          parts,
          path: parts.join(PATH_SEP),
          sel: { subId: s.id, nsId: ns.id, kind, topic, name },
          rowId,
          expand,
        });
      };
      const ent = tree.entities[ns.id];
      for (const q of ent?.queues ?? []) add("queue", "", q.name, `q|${ns.id}|${q.name}`, nsOpen);
      for (const t of ent?.topics ?? []) {
        for (const u of tree.topicSubs[`${ns.id}|${t.name}`] ?? []) {
          add("subscription", t.name, u.name, `u|${ns.id}|${t.name}|${u.name}`, [...nsOpen, `t|${ns.id}|${t.name}`]);
        }
        if (tree.audited[ns.name]) {
          add("history", t.name, HISTORY, `h|${ns.id}|${t.name}`, [...nsOpen, `t|${ns.id}|${t.name}`]);
        }
      }
    }
  }
  return out;
}

/** Row the sidebar should scroll to; the sidebar clears it once done. */
export const reveal = $state({ rowId: "" });

/** revealEntry opens an entry's ancestors and asks the sidebar to scroll to it. */
export function revealEntry(e: Entry): void {
  for (const id of e.expand) tree.expanded[id] = true;
  saveExpanded();
  reveal.rowId = e.rowId;
}
