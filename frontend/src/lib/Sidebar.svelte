<script lang="ts">
  import { app, openInPortal, toast } from "./state.svelte";
  import { ClipboardSetText } from "../../wailsjs/runtime/runtime";
  import { tick } from "svelte";
  import { highlight } from "./highlight";
  import {
    tree, toggle, loadNode, reload, rootError, rootLoading, treeLoading, reveal, HISTORY, PATH_SEP,
    type Selection,
  } from "./tree.svelte";
  import type { PropsTarget } from "./types";

  interface Props {
    onselect: (sel: Selection) => void;
    onproperties: (target: PropsTarget, path: string[], sel?: Selection) => void;
  }
  let { onselect, onproperties }: Props = $props();

  type Row = {
    id: string;
    depth: number;
    type: "sub" | "ns" | "queue" | "topic" | "subscription" | "history" | "loading" | "error";
    label: string;
    expandable: boolean;
    open: boolean;
    retry?: string;
    sel?: Selection;
    path?: string[];
    target?: PropsTarget;
  };

  let filter = $state("");
  let reloading = $state(false);
  let terms = $derived(filter.trim().toLowerCase().split(/\s+/).filter(Boolean));
  let needle = $derived(terms.length > 0);
  // Matched against the full path, so a node's descendants (whose paths contain
  // its name) match whenever it does and stay visible under it.
  const hit = (...path: string[]) => {
    const p = path.join(PATH_SEP).toLowerCase();
    return terms.every((t) => p.includes(t));
  };

  function status(id: string, depth: number): Row[] {
    if (tree.loading[id]) {
      return [{ id: `${id}|l`, depth, type: "loading", label: "Loading…", expandable: false, open: false }];
    }
    if (tree.errors[id]) {
      return [{ id: `${id}|e`, depth, type: "error", label: tree.errors[id], expandable: false, open: false, retry: id }];
    }
    return [];
  }

  // A node is kept when its path matches or any loaded descendant does; a kept
  // ancestor of a match opens itself while filtering.
  function node(id: string, base: Row, kids: Row[] | undefined, ...path: string[]): Row[] {
    const kept = kids ?? [];
    const keep = hit(...path) || (needle && kept.length > 0);
    if (!keep) return [];
    const open = !!tree.expanded[id] || (needle && kept.length > 0);
    return [{ ...base, open, path }, ...(open ? [...status(id, base.depth + 1), ...kept] : [])];
  }

  function build(): Row[] {
    const out: Row[] = [];
    for (const s of tree.subs ?? []) {
      const sid = `s|${s.id}`;
      const nsRows: Row[] = [];
      for (const ns of tree.namespaces[s.id] ?? []) {
        const nid = `n|${ns.id}`;
        const ent = tree.entities[ns.id];
        const entRows: Row[] = [];
        const mk = (kind: Selection["kind"], topic: string, name: string): Selection => ({
          subId: s.id, nsId: ns.id, kind, topic, name,
        });
        for (const q of ent?.queues ?? []) {
          if (!hit(s.name, ns.name, q.name)) continue;
          entRows.push({
            id: `q|${ns.id}|${q.name}`, depth: 3, type: "queue", label: q.name,
            expandable: false, open: false, sel: mk("queue", "", q.name),
            path: [s.name, ns.name, q.name], target: { nsId: ns.id, kind: "queue", topic: "", name: q.name },
          });
        }
        for (const t of ent?.topics ?? []) {
          const tid = `t|${ns.id}|${t.name}`;
          const subs: Row[] = [];
          for (const u of tree.topicSubs[`${ns.id}|${t.name}`] ?? []) {
            if (!hit(s.name, ns.name, t.name, u.name)) continue;
            subs.push({
              id: `u|${ns.id}|${t.name}|${u.name}`, depth: 4, type: "subscription", label: u.name,
              expandable: false, open: false, sel: mk("subscription", t.name, u.name),
              path: [s.name, ns.name, t.name, u.name], target: { nsId: ns.id, kind: "subscription", topic: t.name, name: u.name },
            });
          }
          if (tree.audited[ns.name] && hit(s.name, ns.name, t.name, HISTORY)) {
            subs.push({
              id: `h|${ns.id}|${t.name}`, depth: 4, type: "history", label: HISTORY,
              expandable: false, open: false, sel: mk("history", t.name, HISTORY),
              path: [s.name, ns.name, t.name, HISTORY], target: { nsId: ns.id, kind: "topic", topic: "", name: t.name },
            });
          }
          entRows.push(...node(tid, { id: tid, depth: 3, type: "topic", label: t.name, expandable: true, open: false, target: { nsId: ns.id, kind: "topic", topic: "", name: t.name } }, subs, s.name, ns.name, t.name));
        }
        nsRows.push(...node(nid, { id: nid, depth: 2, type: "ns", label: ns.name, expandable: true, open: false, target: { nsId: ns.id, kind: "namespace", topic: "", name: ns.name } }, entRows, s.name, ns.name));
      }
      out.push(...node(sid, { id: sid, depth: 0, type: "sub", label: s.name, expandable: true, open: false }, nsRows, s.name));
    }
    return out;
  }

  let rows = $derived(build());

  function activate(r: Row) {
    if (r.sel) onselect(r.sel);
    else if (r.expandable) toggle(r.id);
  }

  async function doReload() {
    reloading = true;
    try {
      await reload();
    } finally {
      reloading = false;
    }
  }

  let tree_el: HTMLDivElement | undefined = $state();

  $effect(() => {
    const id = reveal.rowId;
    if (!id) return;
    reveal.rowId = "";
    filter = "";
    tick().then(() => {
      for (const el of tree_el?.querySelectorAll<HTMLElement>("[data-id]") ?? []) {
        if (el.dataset.id === id) el.scrollIntoView({ block: "center" });
      }
    });
  });

  let menu = $state<{ x: number; y: number; row: Row } | null>(null);

  function openMenu(e: MouseEvent, r: Row) {
    e.preventDefault();
    menu = { x: e.clientX, y: e.clientY, row: r };
  }

  async function copy(text: string) {
    menu = null;
    try {
      await ClipboardSetText(text);
      toast("success", "Copied", text);
    } catch (err) {
      toast("error", "Copy failed", String(err));
    }
  }

  const kindTag: Record<string, string> = { queue: "Q", topic: "T", subscription: "S", history: "🕘" };
  let selectedId = $derived(
    app.selected && app.ctx
      ? app.selected.kind === "queue"
        ? `q|${app.ctx.nsId}|${app.selected.name}`
        : app.selected.kind === "history"
          ? `h|${app.ctx.nsId}|${app.selected.topic}`
          : `u|${app.ctx.nsId}|${app.selected.topic}|${app.selected.name}`
      : "",
  );
