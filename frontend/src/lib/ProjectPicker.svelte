<script lang="ts">
  import { untrack } from "svelte";
  import { recentDirs } from "./api/overview";
  import { listTeams } from "./api/team";
  import { listTasks } from "./api/tasks";
  import { errText } from "./api/rpc";
  import { nav } from "./nav.svelte";
  import { project } from "./project.svelte";
  import { menuStep } from "./keys/menu";
  import { fuzzy } from "./keys/fuzzy";
  import { terminals } from "./terminals.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Notice from "./ui/Notice.svelte";
  import Button from "./ui/Button.svelte";
  import DirectoryPicker from "./DirectoryPicker.svelte";
  import { favDigit, starKey, projectRows } from "./projectfavs";
  import { projectFavs, loadProjectFavs, toggleProjectFav } from "./projectfavs.svelte";
  let dirs = $state<string[]>([]), query = $state(""), index = $state(0), error = $state(""), loading = $state(false), browse = $state(false);
  const rows = $derived(["", ...projectRows(projectFavs.dirs, dirs, query, fuzzy)]);
  $effect(() => {
    if (!nav.projectPicker) return;
    let cancelled = false;
    untrack(() => { query="";index=0;error="";browse=false;loading=true;
      void loadProjectFavs().catch(() => {});
      Promise.all([recentDirs(500),listTasks(),listTeams(),terminals.panes().catch(() => [])]).then(([recent,tasks,history,panes]) => {
        if (!cancelled) dirs=[...new Set([project.dir,...recent,...(tasks??[]).flatMap(t=>[t.repo,t.worktree]),...history.teams.map(t=>t.dir),...(panes ?? []).map(p=>p.dir)].filter(Boolean))];
      }).catch(e=>{if(!cancelled)error=errText(e);}).finally(()=>{if(!cancelled)loading=false;});
    });return()=>{cancelled=true;};
  });
  $effect(() => { index=query.trim() && rows.length>1 ? 1 : 0; });
  function choose(dir:string) { project.dir=dir.replace(/\/+$/, "") || (dir ? "/" : ""); nav.projectPicker=false; }
  // The selection stays on the folder as it moves in or out of the favourites.
  async function star(dir:string) {
    error="";
    try { const d=await toggleProjectFav(dir); if(!dirs.includes(d))dirs=[d,...dirs]; index=Math.max(0,rows.indexOf(d)); } catch(e) { error=errText(e); }
  }
  function key(e:KeyboardEvent) {
    if(browse||e.isComposing)return false;
    const fav=favDigit(e);
    if(fav!==null){e.preventDefault();e.stopPropagation();if(projectFavs.dirs[fav]&&!e.repeat)choose(projectFavs.dirs[fav]);return true;}
    if(starKey(e)){e.preventDefault();e.stopPropagation();if(rows[index]&&!e.repeat)void star(rows[index]);return true;}
    const step=e.key==='ArrowDown'?1:e.key==='ArrowUp'?-1:menuStep(e);
    if(step!==null){
      e.preventDefault();e.stopPropagation();index=Math.max(0,Math.min(rows.length-1,index+step));
      queueMicrotask(()=>{const row=document.querySelector<HTMLButtonElement>(`[data-project-index="${index}"]`);row?.scrollIntoView({block:'nearest'});if((e.target as HTMLElement).closest('[data-project-index]'))row?.focus();});
      return true;
    }
    if(e.key==='Enter'&&(e.target as HTMLElement)?.tagName==='INPUT'){e.preventDefault();e.stopPropagation();if(!e.repeat)choose(rows[index]);return true;}
    return false;
  }
</script>
{#if nav.projectPicker}
<Dialog title={browse ? "Find project folder" : "Choose project"} onclose={() => (nav.projectPicker=false)} onkey={key}>
  {#if browse}<DirectoryPicker onchoose={choose} onclose={() => (browse=false)} />{:else}
    <p class="hint">Optional scope for Workspace, Overview, Sessions, Activity and Analytics. All projects keeps the combined view. Quota, the shared vault and agent configuration keep their own scope.</p>
    <input data-autofocus aria-label="Find project" placeholder="Type a project or directory…" bind:value={query} />
    <div class="projects" role="listbox" aria-label="Projects">
      {#each rows as dir,i}<button class="menu-row" role="option" aria-selected={i===index} class:on={i===index} data-project-index={i} onfocus={() => (index=i)} onclick={() => choose(dir)}><strong>{#if projectFavs.dirs.includes(dir)}{@const n=projectFavs.dirs.indexOf(dir)}<span class="fav" aria-label="Favourite">★{#if n<9} <kbd>{n+1}</kbd>{/if}</span> {/if}{dir ? dir.split('/').pop() || '/' : 'All projects'}</strong><span>{dir || 'Every project · no filtering'}</span>{#if dir===project.dir}<small>Current</small>{/if}</button>{/each}
    </div>
    {#if loading}<p class="hint">Reading projects…</p>{/if}
    {#if error}<Notice>{error}</Notice>{/if}
    <div class="footer"><span class="hint"><kbd>↑ ↓</kbd> choose · <kbd>Enter</kbd> apply · <kbd>Ctrl S</kbd> star · <kbd>Alt 1–9</kbd> favourite · <kbd>Esc</kbd> cancel</span><Button onclick={() => (browse=true)}>Find another folder…</Button></div>
  {/if}
</Dialog>
{/if}
<style>
 input { width:100%; } .hint { color:var(--text-dim);font-size:var(--fs-sm);line-height:1.7; }
 .projects { max-height:45vh;overflow:auto;display:grid;gap:var(--sp-2);margin-top:var(--sp-6); }
 .projects button { font:inherit;text-align:left;display:grid;grid-template-columns:minmax(0,1fr) auto;gap:var(--sp-2);padding:var(--sp-6);color:var(--text);background:transparent;border:1px solid transparent;border-radius:var(--r-md);cursor:pointer; }
 .projects button.on { background:var(--surface-menu-selected);border-color:var(--border); }
 .projects button:focus-visible { outline:2px solid var(--accent); }
 .projects span { grid-column:1;color:var(--text-faint);font:var(--fs-xs) var(--mono);overflow-wrap:anywhere; }
 .projects strong .fav { font:inherit;font-weight:normal;color:var(--accent);display:inline-flex;align-items:center;gap:var(--sp-2);margin-right:var(--sp-3); }
 .projects small { grid-column:2;grid-row:1;color:var(--accent); } .footer { display:flex;gap:var(--sp-6);align-items:center;justify-content:space-between;flex-wrap:wrap; }
</style>
