<script lang="ts">
  import { EventsOn } from "../wailsjs/runtime/runtime";
  import * as api from "./lib/api";
  import { app, resetMessages, toast, withBusy } from "./lib/state.svelte";
  import { count } from "./lib/format";
  import { entityLabel, type EntityRef, type ResubmitOptions } from "./lib/types";

  import Connect from "./lib/Connect.svelte";
  import ConfirmDialog from "./lib/ConfirmDialog.svelte";
  import MessageDetail from "./lib/MessageDetail.svelte";
  import MessageList from "./lib/MessageList.svelte";
  import ResubmitDialog from "./lib/ResubmitDialog.svelte";
  import RulesDialog from "./lib/RulesDialog.svelte";
  import SendDialog from "./lib/SendDialog.svelte";
  import Sidebar from "./lib/Sidebar.svelte";
  import Toasts from "./lib/Toasts.svelte";

  type Dialog =
    | { kind: "none" }
    | { kind: "send" }
    | { kind: "rules" }
    | { kind: "resubmit" }
    | { kind: "delete" }
    | { kind: "deadletter" }
    | { kind: "purge" };

  let dialog = $state<Dialog>({ kind: "none" });
  let scanLimit = $state(1000);
  let lockCount = $state(10);
  let dlReason = $state("Removed via asb-pro");
  let dlDescription = $state("");

  let selectedList = $derived([...app.selectedSeqs]);
  let hasSelection = $derived(selectedList.length > 0);

  // The properties of whatever is selected, used for the max-delivery warning
  // and to decide whether the rules button applies.
  let selectedSubscription = $derived.by(() => {
    const ref = app.selected;
    if (!ref || ref.kind !== "subscription") return null;
    const topic = (app.namespace?.topics ?? []).find((t) => t.name === ref.topic);
    return (topic?.subscriptions ?? []).find((s) => s.name === ref.name) ?? null;
  });

  let selectedQueue = $derived.by(() => {
    const ref = app.selected;
    if (!ref || ref.kind !== "queue") return null;
    return (app.namespace?.queues ?? []).find((q) => q.name === ref.name) ?? null;
  });

  let maxDeliveryCount = $derived(
    selectedSubscription?.maxDeliveryCount ?? selectedQueue?.maxDeliveryCount ?? 0,
  );

  let entityCounts = $derived.by(() => {
    const ref = app.selected;
    if (!ref) return null;
    const c = selectedSubscription?.counts ?? selectedQueue?.counts ?? null;
    if (!c) return null;
    return ref.deadLetter ? c.deadLetter : c.active;
  });

  // --- connection ---------------------------------------------------------

  $effect(() => {
    api
      .status()
      .then((s) => {
        app.connection = s;
        if (s.connected) loadNamespace();
      })
      .catch(() => {});
  });

  $effect(() => {
    // Counts go stale after any write; refreshing the tree keeps the sidebar
    // honest without the user having to think about it.
    const off = EventsOn("entities:stale", () => loadNamespace());
    return off;
  });

  async function loadNamespace() {
    app.namespaceLoading = true;
    try {
      app.namespace = await api.listNamespace();
    } catch (err) {
      toast("error", "Could not load the namespace", api.errorText(err));
    } finally {
      app.namespaceLoading = false;
    }
  }

  async function disconnect() {
    app.connection = await api.disconnect();
    app.namespace = null;
    app.selected = null;
    resetMessages();
  }

  // --- browsing -----------------------------------------------------------

  function selectEntity(ref: EntityRef) {
    app.selected = ref;
    resetMessages();
    loadPage(true);
  }

  async function loadPage(reset: boolean) {
    const ref = app.selected;
    if (!ref) return;

    app.messagesLoading = true;
    try {
      const from = reset ? 0 : app.cursor;
      const page = await api.peek(ref, from, app.pageSize);
      const incoming = page.messages ?? [];

      app.messages = reset ? incoming : [...app.messages, ...incoming];
      app.cursor = page.nextSequence;
      app.exhausted = page.exhausted;

      if (reset && incoming.length > 0) app.detail = incoming[0];
    } catch (err) {
      toast("error", "Peek failed", api.errorText(err));
    } finally {
      app.messagesLoading = false;
    }
  }

  // --- locking ------------------------------------------------------------

  async function lockMessages() {
    const ref = app.selected;
    if (!ref) return;

    try {
      const batch = await withBusy("Locking", () => api.lock(ref, lockCount, 5));
      const locked = batch.messages ?? [];

      if (locked.length === 0) {
        toast("info", "Nothing available to lock right now");
        return;
      }

      const next = new Set(app.heldSeqs);
      locked.forEach((m) => next.add(m.sequenceNumber));
      app.heldSeqs = next;

      // Locked copies carry a lock token and a lock expiry that the peeked
      // versions do not, so replace them in place.
      const bySeq = new Map(locked.map((m) => [m.sequenceNumber, m]));
      app.messages = app.messages.map((m) => bySeq.get(m.sequenceNumber) ?? m);
      for (const m of locked) {
        if (!app.messages.some((x) => x.sequenceNumber === m.sequenceNumber)) {
          app.messages = [...app.messages, m];
        }
      }
      if (app.detail) {
        app.detail = bySeq.get(app.detail.sequenceNumber) ?? app.detail;
      }

      toast("success", `Locked ${locked.length} message${locked.length === 1 ? "" : "s"}`);
    } catch (err) {
      toast("error", "Lock failed", api.errorText(err));
    }
  }

  async function releaseLocks() {
    const ref = app.selected;
    if (!ref) return;

    try {
      await api.releaseLocks(ref);
      app.heldSeqs = new Set();
      toast("info", "Released all locks");
      loadPage(true);
    } catch (err) {
      toast("error", "Could not release locks", api.errorText(err));
    }
  }

  async function renewLocks() {
    const ref = app.selected;
    if (!ref) return;

    const held = selectedList.filter((s) => app.heldSeqs.has(s));
    const targets = held.length > 0 ? held : [...app.heldSeqs];
    if (targets.length === 0) {
      toast("info", "Nothing is locked");
      return;
    }

    try {
      const result = await api.renewLocks(ref, targets);
      reportResult(result.message, result.failed);
    } catch (err) {
      toast("error", "Renew failed", api.errorText(err));
    }
  }

  // Abandon and defer only apply to messages this app already holds a lock on,
  // so they settle through the lock session rather than rescanning the entity.
  async function settleHeld(action: "abandon" | "defer") {
    const ref = app.selected;
    if (!ref) return;

    const targets = selectedList.filter((s) => app.heldSeqs.has(s));
    if (targets.length === 0) {
      toast("info", "Select some locked messages first");
      return;
    }

    try {
      const result = await withBusy(
        action === "abandon" ? "Abandoning" : "Deferring",
        () => api.settle(ref, targets, action),
      );
      reportResult(result.message, result.failed);

      const next = new Set(app.heldSeqs);
      (result.succeeded ?? []).forEach((s) => next.delete(s));
      app.heldSeqs = next;
      app.selectedSeqs = new Set();
      loadPage(true);
    } catch (err) {
      toast("error", `${action} failed`, api.errorText(err));
    }
  }

  // --- mutations ----------------------------------------------------------

  function reportResult(message: string, failed: Record<string, string> | null) {
    const failures = Object.entries(failed ?? {});
    if (failures.length === 0) {
      toast("success", message);
    } else {
      toast(
        "warn",
        message,
        failures.map(([seq, why]) => `${seq}: ${why}`).join("\n"),
      );
    }
  }

  async function doDelete() {
    const ref = app.selected;
    if (!ref) return;
    dialog = { kind: "none" };

    try {
      const result = await withBusy("Deleting", () =>
        api.deleteMessages(ref, selectedList, scanLimit),
      );
      reportResult(result.message, result.failed);
      afterMutation();
    } catch (err) {
      toast("error", "Delete failed", api.errorText(err));
    }
  }

  async function doDeadLetter() {
    const ref = app.selected;
    if (!ref) return;
    dialog = { kind: "none" };

    try {
      const result = await withBusy("Dead-lettering", () =>
        api.deadLetterMessages(ref, selectedList, scanLimit, dlReason, dlDescription),
      );
      reportResult(result.message, result.failed);
      afterMutation();
    } catch (err) {
      toast("error", "Dead-letter failed", api.errorText(err));
    }
  }

  async function doResubmit(opts: ResubmitOptions) {
    const ref = app.selected;
    if (!ref) return;
    dialog = { kind: "none" };

    try {
      const result = await withBusy("Resubmitting", () =>
        api.resubmitMessages(ref, selectedList, opts),
      );
      reportResult(result.message, result.failed);
      afterMutation();
    } catch (err) {
      toast("error", "Resubmit failed", api.errorText(err));
    }
  }

  async function doPurge() {
    const ref = app.selected;
    if (!ref) return;
    dialog = { kind: "none" };

    try {
      const result = await withBusy("Purging", () => api.purgeEntity(ref, 0, ref.name));
      toast(result.deleted > 0 ? "success" : "info", result.message);
      afterMutation();
    } catch (err) {
      toast("error", "Purge failed", api.errorText(err));
    }
  }

  function afterMutation() {
    app.selectedSeqs = new Set();
    app.heldSeqs = new Set();
    loadPage(true);
  }
