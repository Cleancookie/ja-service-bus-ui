<script lang="ts">
  // Read-only port of ja-db's JsonView.tsx. The tree is a flat list of visible
  // rows (jsonTree.ts) with one focused row, so the keyboard can walk it.
  import { tick } from "svelte";
  import { toast } from "./state.svelte";
  import { formatJson, jsonValueText, summarise } from "./json";
  import { initialOpen, treeKey, treeRows, treeRowsText, type TreeRow } from "./jsonTree";
  import { highlight } from "./highlight";

  // originals maps a row path to the source value it could not be parsed from.
  let { value, originals }: { value: unknown; originals?: Map<string, unknown> } = $props();

  const ORIGINAL_PREVIEW = 20;
  const originalText = (v: unknown) => (typeof v === "string" ? v : JSON.stringify(v));
  let expanded = $state<Set<string>>(new Set());

  let menu = $state<{ x: number; y: number; row: TreeRow } | null>(null);

  // Re-seeded when the document changes, so a new message opens at its own defaults.
  let open = $state<Set<string>>(new Set());
  let focusPath = $state("$");
  $effect.pre(() => {
    open = initialOpen(value);
    focusPath = "$";
    menu = null;
    expanded = new Set();
  });

  let rows = $derived(treeRows(value, open));
  let index = $derived(Math.max(0, rows.findIndex((r) => r.path === focusPath)));
  let focused = $derived(rows[index]);

  let tree = $state<HTMLDivElement>();
  const rowId = (i: number) => `json-row-${i}`;

  function toggle(path: string, to: boolean) {
    if (open.has(path) === to) return;
    const next = new Set(open);
    if (to) next.add(path);
    else next.delete(path);
    open = next;
  }

  function focusRow(row: TreeRow) {
    focusPath = row.path;
    tree?.focus({ preventScroll: true });
  }

  async function scrollToFocus() {
    await tick();
    document.getElementById(rowId(index))?.scrollIntoView({ block: "nearest" });
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === "Enter" && focused.container) {
      e.preventDefault();
      toggle(focused.path, !focused.open);
      return;
    }
    const step = treeKey(e, rows, index);
    if (!step) return;
    e.preventDefault();
    if ("focus" in step) {
      focusPath = rows[step.focus].path;
      void scrollToFocus();
    } else toggle("open" in step ? step.open : step.close, "open" in step);
  }

  function onclick(row: TreeRow) {
    // A drag that selected text ends in a click; it must not fold the row.
    if (window.getSelection()?.toString()) return;
    focusRow(row);
    if (row.container) toggle(row.path, !row.open);
  }

  // A selection across rows copies as indented key: value lines; within one
  // row the browser's copy is already right.
  function oncopy(e: ClipboardEvent) {
    const sel = window.getSelection();
    const rowAt = (n: Node | null | undefined) =>
      (n instanceof Element ? n : n?.parentElement)?.closest("[data-item]");
    const range = sel?.rangeCount ? sel.getRangeAt(0) : null;
    const [from, to] = [rowAt(range?.startContainer)?.id, rowAt(range?.endContainer)?.id].map((id) =>
      rows.findIndex((_, i) => rowId(i) === id),
    );
    if (from < 0 || to < 0 || from === to) return;
    e.preventDefault();
    e.clipboardData?.setData("text/plain", treeRowsText(rows.slice(from, to + 1)));
  }

  function openMenu(e: MouseEvent, row: TreeRow) {
    e.preventDefault();
    focusPath = row.path;
    menu = { x: e.clientX, y: e.clientY, row };
  }

  async function copy(text: string, what: string) {
    menu = null;
    try {
      await navigator.clipboard.writeText(text);
      toast("success", `Copied ${what}`);
    } catch {
      toast("error", "Clipboard is not available");
    }
  }
</script>

<svelte:window onclick={() => (menu = null)} onblur={() => (menu = null)} />

<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div
  bind:this={tree}
  class="json-tree"
  role="tree"
  aria-label="JSON document"
  tabindex="0"
  aria-activedescendant={rowId(index)}
  {onkeydown}
  {oncopy}
  use:highlight
>
  {#each rows as row, i (row.path)}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      id={rowId(i)}
      class="json-row"
      role="treeitem"
      tabindex="-1"
      aria-level={row.depth + 1}
      aria-expanded={row.container ? row.open : undefined}
      aria-selected={i === index}
      data-item
      data-highlight={i === index || undefined}
      onclick={() => onclick(row)}
      oncontextmenu={(e) => openMenu(e, row)}
    >
      {#each { length: row.depth } as _, d (d)}
        <span class="json-guide" aria-hidden="true"></span>
      {/each}
      <span class="json-twisty" aria-hidden="true">{row.container ? (row.open ? "▾" : "▸") : ""}</span>
      {#if row.name !== null}<span class="json-key">{row.name}:</span>{/if}
      <span class="json-val">
        {#if originals?.has(row.path)}
          {@const text = originalText(originals.get(row.path))}
          <span
            class="json-unparsed"
            role="button"
            tabindex="-1"
            title={`Could not parse - original value:\n${text}`}
            onclick={(e) => {
              e.stopPropagation();
              expanded = new Set(expanded).add(row.path);
            }}
            onkeydown={() => {}}
          >
            ⚠ {expanded.has(row.path) || text.length <= ORIGINAL_PREVIEW
              ? text
              : `${text.slice(0, ORIGINAL_PREVIEW)}… (${text.length} chars, click to view all)`}
          </span>
        {:else if row.container}
          <span class="json-faint">{summarise(row.value)}</span>
        {:else if row.kind === "null"}
          <span class="json-null">null</span>
        {:else if row.kind === "string"}
          <span class="json-str">{row.value as string}</span>
        {:else}
          <span class="json-num">{String(row.value)}</span>
        {/if}
      </span>
    </div>
  {/each}
</div>

{#if menu}
  {@const r = menu.row}
  <div class="ctx-menu" role="menu" style="left:{menu.x}px; top:{menu.y}px">
    <button role="menuitem" disabled={r.name === null} onclick={() => copy(r.name ?? "", "key")}>Copy key</button>
    <button role="menuitem" onclick={() => copy(r.path, "key path")}>Copy key path</button>
    <button role="menuitem" onclick={() => copy(jsonValueText(r.value), "value")}>Copy value</button>
    {#if originals?.has(r.path)}
      <button role="menuitem" onclick={() => copy(originalText(originals.get(r.path)), "original value")}>
        Copy original value
      </button>
    {/if}
    <button
      role="menuitem"
      disabled={formatJson(r.value) === jsonValueText(r.value)}
      onclick={() => copy(formatJson(r.value), "value as JSON")}
    >
      Copy value as JSON
    </button>
  </div>
{/if}
