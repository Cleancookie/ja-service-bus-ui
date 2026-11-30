<script lang="ts">
  import { app, dismissToast } from "./state.svelte";
  import { hud } from "./settings.svelte";
</script>

<div class="toasts">
  {#each app.toasts as t (t.id)}
    <div class="toast {t.kind}">
      <div class="body">
        <div>{t.text}</div>
        {#if t.detail}<div class="detail">{t.detail}</div>{/if}
      </div>
      {#if t.action}
        {@const act = t.action}
        <button class="tiny" onclick={() => { dismissToast(t.id); act.run(); }}>{act.label}</button>
      {/if}
      <button class="ghost tiny" onclick={() => dismissToast(t.id)} aria-label="Dismiss">✕</button>
    </div>
  {/each}
</div>

{#if hud.text}<div class="zoom-hud" role="status">{hud.text}</div>{/if}
