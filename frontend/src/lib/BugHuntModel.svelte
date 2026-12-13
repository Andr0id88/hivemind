<script lang="ts">
  import { onMount } from "svelte";
  import { bugHuntModels } from "./api/hive";
  import { errText } from "./api/rpc";
  import Select from "./ui/Select.svelte";

  let { id, value, disabled, onchange }: {
    id: string; value: string; disabled: boolean; onchange: (value: string) => void;
  } = $props();
  let models = $state<string[]>([]);
  let problem = $state("");
  let loading = $state(true);
  const missing = $derived(!!value && !models.includes(value));
  const options = $derived([
    { value: "", label: "First available local model" },
    ...(missing ? [{ value, label: value, disabled: true }] : []),
    ...models.map(model => ({ value: model, label: model })),
  ]);
  async function load() {
    problem = ""; loading = true;
    try { models = await bugHuntModels() ?? []; }
    catch (e) { problem = errText(e); }
    finally { loading = false; }
  }
  onMount(() => { void load(); });
</script>

<div>
  <Select {id} aria-label="Bug hunt model" {value} {options} {onchange} disabled={disabled || loading} />
  {#if !loading && (problem || missing || !models.length)}
    <p role="status">
      {problem || (missing ? "Saved model unavailable. Choose a model before running a hunt." : "No local models configured.")}
      <button onclick={load}>Retry</button>
    </p>
  {/if}
</div>

<style>
  div { min-width: 0; max-width: 100%; }
  p { margin: var(--sp-3) 0 0; font-size: var(--fs-xs); color: var(--warn); overflow-wrap: anywhere; }
  button { font: inherit; color: var(--accent); background: none; cursor: pointer; border: 0; }
</style>
