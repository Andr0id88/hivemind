<script lang="ts">
  import { LIVING_THEMES } from './sidebar-theme-kind';
  import SidebarLivingScene from './SidebarLivingScene.svelte';
  import spine from '../assets/sidebar/hive-spine-v1.webp';
  import wall from '../assets/sidebar/hive-wall-v1.webp';

  // One full-height picture drawn as part of the live hive's world. The
  // artwork keeps its middle and right edge dark: the menu sits in the middle
  // and the right edge meets the terminal.
  let { theme, atmosphere = 'live', interactive = true }: { theme: string; atmosphere?: string; interactive?: boolean } = $props();
  const art: Record<string, string> = { spine, wall };
</script>

{#if atmosphere !== 'off' && LIVING_THEMES.includes(theme)}
  <SidebarLivingScene {theme} {atmosphere} {interactive}/>
{:else if atmosphere !== 'off' && art[theme]}
  <div class="scene" data-sidebar-art={theme} aria-hidden="true">
    <img src={art[theme]} alt="" draggable="false" />
  </div>
{/if}

<style>
  .scene { position:absolute;inset:0;overflow:hidden;pointer-events:none;z-index:-1; }
  img { display:block;width:100%;height:100%;object-fit:cover;object-position:center; }
</style>
