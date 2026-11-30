<script lang="ts">
  import { tick } from "svelte";
  import { entries, type Entry } from "./tree.svelte";
  import { matchPositions, rankCandidates } from "./fuzzy";
  import { listMove, moveIndex } from "./listNav";

  const MAX_ROWS = 200;

  interface Props {
    onpick: (entry: Entry) => void;
    onclose: () => void;
  }
  let { onpick, onclose }: Props = $props();

  // Snapshot on open so a background refresh cannot shift rows under the cursor.
  const all = entries();
  let query = $state("");
  let selected = $state(0);
  let list: HTMLDivElement | undefined = $state();
  let input: HTMLInputElement | undefined = $state();

  // autofocus only applies on page load, not to elements mounted later.
  $effect(() => input?.focus());

  let results = $derived(rankCandidates(query, all, (e) => e.path).slice(0, MAX_ROWS));

  $effect(() => {
    query;
    selected = 0;
  });

  async function move(to: number) {
    selected = to;
    await tick();
    list?.querySelector(`[data-index="${to}"]`)?.scrollIntoView({ block: "nearest" });
  }

  function onkeydown(e: KeyboardEvent) {
    const m = listMove(e, true);
    if (m) {
      e.preventDefault();
      move(moveIndex(m, selected, results.length));
    } else if (e.key === "Escape") {
      e.preventDefault();
      onclose();
    } else if (e.key === "Enter") {
      e.preventDefault();
      const hit = results[selected];
      if (hit) onpick(hit.item);
    }
  }

  /** parts splits text into runs of matched / unmatched characters. */
  function parts(text: string, q: string): { t: string; hit: boolean }[] {
    const set = new Set(matchPositions(q, text));
    const out: { t: string; hit: boolean }[] = [];
    for (let i = 0; i < text.length; i++) {
      const hit = set.has(i);
      const last = out[out.length - 1];
      if (last && last.hit === hit) last.t += text[i];
      else out.push({ t: text[i], hit });
    }
    return out;
  }
</script>

<div
  class="goto-scrim"
  role="presentation"
  onmousedown={(e) => e.target === e.currentTarget && onclose()}
>
  <div class="goto" role="dialog" aria-modal="true" aria-label="Go to">
    <div class="goto-head">
      <span class="goto-tag">Go to</span>
      <input
        bind:this={input}
        bind:value={query}
        {onkeydown}
        placeholder="Queue or subscription…"
        spellcheck="false"
        aria-label="Go to"
      />
    </div>
    <div class="goto-list" bind:this={list}>
      {#if results.length === 0}
        <div class="goto-empty">Nothing matches</div>
      {/if}
      {#each results as { item }, i (item.rowId)}
        <button
          class="goto-row"
          class:on={i === selected}
          data-index={i}
          onclick={() => onpick(item)}
          onmouseenter={() => (selected = i)}
        >
          <span class="kind {item.sel.kind}">{item.sel.kind === "queue" ? "Q" : "S"}</span>
          <span class="goto-path">
            {#each parts(item.path, query) as p}<span class:hit={p.hit}>{p.t}</span>{/each}
          </span>
        </button>
      {/each}
    </div>
  </div>
</div>
