import { writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { defineConfig, type Plugin } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// main.go embeds frontend/dist with //go:embed, which fails to compile if the
// directory does not exist. Vite empties dist on every build, so the tracked
// placeholder has to be written back afterwards or the next commit silently
// drops it and a fresh clone stops building.
function keepDistTracked(): Plugin {
  return {
    name: "ja-service-bus-ui:keep-dist-tracked",
    apply: "build",
    closeBundle() {
      writeFileSync(resolve(__dirname, "dist/.gitkeep"), "");
    },
  };
}

export default defineConfig({
  plugins: [svelte(), keepDistTracked()],
});
