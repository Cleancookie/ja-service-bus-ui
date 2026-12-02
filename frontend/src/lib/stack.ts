// The toast stack's geometry, ported from ja-db's toasts.ts. Pure, no DOM.

/** Cards visible behind the front one while collapsed. */
export const PEEK_LAYERS = 2;
/** How far each card behind the front one sticks out above it, in px. */
export const PEEK_PX = 10;
export const GAP_PX = 8;

export interface Card {
  y: number;
  scale: number;
  height: number;
  visible: boolean;
}

/**
 * Where each card sits, measured up from the stack's bottom. `heights` is
 * newest first. Collapsed, cards behind the front peek out a few pixels at the
 * front card's height; expanded, they sit in a column.
 */
export function stackLayout(heights: number[], expanded: boolean): { cards: Card[]; total: number } {
  const front = heights[0] ?? 0;
  let y = 0;
  const cards = heights.map((h, i) => {
    const card = expanded
      ? { y, scale: 1, height: h, visible: true }
      : { y: i * PEEK_PX, scale: 1 - i * 0.05, height: i === 0 ? h : front, visible: i <= PEEK_LAYERS };
    y += h + GAP_PX;
    return card;
  });
  const total = expanded
    ? Math.max(0, y - GAP_PX)
    : front + Math.min(heights.length - 1, PEEK_LAYERS) * PEEK_PX;
  return { cards, total };
}
