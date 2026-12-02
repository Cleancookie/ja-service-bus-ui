<script lang="ts">
  // Modelled on ja-db's toasts. The stack sits collapsed with older cards
  // peeking out above the newest; pointing at it (or tabbing in) fans it out
  // and pauses every timer, so a card never vanishes from under the cursor.
  import { ClipboardSetText } from "../../wailsjs/runtime/runtime";
  import { app, dismissAllToasts, dismissToast, toastLifetime, type Toast } from "./state.svelte";
  import { hud } from "./settings.svelte";
  import { stackLayout } from "./stack";

  let expanded = $state(false);
  let heights = $state<Record<number, number>>({});
  let copied = $state<number | null>(null);

  let order = $derived([...app.toasts].reverse());
  let layout = $derived(stackLayout(order.map((t) => heights[t.id] || 56), expanded));

  $effect(() => {
    if (app.toasts.length === 0) expanded = false;
  });

  $effect(() => {
    if (expanded) return;
    const timers = app.toasts.flatMap((t) => {
      const life = toastLifetime(t);
      if (life === null) return [];
      return [setTimeout(() => dismissToast(t.id), Math.max(0, t.at + life - Date.now()))];
    });
    return () => timers.forEach(clearTimeout);
  });

  // A card the user just looked at gets its full time again.
  function collapse() {
    expanded = false;
    const now = Date.now();
    app.toasts = app.toasts.map((t) => ({ ...t, at: now }));
  }

  async function copy(t: Toast) {
    const text = t.detail ? `${t.text}\n${t.detail}` : t.text;
    try {
      await ClipboardSetText(text);
      copied = t.id;
      setTimeout(() => copied === t.id && (copied = null), 1500);
    } catch (err) {
      console.warn("toast copy failed", err);
    }
  }
</script>

{#if order.length > 0}
  <div
    class="toasts"
    role="region"
    aria-label="Notifications"
    onmouseenter={() => (expanded = true)}
    onmouseleave={collapse}
    onfocusin={() => (expanded = true)}
    onfocusout={(e) => {
      if (!e.currentTarget.contains(e.relatedTarget as Node)) collapse();
    }}
  >
    {#if expanded && order.length > 1}
      <button class="toast-clear" onclick={dismissAllToasts}>Clear all {order.length}</button>
    {/if}
    <div class="toast-scroll">
      <div class="toast-stack" style="height:{layout.total}px">
        {#each order as t, i (t.id)}
          {@const card = layout.cards[i]}
          {@const behind = i > 0 && !expanded}
          <div
            class="toast {t.kind}"
            role={t.kind === "error" ? "alert" : "status"}
            aria-hidden={!card.visible}
            inert={!card.visible || behind}
            style="height:{card.height}px; transform:translateY({-card.y}px) scale({card.scale}); opacity:{card.visible ? 1 : 0}; z-index:{100 - i}"
          >
            <div class="toast-body" class:behind bind:offsetHeight={heights[t.id]}>
              <div class="toast-text">
                <div>{t.text}</div>
                {#if t.detail}<div class="detail">{t.detail}</div>{/if}
              </div>
              {#if t.count > 1}<span class="toast-count" title="Raised {t.count} times">×{t.count}</span>{/if}
              {#if t.action}
                {@const act = t.action}
                <button class="toast-btn" onclick={() => { dismissToast(t.id); act.run(); }}>{act.label}</button>
              {:else}
                <button class="toast-btn" onclick={() => copy(t)} title="Copy to clipboard">
                  {copied === t.id ? "Copied" : "Copy"}
                </button>
              {/if}
              <button class="toast-x" onclick={() => dismissToast(t.id)} aria-label="Dismiss" title="Dismiss">✕</button>
            </div>
          </div>
        {/each}
      </div>
    </div>
  </div>
{/if}

{#if hud.text}<div class="zoom-hud" role="status">{hud.text}</div>{/if}
