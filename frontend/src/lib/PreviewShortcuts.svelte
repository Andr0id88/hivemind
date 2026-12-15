<script lang="ts">
  import Dialog from "./ui/Dialog.svelte";
  import Button from "./ui/Button.svelte";
  import { previewDispatcher, previewLabel } from "./keys/preview";
  import type { Binding } from "./keys/bindings";

  let { actions, hints, onclose }: {
    actions: Binding[];
    hints: [string,string][];
    onclose: () => void;
  } = $props();
  const dispatch = previewDispatcher();
</script>

<Dialog title="Preview shortcuts" centered width="min(780px, 96vw)" {onclose}
  onkey={e => dispatch.handle(e, actions.filter(b=>b.command === "preview.help"), onclose)}>
  <dl>
    {#each actions as binding}
      <div><dt>{binding.title}</dt><dd><kbd>{previewLabel(binding)}</kbd></dd></div>
    {/each}
    {#each hints as [description, key]}
      <div><dt>{description}</dt><dd><kbd>{key}</kbd></dd></div>
    {/each}
  </dl>
  <Button size="sm" onclick={onclose}>Back to previews</Button>
</Dialog>

<style>
  dl { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,290px),1fr)); column-gap:var(--sp-12); margin:0 0 var(--sp-8); }
  dl div { display:flex; align-items:center; justify-content:space-between; gap:var(--sp-4); padding:var(--sp-4) 0; border-bottom:1px solid var(--border-soft); font-size:var(--fs-sm); }
  dd { margin:0; text-align:right; }
  kbd { color:var(--accent); white-space:normal; }
</style>
