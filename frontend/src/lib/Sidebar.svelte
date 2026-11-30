<script lang="ts">
  import { app } from "./state.svelte";
  import { tree, toggle, loadNode, reload, rootError, rootLoading, treeLoading } from "./tree.svelte";

  export interface Selection {
    subId: string;
    nsId: string;
    kind: "queue" | "subscription";
    topic: string;
    name: string;
  }

  interface Props {
    onselect: (sel: Selection) => void;
  }
  let { onselect }: Props = $props();

  type Row = {
    id: string;
    depth: number;
    type: "sub" | "ns" | "queue" | "topic" | "subscription" | "loading" | "error";
    label: string;
    expandable: boolean;
    open: boolean;
    retry?: string;
    sel?: Selection;
  };

  let filter = $state("");
  let reloading = $state(false);
  let needle = $derived(filter.trim().toLowerCase());
  const hit = (name: string) => !needle || name.toLowerCase().includes(needle);

  function status(id: string, depth: number): Row[] {
    if (tree.loading[id]) {
      return [{ id: `${id}|l`, depth, type: "loading", label: "Loading…", expandable: false, open: false }];
    }
    if (tree.errors[id]) {
      return [{ id: `${id}|e`, depth, type: "error", label: tree.errors[id], expandable: false, open: false, retry: id }];
    }
    return [];
  }

  // A node is kept when it matches or any loaded descendant does; a kept
  // ancestor of a match opens itself while filtering.
  function node(id: string, base: Row, kids: Row[] | undefined): Row[] {
    const kept = kids ?? [];
    const keep = hit(base.label) || (needle !== "" && kept.length > 0);
    if (!keep) return [];
    const open = !!tree.expanded[id] || (needle !== "" && kept.length > 0);
    return [{ ...base, open }, ...(open ? [...status(id, base.depth + 1), ...kept] : [])];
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
        const mk = (kind: "queue" | "subscription", topic: string, name: string): Selection => ({
          subId: s.id, nsId: ns.id, kind, topic, name,
        });
        for (const q of ent?.queues ?? []) {
          if (!hit(q.name)) continue;
          entRows.push({
            id: `q|${ns.id}|${q.name}`, depth: 3, type: "queue", label: q.name,
            expandable: false, open: false, sel: mk("queue", "", q.name),
          });
        }
        for (const t of ent?.topics ?? []) {
          const tid = `t|${ns.id}|${t.name}`;
          const subs: Row[] = [];
          for (const u of tree.topicSubs[`${ns.id}|${t.name}`] ?? []) {
            if (!hit(u.name)) continue;
            subs.push({
              id: `u|${ns.id}|${t.name}|${u.name}`, depth: 4, type: "subscription", label: u.name,
              expandable: false, open: false, sel: mk("subscription", t.name, u.name),
            });
          }
          entRows.push(...node(tid, { id: tid, depth: 3, type: "topic", label: t.name, expandable: true, open: false }, subs));
        }
        nsRows.push(...node(nid, { id: nid, depth: 2, type: "ns", label: ns.name, expandable: true, open: false }, entRows));
      }
      out.push(...node(sid, { id: sid, depth: 0, type: "sub", label: s.name, expandable: true, open: false }, nsRows));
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

  const kindTag: Record<string, string> = { queue: "Q", topic: "T", subscription: "S" };
  let selectedId = $derived(
    app.selected && app.ctx
      ? app.selected.kind === "queue"
        ? `q|${app.ctx.nsId}|${app.selected.name}`
        : `u|${app.ctx.nsId}|${app.selected.topic}|${app.selected.name}`
      : "",
  );
</script>

<div class="sidebar">
  <div class="sidebar-head">
    <input class="search" placeholder="Filter…" bind:value={filter} />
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

  <div class="tree">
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
          class:selected={r.id === selectedId}
          style="padding-left:{10 + r.depth * 14}px"
          role="button"
          tabindex="0"
          onclick={() => activate(r)}
          onkeydown={(e) => e.key === "Enter" && activate(r)}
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
