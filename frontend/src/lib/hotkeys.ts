// Chord format matches ja-db: "Ctrl+Shift+P", modifiers in Ctrl, Alt, Shift
// order, single characters upper-cased, "Plus" for "+". Meta counts as Ctrl.
// Bindings in a shortcut string are separated by " / ".

const MODIFIER_KEYS = new Set(["Control", "Shift", "Alt", "Meta"]);
const MOD_ORDER = ["Ctrl", "Alt", "Shift"];
const GLYPHS: Record<string, string> = { "←": "ArrowLeft", "→": "ArrowRight", "↑": "ArrowUp", "↓": "ArrowDown" };

function keyName(key: string): string {
  if (key === " ") return "Space";
  if (key === "+") return "Plus";
  return key.length === 1 ? key.toUpperCase() : key;
}

/** The chord for a keydown, or null for a bare modifier press. */
export function chord(e: KeyboardEvent): string | null {
  if (MODIFIER_KEYS.has(e.key)) return null;
  const mods: string[] = [];
  if (e.ctrlKey || e.metaKey) mods.push("Ctrl");
  if (e.altKey) mods.push("Alt");
  if (e.shiftKey) mods.push("Shift");
  return [...mods, keyName(e.key)].join("+");
}

function normalise(step: string): string {
  const pieces = step.trim().split("+");
  const key = pieces.pop()!;
  const mods = MOD_ORDER.filter((m) => pieces.includes(m));
  return [...mods, keyName(GLYPHS[key] ?? key)].join("+");
}

export function parseShortcut(text?: string): string[] {
  if (!text) return [];
  return text.split(" / ").map(normalise).filter(Boolean);
}

/** "Ctrl+Plus" as "Ctrl++", "Ctrl+ArrowLeft" as "Ctrl+←". */
export function display(binding: string): string {
  const glyph = Object.entries(GLYPHS).find(([, name]) => binding.endsWith(`+${name}`) || binding === name);
  if (glyph) return binding.slice(0, binding.length - glyph[1].length) + glyph[0];
  return binding.replace(/\+Plus$/, "++");
}

/** Only a modifier-less key that would be typed is unusable as a binding. */
export function isBindable(c: string): boolean {
  return c.includes("+") || /^F\d{1,2}$/.test(c);
}
