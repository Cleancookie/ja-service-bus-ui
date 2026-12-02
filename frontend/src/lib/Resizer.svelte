<script lang="ts">
  // A pane's draggable edge, ported from ja-db's Resizer. Live while dragging,
  // saved to settings.json once on release rather than per pixel.
  import { PANE_LIMITS, settings, updateSettings, type PaneWidthField } from "./settings.svelte";

  interface Props {
    field: PaneWidthField;
    label: string;
    /** True when dragging leftwards grows the pane (a right-hand pane). */
    invert?: boolean;
    /** Which edge it sits on; the caller knows. */
    edge: "left" | "right";
    dragging?: boolean;
  }
  let { field, label, invert = false, edge, dragging = $bindable(false) }: Props = $props();

  const KEY_STEP = 16;
  let limits = $derived(PANE_LIMITS[field]);
  let startX = 0;
  let startSize = 0;

  const clamp = (px: number) => Math.round(Math.min(limits.max, Math.max(limits.min, px)));
  const sizeAt = (x: number) => startSize + (invert ? startX - x : x - startX);

  function set(px: number, save: boolean) {
    const next = clamp(px);
    if (next !== settings[field] || save) updateSettings({ [field]: next }, save);
    if (save) console.info("pane resized", field, next);
  }

  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    startX = e.clientX;
    startSize = settings[field];
    dragging = true;
  }

  function up(e: PointerEvent) {
    if (!dragging) return;
    (e.currentTarget as HTMLElement).releasePointerCapture(e.pointerId);
    dragging = false;
    set(sizeAt(e.clientX), true);
  }

  function key(e: KeyboardEvent) {
    const grow = invert ? "ArrowLeft" : "ArrowRight";
    const shrink = invert ? "ArrowRight" : "ArrowLeft";
    let to: number | null = null;
    if (e.key === grow) to = settings[field] + KEY_STEP;
    else if (e.key === shrink) to = settings[field] - KEY_STEP;
    else if (e.key === "Home") to = limits.default;
    if (to === null || e.ctrlKey || e.altKey || e.metaKey) return;
    e.preventDefault();
    e.stopPropagation();
    set(to, true);
  }

  // Stops a fast drag over the table painting a text selection across it.
  $effect(() => {
    if (!dragging) return;
    const prev = document.body.style.userSelect;
    document.body.style.userSelect = "none";
    return () => (document.body.style.userSelect = prev);
  });
</script>

<!-- A focusable separator is an ARIA widget; Svelte's check predates that. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  class="resizer {edge}"
  class:dragging
  role="separator"
  aria-orientation="vertical"
  aria-label={label}
  aria-valuenow={settings[field]}
  aria-valuemin={limits.min}
  aria-valuemax={limits.max}
  tabindex="0"
  title="Drag to resize · double-click to reset"
  onpointerdown={down}
  onpointermove={(e) => dragging && set(sizeAt(e.clientX), false)}
  onpointerup={up}
  onpointercancel={() => {
    if (!dragging) return;
    dragging = false;
    set(settings[field], true);
  }}
  onkeydown={key}
  ondblclick={() => set(limits.default, true)}
></div>
