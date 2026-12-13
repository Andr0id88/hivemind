<script lang="ts">
  import NewTerminal from "../../src/lib/NewTerminal.svelte";
  import { nav } from "../../src/lib/nav.svelte";
</script>
<main style="padding:24px;min-width:0"><button onclick={() => nav.newTerminal = true}>Open new terminal</button></main>
<NewTerminal opencodeMissing={location.hash === "#no-opencode"} />
