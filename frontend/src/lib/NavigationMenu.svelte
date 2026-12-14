<script lang="ts">
  import {tick,untrack} from 'svelte';
  import {nav} from './nav.svelte';
  import {VIEWS,viewID} from './viewlist';
  import {commands} from './keys/commands.svelte';
  import {keys} from './keys/keys.svelte';
  import {label} from './keys/bindings';
  import {direction,editable} from './keys/regions';
  import {errText} from './api/rpc';
  import Dialog from './ui/Dialog.svelte';
  import Icon from './ui/Icon.svelte';
  import Notice from './ui/Notice.svelte';

  const destinations=[...VIEWS.map(v=>({id:v.id,name:v.name,command:`go.${v.id}`,icon:v.id})),{id:'previews',name:'Previews',command:'preview.show',icon:'folder'},{id:'settings',name:'Settings',command:'settings.open',icon:'settings'}];
  let selected=$state(0),error=$state(''),opening=$state(false),list:HTMLDivElement|undefined=$state();
  let returnTo: HTMLElement | null = null;
  $effect(() => {
    if (!nav.navigationMenu) { returnTo = null; return; }
    returnTo = document.activeElement as HTMLElement | null;
    const current = untrack(() => viewID(nav.view));
    selected = Math.max(0, destinations.findIndex(d => d.id === current));
    error = '';
    opening = false;
  });
  const shortcut=(command:string)=>label(keys.keysFor(command)[0]??'');
  function focus(index:number){selected=Math.max(0,Math.min(destinations.length-1,index));const row=list?.querySelectorAll<HTMLButtonElement>('[data-item]')[selected];row?.focus();row?.scrollIntoView({block:'nearest'});}
  async function choose(index=selected){
    if(opening)return;
    const destination=destinations[index],command=commands.get(destination.command);
    if(!command||command.available?.()===false){error=`${destination.name} is unavailable right now.`;return;}
    opening=true;error='';nav.navigationMenu=false;
    // Previews opens another dialog over the same view. Let it remember
    // the original control before the selected menu button disappears.
    if (destination.id === 'previews' && returnTo?.isConnected) returnTo.focus({preventScroll:true});
    try{await command.run({list:null});}catch(e){nav.navigationMenu=true;await tick();error=errText(e);focus(index);}finally{opening=false;}
  }
  function key(e:KeyboardEvent){
    if(e.isComposing||e.altKey||e.metaKey||editable(e.target))return false;
    if(!e.ctrlKey&&!e.shiftKey&&(e.key==='Enter'||e.key==='l'||e.key==='ArrowRight')){e.preventDefault();if(!e.repeat)void choose();return true;}
    const move=direction(e);
    if(move==='next'||move==='previous'||move==='first'||move==='last'){
      e.preventDefault();focus(move==='first'?0:move==='last'?destinations.length-1:selected+(move==='next'?1:-1));return true;
    }
    return false;
  }
</script>

{#if nav.navigationMenu}
  <Dialog title="Navigate Hivemind" centered flush height="auto" onclose={()=>nav.navigationMenu=false} onkey={key} restoreFocus={!opening}>
    <div class="destinations" bind:this={list} aria-label="App views">
      {#each destinations as destination,index}
        <button type="button" class="destination" class:selected={selected===index} data-item data-autofocus={selected===index?true:undefined} aria-label={destination.name} aria-current={viewID(nav.view)===destination.id?'page':undefined} onfocus={()=>selected=index} onclick={()=>choose(index)}>
          <Icon name={destination.icon}/><span class="name">{destination.name}</span>{#if viewID(nav.view)===destination.id}<span class="current">Current</span>{/if}{#if shortcut(destination.command)}<kbd>{shortcut(destination.command)}</kbd>{/if}
        </button>
      {/each}
    </div>
    {#if error}<div class="failure"><Notice>{error}</Notice></div>{/if}
    <footer><span><kbd>j k</kbd> select</span><span><kbd>Enter</kbd> / <kbd>l</kbd> open</span><span><kbd>Esc</kbd> close</span></footer>
  </Dialog>
{/if}

<style>
  .destinations{min-height:0;overflow-y:auto;scrollbar-gutter:stable;padding:var(--sp-5);display:flex;flex-direction:column;gap:var(--sp-2)}
  .destination{display:flex;align-items:center;gap:var(--sp-5);min-height:var(--menu-row-h);flex:none;width:100%;padding:var(--sp-5) var(--sp-6);border:1px solid transparent;border-radius:var(--r-md);background:transparent;color:var(--text-dim);font:var(--fs-sm) var(--font);text-align:left;cursor:pointer}
  .name{flex:1;min-width:0;overflow-wrap:anywhere}.current{font-size:var(--fs-xs);color:var(--text-faint)}kbd{flex:none}.selected{background:var(--surface-menu-selected);border-color:var(--border);color:var(--text)}.destination:hover{background:var(--bg-menu-hover)}.destination:focus-visible{outline:2px solid var(--accent);outline-offset:-2px}
  .failure{flex:none;padding:var(--sp-3) var(--sp-6)}
  footer{display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-4) var(--sp-7);padding:var(--sp-6) var(--sp-10);border-top:1px solid var(--border-dialog-divider);font-size:var(--fs-xs);color:var(--text-dim);flex:none}footer span{display:flex;align-items:center;gap:var(--sp-2)}
  @media(max-width:420px){.destination{flex-wrap:wrap;column-gap:var(--sp-3);padding:var(--sp-4)}.current{display:none}.name{min-width:40%}footer{padding:var(--sp-5)}}
</style>
