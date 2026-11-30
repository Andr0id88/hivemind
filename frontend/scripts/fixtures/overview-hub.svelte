<script lang="ts">
 import Overview from '../../src/views/Overview.svelte';
 import TerminalContext from '../../src/lib/TerminalContext.svelte';
 import AgentMenu from '../../src/lib/AgentMenu.svelte';
 import SessionPreview from '../../src/lib/SessionPreview.svelte';
 import {nav} from '../../src/lib/nav.svelte';
 import {project} from '../../src/lib/project.svelte';
 import {inbox} from '../../src/lib/inbox.svelte';
 import {conflicts} from '../../src/lib/conflicts.svelte';
 import {getStatus,type Status} from '../../src/lib/api/overview';
 let status=$state<Status|null>(null),statusError=$state('');
 let session=$state(false);
 async function refresh(){try{status=await getStatus();statusError=''}catch(e){statusError=String(e)}}
 void refresh();
</script>
<main tabindex="-1">
 <div class="fixture-controls"><button onclick={refresh}>Refresh status fixture</button><button onclick={()=>{void inbox.refresh();void conflicts.refresh()}}>Refresh live fixture</button><button onclick={()=>{project.dir=project.dir?'':'/fixture/repo'}}>Toggle project fixture</button><button onclick={()=>{status=null;statusError='Fixture account read failed'}}>Lose status fixture</button><button id="terminal-focus" onclick={()=>nav.terminalContext=true}>Context fixture</button><button onclick={()=>nav.agentMenu='menu'}>Agent menu fixture</button></div>
 <button onclick={()=>session=!session}>Session details fixture</button>
 {#if session}<section aria-label="Session fixture"><SessionPreview agent="codex" id="codex-main" now={Date.now()}/></section>{/if}
 <Overview {status} {statusError} retryStatus={refresh} now={Date.parse('2026-11-04T12:00:00Z')}/>
 {#if nav.terminalContext}<TerminalContext/>{/if}<AgentMenu/>
</main>
<style>main{min-height:100vh;display:flex;flex-direction:column;container-type:inline-size;container-name:workspace}.fixture-controls{display:flex;flex-wrap:wrap;gap:8px;padding:8px}.fixture-controls button{font:12px var(--font);background:var(--surface-button);color:var(--text);border:1px solid var(--border);padding:4px}</style>
