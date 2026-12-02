// Shared reactive state. Svelte 5 deep-proxies a $state object, so components
// can mutate these fields directly and every reader updates.

import type { AuthInfo, Counts, EntityRef, Message, PropsTarget, Template } from "./types";
import { BrowserOpenURL } from "../../wailsjs/runtime/runtime";
import { portalUrl } from "./format";

export interface Toast {
  id: number;
  kind: "info" | "success" | "warn" | "error";
  text: string;
  detail?: string;
  action?: ToastAction;
  /** Times raised while on screen. */
  count: number;
  /** When its timer last started; a repeat or a resume restarts it. */
  at: number;
}

export interface ToastAction {
  label: string;
  run: () => void;
}

let nextToastId = 1;

/**
 * A repeat of a toast on screen bumps its count instead of stacking a copy, so
 * a failing loop cannot bury everything. The repeat moves to the front.
 */
function addToast(list: Toast[], t: Toast): Toast[] {
  const same = t.action
    ? undefined
    : list.find((o) => !o.action && o.kind === t.kind && o.text === t.text && o.detail === t.detail);
  if (!same) return [...list, t];
  return [...list.filter((o) => o !== same), { ...same, count: same.count + 1, at: t.at }];
}

/**
 * How long a toast stays, or null to stay until dismissed. Errors usually
 * carry a line worth reading; an action must still be there when looked for.
 */
export function toastLifetime(t: Toast): number | null {
  if (t.kind === "error" || t.action) return null;
  return t.kind === "warn" ? 8000 : 4000;
}

export const app = $state({
  auth: { signedIn: false, account: "", tenantId: "", logPath: "" } as AuthInfo,
  authChecked: false,

  selected: null as EntityRef | null,
  /** Tree context of the selection, for the breadcrumb and target pickers. */
  ctx: null as { subName: string; nsName: string; nsId: string } | null,
  counts: null as Counts | null,
  /** Properties of a namespace or topic, shown in place of the selection. */
  infoOnly: null as { target: PropsTarget; path: string[] } | null,
  /** False until Refresh is pressed for the current selection. */
  peeked: false,

  messages: [] as Message[],
  messagesLoading: false,
  /** Sequence number to peek from next; 0 means start at the head. */
  cursor: 0,
  exhausted: false,
  pageSize: 100,

  /** History only: opaque cursor for the next page, and the last load error. */
  historyCursor: "",
  historyError: "",
  /** Full documents read for the current history view, by audit id. */

  /** Sequence numbers ticked in the message list. */
  selectedSeqs: new Set<number>(),
  detail: null as Message | null,

  /** Sequence numbers this app currently holds a settleable lock on. */
  heldSeqs: new Set<number>(),

  /** Free-text filter applied client-side over the loaded page. */
  filter: "",

  templates: [] as Template[],
  busy: false,
  busyLabel: "",

  toasts: [] as Toast[],
});

export function toast(
  kind: Toast["kind"],
  text: string,
  detail?: string,
  action?: ToastAction,
): void {
  const entry: Toast = { id: nextToastId++, kind, text, detail, action, count: 1, at: Date.now() };
  app.toasts = addToast(app.toasts, entry);
}

export function dismissAllToasts(): void {
  app.toasts = [];
}

export function dismissToast(id: number): void {
  app.toasts = app.toasts.filter((t) => t.id !== id);
}

/** resetMessages clears the browsing state when the selected entity changes. */
export function resetMessages(): void {
  app.messages = [];
  app.cursor = 0;
  app.historyCursor = "";
  app.historyError = "";
  app.exhausted = false;
  app.selectedSeqs = new Set();
  app.heldSeqs = new Set();
  app.detail = null;
  app.filter = "";
  app.peeked = false;
}

/** withBusy serialises long operations and keeps the UI's busy state honest. */
export async function withBusy<T>(
  label: string,
  fn: () => Promise<T>,
): Promise<T> {
  app.busy = true;
  app.busyLabel = label;
  try {
    return await fn();
  } finally {
    app.busy = false;
    app.busyLabel = "";
  }
}

/** The tree node the main pane is showing, if any. */
export function currentTarget(): PropsTarget | null {
  if (app.infoOnly) return app.infoOnly.target;
  if (!app.selected || !app.ctx) return null;
  const { kind, topic, name } = app.selected;
  if (kind === "history") return { nsId: app.ctx.nsId, kind: "topic", topic: "", name: topic };
  return { nsId: app.ctx.nsId, kind, topic, name };
}

export function openInPortal(t: PropsTarget): void {
  const url = portalUrl(t);
  console.info("open in portal", url);
  BrowserOpenURL(url);
}
