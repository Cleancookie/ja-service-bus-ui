// Self-update flow: a quiet check on launch, an explicit download, then a restart
// that refuses to interrupt a long-running operation.

import * as api from "./api";
import { app, toast } from "./state.svelte";
import type { UpdateRelease } from "./types";

export const update = $state({
  version: "",
  release: null as UpdateRelease | null,
  downloading: false,
  staged: false,
});

export async function checkForUpdate(): Promise<void> {
  try {
    update.version = await api.version();
    const r = await api.checkUpdate();
    console.info("update check", r);
    if (!r.newer) return;
    update.release = r;
    toast("info", `ja-service-bus-ui ${r.latest} is available (you have ${r.current})`, undefined, {
      label: "Download",
      run: downloadUpdate,
    });
  } catch (err) {
    console.warn("update check failed", err);
  }
}

export async function downloadUpdate(): Promise<void> {
  if (update.downloading || update.staged) return;
  update.downloading = true;
  try {
    const r = await api.downloadUpdate();
    update.staged = true;
    toast("success", `ja-service-bus-ui ${r.latest} downloaded`, undefined, {
      label: "Restart now",
      run: applyUpdate,
    });
  } catch (err) {
    toast("error", "Could not download the update", api.errorText(err));
  } finally {
    update.downloading = false;
  }
}

export async function applyUpdate(): Promise<void> {
  if (app.busy) {
    toast("warn", "Finish or cancel the running operation before restarting");
    return;
  }
  try {
    await api.applyUpdate();
  } catch (err) {
    toast("error", "Could not install the update", api.errorText(err));
  }
}

/** The titlebar button: download first, then restart. */
export function installUpdate(): Promise<void> {
  return update.staged ? applyUpdate() : downloadUpdate();
}
