// Settings live in Go (settings.json, same shape as ja-db). A localStorage
// mirror is only for first paint, so the right theme and zoom show before the
// bridge answers.
import * as Wails from "../../wailsjs/go/main/App";
import { DEFAULT_THEME, THEMES, applyTheme } from "./themes.svelte";
import { toast } from "./state.svelte";

export interface Settings {
  theme: string;
  fontSizePx: number;
  /** null follows the OS reduced-motion preference. */
  animationScale: number | null;
  /** Command id to chords; absent keeps defaults, [] means unbound. */
  hotkeys: Record<string, string[]>;
  sidebarWidthPx: number;
  detailWidthPx: number;
  sidebarHidden: boolean;
  detailHidden: boolean;
  /** Cosmos account with the message audit log; empty hides the History nodes. */
  auditCosmosEndpoint: string;
}

/** Dragged pane widths in px. Mirrored in internal/config/settings.go clamp(). */
export const PANE_LIMITS = {
  sidebarWidthPx: { min: 180, max: 560, default: 300 },
  detailWidthPx: { min: 320, max: 1200, default: 520 },
} as const;
export type PaneWidthField = keyof typeof PANE_LIMITS;

export const AUDIT_ENDPOINT_DEFAULT = "https://tal-audit-log-production.documents.azure.com:443/";
export const FONT_DEFAULT = 16;
export const FONT_MIN = 10;
export const FONT_MAX = 28;
export const ANIMATION_SCALES = [null, 0, 0.25, 0.5, 1, 1.5, 2, 4] as const;

const MIRROR_KEY = "ja-settings";
const LEGACY_THEME_KEY = "ja-theme";

const defaults = (): Settings => ({
  theme: DEFAULT_THEME,
  fontSizePx: FONT_DEFAULT,
  animationScale: null,
  hotkeys: {},
  sidebarWidthPx: PANE_LIMITS.sidebarWidthPx.default,
  detailWidthPx: PANE_LIMITS.detailWidthPx.default,
  sidebarHidden: false,
  detailHidden: false,
  auditCosmosEndpoint: AUDIT_ENDPOINT_DEFAULT,
});

function sane(raw: Partial<Settings> | null | undefined): Settings {
  const d = defaults();
  const s = { ...d, ...(raw ?? {}) };
  if (!THEMES.some((t) => t.id === s.theme)) s.theme = d.theme;
  if (!(s.fontSizePx >= FONT_MIN && s.fontSizePx <= FONT_MAX)) s.fontSizePx = d.fontSizePx;
  s.fontSizePx = Math.round(s.fontSizePx);
  if (s.animationScale != null && !(s.animationScale >= 0 && s.animationScale <= 4)) s.animationScale = null;
  s.hotkeys = s.hotkeys && typeof s.hotkeys === "object" ? s.hotkeys : {};
  for (const [field, l] of Object.entries(PANE_LIMITS) as [PaneWidthField, (typeof PANE_LIMITS)[PaneWidthField]][]) {
    if (!(s[field] >= l.min && s[field] <= l.max)) s[field] = l.default;
  }
  s.sidebarHidden = !!s.sidebarHidden;
  s.detailHidden = !!s.detailHidden;
  s.auditCosmosEndpoint = typeof s.auditCosmosEndpoint === "string" ? s.auditCosmosEndpoint.trim() : d.auditCosmosEndpoint;
  return s;
}

function readMirror(): Settings {
  try {
    const m = localStorage.getItem(MIRROR_KEY);
    if (m) return sane(JSON.parse(m));
    const legacy = localStorage.getItem(LEGACY_THEME_KEY);
    if (legacy) return sane({ theme: legacy });
  } catch {
    // storage unavailable: defaults
  }
  return defaults();
}

function writeMirror(s: Settings) {
  try {
    localStorage.setItem(MIRROR_KEY, JSON.stringify(s));
  } catch {
    // not mirrored; the Go file is the source of truth
  }
}

export const settings = $state<Settings>(readMirror());

/** Whether animations are off, so script-driven motion can skip itself. */
export function motionScale(s: number | null): number {
  if (s != null) return s;
  return window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ? 0 : 1;
}

/** Pushes settings onto <html>, where the CSS reads them. Everything is rem, so font size is zoom. */
export function applyAppearance(s: Settings = settings) {
  const root = document.documentElement;
  root.style.fontSize = `${s.fontSizePx}px`;
  const k = motionScale(s.animationScale);
  root.style.setProperty("--motion", String(k));
  root.dataset.motion = k === 0 ? "off" : "on";
  applyTheme(s.theme);
}

/** Reads settings.json, migrating the old localStorage theme once. */
export async function loadSettings(): Promise<void> {
  try {
    const fromGo = sane((await Wails.GetSettings()) as unknown as Settings);
    let legacy: string | null = null;
    try {
      legacy = localStorage.getItem(LEGACY_THEME_KEY);
    } catch {
      // ignore
    }
    Object.assign(settings, fromGo);
    if (legacy && THEMES.some((t) => t.id === legacy) && legacy !== settings.theme) {
      settings.theme = legacy;
      console.info("migrated legacy ja-theme to settings.json", legacy);
      await persist();
    }
    try {
      localStorage.removeItem(LEGACY_THEME_KEY);
    } catch {
      // ignore
    }
    writeMirror(settings);
    applyAppearance();
  } catch (err) {
    console.warn("settings load failed, using mirror", err);
  }
}

async function persist() {
  try {
    await Wails.SaveSettings($state.snapshot(settings) as never);
  } catch (err) {
    toast("error", "Could not save settings", String(err));
  }
}

/** Applies a change live. Pass persist=false while dragging, then save on release. */
export function updateSettings(patch: Partial<Settings>, save = true) {
  Object.assign(settings, patch);
  writeMirror(settings);
  applyAppearance();
  if (save) void persist();
}

// --- zoom -------------------------------------------------------------------

export const hud = $state({ text: "" });
let hudTimer: ReturnType<typeof setTimeout> | undefined;

export const zoomPercent = (px = settings.fontSizePx) => Math.round((px / FONT_DEFAULT) * 100);

function showHud(text: string) {
  hud.text = text;
  clearTimeout(hudTimer);
  hudTimer = setTimeout(() => (hud.text = ""), 1200);
}

export function zoomTo(px: number) {
  const next = Math.min(FONT_MAX, Math.max(FONT_MIN, px));
  if (next !== settings.fontSizePx) updateSettings({ fontSizePx: next });
  showHud(`Zoom ${zoomPercent(next)}%`);
}

export const zoomBy = (delta: number) => zoomTo(settings.fontSizePx + delta);
export const zoomReset = () => zoomTo(FONT_DEFAULT);
