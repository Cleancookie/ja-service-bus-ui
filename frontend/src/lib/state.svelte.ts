// Shared reactive state. Svelte 5 deep-proxies a $state object, so components
// can mutate these fields directly and every reader updates.

import type { AuthInfo, Counts, EntityRef, Message, Template } from "./types";

export interface Toast {
  id: number;
  kind: "info" | "success" | "warn" | "error";
  text: string;
  detail?: string;
  action?: ToastAction;
}

export interface ToastAction {
  label: string;
  run: () => void;
}

let nextToastId = 1;

export const app = $state({
  auth: { signedIn: false, account: "", tenantId: "", logPath: "" } as AuthInfo,
  authChecked: false,

  selected: null as EntityRef | null,
  /** Tree context of the selection, for the breadcrumb and target pickers. */
  ctx: null as { subName: string; nsName: string; nsId: string } | null,
  counts: null as Counts | null,
  /** False until Refresh is pressed for the current selection. */
  peeked: false,

  messages: [] as Message[],
  messagesLoading: false,
  /** Sequence number to peek from next; 0 means start at the head. */
  cursor: 0,
  exhausted: false,
  pageSize: 100,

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
  const entry: Toast = { id: nextToastId++, kind, text, detail, action };
  app.toasts.push(entry);

  // Errors stay until dismissed: they usually carry a line worth reading.
  // Actionable toasts stay too, so the button is still there when the user looks.
  if (kind !== "error" && !action) {
    setTimeout(() => dismissToast(entry.id), kind === "warn" ? 8000 : 4000);
  }
}

export function dismissToast(id: number): void {
  const i = app.toasts.findIndex((t) => t.id === id);
  if (i >= 0) app.toasts.splice(i, 1);
}

/** resetMessages clears the browsing state when the selected entity changes. */
export function resetMessages(): void {
  app.messages = [];
  app.cursor = 0;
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
