<script lang="ts">
  import { app, dismissToast } from "./state.svelte";
</script>

<div class="toasts">
  {#each app.toasts as t (t.id)}
    <div class="toast {t.kind}">
      <div class="body">
        <div>{t.text}</div>
        {#if t.detail}<div class="detail">{t.detail}</div>{/if}
      </div>
      <button class="ghost tiny" onclick={() => dismissToast(t.id)} aria-label="Dismiss">✕</button>
    </div>
  {/each}
</div>
