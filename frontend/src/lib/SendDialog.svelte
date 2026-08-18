<script lang="ts">
  import Modal from "./Modal.svelte";
  import * as api from "./api";
  import { app, toast, withBusy } from "./state.svelte";
  import type { SendOptions, Template } from "./types";

  interface Props {
    /** Entity to preselect, usually whatever the sidebar has selected. */
    initialEntity: string;
    onclose: () => void;
    onsent: () => void;
  }
  let { initialEntity, onclose, onsent }: Props = $props();

  type PropType = "string" | "number" | "boolean";
  interface PropRow {
    key: string;
    value: string;
    type: PropType;
  }

  // Seeded once on mount: the dialog is created fresh each time it opens, and
  // from then on the field belongs to the user.
  // svelte-ignore state_referenced_locally
  let entity = $state(initialEntity);
  let body = $state("");
  let contentType = $state("application/json");
  let subject = $state("");
  let messageId = $state("");
  let correlationId = $state("");
  let sessionId = $state("");
  let partitionKey = $state("");
  let rows = $state<PropRow[]>([]);
  let batchCount = $state(1);
  let scheduleFor = $state("");
  let templateName = $state("");
  let saveAsName = $state("");
  let showSave = $state(false);

  // Sending to a subscription is not a thing - only queues and topics accept
  // messages - so the picker offers exactly those.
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

  let bodyIsJson = $derived(contentType.includes("json"));

  let jsonError = $derived.by(() => {
    if (!bodyIsJson || !body.trim()) return "";
    try {
      JSON.parse(body);
      return "";
    } catch (e) {
      return e instanceof Error ? e.message : "invalid JSON";
    }
  });

  $effect(() => {
    api
      .listTemplates()
      .then((t) => (app.templates = t))
      .catch(() => {});
  });

  function inferType(v: unknown): PropType {
    if (typeof v === "number") return "number";
    if (typeof v === "boolean") return "boolean";
    return "string";
  }

  function applyTemplate(name: string) {
    templateName = name;
    if (!name) return;

    const t = app.templates.find((x) => x.name === name);
    if (!t) return;

    body = t.body;
    contentType = t.contentType;
    subject = t.subject;
    if (t.entity) entity = t.entity;
    rows = Object.entries(t.applicationProperties ?? {}).map(([k, v]) => ({
      key: k,
      value: v === null ? "" : String(v),
      type: inferType(v),
    }));
  }

  function addRow() {
    rows = [...rows, { key: "", value: "", type: "string" }];
  }

  function removeRow(i: number) {
    rows = rows.filter((_, idx) => idx !== i);
  }

  /** buildProperties converts the editor rows into the typed map the broker
      stores. Types are explicit because a SQL filter comparing to 1 does not
      match the string "1". */
  function buildProperties(): Record<string, unknown> {
    const out: Record<string, unknown> = {};
    for (const r of rows) {
      const key = r.key.trim();
      if (!key) continue;

      if (r.type === "number") {
        const n = Number(r.value);
        out[key] = Number.isFinite(n) ? n : 0;
      } else if (r.type === "boolean") {
        out[key] = r.value.trim().toLowerCase() === "true";
      } else {
        out[key] = r.value;
      }
    }
    return out;
  }

  function buildOptions(): SendOptions {
    return {
      entity: entity.trim(),
      body,
      contentType: contentType.trim(),
      subject: subject.trim(),
      messageId: messageId.trim(),
      correlationId: correlationId.trim(),
      sessionId: sessionId.trim(),
      partitionKey: partitionKey.trim(),
      applicationProperties: buildProperties(),
      // datetime-local gives a local wall-clock string; the backend wants
      // RFC3339, and going through Date applies the right offset.
      scheduleFor: scheduleFor ? new Date(scheduleFor).toISOString() : "",
    };
  }

  async function send() {
    const opts = buildOptions();
    if (!opts.entity) {
      toast("warn", "Choose a topic or queue to send to");
      return;
    }

    try {
      const message = await withBusy("Sending", () =>
        batchCount > 1
          ? api.sendBatch(opts, batchCount)
          : api.sendMessage(opts),
      );
      toast("success", message);
      onsent();
      onclose();
    } catch (err) {
      toast("error", "Send failed", api.errorText(err));
    }
  }

  async function saveTemplate() {
    if (!saveAsName.trim()) return;

    const tpl: Template = {
      name: saveAsName.trim(),
      description: "",
      entity: entity.trim(),
      body,
      contentType: contentType.trim(),
      subject: subject.trim(),
      applicationProperties: buildProperties(),
      builtIn: false,
      lastUsed: new Date().toISOString(),
    };

    try {
      await api.saveTemplate(tpl);
      app.templates = await api.listTemplates();
      templateName = tpl.name;
      showSave = false;
      saveAsName = "";
      toast("success", `Saved template "${tpl.name}"`);
    } catch (err) {
      toast("error", "Could not save the template", api.errorText(err));
    }
  }

  async function removeTemplate() {
    const t = app.templates.find((x) => x.name === templateName);
    if (!t || t.builtIn) return;

    try {
      await api.deleteTemplate(t.name);
      app.templates = await api.listTemplates();
      templateName = "";
      toast("info", `Deleted template "${t.name}"`);
    } catch (err) {
      toast("error", "Could not delete the template", api.errorText(err));
    }
  }

  let selectedTemplate = $derived(
    app.templates.find((t) => t.name === templateName),
  );
