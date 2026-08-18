<script lang="ts">
  import { app } from "./state.svelte";
  import { entityKey, type EntityRef } from "./types";

  interface Props {
    onselect: (ref: EntityRef) => void;
    onrefresh: () => void;
  }
  let { onselect, onrefresh }: Props = $props();

  let filter = $state("");
  let expanded = $state(new Set<string>());

  // Topics start collapsed, but a namespace small enough to show at once is
  // more useful open - and filtering implies you want to see what matched.
  $effect(() => {
    const topics = app.namespace?.topics ?? [];
    if (topics.length > 0 && topics.length <= 8 && expanded.size === 0 && !filter) {
      expanded = new Set(topics.map((t) => t.name));
    }
  });

  let needle = $derived(filter.trim().toLowerCase());

  let queues = $derived(
    (app.namespace?.queues ?? []).filter(
      (q) => !needle || q.name.toLowerCase().includes(needle),
    ),
  );

  // A topic survives the filter if it matches by name or if any of its
  // subscriptions do, so searching for a subscription still shows its parent.
  let topics = $derived(
    (app.namespace?.topics ?? [])
      .map((t) => {
        const subs = (t.subscriptions ?? []).filter(
          (s) => !needle || s.name.toLowerCase().includes(needle),
        );
        const selfMatch = !needle || t.name.toLowerCase().includes(needle);
        return { topic: t, subs: selfMatch ? (t.subscriptions ?? []) : subs, selfMatch };
      })
      .filter((e) => e.selfMatch || e.subs.length > 0),
  );

  let selectedKey = $derived(app.selected ? entityKey(app.selected) : "");

  function toggle(name: string) {
    const next = new Set(expanded);
    if (next.has(name)) next.delete(name);
    else next.add(name);
    expanded = next;
  }

  function isOpen(name: string): boolean {
    return expanded.has(name) || needle.length > 0;
  }

  function fmt(n: number): string {
    if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
    if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
    return String(n);
  }
</script>

<div class="sidebar">
  <div class="sidebar-head">
    <input
      class="search"
      placeholder="Filter entities..."
      bind:value={filter}
    />
    <button
      class="ghost tiny"
      onclick={onrefresh}
      title="Refresh namespace"
      disabled={app.namespaceLoading}
      aria-label="Refresh">⟳</button
    >
  </div>

  <div class="tree">
    {#if app.namespaceLoading && !app.namespace}
      <div style="padding:16px;color:var(--dim);font-size:12px">Loading…</div>
    {/if}

    {#if queues.length > 0}
      <div class="tree-section">Queues</div>
      {#each queues as q (q.name)}
        {@const ref = { kind: "queue" as const, topic: "", name: q.name, deadLetter: false }}
        {@const dlRef = { ...ref, deadLetter: true }}
        <div
          class="node"
          class:selected={selectedKey === entityKey(ref)}
          role="button"
          tabindex="0"
          onclick={() => onselect(ref)}
          onkeydown={(e) => e.key === "Enter" && onselect(ref)}
        >
          <span class="caret"></span>
          <span class="name" title={q.name}>{q.name}</span>
          <span class="count" class:active={q.counts.active > 0} class:zero={q.counts.active === 0}>
            {fmt(q.counts.active)}
          </span>
        </div>
        <div
          class="node dlq"
          class:selected={selectedKey === entityKey(dlRef)}
          class:has-messages={q.counts.deadLetter > 0}
          role="button"
          tabindex="0"
          onclick={() => onselect(dlRef)}
          onkeydown={(e) => e.key === "Enter" && onselect(dlRef)}
        >
          <span class="name">dead-letter</span>
          <span class="count" class:dl={q.counts.deadLetter > 0} class:zero={q.counts.deadLetter === 0}>
            {fmt(q.counts.deadLetter)}
          </span>
        </div>
      {/each}
    {/if}

    {#if topics.length > 0}
      <div class="tree-section">Topics</div>
      {#each topics as entry (entry.topic.name)}
        {@const t = entry.topic}
        <div
          class="node"
          role="button"
          tabindex="0"
          onclick={() => toggle(t.name)}
          onkeydown={(e) => e.key === "Enter" && toggle(t.name)}
        >
          <span class="caret" class:open={isOpen(t.name)}>▶</span>
          <span class="name" title={t.name}>{t.name}</span>
          {#if t.scheduledCount > 0}
            <span class="pill scheduled" title="Scheduled messages">
              {fmt(t.scheduledCount)}
            </span>
          {/if}
          <span class="count zero">{(t.subscriptions ?? []).length}</span>
        </div>

        {#if isOpen(t.name)}
          {#each entry.subs as s (s.name)}
            {@const ref = { kind: "subscription" as const, topic: t.name, name: s.name, deadLetter: false }}
            {@const dlRef = { ...ref, deadLetter: true }}
            <div
              class="node sub"
              class:selected={selectedKey === entityKey(ref)}
              role="button"
              tabindex="0"
              onclick={() => onselect(ref)}
              onkeydown={(e) => e.key === "Enter" && onselect(ref)}
            >
              <span class="name" title={s.name}>{s.name}</span>
              <span class="count" class:active={s.counts.active > 0} class:zero={s.counts.active === 0}>
                {fmt(s.counts.active)}
              </span>
            </div>
            <div
              class="node dlq"
              class:selected={selectedKey === entityKey(dlRef)}
              class:has-messages={s.counts.deadLetter > 0}
              role="button"
              tabindex="0"
              onclick={() => onselect(dlRef)}
              onkeydown={(e) => e.key === "Enter" && onselect(dlRef)}
            >
              <span class="name">dead-letter</span>
              <span class="count" class:dl={s.counts.deadLetter > 0} class:zero={s.counts.deadLetter === 0}>
                {fmt(s.counts.deadLetter)}
              </span>
            </div>
          {/each}
          {#if entry.subs.length === 0}
            <div class="node sub" style="color:var(--dim);cursor:default">
              <span class="name">no subscriptions</span>
            </div>
          {/if}
        {/if}
      {/each}
    {/if}

    {#if !app.namespaceLoading && queues.length === 0 && topics.length === 0}
      <div style="padding:16px;color:var(--dim);font-size:12px">
        {#if app.namespace}
          {filter ? "Nothing matches that filter." : "This namespace is empty."}
        {:else}
          Not loaded.
        {/if}
      </div>
    {/if}
  </div>
</div>
