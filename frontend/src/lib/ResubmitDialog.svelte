<script lang="ts">
  import Modal from "./Modal.svelte";
  import { app } from "./state.svelte";
  import type { EntityRef, ResubmitOptions } from "./types";

  interface Props {
    ref: EntityRef;
    count: number;
    onconfirm: (opts: ResubmitOptions) => void;
    oncancel: () => void;
  }
  let { ref, count, onconfirm, oncancel }: Props = $props();

  // Replaying a dead-lettered message means sending it back to the entity it
  // came from, which for a subscription is the topic - never the subscription
  // itself, which cannot be sent to.
  let defaultTarget = $derived(ref.kind === "queue" ? ref.name : ref.topic);

  let target = $state("");
  let removeOriginal = $state(true);
  let scanLimit = $state(1000);

  let targets = $derived([
    ...(app.namespace?.topics ?? []).map((t) => ({
      value: t.name,
      label: `${t.name} (topic)`,
    })),
    ...(app.namespace?.queues ?? []).map((q) => ({
      value: q.name,
      label: `${q.name} (queue)`,
    })),
  ]);

  let effectiveTarget = $derived(target.trim() || defaultTarget);
</script>

<Modal title="Resubmit {count} message{count === 1 ? '' : 's'}" onclose={oncancel}>
  <div class="callout info">
    Each message is re-sent as a <strong>new</strong> message. Broker-assigned
    fields — sequence number, delivery count, dead-letter reason — are not
    carried over, but the original sequence number is recorded in
    <code>asbpro.replayedFromSequence</code>.
  </div>

  <div class="field">
    <label for="rt">Send to</label>
    <div style="display:flex;gap:8px">
      <select
        id="rt"
        style="flex:0 0 45%"
        value={targets.some((t) => t.value === target) ? target : ""}
        onchange={(e) => (target = e.currentTarget.value)}
      >
        <option value="">— {defaultTarget} (original) —</option>
        {#each targets as t (t.value)}
          <option value={t.value}>{t.label}</option>
        {/each}
      </select>
      <input bind:value={target} placeholder={defaultTarget} />
    </div>
  </div>

  <label class="checkline">
    <input type="checkbox" bind:checked={removeOriginal} />
    Remove the original after a successful send (move rather than copy)
  </label>

  <div class="field">
    <label for="sl">Scan limit</label>
    <input id="sl" type="number" min="1" max="10000" bind:value={scanLimit} />
  </div>

  <div class="callout warn">
    Finding a message means receiving the ones ahead of it and putting them
    back, which increases their delivery count. Messages that hit the entity's
    max delivery count get dead-lettered by the broker.
  </div>

  {#snippet footer()}
    <button onclick={oncancel}>Cancel</button>
    <button
      class="primary"
      onclick={() =>
        onconfirm({
          targetEntity: effectiveTarget,
          removeOriginal,
          scanLimit,
        })}
    >
      {removeOriginal ? "Move" : "Copy"} to {effectiveTarget}
    </button>
  {/snippet}
</Modal>
