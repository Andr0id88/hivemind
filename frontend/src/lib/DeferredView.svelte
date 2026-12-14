<script lang="ts" generics="T">
  import type { Snippet } from "svelte";
  import { errText } from "./api/rpc";
  import ReadFailure from "./ui/ReadFailure.svelte";

  let { name, load, children }: {
    name: string;
    load: () => { default: T } | Promise<{ default: T }>;
    children: Snippet<[T]>;
  } = $props();

  let attempt = $state(0);
</script>

{#key attempt}
  {#await load()}
    <p role="status">Opening {name}…</p>
  {:then view}
    {@render children(view.default)}
  {:catch error}
    <ReadFailure what={name} error={errText(error)} retry={() => { attempt++; }} />
  {/await}
{/key}
