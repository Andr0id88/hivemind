<script lang="ts">
  import SessionConversations from './SessionConversations.svelte';
  import Commands from './Commands.svelte';
  import ViewHeader from '../lib/ui/ViewHeader.svelte';
  import Tabs from '../lib/ui/Tabs.svelte';
  import {nav} from '../lib/nav.svelte';
  import {project} from '../lib/project.svelte';
  let {now}:{now:number}=$props();
  // Selection belongs to the project scope, including while Conversations is
  // unmounted for All activity or another view.
  $effect(()=>{if(nav.sessionScope!==project.dir){nav.session=null;nav.sessionScope=project.dir;}});
  function choose(value:string) {
    if(value!=='conversations' && value!=='activity')return;
    nav.sessionsTab=value;
    nav.view=value==='activity'?'commands':'sessions';
  }
</script>
<div class="sessions-hub">
  <header><ViewHeader title="Sessions" sub="Conversations and the actions behind them, in one place." compact help="Conversations searches prompts and answers. All activity searches recorded commands and file changes across sessions. Open an activity row to inspect it or jump to its conversation." />
    <Tabs label="Sessions sections" bind:value={()=>nav.sessionsTab,choose} items={[{id:'conversations',label:'Conversations'},{id:'activity',label:'All activity'}]} />
  </header>
  {#if nav.sessionsTab==='activity'}<div class="activity"><Commands embedded /></div>
  {:else}<SessionConversations {now} embedded />{/if}
</div>
<style>
  .sessions-hub{display:flex;flex-direction:column;min-width:0;min-height:0;flex:1;background:var(--surface-workspace)}
  header{flex:none;padding:var(--sp-12) var(--sp-12) 0;display:flex;flex-direction:column;gap:var(--sp-6)}
  .activity{min-height:0;flex:1;overflow:auto;padding:var(--sp-8) var(--sp-12)}
  @media(max-width:700px){header{padding:var(--sp-8) var(--sp-8) 0}.activity{padding:var(--sp-8)}}
</style>
