<script lang="ts">
  import TerminalContext from "../lib/TerminalContext.svelte";
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  import EmptyState from "../lib/ui/EmptyState.svelte";
  import ContextHelp from "../lib/ui/ContextHelp.svelte";
  import "@xterm/xterm/css/xterm.css";
  import { onMount } from "svelte";
  import Button from "../lib/ui/Button.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import { terminals } from "../lib/terminals.svelte";
  import { nav } from "../lib/nav.svelte";
  import { keys } from "../lib/keys/keys.svelte";
  import { label } from "../lib/keys/bindings";
  import { settings } from "../lib/settings.svelte";
  import { popups } from "../lib/popups.svelte";
  import { PICTURE, terminalWallpaper } from "../lib/wallpaper.svelte";
  import { backdropOf } from "../lib/backdrop";
  import LiveHive from "../lib/LiveHive.svelte";
  import type { Level } from "../lib/hive/sim";
  import { wordmarkStyle } from "../lib/hive/wordmark";

  let host: HTMLDivElement | undefined = $state();
  let dropping = $state(false);
  const paste = $derived(terminals.paste);
  const background = $derived(settings.get<string>("terminal.background", "live"));
  const backdrop = $derived(backdropOf(background, terminalWallpaper.src));
  const wallpaperOpacity = $derived(settings.get("terminal.wallpaper_opacity", 0.35));
  const focusBackground = $derived(settings.get("terminal.background_focus", false));
  const artOpacity = $derived(wallpaperOpacity * (focusBackground ? 0.55 : 1));
  const motion = $derived(settings.get<Level>("terminal.motion", "calm"));
  const hiveNames = $derived(settings.get("terminal.hive_names", true));
  const hiveWordmark = $derived(wordmarkStyle(settings.get<string>("terminal.hive_wordmark", "pulse")));
  const hiveLogo = $derived(settings.get("terminal.hive_logo", true));
  const hiveHeartbeat = $derived(settings.get("terminal.hive_heartbeat", true));

  onMount(() => {
    let away: { id: string; following: boolean } | undefined;
    let frame = 0, generation = 0;
    const cancel = () => { generation++; cancelAnimationFrame(frame); };
    const suspend = () => {
      cancel();
      if (!away && terminals.active) away = { id: terminals.active, following: terminals.atBottom(terminals.active) };
    };
    const settle = () => {
      cancel();
      if (document.hidden) return;
      const mine = generation;
      // Window managers can send focus before the fullscreen dimensions.
      // Two frames allow layout and xterm's viewport to catch up, once.
      frame = requestAnimationFrame(() => { frame = requestAnimationFrame(() => {
        const id = terminals.active;
        if (!id || document.hidden) return;
        const follow = away?.id === id ? away.following : terminals.atBottom(id);
        away = undefined;
        terminals.fit(id);
        if (follow) terminals.restoreLive(id, () => mine === generation && terminals.active === id);
      }); });
    };
    const visibility = () => { if (document.hidden) suspend(); else settle(); };
    // An explicit gesture after returning takes precedence over restoration.
    const interact = () => { away = undefined; cancel(); };
    const ro = new ResizeObserver(settle);
    if (host) ro.observe(host);
    window.addEventListener("blur", suspend);
    window.addEventListener("focus", settle);
    document.addEventListener("visibilitychange", visibility);
    document.addEventListener("fullscreenchange", settle);
    for (const event of ["wheel", "pointerdown", "keydown"]) host?.addEventListener(event, interact, { passive: true });
    return () => {
      cancel(); ro.disconnect();
      window.removeEventListener("blur", suspend);
      window.removeEventListener("focus", settle);
      document.removeEventListener("visibilitychange", visibility);
      document.removeEventListener("fullscreenchange", settle);
      for (const event of ["wheel", "pointerdown", "keydown"]) host?.removeEventListener(event, interact);
    };
  });

  $effect(() => {
    const id = terminals.active;
    if (id && host) {
      host.replaceChildren();
      terminals.attach(id, host);
    }
  });

  // The close question takes the keyboard: Enter closes, Esc goes back to
  // the terminal. A tick later, after the terminal's own focus on show.
  let confirmBox: HTMLDivElement | undefined = $state();
  let inputWarning: HTMLDivElement | undefined = $state();
  $effect(() => {
    const box = terminals.closing ? confirmBox : inputWarning;
    if (!box || keys.modal || popups.count > 0) return;
    const t = setTimeout(() => box.querySelector("button")?.focus(), 0);
    return () => clearTimeout(t);
  });
  function cancelClose() {
    terminals.closing = null;
    terminals.focusActive();
  }

