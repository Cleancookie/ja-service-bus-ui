<script lang="ts">
  // A side pane that slides shut and has a draggable inner edge, as ja-db's
  // TabStrip and RowPane do. Two layers: the slot animates its width so the
  // rest of the layout closes up, the content slides out at its full width so
  // it never reflows mid-animation.
  import type { Snippet } from "svelte";
  import Resizer from "./Resizer.svelte";
  import { settings, type PaneWidthField } from "./settings.svelte";

  interface Props {
    side: "left" | "right";
    field: PaneWidthField;
    hidden: boolean;
    label: string;
    children: Snippet;
  }
  let { side, field, hidden, label, children }: Props = $props();

  let dragging = $state(false);
  let width = $derived(settings[field]);
</script>

<div
  class="pane-slot {side}"
  class:closed={hidden}
  class:dragging
  data-pane={side}
  style="width:{hidden ? 0 : width}px"
  aria-hidden={hidden}
  inert={hidden}
>
  <div class="pane-inner" style="width:{width}px">
    {@render children()}
  </div>
  <Resizer {field} {label} edge={side === "left" ? "right" : "left"} invert={side === "right"} bind:dragging />
</div>
