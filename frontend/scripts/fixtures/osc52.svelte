<script lang="ts">
  // Two real terminals from the terminals store; the backend is faked.
  import { onMount } from 'svelte';
  import '@xterm/xterm/css/xterm.css';
  import { terminals } from '../../src/lib/terminals.svelte';
  import { nav } from '../../src/lib/nav.svelte';
  let a: HTMLDivElement, b: HTMLDivElement;
  onMount(async () => {
    const first = await terminals.open({ kind: 'shell', dir: '/fixture/alpha', name: 'alpha' });
    const second = await terminals.open({ kind: 'shell', dir: '/fixture/beta', name: 'beta' });
    terminals.attach(first.id, a);
    terminals.attach(second.id, b);
    Object.assign(window, { osc: { terminals, ids: [first.id, second.id], want: (id: string) => (terminals as any).feed.want(id) } });
  });
</script>
<div class="fixture">
  <section><h2>alpha</h2><div class="host" bind:this={a}></div></section>
  <section><h2>beta</h2><div class="host" bind:this={b}></div></section>
  {#if nav.note}<div class="termnote" role="status" aria-live="polite">{nav.note}</div>{/if}
</div>
<style>
  .fixture { position: relative; display: grid; grid-template-columns: 1fr 1fr; gap: 16px; padding: 16px; height: 100vh; box-sizing: border-box; background: var(--bg); }
  section { display: grid; grid-template-rows: auto 1fr; min-height: 0; }
  h2 { margin: 0 0 8px; font-size: 14px; color: var(--text-dim); }
  .host { min-height: 0; border: 1px solid var(--border); }
  .termnote { position: absolute; right: var(--sp-8); bottom: var(--sp-6); z-index: 5; padding: var(--sp-2) var(--sp-5); border-radius: var(--r-md); background: var(--bg-raised); border: 1px solid var(--border); color: var(--text-dim); font-size: var(--fs-sm); }
</style>
