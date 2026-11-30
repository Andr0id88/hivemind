<script lang="ts">
  let { text }: { text: string } = $props();
  // Text-only Markdown: no HTML injection or automatic external requests.
  const lines = $derived(text.split("\n"));
</script>

<article class="readable" aria-label="Readable preview">
  {#each lines as line}
    {#if line.startsWith("# ")}<h2>{line.slice(2)}</h2>
    {:else if line.startsWith("## ")}<h3>{line.slice(3)}</h3>
    {:else if line.startsWith("### ")}<h4>{line.slice(4)}</h4>
    {:else if /^[-*] /.test(line)}<p class="bullet"><span aria-hidden="true">•</span>{line.slice(2)}</p>
    {:else if line.trim() === ""}<div class="space" aria-hidden="true"></div>
    {:else}<p>{line}</p>{/if}
  {/each}
</article>

<style>
  .readable { max-width: 76ch; margin-inline: auto; font-size: var(--fs-prose); line-height: 1.75; overflow-wrap: anywhere; }
  p { margin: 0; white-space: pre-wrap; }
  h2 { font-size: var(--fs-xl); margin: var(--sp-8) 0 var(--sp-6); line-height: 1.3; }
  h3 { font-size: var(--fs-lg); margin: var(--sp-6) 0 var(--sp-4); }
  h4 { font-size: var(--fs-md); margin: var(--sp-4) 0; }
  .space { height: var(--sp-5); }
  .bullet { display: flex; gap: var(--sp-4); padding-left: var(--sp-3); }
</style>
