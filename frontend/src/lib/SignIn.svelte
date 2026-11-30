<script lang="ts">
  import * as api from "./api";
  import { app } from "./state.svelte";

  let { onsignedin }: { onsignedin: () => void } = $props();

  let pending = $state(false);
  let error = $state("");

  async function signIn() {
    pending = true;
    error = "";
    try {
      app.auth = await api.signIn();
      onsignedin();
    } catch (err) {
      error = api.errorText(err);
    } finally {
      pending = false;
    }
  }
</script>

<div class="connect-screen">
  <div class="connect-card signin-card">
    <h1>ja-service-bus<span>-ui</span></h1>
    <p class="sub">
      A fast browser for Azure Service Bus queues, topics and subscriptions.
    </p>
    <button class="primary" onclick={signIn} disabled={pending}>
      Sign in with Azure
    </button>
    {#if pending}
      <div class="signin-status">
        <span class="spinner"></span> Complete sign-in in your browser…
      </div>
    {/if}
    {#if error}
      <div class="callout danger">{error}</div>
    {/if}
  </div>
</div>
