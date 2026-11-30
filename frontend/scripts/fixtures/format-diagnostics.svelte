<script lang="ts">
 import {onMount} from 'svelte';
 import AgentCard from '../../src/lib/AgentCard.svelte';
 import InstallHealth from '../../src/lib/InstallHealth.svelte';
 import {getStatus,type Status} from '../../src/lib/api/overview';
 let status=$state<Status|null>(null),health=$state(false);
 async function refresh(){status=await getStatus()}
 onMount(()=>{void refresh()});
</script>
<main style="max-width:960px;margin:auto;padding:24px;min-width:0">
 <button onclick={refresh}>Read latest cached status</button><button onclick={()=>health=true}>Installation health</button>
 {#if status}{#each status.agents as agent}<AgentCard {agent} now={Date.now()} tapEnabled={true}/>{/each}{/if}
 {#if health}<InstallHealth/>{/if}
</main>
