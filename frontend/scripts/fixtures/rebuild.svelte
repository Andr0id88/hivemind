<script lang="ts">
  import Rebuild from "../../src/lib/Rebuild.svelte";
  import { nav } from "../../src/lib/nav.svelte";
  import { drafts } from "../../src/lib/api/knowledge";
  Object.assign(window, { rebuildFixture: { nav, drafts } });
</script>
<button onclick={() => (nav.rebuild = true)}>Rebuild & reload</button>
<Rebuild />
