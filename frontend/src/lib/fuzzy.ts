// Ranking for the Go to palette. fuzzysort scores; this adds a cutoff relative
// to the best hit so a strong match hides the scattered junk.

import fuzzysort from "fuzzysort";

/** Results scoring below best * RELATIVE_CUTOFF are dropped. */
const RELATIVE_CUTOFF = 0.5;
/** Nothing below this is worth showing, even if it is the best there is. */
const ABSOLUTE_FLOOR = 0.15;

export interface Scored<T> {
  item: T;
  score: number;
}

/** rankCandidates filters and ranks items against the query. Space separated
    terms each have to match. An empty query keeps input order. */
export function rankCandidates<T>(query: string, items: T[], text: (item: T) => string): Scored<T>[] {
  const q = query.trim();
  if (!q) return items.map((item) => ({ item, score: 0 }));

  const scored: Scored<T>[] = [];
  for (const item of items) {
    const m = fuzzysort.single(q, text(item));
    if (m) scored.push({ item, score: m.score });
  }
  // Array.prototype.sort is stable, so equal scores keep input order.
  scored.sort((a, b) => b.score - a.score);
  if (scored.length === 0) return scored;

  const cutoff = Math.max(ABSOLUTE_FLOOR, scored[0].score * RELATIVE_CUTOFF);
  return scored.filter((s) => s.score >= cutoff);
}

/** matchPositions returns the indices of `text` the query matched, for
    highlighting. Call it per rendered row, not per candidate. */
export function matchPositions(query: string, text: string): number[] {
  const q = query.trim();
  if (!q) return [];
  const m = fuzzysort.single(q, text);
  return m ? Array.from(m.indexes) : [];
}