</script>

<div class="sidebar">
  <div class="sidebar-head">
    <input class="search" placeholder="Filter… (Ctrl+P to jump)" bind:value={filter} />
    <button
      class="ghost tiny"
      onclick={doReload}
      title="Clear cache and reload"
      disabled={reloading || treeLoading()}
      aria-label="Reload">⟳</button
    >
  </div>
  {#if treeLoading()}
    <div class="tree-note">
      <span class="spinner"></span> Loading {tree.progress.done}/{tree.progress.total}…
    </div>
  {/if}

  <div class="tree" bind:this={tree_el} use:highlight>
    {#if rootLoading() && !tree.subs}
      <div class="tree-note"><span class="spinner"></span> Loading subscriptions…</div>
    {:else if rootError()}
      <div class="tree-note err">
        {rootError()}
        <button class="tiny" onclick={() => loadNode("root")}>Retry</button>
      </div>
    {:else if tree.subs && tree.subs.length === 0}
      <div class="tree-note">No Azure subscriptions found.</div>
    {/if}

    {#each rows as r (r.id)}
      {#if r.type === "loading"}
        <div class="node" style="padding-left:{10 + r.depth * 14}px">
          <span class="caret"></span><span class="spinner"></span>
          <span class="name dim">{r.label}</span>
        </div>
      {:else if r.type === "error"}
        <div class="node err" style="padding-left:{10 + r.depth * 14}px">
          <span class="caret"></span>
          <span class="name" title={r.label}>{r.label}</span>
          <button class="tiny" onclick={() => r.retry && loadNode(r.retry)}>Retry</button>
        </div>
      {:else}
        <div
          class="node"
          data-id={r.id}
          data-item
          data-highlight={r.id === selectedId || undefined}
          class:selected={r.id === selectedId}
          style="padding-left:{10 + r.depth * 14}px"
          role="button"
          tabindex="0"
          onclick={() => activate(r)}
          onkeydown={(e) => e.key === "Enter" && activate(r)}
          oncontextmenu={(e) => openMenu(e, r)}
        >
          <span class="caret" class:open={r.open}>{r.expandable ? "▶" : ""}</span>
          {#if kindTag[r.type]}
            <span class="kind {r.type}" title={r.type}>{kindTag[r.type]}</span>
          {/if}
          <span class="name" title={r.label}>{r.label}</span>
        </div>
      {/if}
    {/each}

    {#if needle && rows.length === 0 && tree.subs}
      <div class="tree-note">Nothing loaded matches that filter.</div>
    {/if}
  </div>
</div>

<svelte:window
  onclick={() => (menu = null)}
  onblur={() => (menu = null)}
  onkeydown={(e) => e.key === "Escape" && (menu = null)}
/>

{#if menu}
  <div class="ctx-menu" role="menu" style="left:{menu.x}px; top:{menu.y}px">
    {#if menu.row.target}
      {@const r = menu.row}
      <button role="menuitem" onclick={() => r.target && onproperties(r.target, r.path ?? [r.label], r.sel)}>
        View properties
      </button>
      <button role="menuitem" onclick={() => r.target && openInPortal(r.target)}>Open in Azure portal</button>
    {/if}
    <button role="menuitem" onclick={() => menu && copy(menu.row.label)}>Copy name</button>
    <button role="menuitem" onclick={() => menu && copy((menu.row.path ?? [menu.row.label]).join(PATH_SEP))}>
      Copy path
    </button>
  </div>
{/if}
