<script lang="ts">
  import { commands } from "./keys/commands.svelte";
  import { keys } from "./keys/keys.svelte";
  import { nav } from "./nav.svelte";
  import Notice from "./ui/Notice.svelte";
  import { popup } from "./popups.svelte";
  import { leaderCompletions, LEADER_ACTIONS, label } from "./keys/bindings";

  const primary = $derived(leaderCompletions(keys.bindings));

  // Generated from the binding table the dispatcher uses, overrides
  // included, so it lists what the keys actually do.
  const groups = $derived.by(() => {
    const m = new Map<string, { title: string; keys: string[] }[]>();
    for (const b of keys.bindings) {
      if (!b.keys.length) continue;
      const title = commands.get(b.command)?.title ?? b.command;
      if (!m.has(b.group)) m.set(b.group, []);
      m.get(b.group)!.push({ title, keys: b.keys });
    }
    return [...m.entries()];
  });

  // Keys inside one dialog are not bindings: they are listed as written.
  const NEW_TERMINAL: [string, string[]][] = [
    ["Open what the dialog shows", ["Enter"]],
    ["Open from any button", ["Ctrl Enter"]],
    ["Agent: Claude Code, Codex, Copilot CLI, Gemini, opencode, Shell", ["c", "x", "p", "g", "o", "s"]],
    ["Placement: window, split right, split down, tab", ["w", "r", "d", "t"]],
    ["Repository: favourite or recent folder", ["1–9"]],
    ["Find folder, model, window name", ["f", "m", "n"]],
    ["Star or unstar the repository", ["Ctrl S"]],
    ["The same letters while typing in a field", ["Alt + key"]],
  ];

  let box: HTMLDivElement | undefined = $state();
  // Focus goes back where it was when the overlay closes.
  let returnTo: HTMLElement | null = null;
  $effect(() => {
    if (nav.help) {
      returnTo = document.activeElement as HTMLElement | null;
      queueMicrotask(() => box?.focus());
    } else if (returnTo) {
      const el = returnTo;
      returnTo = null;
      queueMicrotask(() => { if (el.isConnected) el.focus(); });
    }
  });

  function key(e: KeyboardEvent) {
    if (e.key === "Tab" && box) {
      const controls = [...box.querySelectorAll<HTMLElement>('button, a[href], summary, input, select, textarea, [tabindex="0"]')]
        .filter(el => !el.matches(":disabled") && el.getClientRects().length > 0);
      const index = controls.indexOf(document.activeElement as HTMLElement);
      if (index < 0 || (e.shiftKey ? index === 0 : index === controls.length - 1)) {
        e.preventDefault(); e.stopPropagation();
        (e.shiftKey ? controls.at(-1) ?? box : controls[0] ?? box).focus();
      }
    }
    if (e.key === "Escape" || e.key === "?" || e.key === "q") { e.preventDefault(); nav.help = false; }
  }

  // "ctrl+k" as Ctrl K, "g o" as g o: one kbd per key.
  const chords = (seq: string) => seq.split(" ").map((c) => c.split("+").map((p) => (p.length === 1 && c.includes("+") ? p.toUpperCase() : p.length === 1 ? p : p[0].toUpperCase() + p.slice(1))).join(" ")
    .replace("Arrowdown", "↓").replace("Arrowup", "↑"));
</script>

{#if nav.help}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="scrim" onclick={() => (nav.help = false)}>
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <div use:popup class="box popup-surface" role="dialog" aria-modal="true" aria-label="Keyboard shortcuts" tabindex="-1" bind:this={box} onkeydown={key} onclick={(e) => e.stopPropagation()}>
      <h2>Keyboard</h2>
      <div class="sub">Press and release <kbd>{label(keys.keysFor("keys.hints")[0] ?? "ctrl+space")}</kbd>, then choose an action.
        In a picker, type to search, use <kbd>↑</kbd> / <kbd>↓</kbd> to choose, and <kbd>Enter</kbd> to open.
        <kbd>Esc</kbd> returns you to where you were typing. Search Commands for everything else.</div>
      <dl class="primary">
        {#each primary as p (p.command)}<dt>{LEADER_ACTIONS[p.command]}</dt><dd><kbd>{label(p.key)}</kbd></dd>{/each}
      </dl>
      {#each keys.problems as p}<Notice kind="warn">{p}</Notice>{/each}
      <details>
      <summary>All shortcuts and aliases</summary>
      <div class="cols">
        {#each groups as [g, rows] (g)}
          <section>
            <h3>{g}</h3>
            <dl>
              {#each rows as r (r.title)}
                <dt>{r.title}</dt>
                <dd>{#each r.keys as k, i}{#if i}<span class="or">or</span>{/if}{#each chords(k) as c}<kbd>{c}</kbd>{/each}{/each}</dd>
              {/each}
            </dl>
          </section>
        {/each}
        <section>
          <h3>New terminal dialog</h3>
          <dl>
            {#each NEW_TERMINAL as [title, ks] (title)}
              <dt>{title}</dt>
              <dd>{#each ks as k}<kbd>{k}</kbd>{/each}</dd>
            {/each}
          </dl>
        </section>
      </div>
      </details>
      <div class="foot">Change any of them in <code>{keys.configPath || "~/.config/hivemind/config.toml"}</code> under <code>[keys]</code>,
        e.g. <code>"sessions.open" = "leader s"</code>, a list, or <code>""</code> to unbind. Reload the window to apply.</div>
    </div>
  </div>
{/if}

<style>
  .scrim { position: fixed; inset: 0; background: var(--scrim); display: flex; justify-content: center; align-items: flex-start; padding-top: 8vh; z-index: 50; }
  .box { position: relative; isolation: isolate; width: min(calc(920px * var(--ui-scale)), calc(100vw - calc(32px * var(--ui-scale)))); max-height: 84vh; overflow-y: auto; background: var(--surface-dialog); border: 1px solid var(--border-dialog);
    border-radius: var(--r-xl); box-shadow: var(--shadow-dialog); padding: var(--sp-8) var(--sp-10); outline: none; }
  h2 { margin: 0 0 var(--sp-1); font-size: var(--fs-xl); font-weight: 600; }
  h3 { margin: 0 0 var(--sp-3); font-size: var(--fs-xs); font-weight: 500; color: var(--text-faint); text-transform: uppercase; letter-spacing: 0.06em; }
  .sub { color: var(--text-faint); font-size: var(--fs-sm); margin-bottom: var(--sp-6); }
  .cols { display: grid; grid-template-columns: repeat(auto-fit, minmax(calc(260px * var(--ui-scale)), 1fr)); gap: var(--sp-8) var(--sp-12); }
  .primary { max-width: calc(var(--sp-20) * 10); margin-bottom: var(--sp-8); }
  summary { cursor: pointer; color: var(--text-dim); font-size: var(--fs-sm); margin-bottom: var(--sp-6); }
  dl { margin: 0; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--sp-2) var(--sp-6); align-items: center; }
  dt { color: var(--text-dim); font-size: var(--fs-sm); }
  dd { margin: 0; display: flex; gap: var(--sp-1); align-items: center; justify-content: flex-end; flex-wrap: wrap; }
  .or { color: var(--text-faint); font-size: var(--fs-xs); margin: 0 var(--sp-1); }
  .foot { margin-top: var(--sp-8); color: var(--text-faint); font-size: var(--fs-xs); }
  code { font: var(--fs-xs) var(--mono); }
</style>
