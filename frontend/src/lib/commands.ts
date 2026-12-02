// The command registry. Every keyboard-reachable action has an id, a title and
// a default chord; users override chords in Settings (settings.hotkeys).
import { app, currentTarget } from "./state.svelte";
import { settings } from "./settings.svelte";
import { chord, parseShortcut } from "./hotkeys";

export interface CommandDef {
  id: string;
  title: string;
  /** Default bindings, " / " separated. */
  shortcut?: string;
  keywords?: string;
  /** Still fires while a dialog or palette is open. */
  overModals?: boolean;
  /** False hides it from the palette and makes the key a no-op (still claimed). */
  when?: () => boolean;
}

const signedIn = () => app.auth.signedIn;
const hasSelection = () => app.auth.signedIn && !!app.selected;
// History is read-only: nothing that touches a live entity applies to it.
const hasLiveSelection = () => hasSelection() && app.selected?.kind !== "history";

export const COMMANDS: CommandDef[] = [
  { id: "palette:go", title: "Go to…", shortcut: "Ctrl+P", keywords: "jump queue topic subscription navigate", overModals: true, when: signedIn },
  { id: "palette:run", title: "Run a command…", shortcut: "Ctrl+Shift+P", keywords: "palette actions", overModals: true },
  { id: "app:settings", title: "Settings", shortcut: "Ctrl+,", keywords: "preferences options theme font zoom animation hotkeys keyboard", overModals: true },
  { id: "messages:refresh", title: "Refresh messages", shortcut: "F5", keywords: "peek reload", when: hasSelection },
  { id: "messages:toggle-dlq", title: "Toggle Active / Dead-letter", shortcut: "Ctrl+Shift+D", keywords: "dlq queue", when: hasLiveSelection },
  { id: "tree:reload", title: "Reload tree", shortcut: "Ctrl+Shift+R", keywords: "sidebar cache refresh", when: signedIn },
  { id: "pane:left", title: "Toggle sidebar", shortcut: "Ctrl+B / Ctrl+←", keywords: "left pane panel show hide tree", when: signedIn },
  { id: "pane:right", title: "Toggle message detail", shortcut: "Ctrl+→ / Ctrl+Space", keywords: "right pane panel show hide body properties", when: hasSelection },
  { id: "sidebar:filter", title: "Focus sidebar filter", shortcut: "Ctrl+L", keywords: "search find", when: signedIn },
  { id: "azure:open", title: "Open in Azure portal", keywords: "portal browser link resource blade", when: () => !!currentTarget() },
  { id: "message:send", title: "Send message", shortcut: "Ctrl+Shift+M", keywords: "publish new", when: hasLiveSelection },
  { id: "zoom:in", title: "Zoom in", shortcut: "Ctrl+= / Ctrl+Plus / Ctrl+Shift+Plus", keywords: "font size bigger larger", overModals: true },
  { id: "zoom:out", title: "Zoom out", shortcut: "Ctrl+- / Ctrl+Shift+_", keywords: "font size smaller", overModals: true },
  { id: "zoom:reset", title: "Reset zoom", shortcut: "Ctrl+0", keywords: "font size default", overModals: true },
  { id: "toast:test", title: "Show test toasts", keywords: "notification debug demo info success warn error" },
  { id: "app:signout", title: "Sign out", keywords: "logout account", when: signedIn },
];

export const defaultBindings = (c: CommandDef) => parseShortcut(c.shortcut);

/** The user's chords if they set any, else the defaults. */
export function bindingsOf(c: CommandDef, overrides: Record<string, string[]> = settings.hotkeys): string[] {
  return overrides[c.id] ?? defaultBindings(c);
}

export const isEnabled = (c: CommandDef) => !c.when || c.when();

/** Other commands already holding `binding`. */
export function conflictsFor(id: string, binding: string, overrides = settings.hotkeys): CommandDef[] {
  return COMMANDS.filter((c) => c.id !== id && bindingsOf(c, overrides).includes(binding));
}

const handlers = new Map<string, () => void>();

export function registerHandlers(h: Record<string, () => void>): () => void {
  for (const [id, fn] of Object.entries(h)) handlers.set(id, fn);
  return () => {
    for (const id of Object.keys(h)) handlers.delete(id);
  };
}

export function runCommand(id: string): void {
  const def = COMMANDS.find((c) => c.id === id);
  if (!def || !isEnabled(def)) return;
  console.info("command", id);
  handlers.get(id)?.();
}

/** Returns true when the key was claimed. `blocked` is true while a dialog or palette is open. */
export function dispatchKey(e: KeyboardEvent, blocked: boolean): boolean {
  const c = chord(e);
  if (!c) return false;
  // Ctrl+← and friends move by word in a text field; leave them to it.
  if (isTyping(e.target) && /(Arrow\w+|Home|End)$/.test(c)) return false;
  const def = COMMANDS.find((cmd) => bindingsOf(cmd).includes(c));
  if (!def || (blocked && !def.overModals)) return false;
  // Claimed even when disabled so the webview's own meaning (F5 reload,
  // Ctrl+= page zoom) never runs.
  e.preventDefault();
  runCommand(def.id);
  return true;
}

function isTyping(t: EventTarget | null): boolean {
  if (!(t instanceof HTMLElement)) return false;
  if (t.isContentEditable || t.tagName === "TEXTAREA") return true;
  return t.tagName === "INPUT" && !["checkbox", "radio", "button"].includes((t as HTMLInputElement).type);
}
