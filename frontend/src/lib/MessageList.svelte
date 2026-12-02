<script lang="ts">
  import { app } from "./state.svelte";
  import { settings } from "./settings.svelte";
  import { runCommand } from "./commands";
  import { bytes, preview, shortTime } from "./format";
  import type { Message } from "./types";
  import { highlight } from "./highlight";

  interface Props {
    maxDeliveryCount: number;
    onloadmore: () => void;
  }
  let { maxDeliveryCount, onloadmore }: Props = $props();

  // The filter runs over what is already loaded rather than asking the broker:
  // Service Bus has no server-side search, so pretending otherwise would mean
  // silently peeking the whole entity.
  let visible = $derived.by(() => {
    const needle = app.filter.trim().toLowerCase();
    if (!needle) return app.messages;

    return app.messages.filter((m) => {
      if (m.messageId.toLowerCase().includes(needle)) return true;
      if (m.subject.toLowerCase().includes(needle)) return true;
      if (m.correlationId.toLowerCase().includes(needle)) return true;
      if (String(m.sequenceNumber).includes(needle)) return true;
      if (m.body.toLowerCase().includes(needle)) return true;
      if (m.deadLetterReason.toLowerCase().includes(needle)) return true;
      return Object.entries(m.applicationProperties ?? {}).some(
        ([k, v]) =>
          k.toLowerCase().includes(needle) ||
          String(v).toLowerCase().includes(needle),
      );
    });
  });

  let allChecked = $derived(
    visible.length > 0 && visible.every((m) => app.selectedSeqs.has(m.sequenceNumber)),
  );

  function toggleAll() {
    const next = new Set(app.selectedSeqs);
    if (allChecked) visible.forEach((m) => next.delete(m.sequenceNumber));
    else visible.forEach((m) => next.add(m.sequenceNumber));
    app.selectedSeqs = next;
  }

  function toggleOne(m: Message, e: Event) {
    e.stopPropagation();
    const next = new Set(app.selectedSeqs);
    if (next.has(m.sequenceNumber)) next.delete(m.sequenceNumber);
    else next.add(m.sequenceNumber);
    app.selectedSeqs = next;
  }

  let history = $derived(app.selected?.kind === "history");

  // An explicit click reveals a hidden detail pane, through the same command
  // Ctrl+→ runs so focus handling stays in one place.
  function select(m: Message) {
    app.detail = m;
    if (settings.detailHidden) runCommand("pane:right");
  }

  // Delivery count matters: a message near the entity's max delivery count is
  // one abandon away from being dead-lettered, which the operator should see
  // before they start locking things.
  function deliveryWarn(m: Message): boolean {
    return maxDeliveryCount > 0 && m.deliveryCount >= maxDeliveryCount - 2;
  }
</script>

<div class="table-scroll" use:highlight>
  <table class="messages">
    <thead>
      <tr>
        <th class="check">
          {#if !history}
            <input
              type="checkbox"
              checked={allChecked}
              onchange={toggleAll}
              aria-label="Select all"
            />
          {/if}
        </th>
        <th>Seq</th>
        <th>Enqueued</th>
        <th>Message ID</th>
        <th>Subject</th>
        <th>Dlv</th>
        <th>Size</th>
        <th>Body</th>
      </tr>
    </thead>
    <tbody>
      {#each visible as m (m.auditId || m.sequenceNumber)}
        <tr
          data-item
          data-highlight={app.detail?.sequenceNumber === m.sequenceNumber || undefined}
          class:current={app.detail?.sequenceNumber === m.sequenceNumber}
          class:locked={app.heldSeqs.has(m.sequenceNumber)}
          onclick={() => select(m)}
        >
          <td class="check">
            {#if !history}
              <input
                type="checkbox"
                checked={app.selectedSeqs.has(m.sequenceNumber)}
                onclick={(e) => toggleOne(m, e)}
                aria-label="Select message"
              />
            {/if}
          </td>
          <td class="seq">{m.sequenceNumber}</td>
          <td class="num">{shortTime(m.enqueuedTime)}</td>
          <td title={m.messageId}>
            {m.messageId || "—"}
            {#if app.heldSeqs.has(m.sequenceNumber)}
              <span class="pill locked">locked</span>
            {/if}
            {#if m.state === "deferred"}
              <span class="pill deferred">deferred</span>
            {:else if m.state === "scheduled"}
              <span class="pill scheduled">scheduled</span>
            {/if}
          </td>
          <td title={m.subject}>{m.subject || "—"}</td>
          <td class="num" class:delivery-warn={deliveryWarn(m)}>
            {m.deliveryCount}
          </td>
          <td class="num">{bytes(m.bodySize)}</td>
          <td class="preview" title={m.deadLetterReason || undefined}>
            {#if m.deadLetterReason}
              <span class="pill dl">{m.deadLetterReason}</span>
            {/if}
            {preview(m.body)}
          </td>
        </tr>
      {/each}
    </tbody>
  </table>

  {#if visible.length === 0}
    <div class="empty">
      {#if app.messagesLoading}
        <span class="spinner"></span>
        <div>{history ? "Loading history…" : "Peeking…"}</div>
      {:else if app.historyError}
        <div class="big">⚠</div>
        <div>{app.historyError}</div>
      {:else if !app.peeked}
        <div class="big">⟳</div>
        <div>Press Refresh to peek messages</div>
      {:else if app.filter && app.messages.length > 0}
        <div class="big">⌕</div>
        <div>None of the {app.messages.length} loaded messages match.</div>
        <div class="hint">
          The filter searches only what is loaded. Load more to widen it.
        </div>
      {:else}
        <div class="big">∅</div>
        <div>No messages here.</div>
      {/if}
    </div>
  {:else if !app.exhausted}
    <div style="padding:10px;text-align:center">
      <button onclick={onloadmore} disabled={app.messagesLoading}>
        {#if app.messagesLoading}<span class="spinner"></span>{/if}
        Load {app.pageSize} more
      </button>
    </div>
  {:else}
    <div
      style="padding:10px;text-align:center;color:var(--dim)"
    >
      {history ? "End of history" : "End of entity"} — {app.messages.length} loaded
    </div>
  {/if}
</div>
