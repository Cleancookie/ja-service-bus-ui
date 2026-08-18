<script lang="ts">
  import type { Snippet } from "svelte";
  import Modal from "./Modal.svelte";

  interface Props {
    title: string;
    confirmLabel?: string;
    danger?: boolean;
    /** When set, the user must type this exactly before confirming. Used for
        operations with no undo, so a stray click cannot trigger them. */
    typeToConfirm?: string;
    onconfirm: () => void;
    oncancel: () => void;
    children: Snippet;
  }

  let {
    title,
    confirmLabel = "Confirm",
    danger = false,
    typeToConfirm = "",
    onconfirm,
    oncancel,
    children,
  }: Props = $props();

  let typed = $state("");
  let ready = $derived(!typeToConfirm || typed === typeToConfirm);
</script>

<Modal {title} onclose={oncancel}>
  {@render children()}

  {#if typeToConfirm}
    <div class="field" style="margin-top:14px">
      <label for="confirm-input">
        Type <code>{typeToConfirm}</code> to confirm
      </label>
      <input
        id="confirm-input"
        bind:value={typed}
        placeholder={typeToConfirm}
        onkeydown={(e) => e.key === "Enter" && ready && onconfirm()}
      />
    </div>
  {/if}

  {#snippet footer()}
    <button onclick={oncancel}>Cancel</button>
    <button class={danger ? "danger" : "primary"} onclick={onconfirm} disabled={!ready}>
      {confirmLabel}
    </button>
  {/snippet}
</Modal>
