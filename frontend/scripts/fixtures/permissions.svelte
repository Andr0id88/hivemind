<script lang="ts">
  import NewTerminal from "../../src/lib/NewTerminal.svelte";
  import SessionPreview from "../../src/lib/SessionPreview.svelte";
  import { nav } from "../../src/lib/nav.svelte";
</script>
<main style="padding:24px;min-width:0"><button onclick={() => nav.newTerminal = true}>New Codex session</button><SessionPreview agent="codex" id="fixture-session" now={Date.now()} /></main>
<NewTerminal />
