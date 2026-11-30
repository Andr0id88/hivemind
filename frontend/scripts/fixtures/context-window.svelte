<script lang="ts">
 import Overview from '../../src/views/Overview.svelte';
 import TerminalContext from '../../src/lib/TerminalContext.svelte';
 import {nav} from '../../src/lib/nav.svelte';
 import {inbox} from '../../src/lib/inbox.svelte';
 const now=Date.parse('2026-11-03T02:00:00Z');
 const status={generatedAt:'2026-11-03T02:00:00Z',agents:[],daily:[],recent:[],tapEnabled:true};
</script>
<main><button onclick={()=>inbox.refresh()}>Refresh observations</button><Overview {status} {now}/><section aria-label="Terminal fixture"><h2>Active terminal</h2><button onclick={()=>nav.terminalContext=true}>Inspect active context</button>{#if nav.terminalContext}<TerminalContext/>{/if}</section></main>
<style>main{display:flex;flex-direction:column;min-height:100vh;}section{padding:16px;}h2{margin:0;}</style>
