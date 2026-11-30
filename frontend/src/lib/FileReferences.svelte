<script lang="ts">
  import OpenFile from './OpenFile.svelte';
  import { fileReferences } from './file-references';
  let { text, dir = '' }: {text:string;dir?:string} = $props();
  const references = $derived(fileReferences(text));
</script>
{#if references.length}<div class="references" aria-label="Referenced files">{#each references as ref (`${ref.path}:${ref.line}`)}<OpenFile path={ref.path} line={ref.line} {dir} label={`${ref.path}:${ref.line}`} />{/each}</div>{/if}
<style>.references { display:flex;flex-wrap:wrap;gap:var(--sp-3);margin-block:var(--sp-3); }</style>