</script>

<Modal title="Send message" wide {onclose}>
  <div class="field-row">
    <div class="field" style="flex:2">
      <label for="tpl">Template</label>
      <select
        id="tpl"
        value={templateName}
        onchange={(e) => applyTemplate(e.currentTarget.value)}
      >
        <option value="">— start from blank —</option>
        <optgroup label="Built-in">
          {#each app.templates.filter((t) => t.builtIn) as t (t.name)}
            <option value={t.name}>{t.name}</option>
          {/each}
        </optgroup>
        {#if app.templates.some((t) => !t.builtIn)}
          <optgroup label="Saved">
            {#each app.templates.filter((t) => !t.builtIn) as t (t.name)}
              <option value={t.name}>{t.name}</option>
            {/each}
          </optgroup>
        {/if}
      </select>
    </div>
    <div class="field" style="flex:0 0 auto;display:flex;align-items:flex-end;gap:6px">
      <button class="tiny" onclick={() => (showSave = !showSave)}>
        Save as template
      </button>
      {#if selectedTemplate && !selectedTemplate.builtIn}
        <button class="tiny danger" onclick={removeTemplate}>Delete</button>
      {/if}
    </div>
  </div>

  {#if selectedTemplate?.description}
    <div class="callout info">{selectedTemplate.description}</div>
  {/if}

  {#if showSave}
    <div class="field-row">
      <div class="field" style="flex:1">
        <input
          bind:value={saveAsName}
          placeholder="Template name"
          onkeydown={(e) => e.key === "Enter" && saveTemplate()}
        />
      </div>
      <div class="field" style="flex:0 0 auto">
        <button class="primary" onclick={saveTemplate} disabled={!saveAsName.trim()}>
          Save
        </button>
      </div>
    </div>
  {/if}

  <hr />

  <div class="field">
    <label for="target">Send to</label>
    <div style="display:flex;gap:8px">
      <select
        id="target"
        style="flex:0 0 45%"
        value={targets.some((t) => t.value === entity) ? entity : ""}
        onchange={(e) => (entity = e.currentTarget.value)}
      >
        <option value="">— pick —</option>
        {#each targets as t (t.value)}
          <option value={t.value}>{t.label}</option>
        {/each}
      </select>
      <input bind:value={entity} placeholder="or type an entity name" />
    </div>
  </div>

  <div class="field-row">
    <div class="field">
      <label for="ct">Content type</label>
      <input id="ct" bind:value={contentType} />
    </div>
    <div class="field">
      <label for="subj">Subject (Label)</label>
      <input id="subj" bind:value={subject} />
    </div>
  </div>

  <div class="field">
    <label for="body">Body</label>
    <textarea id="body" rows="10" bind:value={body}></textarea>
    {#if jsonError}
      <div class="callout warn" style="margin-top:6px">
        Content type says JSON but the body does not parse: <code>{jsonError}</code>
        — it will still be sent exactly as typed.
      </div>
    {/if}
  </div>

  <div class="group-title">Application properties</div>
  <div class="kv-editor">
    {#each rows as row, i (i)}
      <div class="kv-row">
        <input placeholder="key" bind:value={row.key} />
        <select style="flex:0 0 100px" bind:value={row.type}>
          <option value="string">string</option>
          <option value="number">number</option>
          <option value="boolean">boolean</option>
        </select>
        {#if row.type === "boolean"}
          <select bind:value={row.value}>
            <option value="true">true</option>
            <option value="false">false</option>
          </select>
        {:else}
          <input placeholder="value" bind:value={row.value} />
        {/if}
        <button class="ghost tiny" onclick={() => removeRow(i)} aria-label="Remove">✕</button>
      </div>
    {/each}
    <div>
      <button class="tiny" onclick={addRow}>+ Add property</button>
    </div>
  </div>

  <div class="group-title">Identity and routing</div>
  <div class="field-row">
    <div class="field">
      <label for="mid">Message ID</label>
      <input id="mid" bind:value={messageId} placeholder="auto" />
    </div>
    <div class="field">
      <label for="cid">Correlation ID</label>
      <input id="cid" bind:value={correlationId} />
    </div>
  </div>
  <div class="field-row">
    <div class="field">
      <label for="sid">Session ID</label>
      <input id="sid" bind:value={sessionId} />
    </div>
    <div class="field">
      <label for="pk">Partition key</label>
      <input id="pk" bind:value={partitionKey} />
    </div>
  </div>

  <div class="group-title">Delivery</div>
  <div class="field-row">
    <div class="field">
      <label for="cnt">Copies to send</label>
      <input id="cnt" type="number" min="1" max="500" bind:value={batchCount} />
    </div>
    <div class="field">
      <label for="sched">Scheduled enqueue time</label>
      <input id="sched" type="datetime-local" bind:value={scheduleFor} />
    </div>
  </div>

  {#if batchCount > 1}
    <div class="callout info">
      Sending {batchCount} copies. Each gets <code>asbpro.batchIndex</code> and,
      if a message ID is set, a numbered suffix so duplicate detection does not
      swallow them.
    </div>
  {/if}

  {#snippet footer()}
    <button onclick={onclose}>Cancel</button>
    <button class="primary" onclick={send} disabled={app.busy || !entity.trim()}>
      {#if app.busy}<span class="spinner"></span>{/if}
      Send{batchCount > 1 ? ` ×${batchCount}` : ""}
    </button>
  {/snippet}
</Modal>
