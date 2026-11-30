<script lang="ts">
  import Code from "./Code.svelte";

  // A unified diff, its added and removed lines marked: the task diff and a
  // session's file diff look the same.
  let { patch, max = 420 }: { patch: string; max?: number } = $props();
  const kind = (l: string) =>
    l.startsWith("+") && !l.startsWith("+++") ? "add" : l.startsWith("-") && !l.startsWith("---") ? "del" : l.startsWith("@@") ? "hunk" : l.startsWith("commit ") ? "commit" : "";
</script>

<Code {max}>{#each patch.split("\n") as l}<span class="l {kind(l)}">{l}
</span>{/each}</Code>

<style>
  .l { display: block; }
  .add { color: var(--ok); background: var(--ok-soft); }
  .del { color: var(--error); background: var(--error-soft); }
  .hunk { color: var(--accent); }
  .commit { color: var(--warn); }
</style>