</script>

<div class="titlebar">
  <span class="brand">asb<span>-pro</span></span>
  {#if app.connection.connected}
    <span class="ns">{app.connection.namespace}</span>
    {#if app.namespace?.sku}<span class="type-tag">{app.namespace.sku}</span>{/if}
  {/if}
  <span class="spacer"></span>
  {#if app.connection.connected}
    <button class="tiny" onclick={() => (dialog = { kind: "send" })}>
      ✉ Send message
    </button>
    <button class="ghost tiny" onclick={disconnect}>Disconnect</button>
  {/if}
</div>

{#if !app.connection.connected}
  <Connect onconnected={loadNamespace} />
{:else}
  <div class="workspace">
    <Sidebar onselect={selectEntity} onrefresh={loadNamespace} />

    <div class="main">
      {#if !app.selected}
        <div class="empty">
          <div class="big">◧</div>
          <div>Pick a queue or subscription</div>
          <div class="hint">
            Browsing peeks messages without locking or removing them, so it is
            safe to look at a live subscription.
          </div>
        </div>
      {:else}
        <div class="toolbar">
          <span class="path">
            {entityLabel(app.selected).replace("/$DeadLetterQueue", "")}
            {#if app.selected.deadLetter}
              <span class="dlq-tag">/$DeadLetterQueue</span>
            {/if}
          </span>
          {#if entityCounts !== null}
            <span class="count" class:active={entityCounts > 0}>
              {count(entityCounts)}
            </span>
          {/if}

          <span class="sep"></span>

          <button class="tiny" onclick={() => loadPage(true)} disabled={app.messagesLoading}>
            ⟳ Peek
          </button>
          <input
            class="num"
            type="number"
            min="1"
            max="250"
            bind:value={app.pageSize}
            title="Messages per page"
          />

          <span class="sep"></span>

          <button class="tiny" onclick={lockMessages} disabled={app.busy}>
            🔒 Lock {lockCount}
          </button>
          <input
            class="num"
            type="number"
            min="1"
            max="250"
            bind:value={lockCount}
            title="How many to lock"
          />
          {#if app.heldSeqs.size > 0}
            <button class="tiny" onclick={renewLocks}>Renew</button>
            <button
              class="tiny"
              onclick={() => settleHeld("abandon")}
              disabled={!hasSelection || app.busy}
              title="Unlock the selected messages and increment their delivery count"
            >
              Abandon
            </button>
            <button
              class="tiny"
              onclick={() => settleHeld("defer")}
              disabled={!hasSelection || app.busy}
              title="Set aside the selected messages; they stay retrievable by sequence number"
            >
              Defer
            </button>
            <button class="tiny" onclick={releaseLocks}>
              Release {app.heldSeqs.size}
            </button>
          {/if}

          <span class="sep"></span>

          <button
            class="tiny danger"
            disabled={!hasSelection || app.busy}
            onclick={() => (dialog = { kind: "delete" })}
          >
            Delete{hasSelection ? ` ${selectedList.length}` : ""}
          </button>
          {#if !app.selected.deadLetter}
            <button
              class="tiny"
              disabled={!hasSelection || app.busy}
              onclick={() => (dialog = { kind: "deadletter" })}
            >
              Dead-letter
            </button>
          {/if}
          <button
            class="tiny"
            disabled={!hasSelection || app.busy}
            onclick={() => (dialog = { kind: "resubmit" })}
          >
            ↻ Resubmit
          </button>

          <span class="grow"></span>

          {#if app.selected.kind === "subscription" && !app.selected.deadLetter}
            <button class="ghost tiny" onclick={() => (dialog = { kind: "rules" })}>
              Filters
            </button>
          {/if}
          <button class="tiny danger" onclick={() => (dialog = { kind: "purge" })}>
            Purge
          </button>

          <input
            class="search"
            placeholder="Filter loaded messages..."
            bind:value={app.filter}
          />
        </div>

        <div class="split">
          <div class="list-pane">
            <MessageList {maxDeliveryCount} onloadmore={() => loadPage(false)} />
          </div>
          <MessageDetail />
        </div>
      {/if}
    </div>
  </div>

  <div class="statusbar">
    {#if app.busy}
      <span class="spinner"></span>
      <span>{app.busyLabel}…</span>
      <button class="ghost tiny" onclick={api.cancelOperation}>Cancel</button>
    {:else if app.selected}
      <span>{app.messages.length} loaded</span>
      {#if app.selectedSeqs.size > 0}<span>{app.selectedSeqs.size} selected</span>{/if}
      {#if app.heldSeqs.size > 0}<span>{app.heldSeqs.size} locked</span>{/if}
    {:else}
      <span>Ready</span>
    {/if}
    <span class="spacer"></span>
    {#if app.namespace}
      <span>
        {(app.namespace.queues ?? []).length} queues ·
        {(app.namespace.topics ?? []).length} topics
      </span>
    {/if}
  </div>
{/if}

{#if dialog.kind === "send"}
  <SendDialog
    initialEntity={app.selected?.kind === "subscription"
      ? app.selected.topic
      : (app.selected?.name ?? "")}
    onclose={() => (dialog = { kind: "none" })}
    onsent={loadNamespace}
  />
{:else if dialog.kind === "rules" && app.selected}
  <RulesDialog
    topic={app.selected.topic}
    subscription={app.selected.name}
    onclose={() => (dialog = { kind: "none" })}
  />
{:else if dialog.kind === "resubmit" && app.selected}
  <ResubmitDialog
    ref={app.selected}
    count={selectedList.length}
    onconfirm={doResubmit}
    oncancel={() => (dialog = { kind: "none" })}
  />
{:else if dialog.kind === "delete"}
  <ConfirmDialog
    title="Delete {selectedList.length} message{selectedList.length === 1 ? '' : 's'}"
    confirmLabel="Delete permanently"
    danger
    onconfirm={doDelete}
    oncancel={() => (dialog = { kind: "none" })}
  >
    <div class="callout danger">
      This removes the messages from Service Bus. There is no undo.
    </div>
    <div class="callout warn">
      Reaching a message means receiving the ones ahead of it and putting them
      back, which increases their delivery count. At the entity's max delivery
      count ({maxDeliveryCount || "unknown"}) the broker dead-letters them.
    </div>
    <div class="field">
      <label for="dsl">Scan limit</label>
      <input id="dsl" type="number" min="1" max="10000" bind:value={scanLimit} />
    </div>
  </ConfirmDialog>
{:else if dialog.kind === "deadletter"}
  <ConfirmDialog
    title="Dead-letter {selectedList.length} message{selectedList.length === 1 ? '' : 's'}"
    confirmLabel="Move to dead-letter"
    onconfirm={doDeadLetter}
    oncancel={() => (dialog = { kind: "none" })}
  >
    <div class="callout info">
      The messages move to this entity's dead-letter queue, where they stay
      until you delete or resubmit them.
    </div>
    <div class="field">
      <label for="dlr">Reason</label>
      <input id="dlr" bind:value={dlReason} />
    </div>
    <div class="field">
      <label for="dld">Description</label>
      <input id="dld" bind:value={dlDescription} />
    </div>
    <div class="field">
      <label for="dlsl">Scan limit</label>
      <input id="dlsl" type="number" min="1" max="10000" bind:value={scanLimit} />
    </div>
  </ConfirmDialog>
{:else if dialog.kind === "purge" && app.selected}
  <ConfirmDialog
    title="Purge {entityLabel(app.selected)}"
    confirmLabel="Purge everything"
    danger
    typeToConfirm={app.selected.name}
    onconfirm={doPurge}
    oncancel={() => (dialog = { kind: "none" })}
  >
    <div class="callout danger">
      This deletes <strong>every</strong> message in
      <code>{entityLabel(app.selected)}</code>, not just the loaded page.
      {#if entityCounts !== null}
        That is currently <strong>{count(entityCounts)}</strong> messages.
      {/if}
      There is no undo.
    </div>
  </ConfirmDialog>
{/if}

<Toasts />
