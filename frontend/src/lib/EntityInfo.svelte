<script lang="ts">
  import * as api from "./api";
  import { toast } from "./state.svelte";
  import { ClipboardSetText } from "../../wailsjs/runtime/runtime";
  import { duration, fullTime, relative, stringifyValue } from "./format";
  import type { PropsSection, PropsTarget } from "./types";

  interface Props {
    target: PropsTarget;
  }
  let { target }: Props = $props();

  let sections = $state<PropsSection[]>([]);
  let loading = $state(true);
  let error = $state("");
  let nonce = $state(0);

  $effect(() => {
    const t = { ...target };
    void nonce;
    loading = true;
    api
      .getProperties(t)
      .then((s) => {
        sections = s;
        error = "";
      })
      .catch((err) => (error = api.errorText(err)))
      .finally(() => (loading = false));
  });

  type Row = { key: string; value: string; hint: string; empty: boolean };

  // ARM nests the interesting settings under "properties"; they are listed
  // first and without the prefix, followed by the resource envelope.
  function rows(resource: Record<string, unknown>): Row[] {
    const flat: [string, unknown][] = [];
    const walk = (v: unknown, key: string) => {
      if (v && typeof v === "object" && !Array.isArray(v)) {
        for (const [k, x] of Object.entries(v)) walk(x, key ? `${key}.${k}` : k);
      } else flat.push([key, v]);
    };
    walk(resource, "");
    const inner = (k: string) => k.startsWith("properties.");
    return flat
      .map(([k, v]): [string, unknown, boolean] => [inner(k) ? k.slice(11) : k, v, inner(k)])
      .sort((a, b) => Number(b[2]) - Number(a[2]) || a[0].localeCompare(b[0]))
      .map(([key, v]) => ({ key, ...describe(v) }));
  }

  function describe(v: unknown): { value: string; hint: string; empty: boolean } {
    if (v === null || v === undefined || v === "") return { value: "—", hint: "", empty: true };
    if (typeof v === "string") {
      if (v.startsWith("0001-01-01")) return { value: "never", hint: "", empty: true };
      const d = duration(v);
      if (d) return { value: d, hint: v, empty: false };
      if (/^\d{4}-\d\d-\d\dT/.test(v)) return { value: fullTime(v), hint: relative(v), empty: false };
    }
    return { value: stringifyValue(v), hint: "", empty: false };
  }

  async function copyJson(s: PropsSection) {
    try {
      await ClipboardSetText(JSON.stringify(s.resource, null, 2));
      toast("success", "Copied", `${s.title} JSON`);
    } catch (err) {
      toast("error", "Copy failed", String(err));
    }
  }
</script>

<div class="entity-info">
  {#if loading && sections.length === 0}
    <div class="empty"><span class="spinner"></span></div>
  {:else if error}
    <div class="callout danger">{error}</div>
  {:else}
    {#each sections as s (s.title)}
      <section>
        <div class="info-head">
          <h3>{s.title}</h3>
          <span class="grow"></span>
          {#if s === sections[0]}
            <button class="ghost tiny" onclick={() => nonce++} disabled={loading}>⟳ Refresh</button>
          {/if}
          <button class="ghost tiny" onclick={() => copyJson(s)}>Copy JSON</button>
        </div>
        <table class="props">
          <tbody>
            {#each rows(s.resource) as r (r.key)}
              <tr>
                <td class="k">{r.key}</td>
                <td class="v" class:empty={r.empty}>
                  {r.value}
                  {#if r.hint}<span class="hint"> ({r.hint})</span>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </section>
    {/each}
  {/if}
</div>

<style>
  .entity-info {
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: 8px 12px 24px;
  }
  section + section {
    margin-top: 20px;
  }
  .info-head {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 0 6px;
  }
  h3 {
    margin: 0;
    font-size: 1em;
  }
  .grow {
    flex: 1;
  }
  .hint {
    color: var(--dim);
  }
</style>
