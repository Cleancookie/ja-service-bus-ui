<script lang="ts">
  import * as api from "./api";
  import { app, toast } from "./state.svelte";
  import type { Profile } from "./types";

  interface Props {
    onconnected: () => void;
  }
  let { onconnected }: Props = $props();

  let connString = $state("");
  let profiles = $state<Profile[]>([]);
  let connecting = $state(false);
  let saveProfile = $state(true);
  let profileName = $state("");
  let allowPlaintext = $state(false);

  // A connection string is long and mostly noise; the namespace host is the
  // part worth echoing back so the user can see they pasted the right one.
  let detectedNamespace = $derived.by(() => {
    const m = connString.match(/Endpoint=sb:\/\/([^;/]+)/i);
    return m ? m[1] : "";
  });

  let keyringMissing = $derived(
    !app.connection.keyringAvailable && app.connection.profilePath !== "",
  );

  async function refreshProfiles() {
    try {
      profiles = await api.listProfiles();
    } catch (err) {
      // Not fatal - connecting by pasting a string still works.
      profiles = [];
    }
  }

  $effect(() => {
    refreshProfiles();
  });

  $effect(() => {
    if (detectedNamespace && !profileName) {
      profileName = detectedNamespace.replace(/\.servicebus\.windows\.net$/i, "");
    }
  });

  async function connect() {
    if (!connString.trim()) return;
    connecting = true;
    try {
      const info = await api.connect(connString.trim());
      app.connection = info;

      if (saveProfile && profileName.trim()) {
        try {
          await api.saveProfile(
            profileName.trim(),
            info.namespace,
            connString.trim(),
            allowPlaintext,
          );
        } catch (err) {
          toast(
            "warn",
            "Connected, but the profile was not saved",
            api.errorText(err),
          );
        }
      }

      connString = "";
      onconnected();
    } catch (err) {
      toast("error", "Could not connect", api.errorText(err));
    } finally {
      connecting = false;
    }
  }

  async function connectSaved(name: string) {
    connecting = true;
    try {
      app.connection = await api.connectProfile(name);
      onconnected();
    } catch (err) {
      toast("error", `Could not connect using "${name}"`, api.errorText(err));
    } finally {
      connecting = false;
    }
  }

  async function removeProfile(name: string, e: MouseEvent) {
    e.stopPropagation();
    try {
      await api.deleteProfile(name);
      await refreshProfiles();
      toast("info", `Removed profile "${name}"`);
    } catch (err) {
      toast("error", "Could not remove the profile", api.errorText(err));
    }
  }
</script>

<div class="connect-screen">
  <div class="connect-card">
    <h1>asb<span>-pro</span></h1>
    <p class="sub">
      A fast browser for Azure Service Bus queues, topics and subscriptions.
    </p>

    {#if profiles.length > 0}
      <div class="group-title">Saved connections</div>
      {#each profiles as p (p.name)}
        <div
          class="profile-row"
          role="button"
          tabindex="0"
          onclick={() => connectSaved(p.name)}
          onkeydown={(e) => e.key === "Enter" && connectSaved(p.name)}
        >
          <div style="flex:1;min-width:0">
            <div class="pname">{p.name}</div>
            <div class="pns">{p.namespace}</div>
          </div>
          {#if p.secretInFile}
            <span class="pill dl" title="Stored in plain text on this machine">
              plaintext
            </span>
          {/if}
          <button
            class="ghost tiny"
            onclick={(e) => removeProfile(p.name, e)}
            aria-label="Delete profile">✕</button
          >
        </div>
      {/each}
      <hr />
    {/if}

    <div class="field">
      <label for="cs">Connection string</label>
      <textarea
        id="cs"
        rows="4"
        bind:value={connString}
        placeholder="Endpoint=sb://your-namespace.servicebus.windows.net/;SharedAccessKeyName=RootManageSharedAccessKey;SharedAccessKey=..."
      ></textarea>
    </div>

    {#if detectedNamespace}
      <div class="callout info">
        Namespace: <code>{detectedNamespace}</code>
      </div>
    {/if}

    <label class="checkline">
      <input type="checkbox" bind:checked={saveProfile} />
      Remember this connection
    </label>

    {#if saveProfile}
      <div class="field">
        <label for="pn">Profile name</label>
        <input id="pn" bind:value={profileName} placeholder="my-namespace" />
      </div>

      {#if keyringMissing}
        <div class="callout warn">
          No OS keyring is available here, so the connection string would be
          written to <code>{app.connection.profilePath}</code> in plain text.
          {#if app.connection.keyringReason}
            <div style="margin-top:6px;opacity:0.8;font-size:11px">
              {app.connection.keyringReason}
            </div>
          {/if}
        </div>
        <label class="checkline">
          <input type="checkbox" bind:checked={allowPlaintext} />
          Store it in plain text anyway
        </label>
      {/if}
    {/if}

    <div style="display:flex;gap:8px;margin-top:14px">
      <button
        class="primary"
        onclick={connect}
        disabled={connecting || !connString.trim()}
      >
        {#if connecting}<span class="spinner"></span>{/if}
        Connect
      </button>
    </div>

    <div class="callout info" style="margin-top:20px">
      A <strong>Manage</strong> policy is needed to list queues, topics and
      subscriptions. <strong>Listen</strong> alone will browse messages but
      cannot enumerate the namespace.
    </div>
  </div>
</div>
