import { mount } from "svelte";
import "./styles/tokens.css";
import "./app.css";
import "./styles/popups.css";
import { startAppearance } from "./lib/appearance.svelte";
import App from "./App.svelte";

startAppearance();
mount(App, { target: document.getElementById("app")! });
