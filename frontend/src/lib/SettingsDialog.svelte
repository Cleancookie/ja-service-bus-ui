<script lang="ts">
  import Modal from "./Modal.svelte";
  import { THEMES } from "./themes.svelte";
  import {
    ANIMATION_SCALES,
    FONT_DEFAULT,
    FONT_MAX,
    FONT_MIN,
    settings,
    updateSettings,
    zoomPercent,
  } from "./settings.svelte";
  import { COMMANDS, bindingsOf, conflictsFor, defaultBindings, runCommand, type CommandDef } from "./commands";
  import { app } from "./state.svelte";
  import { chord, display, isBindable } from "./hotkeys";

  let { onclose }: { onclose: () => void } = $props();

  // --- keyboard recorder ---------------------------------------------------

  let recording = $state<string | null>(null);
  let notice = $state("");

  function setBinding(id: string, chords: string[]) {
    const hotkeys = { ...settings.hotkeys };
    const def = COMMANDS.find((c) => c.id === id)!;
    const same = chords.length === defaultBindings(def).length && chords.every((c, i) => c === defaultBindings(def)[i]);
    if (same) delete hotkeys[id];
    else hotkeys[id] = chords;
    updateSettings({ hotkeys });
  }

  // Capture phase and stopImmediatePropagation so the pressed chord is recorded
  // instead of running, and Esc cancels instead of closing the dialog.
  $effect(() => {
    if (!recording) return;
    const id = recording;
    const onkey = (e: KeyboardEvent) => {
      e.preventDefault();
      e.stopImmediatePropagation();
      if (e.key === "Escape") {
        recording = null;
        notice = "";
        return;
      }
      const c = chord(e);
      if (!c) return;
      if (!isBindable(c)) {
        notice = `${display(c)} needs Ctrl or Alt, or be a function key`;
        return;
      }
      const clash = conflictsFor(id, c);
      if (clash.length) {
        notice = `${display(c)} is already used by ${clash.map((x) => x.title).join(", ")}. Press another key or Esc.`;
        return;
      }
      setBinding(id, [c]);
      recording = null;
      notice = "";
    };
    window.addEventListener("keydown", onkey, true);
    return () => window.removeEventListener("keydown", onkey, true);
  });

  const isCustom = (c: CommandDef) => c.id in settings.hotkeys;
  const anyCustom = $derived(Object.keys(settings.hotkeys).length > 0);

  function label(k: number | null) {
    if (k === null) return "System (off if the OS asks for reduced motion)";
    if (k === 0) return "Off";
    return `${k}×${k < 1 ? " (faster)" : k > 1 ? " (slower)" : ""}`;
  }
</script>

<Modal title="Settings" wide {onclose}>
  <section class="set-sec">
    <h3>Appearance</h3>

    <div class="set-row">
      <div class="set-name">Theme</div>
      <div class="theme-grid">
        {#each THEMES as t (t.id)}
          <button
            class="theme-card"
            class:on={settings.theme === t.id}
            onclick={() => updateSettings({ theme: t.id })}
            title={t.note}
          >
            <span class="theme-sw" style="background:{t.swatch.bg}">
              <span style="background:{t.swatch.accent}"></span>
            </span>
            {t.name}
          </button>
        {/each}
      </div>
    </div>

    <div class="set-row">
      <div class="set-name">
        Font size and zoom
        <div class="set-hint">Scales the whole interface. Ctrl + / Ctrl - / Ctrl 0 work anywhere.</div>
      </div>
      <div class="set-ctl">
        <input
          type="range"
          min={FONT_MIN}
          max={FONT_MAX}
          step="1"
          value={settings.fontSizePx}
          oninput={(e) => updateSettings({ fontSizePx: +e.currentTarget.value }, false)}
          onchange={(e) => updateSettings({ fontSizePx: +e.currentTarget.value })}
          aria-label="Font size"
        />
        <span class="set-val">{settings.fontSizePx}px · {zoomPercent()}%</span>
        <button class="tiny" disabled={settings.fontSizePx === FONT_DEFAULT} onclick={() => updateSettings({ fontSizePx: FONT_DEFAULT })}>Reset</button>
      </div>
    </div>

    <div class="set-row">
      <div class="set-name">
        Animation speed
        <div class="set-hint">Multiplies every animation's duration.</div>
      </div>
      <div class="set-ctl">
        <select
          value={String(settings.animationScale)}
          onchange={(e) => updateSettings({ animationScale: e.currentTarget.value === "null" ? null : Number(e.currentTarget.value) })}
        >
          {#each ANIMATION_SCALES as k}
            <option value={String(k)}>{label(k)}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="set-row">
      <div class="set-name">
        Audit history endpoint
        <div class="set-hint">Cosmos account behind each topic's History node. Empty hides it. Reload the tree to apply.</div>
      </div>
      <div class="set-ctl">
        <input
          type="text"
          value={settings.auditCosmosEndpoint}
          onchange={(e) => updateSettings({ auditCosmosEndpoint: e.currentTarget.value.trim() })}
          aria-label="Audit Cosmos endpoint"
        />
      </div>
    </div>
  </section>

  <section class="set-sec">
    <div class="set-headrow">
      <h3>Keyboard</h3>
      <button class="tiny" disabled={!anyCustom} onclick={() => updateSettings({ hotkeys: {} })}>Reset all</button>
    </div>
    <div class="set-hint">Click a chord, then press the new one. Esc cancels.</div>
    <div class="keys">
      {#each COMMANDS as c (c.id)}
        {@const binds = bindingsOf(c)}
        <div class="key-row">
          <span class="key-title">{c.title}</span>
          <button
            class="key-chord"
            class:rec={recording === c.id}
            onclick={() => { recording = c.id; notice = ""; }}
          >
            {#if recording === c.id}
              Press keys…
            {:else if binds.length}
              {binds.map(display).join("  /  ")}
            {:else}
              <span class="faint">Unbound</span>
            {/if}
          </button>
          <button
            class="ghost tiny"
            disabled={!isCustom(c)}
            onclick={() => setBinding(c.id, defaultBindings(c))}
            title="Restore default"
            aria-label="Reset {c.title}">↺</button
          >
          <button
            class="ghost tiny"
            disabled={binds.length === 0}
            onclick={() => setBinding(c.id, [])}
            title="Remove binding"
            aria-label="Unbind {c.title}">✕</button
          >
        </div>
        {#if recording === c.id && notice}<div class="key-warn">{notice}</div>{/if}
      {/each}
    </div>
  </section>

  {#if app.auth.signedIn}
    <section class="set-sec">
      <h3>Account</h3>
      <div class="set-row">
        <span title={app.auth.tenantId}>{app.auth.account}</span>
        <button class="tiny" onclick={() => { onclose(); runCommand("app:signout"); }}>Sign out</button>
      </div>
    </section>
  {/if}

  {#snippet footer()}
    <button class="primary" onclick={onclose}>Done</button>
  {/snippet}
</Modal>
