<script lang="ts">
  import { app, toast } from "./state.svelte";
  import {
    bytes,
    describeValue,
    fullTime,
    relative,
    stringifyValue,
  } from "./format";
  import { parseJson } from "./json";
  import JsonView from "./JsonView.svelte";

  type Tab = "body" | "properties" | "system" | "json" | "raw";
  let tab = $state<Tab>("body");

  let m = $derived(app.detail);

  let props = $derived(Object.entries(m?.applicationProperties ?? {}));

  // The broker-set fields, in the order an operator tends to want them:
  // identity first, then routing, then lifecycle.
  let systemRows = $derived.by(() => {
    if (!m) return [] as Array<[string, string, string?]>;

    const rows: Array<[string, string, string?]> = [
      ["Sequence number", String(m.sequenceNumber)],
      ["Message ID", m.messageId],
      ["Correlation ID", m.correlationId],
      ["Subject (Label)", m.subject],
      ["Content type", m.contentType],
      ["Session ID", m.sessionId],
      ["Partition key", m.partitionKey],
      ["Reply to", m.replyTo],
      ["Reply to session", m.replyToSessionId],
      ["To", m.to],
      ["Delivery count", String(m.deliveryCount)],
      ["State", m.state],
      ["Body size", bytes(m.bodySize)],
      ["Time to live", m.timeToLive],
    ];

    if (m.enqueuedTime)
      rows.push(["Enqueued", fullTime(m.enqueuedTime), relative(m.enqueuedTime)]);
    if (m.expiresAt)
      rows.push(["Expires", fullTime(m.expiresAt), relative(m.expiresAt)]);
    if (m.scheduledEnqueueTime)
      rows.push([
        "Scheduled for",
        fullTime(m.scheduledEnqueueTime),
        relative(m.scheduledEnqueueTime),
      ]);
    if (m.lockedUntil)
      rows.push([
        "Locked until",
        fullTime(m.lockedUntil),
        relative(m.lockedUntil),
      ]);
    if (m.lockToken) rows.push(["Lock token", m.lockToken]);

    if (m.deadLetterReason)
      rows.push(["Dead-letter reason", m.deadLetterReason]);
    if (m.deadLetterDescription)
      rows.push(["Dead-letter description", m.deadLetterDescription]);
    if (m.deadLetterSource) rows.push(["Dead-letter source", m.deadLetterSource]);

    return rows;
  });

  // The parsed message, without the source it was parsed from.
  let parsed = $derived.by(() => {
    if (!m) return null;
    const { raw: _raw, unparsed: _unparsed, ...rest } = m;
    return rest;
  });
  let parsedJson = $derived(parsed ? JSON.stringify(parsed, null, 2) : "");
  let originals = $derived(
    new Map(Object.entries(m?.unparsed ?? {}).map(([k, v]) => [`$.${k}`, v])),
  );

  // JSON bodies and the raw message render as a tree. parseJson refuses
  // documents over JSON_VIEW_MAX_CHARS and anything invalid; those fall back
  // to plain text, with the reason shown.
  let bodyParse = $derived(m?.bodyKind === "json" ? parseJson(m.body) : null);
  let parsedParse = $derived(parsedJson ? parseJson(parsedJson) : null);
  let asText = $state(false);

  async function copy(text: string, what: string) {
    try {
      await navigator.clipboard.writeText(text);
      toast("success", `Copied ${what}`);
    } catch {
      toast("error", "Clipboard is not available");
    }
  }
</script>