</script>

<div class="wrap">
  {#if terminals.tabs.length === 0}
    <div class="empty">
      <EmptyState title="Your workspace is ready" description="Open an agent in tmux with your usual prefix, splits and windows. Previous conversations remain available in Sessions." action="New terminal" command="terminal.new" primary onaction={() => (nav.newTerminal = true)} />
      <div class="start"><Button onclick={() => (nav.startTeam = true)}>Start a team <kbd>{label(keys.keysFor("team.start")[0] ?? "")}</kbd></Button></div>
      <ContextHelp label="Terminal controls">
      <div class="hint"><kbd>{label(keys.keysFor("keys.hints")[0] ?? "ctrl+space")}</kbd> opens the workspace menu: <kbd>s</kbd> sessions, <kbd>t</kbd> terminals, <kbd>n</kbd> new terminal, <kbd>a</kbd> agent, <kbd>r</kbd> team roles, <kbd>d</kbd> project, <kbd>w</kbd> working agents, and <kbd>Space</kbd> commands. <kbd>Esc</kbd> cancels.
        Selecting copies; <kbd>Alt V</kbd> or <kbd>Ctrl Shift V</kbd> pastes, <kbd>Alt C</kbd> copies; <kbd>Ctrl</kbd>+click opens a link.
        Font, size and scrollback: <code>[terminal]</code> in <code>~/.config/hivemind/config.toml</code>.</div>
      </ContextHelp>
    </div>
  {/if}
  {#if nav.terminalContext}<TerminalContext />{/if}
  {#if paste?.images.length}
    {@const shown = paste.images}
    <div class="chips" aria-label="Images pasted into this prompt">
      {#each shown as p (p)}
        <span class="chip" title={p.path}>{#if p.url}<img src={p.url} alt="" />{/if}{p.path.split("/").pop()}</span>
      {/each}
      <span class="note">{shown.length === 1 ? "goes" : "go"} with the prompt; deleted after a day</span>
      <button class="x" onclick={() => paste?.clear()} aria-label="Hide pasted images">×</button>
    </div>
  {/if}
  {#if terminals.closing}
    {@const c = terminals.closing}
    <div class="confirm" role="alertdialog" tabindex="-1" aria-label="Close this terminal?" bind:this={confirmBox}
      onkeydown={(e) => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); cancelClose(); } }}>
      {#if c.unknown}
        <span>Could not check running work. Closing may stop a running process. {c.what}</span>
        <Button size="sm" onclick={cancelClose}>Cancel</Button>
        <Button size="sm" onclick={() => terminals.close(c.id)}>Close anyway</Button>
      {:else}
        <span>{#if c.what}<code>{c.what}</code> is still running.{:else}Close this terminal?{/if} Closing hangs up on it.</span>
        <Button size="sm" variant="primary" onclick={() => terminals.close(c.id)}>Close</Button>
        <Button size="sm" onclick={cancelClose}>Cancel</Button>
      {/if}
    </div>
  {/if}
  {#if terminals.outputErrors[terminals.active]}<div class="err"><ReadFailure what="terminal output" error={terminals.outputErrors[terminals.active]} retry={()=>terminals.retryOutput(terminals.active)} retained /></div>{/if}
  {#if terminals.inputErrors[terminals.active]}
    <div class="confirm" bind:this={inputWarning}>
      <Notice>Input paused. Check the prompt before typing again. {terminals.inputErrors[terminals.active]}</Notice>
      <Button size="sm" onclick={() => terminals.resumeInput(terminals.active)}>Resume input</Button>
    </div>
  {/if}
  <div class="terminal-surface" class:hidden={terminals.tabs.length === 0}>
    {#if backdrop === "live" && terminals.tabs.length > 0 && wallpaperOpacity > 0}
      <div class="backdrop live" aria-hidden="true" style="opacity: {artOpacity}">
        <LiveHive level={motion} names={hiveNames} logo={hiveLogo} wordmark={hiveWordmark} heartbeat={hiveHeartbeat} paused={popups.count > 0 || !!terminals.closing} />
      </div>
    {:else if backdrop === "picture" || backdrop === "image"}
      <div class="backdrop" aria-hidden="true" style="--wallpaper-opacity: {artOpacity}">
        <img src={backdrop === "image" ? terminalWallpaper.src : PICTURE} alt="" draggable="false"
          onerror={() => { if (backdrop === "image") terminalWallpaper.failed(); }} />
      </div>
    {/if}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="host" bind:this={host} class:dropping class:fullscreen={nav.terminalFullscreen}
      data-renderer={terminals.active ? terminals.renderer(terminals.active) : ""}
      ondragover={(e) => { if (e.dataTransfer?.types.includes("Files")) { e.preventDefault(); dropping = true; } }}
      ondragleave={() => (dropping = false)}
      ondrop={(e) => { dropping = false; const fs = [...(e.dataTransfer?.files ?? [])]; if (fs.length && paste) { e.preventDefault(); void paste.files(fs); } }}></div>
  </div>
  {#if terminals.zoomed && terminals.zoomed.id === terminals.active}
    <div class="zoomnote" role="status">{terminals.zoomed.size}px · Ctrl 0 resets</div>
  {/if}
</div>

<style>
  .wrap { flex: 1; display: flex; flex-direction: column; min-height: 0; position: relative; }
  .zoomnote { position: absolute; right: var(--sp-8); bottom: var(--sp-6); padding: var(--sp-2) var(--sp-5); border-radius: var(--r-md);
    background: var(--bg-raised); color: var(--text-dim); border: 1px solid var(--border); font: var(--fs-xs) var(--mono); pointer-events: none; }
  .chips .x:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .start { margin-top: var(--sp-6); }
  .terminal-surface { flex: 1; min-height: 0; position: relative; display: flex; background: var(--term-bg); overflow: hidden; isolation: isolate; }
  .terminal-surface.hidden { display: none; }
  .backdrop { position: absolute; inset: 0; z-index: 0; pointer-events: none; user-select: none; }
  .backdrop.live { mask-image: var(--hive-reading-mask); }
  .backdrop img { width: 100%; height: 100%; object-fit: cover; object-position: right top; opacity: var(--wallpaper-opacity); filter: var(--term-art-filter); }
  /* The inset is on .xterm, not the host: the fit addon sizes the terminal
     to the host's height, which with border-box includes the host's own
     padding, and subtracts only .xterm's. Padding the host made the last
     row hang under the status bar. */
  .host { flex: 1; min-width: 0; min-height: 0; position: relative; z-index: 1; }
  .host :global(.xterm) { padding: var(--sp-3) 0 0 var(--sp-4); }
  .host.fullscreen :global(.xterm) { padding: 0; }
  .host.dropping { outline: 2px dashed var(--accent); outline-offset: -4px; }
  .chips { display: flex; gap: var(--sp-3); align-items: center; flex-wrap: wrap; padding: var(--sp-2) var(--sp-5); background: var(--bg-sidebar); border-bottom: 1px solid var(--border-soft); font-size: var(--fs-xs); color: var(--text-dim); }
  .chip { display: inline-flex; gap: var(--sp-3); align-items: center; background: var(--bg-raised); border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-1) var(--sp-3) var(--sp-1) var(--sp-1); font-family: var(--mono); }
  .chip img { width: calc(28px * var(--ui-scale)); height: calc(28px * var(--ui-scale)); object-fit: cover; border-radius: var(--r-sm); }
  .chips .note { color: var(--text-faint); }
  .chips .x { all: unset; cursor: pointer; margin-left: auto; color: var(--text-faint); padding: 0 var(--sp-2); }
  .host :global(.xterm) { height: 100%; }
  .empty { padding: var(--sp-20); color: var(--text-dim); }
  .hint { margin-top: var(--sp-4); color: var(--text-faint); font-size: var(--fs-sm); }
  .err { padding: var(--sp-3) var(--sp-6); }
  .confirm { display: flex; gap: var(--sp-4); align-items: center; padding: var(--sp-3) var(--sp-6); background: var(--warn-soft); border-bottom: 1px solid var(--border-soft); color: var(--text); font-size: var(--fs-sm); }
  .confirm span { margin-right: auto; }
  code { font: var(--fs-xs) var(--mono); }
</style>
