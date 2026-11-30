import "./style.css";
import { mount } from "svelte";
import App from "./App.svelte";
import { applyAppearance } from "./lib/settings.svelte";

applyAppearance();

const app = mount(App, {
  target: document.getElementById("app")!,
});

export default app;
