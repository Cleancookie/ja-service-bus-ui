// Theme ids, names and swatches mirror ja-database-ui (frontend/src/themes.ts).
// Colours live in src/themes.css as :root[data-theme="..."] blocks.
export interface Theme {
  id: string
  name: string
  /** One line on the mood, shown under the name. */
  note: string
  swatch: { bg: string; accent: string }
}

export const THEMES: Theme[] = [
  {
    id: 'sherbet',
    name: 'Sherbet',
    note: 'Warm paper and pastels',
    swatch: { bg: '#fbfaff', accent: '#7a68e8' },
  },
  {
    id: 'gruvbox-dark',
    name: 'Gruvbox Dark',
    note: 'Retro groove, warm and dim',
    swatch: { bg: '#282828', accent: '#fabd2f' },
  },
  {
    id: 'gruvbox-light',
    name: 'Gruvbox Light',
    note: 'The same hues on cream',
    swatch: { bg: '#fbf1c7', accent: '#96600e' },
  },
  {
    id: 'one-dark',
    name: 'One Dark',
    note: 'Cool blue-grey, editor classic',
    swatch: { bg: '#282c34', accent: '#61afef' },
  },
  {
    id: 'catppuccin-latte',
    name: 'Catppuccin Latte',
    note: 'Soft lavender paper, the light flavour',
    swatch: { bg: '#eff1f5', accent: '#8839ef' },
  },
  {
    id: 'catppuccin-frappe',
    name: 'Catppuccin Frappé',
    note: 'Muted blue-grey, the gentle dark',
    swatch: { bg: '#303446', accent: '#ca9ee6' },
  },
  {
    id: 'catppuccin-macchiato',
    name: 'Catppuccin Macchiato',
    note: 'Deeper slate, a dim middle ground',
    swatch: { bg: '#24273a', accent: '#c6a0f6' },
  },
  {
    id: 'catppuccin-mocha',
    name: 'Catppuccin Mocha',
    note: 'The darkest flavour, mauve on charcoal',
    swatch: { bg: '#1e1e2e', accent: '#cba6f7' },
  },
]

export const DEFAULT_THEME = 'one-dark'

/** The theme written as the bare `:root` block, and so the one with no attribute. */
const BARE_THEME = 'sherbet'

export function themeName(id: string): string {
  return THEMES.find((t) => t.id === id)?.name ?? id
}

/** Writes the attribute themes.css keys off. Persistence lives in settings.svelte.ts. */
export function applyTheme(id: string) {
  const known = THEMES.some((t) => t.id === id) ? id : DEFAULT_THEME;
  const root = document.documentElement;
  if (known === BARE_THEME) root.removeAttribute("data-theme");
  else root.setAttribute("data-theme", known);
}
