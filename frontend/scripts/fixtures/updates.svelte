<script lang="ts">
  import About from '../../src/lib/About.svelte';
  import SidebarUpdate from '../../src/lib/SidebarUpdate.svelte';
  import Dictation from '../../src/lib/Dictation.svelte';
  import { dictation } from '../../src/lib/dictation.svelte';
  import { drafts } from '../../src/lib/api/knowledge';
  import { nav } from '../../src/lib/nav.svelte';
  import { updates } from '../../src/lib/updates.svelte';
  let compact = $state(false);
  let showAbout = $state(true);
  let showDictation = $state(true);
  Object.assign(window, { updateFixture: { nav, dictation, drafts, updates, compact: (value: boolean) => compact = value, showAbout: (value: boolean) => showAbout = value, showDictation: (value: boolean) => showDictation = value } });
  function open() { document.querySelector<HTMLElement>('h2')?.focus(); }
</script>
<div class="fixture">
  <aside style:width={compact ? '48px' : '180px'}><SidebarUpdate {compact} onclick={open}/></aside>
  <main tabindex="-1">{#if showAbout}<About/>{/if}</main>
</div>
{#if showDictation}<Dictation/>{/if}
<style>
  .fixture { display:flex;gap:24px;padding:24px;align-items:start; }
  aside { flex:none; }
  main { min-width:0;flex:1; }
  @media(max-width:600px) { .fixture { flex-direction:column;padding:12px; }.fixture main{width:100%;} }
</style>
