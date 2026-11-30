<script lang="ts">
  import Select from './ui/Select.svelte';
  import { development, type BuildRevisions, type BuildRevisionPlan } from './api/development';
  import { buildSelection } from './build-selection.svelte';
  import { nav } from './nav.svelte';
  import { errText } from './api/rpc';
  import Button from './ui/Button.svelte';
  import Notice from './ui/Notice.svelte';
  let {source}:{source:string}=$props();
  let expanded=$state(false),busy=$state(false),error=$state(''),ref=$state(''),custom=$state(''),acknowledged=$state(false);
  let choices=$state<BuildRevisions|null>(null),plan=$state<BuildRevisionPlan|null>(null);
  async function load(){busy=true;error='';plan=null;acknowledged=false;try{choices=await development.revisions(source);ref=choices.choices.find(c=>c.name==='refs/heads/'+choices!.branch)?.name??'custom';custom=choices.head;}catch(e){error=errText(e)}finally{busy=false}}
  function changed(){plan=null;acknowledged=false;error=''}
  async function review(){busy=true;error='';acknowledged=false;try{plan=await development.plan(source,ref==='custom'?custom:ref)}catch(e){plan=null;error=errText(e)}finally{busy=false}}
  function build(){if(!plan||plan.requiresChoice&&!acknowledged)return;buildSelection.plan=plan;nav.rebuild=true;}
  $effect(()=>{void source;choices=null;plan=null;expanded=false;});
</script>
<section aria-label="Build another revision">
  <h4>Build another branch or revision</h4>
  <p>Choose committed code from this source repository without switching or modifying an active checkout. Ordinary Rebuild &amp; reload still builds the current checkout, including its working files.</p>
  <Button disabled={!source||busy} aria-expanded={expanded} onclick={()=>{expanded=!expanded;if(expanded)void load()}}>{expanded?'Hide branch selection':'Choose branch or revision'}</Button>
  {#if expanded}
    {#if busy}<p role="status">Reading source revisions…</p>{/if}
    {#if error}<Notice>{error}</Notice><Button disabled={busy} onclick={load}>Refresh revisions</Button>{/if}
    {#if choices}
      <label>Local branch or tag<Select aria-label="Local branch or tag" bind:value={ref} disabled={busy} onchange={changed} options={[...(choices.choices).map(choice => ({value: choice.name, label: String(choice.kind ?? '') + " · " + String(choice.commit.slice(0,10))})), {value: "custom", label: "Commit or other local ref"}]} /></label>
      {#if ref==='custom'}<label>Commit or local ref<input bind:value={custom} disabled={busy} spellcheck="false" oninput={changed}/></label>{/if}
      <p>No remote fetch runs. Branches without an existing checkout can be built here.</p>
      <Button disabled={busy||!(ref==='custom'?custom.trim():ref)} onclick={review}>Review build selection</Button>
    {/if}
    {#if plan}
      <div class="plan" aria-label="Reviewed build selection">
        <h4>Only this committed revision</h4><code>{plan.ref}</code><code>{plan.commit}</code>
        <p>An independent build checkout includes this commit. Uncommitted files and other branches are never merged automatically.</p>
        {#each plan.exclusions as exclusion}<p>{exclusion}</p>{/each}
        {#if plan.requiresChoice}<label class="ack"><input type="checkbox" bind:checked={acknowledged}/>Build this committed revision, leaving the changes listed above out of the installed app.</label>{/if}
        <p>A successful build uses the normal reload flow to replace the app. Unsaved drafts and voice text still pause restart. Existing tmux agents keep running.</p>
        <Button variant="primary" disabled={busy||(plan.requiresChoice&&!acknowledged)} onclick={build}>Build selected revision</Button>
      </div>
    {/if}
  {/if}
</section>
<style>
 section,.plan {display:grid;gap:var(--sp-5);min-width:0;} section {padding-block:var(--sp-7);border-top:1px solid var(--border-soft);}
 h4 {margin:0;font-size:var(--fs-md);font-weight:550;} p {margin:0;color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6;overflow-wrap:anywhere;}
 label {display:grid;gap:var(--sp-3);font-size:var(--fs-sm);} label :global(.select-control),input {width:100%;min-width:0;max-width:100%;}code {font-size:var(--fs-sm);overflow-wrap:anywhere;white-space:normal;}
 .plan {border:1px solid var(--border);border-radius:var(--r-md);padding:var(--sp-6);background:var(--surface-panel);} .ack {display:flex;align-items:flex-start;line-height:1.6;gap:var(--sp-4);} .ack input {width:auto;flex:none;margin-top:var(--sp-3);}
 section :global(button) {max-width:100%;white-space:normal;overflow-wrap:anywhere;justify-self:start;}
</style>