<div class="detail-pane" tabindex="-1">
  {#if !m}
    <div class="empty">
      <div class="big">☰</div>
      <div>Select a message</div>
      <div class="hint">
        Its payload, application properties and broker metadata appear here.
      </div>
    </div>
  {:else}
    <div class="tabs">
      <div
        class="tab"
        class:active={tab === "body"}
        role="button"
        tabindex="0"
        onclick={() => (tab = "body")}
        onkeydown={(e) => e.key === "Enter" && (tab = "body")}
      >
        Body<span class="badge">{m.bodyKind}</span>
      </div>
      <div
        class="tab"
        class:active={tab === "properties"}
        role="button"
        tabindex="0"
        onclick={() => (tab = "properties")}
        onkeydown={(e) => e.key === "Enter" && (tab = "properties")}
      >
        Properties<span class="badge">{props.length}</span>
      </div>
      <div
        class="tab"
        class:active={tab === "system"}
        role="button"
        tabindex="0"
        onclick={() => (tab = "system")}
        onkeydown={(e) => e.key === "Enter" && (tab = "system")}
      >
        Broker
      </div>
      <div
        class="tab"
        class:active={tab === "json"}
        role="button"
        tabindex="0"
        onclick={() => (tab = "json")}
        onkeydown={(e) => e.key === "Enter" && (tab = "json")}
      >
        JSON{#if originals.size}<span class="badge" title="Values that could not be parsed">⚠ {originals.size}</span>{/if}
      </div>
      <div
        class="tab"
        class:active={tab === "raw"}
        role="button"
        tabindex="0"
        onclick={() => (tab = "raw")}
        onkeydown={(e) => e.key === "Enter" && (tab = "raw")}
      >
        Raw
      </div>
      <span style="flex:1"></span>
      {#if (tab === "body" && bodyParse?.ok) || (tab === "json" && parsedParse?.ok)}
        <button class="ghost tiny" style="margin:4px 0" onclick={() => (asText = !asText)}>
          {asText ? "Tree" : "Text"}
        </button>
      {/if}
      <button
        class="ghost tiny"
        style="margin:4px 6px"
        onclick={() =>
          copy(
            tab === "raw" ? m.raw : tab === "body" ? m.body : parsedJson,
            tab === "body" ? "body" : tab === "raw" ? "raw message" : "message JSON",
          )}
      >
        Copy
      </button>
    </div>

    <div class="detail-body">
      {#if tab === "body"}
        {#if m.bodyKind === "binary"}
          <div class="callout warn">
            This body is not valid UTF-8, so it is shown as base64.
            {bytes(m.bodySize)} of binary.
          </div>
          <pre class="payload">{m.bodyBase64}</pre>
        {:else if m.body === ""}
          <div class="empty" style="padding:20px">
            <div>Empty body</div>
          </div>
        {:else if bodyParse?.ok && !asText}
          <JsonView value={bodyParse.value} />
        {:else}
          {#if bodyParse && !bodyParse.ok}
            <div class="callout warn">Shown as text: {bodyParse.reason}.</div>
          {/if}
          <pre class="payload">{m.body}</pre>
        {/if}
      {:else if tab === "properties"}
        {#if props.length === 0}
          <div class="empty" style="padding:20px">
            <div>No application properties</div>
            <div class="hint">
              These are the custom key/value pairs a publisher attaches to a
              message — the equivalent of HTTP headers. Subscription SQL filters
              match on them.
            </div>
          </div>
        {:else}
          <table class="props">
            <tbody>
              {#each props as [k, v] (k)}
                <tr>
                  <td class="k">
                    {k}<span class="type-tag">{describeValue(v)}</span>
                  </td>
                  <td class="v" class:empty={v === null || v === ""}>
                    {v === null ? "null" : v === "" ? "(empty)" : stringifyValue(v)}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      {:else if tab === "system"}
        <table class="props">
          <tbody>
            {#each systemRows as [k, v, rel] (k)}
              <tr>
                <td class="k">{k}</td>
                <td class="v" class:empty={!v}>
                  {v || "—"}
                  {#if rel}
                    <span style="color:var(--dim)"> ({rel})</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      {:else if tab === "json"}
        {#if parsedParse?.ok && !asText}
          <JsonView value={parsedParse.value} {originals} />
        {:else}
          {#if parsedParse && !parsedParse.ok}
            <div class="callout warn">Shown as text: {parsedParse.reason}.</div>
          {/if}
          <pre class="payload">{parsedJson}</pre>
        {/if}
      {:else if m.raw}
        <pre class="payload">{m.raw}</pre>
      {:else}
        <div class="empty" style="padding:20px">
          <div>No raw source for this message</div>
        </div>
      {/if}
    </div>
  {/if}
</div>
