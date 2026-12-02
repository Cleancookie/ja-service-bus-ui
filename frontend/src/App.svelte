<script lang="ts">
  import { tick } from "svelte";
  import { EventsOn } from "../wailsjs/runtime/runtime";
  import * as api from "./lib/api";
  import { app, currentTarget, openInPortal, resetMessages, toast, withBusy } from "./lib/state.svelte";
  import { entries, findNamespace, reload, restore, revealEntry, tree, type Entry, type Selection } from "./lib/tree.svelte";
  import { count } from "./lib/format";
  import { loadHistory } from "./lib/history";
  import { entityLabel, type EntityRef, type PropsTarget, type ResubmitOptions } from "./lib/types";

  import ConfirmDialog from "./lib/ConfirmDialog.svelte";
  import MessageDetail from "./lib/MessageDetail.svelte";
  import MessageList from "./lib/MessageList.svelte";
  import ResubmitDialog from "./lib/ResubmitDialog.svelte";
  import RulesDialog from "./lib/RulesDialog.svelte";
  import SendDialog from "./lib/SendDialog.svelte";
  import SettingsDialog from "./lib/SettingsDialog.svelte";
  import { dispatchKey, registerHandlers, runCommand } from "./lib/commands";
  import { loadSettings, settings, updateSettings, zoomBy, zoomReset } from "./lib/settings.svelte";
  import Pane from "./lib/Pane.svelte";
  import GoTo from "./lib/GoTo.svelte";
  import Sidebar from "./lib/Sidebar.svelte";
  import EntityInfo from "./lib/EntityInfo.svelte";
  import SignIn from "./lib/SignIn.svelte";
  import Toasts from "./lib/Toasts.svelte";
  import { checkForUpdate, installUpdate, update } from "./lib/update.svelte";

  type Dialog =
    | { kind: "none" }
    | { kind: "send" }
    | { kind: "rules" }
    | { kind: "resubmit" }
    | { kind: "delete" }
    | { kind: "deadletter" }
    | { kind: "purge" }
    | { kind: "settings" };

  let dialog = $state<Dialog>({ kind: "none" });
  let scanLimit = $state(1000);
  let lockCount = $state(10);

  // "info" swaps the message list for the selected entity's ARM properties.
  let view = $state<"messages" | "info">("messages");
  let isHistory = $derived(app.selected?.kind === "history");
  let selectedTarget = $derived(app.selected ? currentTarget() : null);
  let dlReason = $state("Removed via ja-service-bus-ui");
  let dlDescription = $state("");

  let selectedList = $derived([...app.selectedSeqs]);
  let hasSelection = $derived(selectedList.length > 0);

  // Only the ARM list nodes are cached; max delivery count is not exposed.
  let maxDeliveryCount = 0;

  let entityCounts = $derived.by(() => {
    if (!app.selected || !app.counts) return null;
    return app.selected.deadLetter ? app.counts.deadLetter : app.counts.active;
  });

  let palette = $state<null | "go" | "run">(null);

  let current = $derived.by(() => {
    const sel = app.selected;
    const nsId = app.ctx?.nsId;
    if (!sel || !nsId) return undefined;
    return entries().find(
      (e) => e.sel.nsId === nsId && e.sel.kind === sel.kind && e.sel.topic === sel.topic && e.sel.name === sel.name,
    );
  });
  let crumbs = $derived(current?.parts ?? []);

  function pick(e: Entry) {
    palette = null;
    selectEntity(e.sel);
    revealEntry(e);
  }

  function onwindowkeydown(e: KeyboardEvent) {
    dispatchKey(e, palette !== null || dialog.kind !== "none");
  }

  // Focus follows a pane: into one that opens, back to the main area from one
  // that closes, so the keyboard is never left on a hidden control.
  async function setPane(side: "left" | "right", open: boolean) {
    const field = side === "left" ? "sidebarHidden" : "detailHidden";
    const root = document.querySelector<HTMLElement>(`[data-pane="${side}"]`);
    const hadFocus = !!root?.contains(document.activeElement);
    updateSettings({ [field]: !open });
    console.info("pane toggled", side, open ? "shown" : "hidden");
    await tick();
    if (!open) {
      if (hadFocus) document.querySelector<HTMLElement>(".main")?.focus();
      return;
    }
    const home = side === "left" ? ".sidebar .search" : ".detail-pane";
    root?.querySelector<HTMLElement>(home)?.focus();
  }

  function togglePalette(mode: "go" | "run") {
    palette = palette === mode ? null : mode;
  }

  $effect(() =>
    registerHandlers({
      "palette:go": () => togglePalette("go"),
      "palette:run": () => togglePalette("run"),
      "app:settings": () => {
        palette = null;
        dialog = dialog.kind === "settings" ? { kind: "none" } : { kind: "settings" };
      },
      "messages:refresh": refresh,
      "messages:toggle-dlq": () => app.selected && showMessages(!app.selected.deadLetter),
      "tree:reload": () => void reload(),
      "azure:open": () => {
        const t = currentTarget();
        if (t) openInPortal(t);
      },
      "pane:left": () => void setPane("left", settings.sidebarHidden),
      "pane:right": () => void setPane("right", settings.detailHidden),
      "sidebar:filter": async () => {
        if (settings.sidebarHidden) await setPane("left", true);
        const el = document.querySelector<HTMLInputElement>(".sidebar .search");
        el?.focus();
        el?.select();
      },
      "message:send": () => (dialog = { kind: "send" }),
      "zoom:in": () => zoomBy(1),
      "zoom:out": () => zoomBy(-1),
      "zoom:reset": zoomReset,
      "app:signout": () => void signOut(),
      "toast:test": () => {
        toast("info", "Test info toast");
        toast("success", "Test success toast", "Production / crm-prod / orders");
        toast("warn", "Test warning toast", "Shown for 8 seconds");
        toast("error", "Test error toast", "Errors stay until dismissed");
      },
    }),
  );

  $effect(() => {
    void loadSettings();
  });

  // Independent of sign-in: the release check needs no Azure session.
  $effect(() => {
    checkForUpdate();
  });

  // --- auth ---------------------------------------------------------------

  $effect(() => {
    api
      .authStatus()
      .then((a) => {
        app.auth = a;
        if (a.signedIn) restore();
      })
      .catch(() => {})
      .finally(() => (app.authChecked = true));
  });

  $effect(() => {
    const off = EventsOn("entities:stale", (ev: EntityRef) => {
      const sel = app.selected;
      if (
        sel &&
        sel.kind !== "history" &&
        ev &&
        ev.namespace === sel.namespace &&
        ev.name === (sel.kind === "queue" ? sel.name : sel.topic)
      ) {
        fetchCounts();
      }
    });
    return off;
  });

  async function signOut() {
    app.auth = await api.signOut();
    app.selected = null;
    app.ctx = null;
    app.counts = null;
    tree.subs = null;
    resetMessages();
  }

  async function fetchCounts() {
    const ref = app.selected;
    if (!ref) return;
    try {
      const c = await api.getCounts(ref);
      if (app.selected === ref) app.counts = c;
    } catch (err) {
      toast("error", "Could not load message counts", api.errorText(err));
    }
  }

  // --- browsing -----------------------------------------------------------

  function selectEntity(sel: Selection) {
    const ns = findNamespace(sel.nsId);
    if (!ns) return;
    const sub = (tree.subs ?? []).find((x) => x.id === sel.subId);
    app.selected = {
      namespace: ns.fqdn,
      kind: sel.kind,
      topic: sel.topic,
      name: sel.name,
      deadLetter: false,
    };
    app.ctx = { subName: sub?.name ?? "", nsName: ns.name, nsId: sel.nsId };
    app.infoOnly = null;
    app.counts = null;
    resetMessages();
    if (sel.kind === "history") {
      view = "messages";
      loadHistory(true);
    } else {
      fetchCounts();
    }
  }

  function showMessages(deadLetter: boolean) {
    view = "messages";
    setDeadLetter(deadLetter);
  }

  function showProperties(target: PropsTarget, path: string[], sel?: Selection) {
    if (sel && sel.kind !== "history") {
      selectEntity(sel);
      view = "info";
    } else {
      app.infoOnly = { target, path: sel ? path.slice(0, -1) : path };
    }
  }

  function setDeadLetter(deadLetter: boolean) {
    if (!app.selected || app.selected.deadLetter === deadLetter) return;
    app.selected = { ...app.selected, deadLetter };
    resetMessages();
  }

  function refresh() {
    loadPage(true);
    if (!isHistory) fetchCounts();
  }

  async function loadPage(reset: boolean) {
    const ref = app.selected;
    if (!ref) return;
    if (ref.kind === "history") return loadHistory(reset);

    app.messagesLoading = true;
    try {
      const from = reset ? 0 : app.cursor;
      const page = await api.peek(ref, from, app.pageSize);
      const incoming = page.messages ?? [];

      app.messages = reset ? incoming : [...app.messages, ...incoming];
      app.cursor = page.nextSequence;
      app.exhausted = page.exhausted;

      app.peeked = true;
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
    fetchCounts();
  }
</script>

<svelte:window onkeydown={onwindowkeydown} />

{#if !app.authChecked}
  <div class="connect-screen"><span class="spinner"></span></div>
{:else if !app.auth.signedIn}
  <SignIn onsignedin={restore} />
{:else}
  <div class="workspace">
    <Pane side="left" field="sidebarWidthPx" hidden={settings.sidebarHidden} label="Resize the sidebar">
      <Sidebar onselect={selectEntity} onproperties={showProperties} />
    </Pane>

    <div class="main" tabindex="-1">
      {#if app.infoOnly}
        <div class="crumbs">
          {#each app.infoOnly.path as c, i}
            {#if i > 0}<span class="sepc">›</span>{/if}
            <span class:last={i === app.infoOnly.path.length - 1}>{c}</span>
          {/each}
        </div>
        <EntityInfo target={app.infoOnly.target} />
      {:else if !app.selected}
        <div class="empty">
          <div class="big">◧</div>
          <div>Pick a queue or subscription</div>
          <div class="hint">
            Browsing peeks messages without locking or removing them, so it is
            safe to look at a live subscription.
          </div>
        </div>
      {:else}
        <div class="crumbs">
          {#each crumbs as c, i}
            {#if i > 0}<span class="sepc">›</span>{/if}
            <span class:last={i === crumbs.length - 1}>{c}</span>
          {/each}
        </div>
        <div class="countbar">
          {#if isHistory}
            <span class="dim">🕘 History · read-only audit log</span>
          {:else}
          <span class="seg">
            <button class:on={view === "messages" && !app.selected.deadLetter} onclick={() => showMessages(false)}>
              Active <strong>{app.counts ? count(app.counts.active) : "–"}</strong>
            </button>
            <button class:on={view === "messages" && app.selected.deadLetter} onclick={() => showMessages(true)}>
              Dead-letter
              <strong class:warn={(app.counts?.deadLetter ?? 0) > 0}>{app.counts ? count(app.counts.deadLetter) : "–"}</strong>
            </button>
            <button class:on={view === "info"} onclick={() => (view = "info")}>Properties</button>
          </span>
          {/if}
        </div>
        {#if view === "info" && selectedTarget}
          <EntityInfo target={selectedTarget} />
        {:else}
        <div class="toolbar">
          <button class="tiny" onclick={refresh} disabled={app.messagesLoading}>
            ⟳ Refresh
          </button>
          <input
            class="num"
            type="number"
            min="1"
            max="250"
            bind:value={app.pageSize}
            title="Messages per page"
          />

          {#if !isHistory}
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
          {/if}

          <span class="grow"></span>

          {#if !isHistory}
            {#if app.selected.kind === "subscription" && !app.selected.deadLetter}
              <button class="ghost tiny" onclick={() => (dialog = { kind: "rules" })}>
                Filters
              </button>
            {/if}
            <button class="tiny danger" onclick={() => (dialog = { kind: "purge" })}>
              Purge
            </button>
          {/if}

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
          <Pane side="right" field="detailWidthPx" hidden={settings.detailHidden} label="Resize the message detail">
            <MessageDetail />
          </Pane>
        </div>
        {/if}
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
    {#if update.staged}
      <button class="tiny" onclick={installUpdate}>Restart to update</button>
    {:else if update.release?.newer}
      <button class="tiny" disabled={update.downloading} onclick={installUpdate}>
        {update.downloading ? "Downloading…" : `Update ${update.release.latest}`}
      </button>
    {/if}
    <span title="ja-service-bus-ui version">{update.version}</span>
    <button class="ghost tiny" onclick={() => (dialog = { kind: "settings" })} title="Settings (Ctrl+,)" aria-label="Settings">⚙</button>
  </div>
{/if}

{#if dialog.kind === "send"}
  <SendDialog
    initialEntity={app.selected?.kind === "subscription"
      ? app.selected.topic
      : (app.selected?.name ?? "")}
    onclose={() => (dialog = { kind: "none" })}
    onsent={fetchCounts}
  />
{:else if dialog.kind === "rules" && app.selected}
  <RulesDialog
    namespace={app.selected.namespace}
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

{#if dialog.kind === "settings"}
  <SettingsDialog onclose={() => (dialog = { kind: "none" })} />
{/if}

{#if palette}
  {#key palette}
    <GoTo
      mode={palette}
      onpick={pick}
      onrun={(id) => {
        palette = null;
        runCommand(id);
      }}
      onclose={() => (palette = null)}
    />
  {/key}
{/if}

<Toasts />
