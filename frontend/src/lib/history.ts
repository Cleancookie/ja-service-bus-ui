// Audit history: read-only pages from the Cosmos audit log.
import * as api from "./api";
import { app, toast } from "./state.svelte";

const ACCESS_ERROR = /Built-in Data Reader/;

/** loadHistory reads the first page (reset) or the next one for the selected topic. */
export async function loadHistory(reset: boolean): Promise<void> {
  const sel = app.selected;
  const db = app.ctx?.nsName;
  if (!sel || sel.kind !== "history" || !db) return;

  app.messagesLoading = true;
  try {
    const page = await api.auditList(db, sel.topic, reset ? "" : app.historyCursor, app.pageSize);
    if (app.selected !== sel) return;
    const incoming = page.messages ?? [];
    app.messages = reset ? incoming : [...app.messages, ...incoming];
    app.historyCursor = page.cursor;
    app.exhausted = page.exhausted;
    app.historyError = "";
    app.peeked = true;
    if (reset) app.detail = incoming[0] ?? null;
  } catch (err) {
    if (app.selected !== sel) return;
    const text = api.errorText(err);
    app.historyError = text;
    app.peeked = true;
    if (!ACCESS_ERROR.test(text)) toast("error", "History failed", text);
  } finally {
    if (app.selected === sel) app.messagesLoading = false;
  }
}
