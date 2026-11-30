<script lang="ts">
  import { onMount } from 'svelte';
  import upper from '../assets/sidebar/neural-upper.png';
  import { neuralScene } from './sidebar-neural';
  let { companion=false,scale=1,atmosphere='live',tint='theme' }: { companion?:boolean;scale?:number;atmosphere?:string;tint?:string } = $props();
  let space: HTMLDivElement | undefined=$state();
  let height=$state(0),width=$state(0);
  const visible=$derived(atmosphere!=='off' && height>=64*scale);
  onMount(()=>{
    // Observe the grid slot itself. WebKit retains stale dimensions on an
    // absolute child after a grid row collapses; explicitly size that child.
    const slot=space?.parentElement;
    const observer=new ResizeObserver(entries=>{height=entries[0]?.contentRect.height??0;width=entries[0]?.contentRect.width??0;});
    if(slot)observer.observe(slot);
    return()=>observer.disconnect();
  });
</script>

<div class="figure-space" class:companion bind:this={space} style:height={`${height}px`} aria-hidden="true" data-visible={visible}>
  {#if visible}
    <div class="neural-scene" use:neuralScene={{src:upper,companion,width,height,scale,tint,animated:atmosphere==='live'}}></div>
  {/if}
</div>

<style>
  .figure-space { position:absolute;inset:0;overflow:hidden;pointer-events:none; }
  .neural-scene { position:absolute;inset:0; }
  .neural-scene :global(canvas) { position:absolute;inset:0;width:100%;height:100%;pointer-events:none; }
  .neural-scene :global(.neural-light) { mix-blend-mode:screen; }
</style>
