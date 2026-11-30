<script lang="ts">
  import Modal from "./Modal.svelte";
  import * as api from "./api";
  import type { Rule } from "./types";

  interface Props {
    namespace: string;
    topic: string;
    subscription: string;
    onclose: () => void;
  }
  let { namespace, topic, subscription, onclose }: Props = $props();

  let rules = $state<Rule[]>([]);
  let loading = $state(true);
  let error = $state("");

  $effect(() => {
    loading = true;
    api
      .listRules(namespace, topic, subscription)
      .then((r) => {
        rules = r;
        error = "";
      })
      .catch((err) => (error = api.errorText(err)))
      .finally(() => (loading = false));
  });
</script>

<Modal title="Filters on {topic}/{subscription}" wide {onclose}>
  {#if loading}
    <div class="empty"><span class="spinner"></span></div>
  {:else if error}
    <div class="callout danger">{error}</div>
  {:else if rules.length === 0}
    <div class="empty">
      <div>No rules</div>
      <div class="hint">
        A subscription with no rules receives nothing. This usually means the
        default rule was deleted without a replacement.
      </div>
    </div>
  {:else}
    <div class="callout info">
      A message reaches this subscription if it matches <strong>any</strong> of
      these rules. Filters match on application properties and on broker fields
      like <code>sys.Label</code>.
    </div>
    <div class="rules-list">
      {#each rules as r (r.name)}
        <div class="rule">
          <div class="rname">
            {r.name}
            <span class="type-tag">{r.filterType}</span>
          </div>
          {#if r.sqlExpression}
            <div class="rexpr">{r.sqlExpression}</div>
          {/if}
          {#if r.filterType === "correlation"}
            <table class="props" style="margin-top:6px">
              <tbody>
                {#if r.correlationId}
                  <tr>
                    <td class="k">CorrelationId</td>
                    <td class="v">{r.correlationId}</td>
                  </tr>
                {/if}
                {#each Object.entries(r.correlationProperties ?? {}) as [k, v] (k)}
                  <tr>
                    <td class="k">{k}</td>
                    <td class="v">{v}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          {/if}
          {#if r.action}
            <div style="margin-top:6px">
              <span class="type-tag">action</span>
              <span class="rexpr">{r.action}</span>
            </div>
          {/if}
        </div>
      {/each}
    </div>
  {/if}

  {#snippet footer()}
    <button onclick={onclose}>Close</button>
  {/snippet}
</Modal>
