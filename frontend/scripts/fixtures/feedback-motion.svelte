<script lang="ts">
 import {onMount} from 'svelte';
 import TaskChecks from '../../src/lib/TaskChecks.svelte';
 import type {CheckView} from '../../src/lib/api/tasks';
 import {settings} from '../../src/lib/settings.svelte';
 const record={id:'old',status:'passed',command:'fixture check',directory:'/fixture/task',snapshot:{head:'fixture-head',base:'fixture-base',fingerprint:'fixture'},started:'2026-01-01T12:00:00Z',ended:'2026-01-01T12:00:01Z',exit:0,output:'Synthetic fixture: all checks passed',truncated:false};
 let checks=$state<CheckView>({command:'fixture check',ready:true,reason:'Required command passed for the current task and base revisions',latest:record,history:[record]});
 let completed=$state(''),mounted=$state(true),hidden=$state(false),count=0,updates=$state(0);
 async function run(){const r={...record,id:'explicit-'+(++count)};checks={...checks,latest:r,history:[r]};completed=r.id;}
 onMount(()=>{
  const api={run,remount:async()=>{mounted=false;await new Promise(r=>setTimeout(r,30));mounted=true;},hide:(value:boolean)=>hidden=value,reset:()=>completed='',motion:async(value:string)=>{await settings.set('terminal.motion',value);},refresh:()=>checks={...checks},busy:(enabled:boolean)=>{busy=enabled;}};
  (window as any).motionFixture=api;
  let busy=false;
  const timer=setInterval(()=>{if(busy)updates++;},80);
  return()=>{clearInterval(timer);delete (window as any).motionFixture;};
 });
</script>
<main>
 <h1>Check feedback fixture</h1>
 <p>Synthetic results only. No command or agent runs.</p>
 <div style:display={hidden?'none':undefined}>
 {#if mounted}<TaskChecks {checks} error="" busy={false} open={true} retry={async()=>checks={...checks}} {run} cancel={async()=>{}} {completed}/>{/if}
 </div>
 <section aria-label="Synthetic busy workspace" class="busy">{#each Array(40) as _,i}<div>Task {i+1} · observed output {updates} · fixture logs remain local</div>{/each}</section>
</main>
<style>main{max-width:1000px;padding:20px;margin:auto}.busy{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));font-family:var(--font-mono);font-size:var(--fs-xs);gap:5px;margin-top:20px}.busy div{overflow-wrap:anywhere}h1{font-size:var(--fs-lg)}</style>
