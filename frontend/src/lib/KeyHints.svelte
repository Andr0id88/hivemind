<script lang="ts">
  // What can follow a prefix: after g and a short pause, or at once with
  // Ctrl Space (which works in a terminal and a text field too). It waits for
  // the next key or Esc; a click picks one, a click elsewhere closes it.
  import { keys, runCommand } from "./keys/keys.svelte";
  import { commands } from "./keys/commands.svelte";
  import { completions, leaderCompletions, LEADER_ACTIONS, label } from "./keys/bindings";
  import { popup } from "./popups.svelte";

  const shown = $derived(!keys.hints ? [] : keys.pending === "leader" ? leaderCompletions(keys.bindings) : completions(keys.bindings.filter((b) => b.scope === "global"), keys.pending));

  function pick(command: string) {
    keys.reset();
    void runCommand(commands.get(command));
  }
</script>

<svelte:window onpointerdown={(e) => { if (keys.hints && !(e.target as HTMLElement).closest?.(".hints")) keys.reset(); }} />

{#if shown.length}
  <div use:popup class="hints popup-surface" class:leader={keys.pending === "leader"} role="dialog" aria-label="Keys after {label(keys.pending)}">
    <div class="content">
      <div class="head"><span><kbd>{label(keys.pending)}</kbd> then</span><span class="dismiss"><kbd>Esc</kbd> closes</span></div>
      <ul>
        {#each shown as c (c.key)}
          <li><button class="menu-row" type="button" onclick={() => pick(c.command)}><kbd>{label(c.key)}</kbd><span>{keys.pending === "leader" ? LEADER_ACTIONS[c.command] : commands.get(c.command)?.title ?? c.command}</span></button></li>
        {/each}
      </ul>
    </div>
  </div>
{/if}

<style>
  .hints { position: fixed; z-index: 40; left: 50%; bottom: var(--sp-15); transform: translateX(-50%); width: calc(500px * var(--ui-scale)); max-width: calc(100vw - var(--sp-8)); max-height: calc(100vh - var(--sp-20));
    background: var(--surface-dialog); border: 1px solid var(--border-dialog); border-radius: var(--r-xl); box-shadow: var(--shadow-dialog); padding: var(--sp-6); font-size: var(--fs-sm); overflow-y: auto; }
  .content { position: relative; }
  .head { display: flex; justify-content: space-between; gap: var(--sp-6); color: var(--text-faint); font-size: var(--fs-xs); padding: var(--sp-2) var(--sp-3) var(--sp-5); margin-bottom: var(--sp-3); border-bottom: 1px solid var(--border-soft); }
  .dismiss { margin-left: auto; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--sp-2) var(--sp-6); }
  button { all: unset; box-sizing: border-box; width: 100%; display: flex; gap: var(--sp-6); align-items: center; min-height: var(--menu-row-h); font-size: var(--fs-lg); padding: var(--sp-4); border-radius: var(--r-md); cursor: pointer; color: var(--text-dim); }
  button:hover, button:focus-visible { background: var(--surface-menu-selected); color: var(--text); }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  button span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  button kbd { min-width: calc(28px * var(--ui-scale)); min-height: calc(24px * var(--ui-scale)); text-align: center; }
  .leader { width: calc(744px * var(--ui-scale)); }
  .leader ul {
    grid-template-columns: repeat(auto-fit, minmax(min(100%, calc(218px * var(--ui-scale))), 1fr));
    row-gap: 0;
  }
  .leader button span { white-space: normal; overflow-wrap: anywhere; }
  .leader button kbd { color: var(--accent); min-width: calc(46px * var(--ui-scale)); }
  @media (max-width: 600px) { .hints { width: calc(100% - var(--sp-8)); min-width: 0; max-height: 75vh; overflow-y: auto; } ul { grid-template-columns: minmax(0, 1fr); } }
</style>
