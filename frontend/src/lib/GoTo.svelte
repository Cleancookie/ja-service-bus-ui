<script lang="ts">
  import { highlight } from "./highlight";
  import { tick } from "svelte";
  import { entries, type Entry } from "./tree.svelte";
  import { matchPositions, rankCandidates } from "./fuzzy";
  import { listMove, moveIndex } from "./listNav";
  import { THEMES } from "./themes.svelte";
  import { settings, updateSettings } from "./settings.svelte";
  import { COMMANDS, bindingsOf, isEnabled } from "./commands";
  import { display } from "./hotkeys";

  const MAX_ROWS = 200;

  interface Props {
    /** "go" jumps to queues and subscriptions; "run" lists commands and themes. */
    mode: "go" | "run";
    onpick: (entry: Entry) => void;
    onrun: (id: string) => void;
    onclose: () => void;
  }
  let { mode, onpick, onrun, onclose }: Props = $props();

  // Snapshot on open so a background refresh cannot shift rows under the cursor.
  // svelte-ignore state_referenced_locally
  const all = mode === "go" ? entries() : [];
  let query = $state("");
  let selected = $state(0);
  let list: HTMLDivElement | undefined = $state();
  let input: HTMLInputElement | undefined = $state();

  // autofocus only applies on page load, not to elements mounted later.
  $effect(() => input?.focus());

  type Row =
    | { kind: "entry"; path: string; rowId: string; entry: Entry }
    | { kind: "theme"; path: string; rowId: string; id: string; accent: string }
    | { kind: "command"; path: string; rowId: string; id: string; keys: string };

  // svelte-ignore state_referenced_locally
  const rows: Row[] =
    mode === "go"
      ? all.map((entry): Row => ({ kind: "entry", path: entry.path, rowId: entry.rowId, entry }))
      : [
          ...COMMANDS.filter((c) => c.id !== "palette:run" && isEnabled(c)).map(
            (c): Row => ({ kind: "command", path: c.title, rowId: `cmd:${c.id}`, id: c.id, keys: bindingsOf(c).map(display).join(" / ") }),
          ),
          ...THEMES.map((t): Row => ({ kind: "theme", path: `Theme: ${t.name}`, rowId: `theme:${t.id}`, id: t.id, accent: t.swatch.accent })),
        ];

  let results = $derived(rankCandidates(query, rows, (r) => r.path).slice(0, MAX_ROWS));

  function run(row: Row) {
    if (row.kind === "entry") return onpick(row.entry);
    if (row.kind === "command") return onrun(row.id);
    updateSettings({ theme: row.id });
    onclose();
  }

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
      if (hit) run(hit.item);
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
      <span class="goto-tag">{mode === "go" ? "Go to" : "Run"}</span>
      <input
        bind:this={input}
        bind:value={query}
        {onkeydown}
        placeholder={mode === "go" ? "Queue or subscription…" : "Command or theme…"}
        spellcheck="false"
        aria-label={mode === "go" ? "Go to" : "Run a command"}
      />
    </div>
    <div class="goto-list" bind:this={list} use:highlight>
      {#if results.length === 0}
        <div class="goto-empty">Nothing matches</div>
      {/if}
      {#each results as { item }, i (item.rowId)}
        <button
          class="goto-row"
          data-item
          data-highlight={i === selected || undefined}
          data-index={i}
          onclick={() => run(item)}
          onmouseenter={() => (selected = i)}
        >
          {#if item.kind === "entry"}
            <span class="kind {item.entry.sel.kind}">{item.entry.sel.kind === "queue" ? "Q" : item.entry.sel.kind === "history" ? "🕘" : "S"}</span>
          {:else if item.kind === "command"}
            <span class="kind">⌘</span>
          {:else}
            <span class="swatch" style="background:{item.accent}"></span>
          {/if}
          <span class="goto-path">
            {#each parts(item.path, query) as p}<span class:hit={p.hit}>{p.t}</span>{/each}
          </span>
          {#if item.kind === "theme" && settings.theme === item.id}<span class="goto-kbd">current</span>{/if}
          {#if item.kind === "command" && item.keys}<span class="goto-kbd">{item.keys}</span>{/if}
        </button>
      {/each}
    </div>
  </div>
</div>
