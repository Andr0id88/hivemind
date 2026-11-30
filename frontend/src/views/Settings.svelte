<script lang="ts">
  import { tick, untrack } from "svelte";
  import { commands } from "../lib/keys/commands.svelte";
  import { keys } from "../lib/keys/keys.svelte";
  import { label as keyLabel } from "../lib/keys/bindings";
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  import EmptyState from "../lib/ui/EmptyState.svelte";
  // How Hivemind looks and behaves. A change applies at once; config.toml,
  // written by hand, wins over what is set here, and its rows say so.
  import { errText, service } from "../lib/api/rpc";
  import { settings, type Def } from "../lib/settings.svelte";
  import { formatValue, groupStatus, matches, orderSections, rowChanged, rowKey, searchGroups, sectionFor } from "../lib/settings-model";
  import { openConfigFile } from "../lib/config-file";
  import SettingRow from "../lib/SettingRow.svelte";
  import Approvals from "../lib/Approvals.svelte";
  import { nav } from "../lib/nav.svelte";
  import About from "../lib/About.svelte";
  import VoiceSettings from "../lib/VoiceSettings.svelte";
  import InstallHealth from "../lib/InstallHealth.svelte";
  import DevelopmentSettings from "../lib/DevelopmentSettings.svelte";
  import { recovery } from "../lib/recovery.svelte";
  import { updates } from "../lib/updates.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import Dialog from "../lib/ui/Dialog.svelte";
  import Confirm from "../lib/ui/Confirm.svelte";
  import ControlHeader from "../lib/ui/ControlHeader.svelte";
  import Icon from "../lib/ui/Icon.svelte";

  let content: HTMLElement | undefined = $state();
  let page: HTMLElement | undefined = $state();
  let q = $state("");
  let group = $state("General");
  let groupVisit = $state(0);
  let onlyChanged = $state(false);
  let confirmReset = $state(false);
  let note = $state("");
  let error = $state("");
  // Notifications that are on but cannot be shown (notify-send missing) say
  // so on the cards holding the notification switches, read again whenever
  // one of those switches changes.
  let notifyProblem = $state("");
  const notifyOn = $derived(settings.defs.filter((d) => d.key.startsWith("notify.") && d.kind === "bool").map((d) => settings.get<boolean>(d.key, false)).join());
  $effect(() => {
    void notifyOn;
    let stale = false;
    service("NotifyService")<string>("Problem").then((p) => { if (!stale) notifyProblem = p ?? ""; }).catch(() => {});
    return () => { stale = true; };
  });
  $effect(() => { if (nav.settingsGroup) { group = nav.settingsGroup; q = ""; groupVisit++; nav.settingsGroup = ""; } });

  const rows = $derived(settings.defs.filter((d) => !d.noRow && settings.applies(d)));
  // The rail: setting categories in a fixed order (Voice has no rows of its
  // own), then the tool pages. Group ids are the names shown.
  const ORDER = ["General", "Appearance", "Sidebar", "Terminals", "Agents", "Startup", "Notifications", "Keyboard", "Voice", "Knowledge"];
  const TOOLS = ["Health", "Build & updates", "About"];
  const groups = $derived([...ORDER, ...new Set(rows.map((d) => d.group).filter((g) => !ORDER.includes(g) && !TOOLS.includes(g))), ...TOOLS]);
  const tools = new Set(TOOLS);
  // A config.toml problem shows on its row; one no row shows (the file does
  // not parse, or a key kept without a row of its own) shows above them all.
  const owner = (p: string) => settings.defs.find((d) => p.startsWith((d.toml || d.key) + ":"));
  const loose = $derived(settings.problems.filter((p) => !owner(p) || owner(p)!.noRow));
  const troubled = $derived(new Set(settings.problems.map((p) => owner(p)).filter((d) => d && !d.noRow).map((d) => d!.group)));
  $effect(() => { if (!group && groups.length) group = groups[0]; });

  const changedRow = (d: Def) => rowChanged(d, (k) => settings.source(k));
  // The keys a row's reset covers: the Views row also owns the hidden views.
  const rowKeys = (d: Def) => (d.key === "views.order" ? ["views.order", "views.hidden"] : [d.key]);
  const status = $derived(groupStatus(rows, (k) => settings.source(k)));
  const changedRows = $derived(rows.filter(changedRow));
  const pinnedCount = $derived(rows.filter((d) => settings.source(d.key) === "toml").length);

  const words = $derived(q.toLowerCase().split(/\s+/).filter(Boolean));
  // A search looks in every group; without one, the chosen group shows.
  const voiceMatch = $derived(!onlyChanged && words.length > 0 && words.every(w => "voice microphone audio recording dictation speech whisper test spoken language".includes(w)));
  const showHealth = $derived((!words.length && group === "Health") || (words.length > 0 && words.every(w => "health installation setup agent binary path parsing transcript tap vault cache schema config diagnostics".includes(w))));
  const showDevelopment = $derived((!words.length && group === "Build & updates") || (words.length > 0 && words.every(w => "build & updates development source checkout rebuild reload override executable automatic folder branch".includes(w))));
  const showRecovery = $derived(!onlyChanged && ((!words.length && group === "Startup") || (words.length > 0 && words.every(w => "startup workspace recovery resume sessions restore fresh".includes(w)))));
  const showApprovals = $derived(!onlyChanged && ((!words.length && group === "Agents") || (words.length > 0 && words.every(w => "agents approvals permissions command rules allow ask deny codex claude copilot gemini scope policy".includes(w)))));
  const filtered = $derived(onlyChanged ? rows.filter(changedRow) : rows);
  const everywhere = $derived(onlyChanged && group === "General" && !words.length);
  const shown = $derived(words.length ? filtered.filter((d) => matches(d, words)) : everywhere ? filtered : filtered.filter((d) => d.group === group));
  const descriptions:Record<string,string>={Appearance:'Typography, spacing and workspace atmosphere.',Sidebar:'Choose the materials, artwork and layout of your sidebar.',Terminals:'Configure terminal text, backgrounds and interaction.',Startup:'What you see when Hivemind opens.',Agents:'Agent defaults, permissions and routing.',Notifications:'Choose which events should get your attention.',Keyboard:'Keyboard navigation and command access.',Knowledge:'Knowledge maintenance and memory preferences.','Text and history':'How terminal text looks and how far back you can scroll.',Background:'What sits behind the text.','Coloured lines':'How coloured prompt and output lines are drawn.','Hive art':'The live hive behind idle terminals.',Interaction:'Closing, copying and other terminal behaviour.','New agents':'What new terminals, tasks and projects start from.','Second opinions and councils':'Where a partner opens and who the council asks.',Views:'Their order in the sidebar and the one that opens first.','Workspace recovery':'What returns when you open Hivemind.','Memory vault':'Where the shared notes live.','Session sweep':'Turning finished sessions into notes.',Updates:'How Hivemind looks for new releases.'};
  const icons:Record<string,string>={General:'hive',Appearance:'overview',Sidebar:'tasks',Startup:'folder',Terminals:'terminals',Agents:'hive',Notifications:'bell',Keyboard:'commands',Knowledge:'brain',Voice:'commands',Health:'analytics','Build & updates':'rebuild',About:'config'};
  async function choose(g:string,focusContent=false){group=g;q='';groupVisit++;if(focusContent){await tick();content?.focus();}}

  const general = $derived(group === "General" && !words.length && !onlyChanged);
  const pick = (keys: string[]) => keys.map((k) => rows.find((d) => d.key === k)).filter((d): d is Def => !!d);
  type Section = { title: string; description: string; icon: string; rows: Def[]; more?: { label: string; group: string }; open?: string };
  const sections = $derived.by((): Section[] => {
    if (general) return [
      { title: "Startup", description: "What you see when Hivemind opens.", icon: "hive", rows: pick(["startup.view", "startup.recovery", "defaults.agent"]) },
      { title: "Interface", description: "Text, spacing and motion.", icon: "overview", rows: pick(["ui.scale", "ui.density", "ui.reduce_motion"]), more: { label: "All appearance settings", group: "Appearance" } },
      { title: "Notifications and closing", description: "When Hivemind asks for your attention.", icon: "bell", rows: pick(["notify.waiting", "notify.task_done", "notify.when_focused", "terminal.confirm_close"]), more: { label: "All notification settings", group: "Notifications" } },
    ].filter((s) => s.rows.length);
    if (words.length || everywhere) return searchGroups(filtered, words, (d) => sectionFor(d, d.group)).map((g) => ({
      title: g.section === g.group ? g.group : `${g.group}, ${g.section}`, description: "", icon: icons[g.group] ?? "settings", rows: g.rows, open: g.group,
    }));
    const titles = orderSections([...new Set(shown.map((d) => sectionFor(d, group)))], group);
    return titles.map((title) => ({ title, description: descriptions[title] ?? "", icon: icons[title] ?? icons[group] ?? "settings", rows: shown.filter((d) => sectionFor(d, group) === title) }));
  });
  const groupChanged = $derived(rows.filter((d) => d.group === group && changedRow(d)));
  const chips = $derived(!general && !words.length && !everywhere && sections.length > 1 ? sections.map((s) => s.title) : []);
  const fullWidth = $derived(words.length > 0 || everywhere || (!general && !tools.has(group)));
  const cardId = (t: string) => "settings-section-" + t.toLowerCase().replace(/\W+/g, "-");
  function jump(t: string) {
    const reduce = document.documentElement.dataset.motion === "reduce";
    document.getElementById(cardId(t))?.scrollIntoView({ block: "start", behavior: reduce ? "auto" : "smooth" });
  }
  const categories = $derived(new Set(shown.map((d) => d.group)).size);
  const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
  const resultRows = () => [...(content?.querySelectorAll<HTMLElement>("[data-setting]") ?? [])];
  // In search results: arrows move between rows, Enter opens a row in its category.
  function resultKeys(e: KeyboardEvent) {
    if (!words.length) return;
    if (e.key === "Escape" && !(e.target as HTMLElement).closest('[role="listbox"], [popover]')) { e.preventDefault(); q = ""; searchField?.focus(); return; }
    const row = (e.target as HTMLElement).closest<HTMLElement>("[data-setting]");
    if (!row || row !== e.target) return; // a control inside the row keeps its own keys
    const all = resultRows(), at = all.indexOf(row);
    if (e.key === "ArrowDown" && at < all.length - 1) { e.preventDefault(); all[at + 1].focus(); }
    else if (e.key === "ArrowUp") { e.preventDefault(); (at > 0 ? all[at - 1] : searchField)?.focus(); }
    else if (e.key === "Enter") { e.preventDefault(); void openResult(row.dataset.setting!); }
  }
  async function openResult(key: string) {
    const d = rows.find((r) => r.key === key);
    if (!d) return;
    await choose(d.group);
    await tick();
    const row = content?.querySelector<HTMLElement>(`[data-setting="${CSS.escape(key)}"]`);
    row?.focus({ preventScroll: true });
    row?.scrollIntoView({ block: "center" });
  }
  let searchField: HTMLInputElement | undefined = $state();
  function searchKeys(e: KeyboardEvent) {
    if (e.key === "Escape" && q) { e.preventDefault(); q = ""; }
    else if (e.key === "ArrowDown" && words.length) { const first = resultRows()[0]; if (first) { e.preventDefault(); first.focus(); } }
  }

  // Undo: the last change made here, for six seconds, by the toast's button or u.
  let toast = $state("");
  let toastUndo = $state(false);
  let toastTimer: ReturnType<typeof setTimeout> | undefined;
  function showToast(text: string, undoable: boolean, ms: number) {
    toast = text; toastUndo = undoable;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { toast = ""; toastUndo = false; if (undoable) settings.lastChange = null; }, ms);
  }
  $effect(() => {
    const c = settings.lastChange;
    if (!c || Date.now() - c.at > 6000) return;
    untrack(() => {
      const d = settings.def(rowKey(c.key));
      const label = d?.label || c.key;
      const text = c.kind === "reset" ? `${label} reset to default.` : !d || d.kind === "list" ? `${label} changed.` : `${label} set to ${formatValue(d, settings.values[c.key]?.value)}.`;
      showToast(text, true, 6000);
    });
  });
  async function undo() {
    const key = settings.lastChange?.key;
    const fromToast = !!document.activeElement?.closest(".undo-toast");
    const message = await settings.undo();
    if (!message) return;
    showToast(message, false, 2500);
    if (fromToast && key) await tick().then(() => content?.querySelector<HTMLElement>(`[data-setting="${CSS.escape(key)}"] .ctl :is(button, input, select):not(:disabled)`)?.focus());
  }
  $effect(() => untrack(() => commands.add({ id: "settings.undo", title: "Undo the last settings change", group: "Settings", run: () => void undo() })));
  const undoKey = $derived(keyLabel(keys.keysFor("settings.undo")[0] ?? ""));
  $effect(() => () => { clearTimeout(toastTimer); settings.lastChange = null; });

  // After a reset from the Changed card its line disappears; focus moves to the next line or the card.
  async function resetChanged(d: Def, button: HTMLElement) {
    const card = button.closest("section"), items = [...(card?.querySelectorAll<HTMLElement>(".changes .mini") ?? [])], at = items.indexOf(button);
    await settings.reset(d.key, { record: true });
    if (d.key === "views.order") await settings.reset("views.hidden");
    await tick();
    const left = [...(card?.querySelectorAll<HTMLElement>(".changes .mini") ?? [])];
    (left[Math.min(at, left.length - 1)] ?? card?.querySelector<HTMLElement>("button") ?? content)?.focus({ preventScroll: true });
  }

  async function resetGroup() {
    confirmReset = false; error = "";
    const failed = await settings.resetMany(groupChanged.flatMap(rowKeys));
    await tick(); content?.focus({ preventScroll: true });
    if (failed.length) error = `Could not reset ${failed.length === 1 ? "one setting" : `${failed.length} settings`}; the reasons are on their rows.`;
  }

  async function copyTOML() {
    error = ""; note = "";
    try {
      const t = await settings.toml();
      if (!t) { note = "Nothing is set here: every value is a default or comes from config.toml."; return; }
      await navigator.clipboard.writeText(t);
      note = "Copied. Paste it into config.toml to pin these values in your dotfiles; where the file already has a table of the same name ([terminal], [notify]…), move the lines into that table, since TOML refuses a table defined twice.";
    } catch (e) { error = errText(e); }
  }

  async function openConfig() {
    error = "";
    try { await openConfigFile(settings.path); } catch (e) { error = errText(e); }
  }
</script>

{#snippet search()}
  <div class="search-box"><Icon name="search"/><input class="filter" bind:this={searchField} bind:value={q} onkeydown={searchKeys} placeholder="Search {rows.length} settings or TOML keys" aria-label="Find a setting" spellcheck="false" data-filter/>{#if q}<button type="button" onclick={()=>q=''} aria-label="Clear search">×</button>{:else}<kbd aria-hidden="true">/</kbd>{/if}</div>
{/snippet}

{#snippet changedCard()}
  <section class="settings-card changed-card" aria-label="Changed from default settings">
    <header class="card-heading"><span class="card-icon"><Icon name="config"/></span><div><h3>Changed from default</h3><p>Everything you set here.</p></div></header>
    {#if changedRows.length}
      <ul class="changes">
        {#each changedRows.slice(0, 6) as d (d.key)}
          {@const was = formatValue(d, d.default)}{@const now = formatValue(d, settings.values[d.key]?.value)}
          <li><div><strong>{d.label}</strong><small>{d.group}</small></div><span class="val">{#if was === now}<em>{now}</em>, saved here{:else}<s>{was}</s> → <em>{now}</em>{/if}</span><button type="button" class="mini" aria-label="Reset {d.label}" onclick={(e) => resetChanged(d, e.currentTarget)}>Reset</button></li>
        {/each}
      </ul>
    {:else}
      <p class="empty">Nothing changed yet. Every value is a default or comes from config.toml.</p>
    {/if}
    <div class="card-foot">
      <span>{#if changedRows.length > 6}<button type="button" class="link" onclick={() => (onlyChanged = true)}>{changedRows.length - 6} more</button>{/if}{#if pinnedCount} {pinnedCount} set in config.toml.{/if}</span>
      {#if changedRows.length}<Button size="sm" onclick={copyTOML}>Copy changes as TOML</Button>{/if}
    </div>
  </section>
{/snippet}

{#snippet toolsStrip()}
  <nav class="tools" aria-label="Tools">
    <span>Tools</span>
    <button type="button" onclick={()=>choose('Build & updates',true)}>Build & updates{#if updates.status?.version}<small>{updates.status.version}</small>{/if}</button>
    <button type="button" onclick={()=>choose('Health',true)}>Installation health</button>
    <button type="button" onclick={()=>recovery.show()}>Saved workspace{#if recovery.state?.items.length}<small>{recovery.state.items.length} {recovery.state.items.length === 1 ? "session" : "sessions"}</small>{/if}</button>
    <button type="button" onclick={()=>(nav.help = true)}>Keyboard shortcuts</button>
  </nav>
{/snippet}

<div class="settings-view control-center"><div class="settings-page" class:toasting={!!toast} bind:this={page}>
 <ControlHeader compact title="Settings" section="System / Settings" description="Changes apply at once. Values in config.toml always win." aside={search}/>
  {#if settings.schemaError}<ReadFailure what="settings controls" error={settings.schemaError} retry={()=>settings.schema()} retained={settings.defs.length>0} />{/if}
  {#if settings.loadError}<ReadFailure what="saved settings" error={settings.loadError} retry={()=>settings.load()} retained />{/if}
  {#if loose.length}
    <div class="loose">
      <Notice kind="warn">
        config.toml{loose.length === 1 ? " has a problem" : ` has ${loose.length} problems`}; the values it concerns use their default or what is set here:
        <ul>{#each loose as p (p)}<li><code>{p}</code></li>{/each}</ul>
      </Notice>
    </div>
  {/if}
  <div class="layout">
    <nav class="groups" aria-label="Setting groups" data-list>
      {#each groups as g (g)}
        {#if g === "Health"}<hr aria-hidden="true"/>{/if}
        {@const st = status.get(g)}
        {@const about = [st?.changed ? `${st.changed} changed` : "", st?.locked ? "set in config.toml" : "", troubled.has(g) ? "config.toml problem" : ""].filter(Boolean).join(", ")}
        <button type="button" data-item class:active={!words.length && g === group} aria-current={!words.length && g === group ? "page" : undefined} aria-describedby={about ? `rail-about-${g}` : undefined}
          onclick={() => choose(g)}><Icon name={icons[g]??'settings'}/><span class="label">{g}</span>{#if troubled.has(g)}<span class="warn" aria-hidden="true" title="A config.toml problem in this group">⚠</span>{/if}{#if st?.locked}<span class="lock" aria-hidden="true" title="A value here is set in config.toml">🔒</span>{/if}{#if st?.changed}<span class="n" aria-hidden="true">{st.changed}</span>{/if}</button>
        {#if about}<span class="sr" id="rail-about-{g}">{about}</span>{/if}
      {/each}
      <hr aria-hidden="true"/>
      <label class="only"><span>Only changed</span><input type="checkbox" role="switch" bind:checked={onlyChanged}/></label>
    </nav>
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <section class="rows" bind:this={content} tabindex="-1" aria-label={words.length ? "Matching settings" : group} onkeydown={resultKeys}>
      {#if words.length}<div class="search-heading"><h2>Search results</h2><span>{plural(shown.length, "setting", "settings")} in {plural(categories, "category", "categories")}</span>{#if shown.length}<span class="hint"><kbd>↑</kbd> <kbd>↓</kbd> move <kbd>Enter</kbd> open in its category <kbd>Esc</kbd> clear</span>{/if}</div>{/if}
      {#if chips.length}
        <div class="chips">
          <nav aria-label="Sections">{#each chips as c (c)}<button type="button" onclick={() => jump(c)}>{c}</button>{/each}</nav>
          {#if groupChanged.length}<span class="chip-side">{groupChanged.length} changed<Button size="sm" onclick={() => (confirmReset = true)}>Reset {group}…</Button></span>{/if}
        </div>
      {:else if !general && !words.length && groupChanged.length && !tools.has(group)}
        <div class="chips"><span class="chip-side">{groupChanged.length} changed<Button size="sm" onclick={() => (confirmReset = true)}>Reset {group}…</Button></span></div>
      {/if}
      <div class="settings-cards" class:general class:full={fullWidth}>
      {#if !words.length && group === "About"}
        <About />
      {:else if !settings.defs.length && !settings.schemaError && !showHealth && !showDevelopment}
        <p class="faint">Loading…</p>
      {:else if onlyChanged && !shown.length && !tools.has(group)}
        <EmptyState compact title="No changed settings" description={words.length ? "Nothing you changed matches this search." : `Everything in ${group} is a default or comes from config.toml.`} action="Show all settings" onaction={() => (onlyChanged = false)} />
      {:else if !shown.length && (group !== "General" || words.length) && group !== "Voice" && !voiceMatch && !showApprovals && !showRecovery && !showHealth && !showDevelopment}
        <EmptyState compact title="No matching settings" description="Try a shorter phrase, or return to the selected settings group." action="Clear search" onaction={() => (q = "")} />
      {/if}
      {#if ((!words.length && group === "Voice") || voiceMatch) && !onlyChanged}<VoiceSettings />{/if}
      {#if showHealth}<InstallHealth />{/if}
      {#if showDevelopment}{#key groupVisit}{#if !words.length}<About embedded />{/if}<DevelopmentSettings />{/key}{/if}
      {#each sections as section, i (section.title)}
       <section id={cardId(section.title)} class="settings-card" class:theme-card={section.title==='Theme'} aria-label={section.title+' settings'}>
        <header class="card-heading"><span class="card-icon"><Icon name={section.icon}/></span><div><h3>{section.title}</h3>{#if section.description}<p>{section.description}</p>{/if}</div>{#if section.more}{@const more = section.more}<button type="button" class="more" onclick={()=>choose(more.group,true)}>{more.label}</button>{/if}{#if section.open}{@const target = section.open}<button type="button" class="more" onclick={()=>choose(target,true)}>Open {target}</button>{/if}</header>
        {#if notifyProblem && section.rows.some((d) => d.key.startsWith("notify."))}<Notice kind="warn">{notifyProblem[0].toUpperCase() + notifyProblem.slice(1)}, so none are shown. Install notify-send (your distribution's libnotify tools), or turn these off.</Notice>{/if}
        {#each section.rows as d (d.key)}<SettingRow def={d} {words}/>{/each}
       </section>
       {#if general && i === 0}{@render changedCard()}{/if}
      {/each}
      {#if general}{@render toolsStrip()}{/if}
      {#if showApprovals}<Approvals />{/if}
      {#if showRecovery}
        <div class="recovery-settings">
          <h4>Saved sessions</h4>
          <p>Review saved sessions, choose which to resume, or remove entries you no longer need.</p>
          {#if recovery.error || recovery.state?.problem}<Notice>{recovery.error || recovery.state?.problem}</Notice>{/if}
          <Button onclick={() => recovery.show()}>Review workspace recovery{recovery.state?.items.length ? ` (${recovery.state.items.length})` : ""}</Button>
        </div>
      {/if}
    </div></section>
  </div>
  <footer class="toml">
    <span class="path">config.toml: <code>{settings.path || "…"}</code></span>
    <Button size="sm" onclick={openConfig}>Open</Button>
    <Button size="sm" onclick={copyTOML}>Copy as TOML</Button>
    <span class="counts"><span><b>{changedRows.length}</b> changed here</span>{#if pinnedCount}<span class="warn">{pinnedCount} set in config.toml</span>{/if}</span>
    {#if note}<span class="note">{note}</span>{/if}
    {#if error}<Notice>{error}</Notice>{/if}
  </footer>
</div></div>

{#if toast}
  <div class="undo-toast" role="status">
    <span>{toast}</span>
    {#if toastUndo}<Button size="sm" onclick={undo}>Undo</Button>{#if undoKey}<kbd aria-hidden="true">{undoKey}</kbd>{/if}{/if}
  </div>
{/if}

{#if confirmReset}
  <Dialog title="Reset {group}" onclose={() => (confirmReset = false)}>
    <Confirm danger confirm="Reset {groupChanged.length === 1 ? 'one setting' : `${groupChanged.length} settings`}" onconfirm={resetGroup} oncancel={() => (confirmReset = false)}>
      {#snippet head()}Reset {group} to defaults?{/snippet}
      <p>These go back to their defaults: {groupChanged.map((d) => d.label).join(", ")}. Values set in config.toml stay as they are.</p>
    </Confirm>
  </Dialog>
{/if}

<style>
 .settings-view{container:settings/inline-size;flex:1;min-width:0;min-height:0;display:flex;overflow:hidden}.settings-page{flex:1;min-width:0;overflow:auto;padding:var(--sp-10) var(--sp-10) 0;display:flex;flex-direction:column;gap:var(--sp-10);background:var(--surface-workspace)}
 .search-box{display:flex;align-items:center;gap:var(--sp-5);border:1px solid var(--control-border);background:var(--control-surface);border-radius:var(--r-lg);padding:var(--sp-3) var(--sp-6);color:var(--text-dim);min-height:calc(40px * var(--ui-scale))}.search-box:focus-within{border-color:var(--accent)}.filter{flex:1;min-width:0;background:none;border:0;box-shadow:none;outline:none;font-size:var(--fs-sm)}.search-box button{color:var(--text-dim);background:none;border:0;font-size:var(--fs-num);cursor:pointer}
 kbd{font:var(--fs-2xs) var(--mono);color:var(--text-keycap);border:1px solid var(--control-border);border-bottom-width:2px;border-radius:var(--r-sm);padding:0 var(--sp-3)}
 .layout{display:grid;grid-template-columns:calc(200px * var(--ui-scale)) minmax(0,1fr);gap:var(--sp-12);align-items:start}.groups{display:flex;flex-direction:column;gap:var(--sp-1);position:sticky;top:0;background:var(--control-surface);border:1px solid var(--control-border);border-radius:var(--r-lg);padding:var(--sp-4)}.groups button{display:flex;align-items:center;gap:var(--sp-6);font:var(--fs-sm) var(--font);text-align:left;background:none;border:1px solid transparent;color:var(--text-dim);min-height:calc(36px * var(--ui-scale));padding:var(--sp-3) var(--sp-5);border-radius:var(--r-md);cursor:pointer}.groups .label{flex:1;min-width:0}.groups button.active{background:var(--control-selection);border-color:var(--accent);box-shadow:var(--shadow-control);color:var(--text);font-weight:550}.groups button:hover{color:var(--text);background:var(--bg-hover)}button:focus-visible,.only input:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
 .groups hr{border:0;border-top:1px solid var(--border-soft);margin:var(--sp-3) var(--sp-2);width:auto}.n{font-size:var(--fs-2xs);min-width:calc(18px * var(--ui-scale));text-align:center;border-radius:var(--r-pill);padding:0 var(--sp-3);background:var(--accent-soft);color:var(--accent)}.lock{font-size:var(--fs-2xs)}.sr{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}
 .only{display:flex;align-items:center;justify-content:space-between;gap:var(--sp-4);padding:var(--sp-3) var(--sp-5);font-size:var(--fs-xs);color:var(--text-dim);cursor:pointer}.only input{appearance:none;width:calc(32px * var(--ui-scale));height:calc(18px * var(--ui-scale));border:1px solid var(--border);border-radius:var(--r-pill);background:var(--track);position:relative;margin:0;cursor:pointer;flex:none}.only input::before{content:"";position:absolute;width:calc(12px * var(--ui-scale));height:calc(12px * var(--ui-scale));top:calc(2px * var(--ui-scale));left:calc(2px * var(--ui-scale));background:var(--text);border-radius:50%}.only input:checked{background:var(--accent);border-color:var(--accent)}.only input:checked::before{transform:translateX(calc(14px * var(--ui-scale)))}
 .rows{min-width:0}.rows:focus-visible{outline:2px solid var(--accent);outline-offset:4px}.settings-cards{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:var(--sp-10);align-items:stretch}.settings-cards.full{grid-template-columns:minmax(0,1fr);max-width:calc(1180px * var(--ui-scale))}.settings-card{container-type:inline-size;min-width:0;background:var(--control-surface);border:1px solid var(--control-border);border-radius:var(--r-lg);box-shadow:var(--shadow-control);padding:var(--sp-8) var(--sp-10) var(--sp-3);scroll-margin-top:calc(var(--sp-20) * 1.5)}.card-heading{display:flex;gap:var(--sp-6);align-items:center;padding-bottom:var(--sp-6);border-bottom:1px solid var(--border-soft)}.card-heading>div{flex:1;min-width:0}.card-heading h3{font-size:var(--fs-lg);font-weight:600;margin:0 0 var(--sp-1)}.card-heading p{font-size:var(--fs-xs);line-height:1.5;color:var(--text-faint);margin:0}.card-icon{display:flex;align-items:center;justify-content:center;flex:none;width:calc(28px * var(--ui-scale));height:calc(28px * var(--ui-scale));color:var(--accent)}.card-icon :global(.icon){width:calc(18px * var(--ui-scale));height:calc(18px * var(--ui-scale))}
 .more,.link{background:none;border:0;padding:0;color:var(--accent);font:var(--fs-xs) var(--font);cursor:pointer;white-space:nowrap}.link{text-decoration:underline;text-underline-offset:2px}
 .theme-card,.settings-cards>:global(.development),.settings-cards>:global(.health){grid-column:1/-1}.settings-cards>:global(:not(.settings-card)){min-width:0;grid-column:1/-1}
 .changes{list-style:none;margin:0;padding:0}.changes li{display:grid;grid-template-columns:minmax(0,1fr) auto auto;gap:var(--sp-3) var(--sp-8);align-items:center;padding:var(--sp-5) 0;border-bottom:1px solid var(--border-soft)}.changes strong{display:block;font-weight:500;font-size:var(--fs-md)}.changes small{color:var(--text-faint);font-size:var(--fs-xs)}.val{font-size:var(--fs-sm);color:var(--text-dim);white-space:nowrap}.val s{color:var(--text-faint)}.val em{font-style:normal;color:var(--text)}
 .mini{background:none;border:1px solid var(--control-border);border-radius:var(--r-sm);color:var(--accent);font:var(--fs-xs) var(--font);padding:var(--sp-1) var(--sp-3);cursor:pointer}.mini:hover{border-color:var(--accent)}
 .empty{color:var(--text-dim);font-size:var(--fs-sm);margin:var(--sp-8) 0}.card-foot{display:flex;align-items:center;justify-content:space-between;gap:var(--sp-6);padding:var(--sp-5) 0 var(--sp-4);color:var(--text-faint);font-size:var(--fs-xs)}
 .tools{grid-column:1/-1;display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-5);padding:var(--sp-6) var(--sp-8);border:1px solid var(--control-border);border-radius:var(--r-lg);background:var(--control-surface)}.tools>span{color:var(--text-faint);font-size:var(--fs-xs);margin-right:var(--sp-3)}.tools button{display:inline-flex;align-items:center;gap:var(--sp-4);min-height:var(--control-h-sm);padding:0 var(--sp-6);border:1px solid var(--control-border);border-radius:var(--r-md);background:var(--bg-panel);color:var(--text);font:var(--fs-xs) var(--font);cursor:pointer}.tools button:hover{border-color:var(--accent)}.tools small{color:var(--text-faint);font-size:var(--fs-2xs)}
 .chips{position:sticky;top:0;z-index:2;display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-4);padding:0 0 var(--sp-8);background:linear-gradient(var(--bg) 70%,transparent);max-width:calc(1180px * var(--ui-scale))}.chips nav{display:flex;flex-wrap:wrap;gap:var(--sp-3)}.chips nav button{padding:var(--sp-2) var(--sp-6);border:1px solid var(--control-border);border-radius:var(--r-pill);background:var(--bg-panel);color:var(--text-dim);font:var(--fs-xs) var(--font);cursor:pointer}.chips nav button:hover{color:var(--text);border-color:var(--accent)}.chip-side{margin-left:auto;display:flex;align-items:center;gap:var(--sp-6);color:var(--text-faint);font-size:var(--fs-xs)}
 .search-heading{display:flex;align-items:baseline;gap:var(--sp-8);margin-bottom:var(--sp-6);max-width:calc(1180px * var(--ui-scale))}.search-heading .hint{margin-left:auto;font-size:var(--fs-xs);color:var(--text-faint)}.search-heading h2{font-size:var(--fs-num);margin:0}.search-heading span,.faint{color:var(--text-dim);font-size:var(--fs-sm)}
 .recovery-settings{display:grid;gap:var(--sp-5);padding:var(--sp-8);border:1px solid var(--control-border);border-radius:var(--r-lg);background:var(--control-surface)}.recovery-settings h4,.recovery-settings p{margin:0}.recovery-settings p{color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6}.loose ul{margin:var(--sp-3) 0;padding-left:var(--sp-10)}.warn{color:var(--warn)}
 .toml{position:sticky;bottom:0;z-index:3;margin-top:auto;padding:var(--sp-5) var(--sp-8);background:var(--bg-panel);border-top:1px solid var(--control-border);display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-4);color:var(--text-dim);font-size:var(--fs-xs);margin-inline:calc(-1 * var(--sp-10))}.path{min-width:0;overflow-wrap:anywhere}.counts{margin-left:auto;display:flex;gap:var(--sp-8)}.counts b{color:var(--accent);font-weight:500}.note{flex-basis:100%;color:var(--ok)}
 .toasting .layout{padding-bottom:calc(var(--sp-20) * 2.5)}
 .undo-toast{position:fixed;right:var(--sp-12);bottom:calc(var(--sp-20) * 2);z-index:20;display:flex;align-items:center;gap:var(--sp-6);padding:var(--sp-5) var(--sp-6) var(--sp-5) var(--sp-8);border:1px solid var(--accent);border-radius:var(--r-lg);background:var(--bg-raised);box-shadow:var(--shadow-pop);color:var(--text);font-size:var(--fs-sm)}
 @container settings (max-width:1200px){.settings-cards{grid-template-columns:minmax(0,1fr)}}
 @container settings (max-width:750px){.layout{grid-template-columns:minmax(0,1fr)}.groups{flex-direction:row;flex-wrap:nowrap;overflow-x:auto;position:static}.groups hr{display:none}.groups button{flex:none;white-space:nowrap;min-height:var(--control-h);padding:var(--sp-3)}.only{flex:none;white-space:nowrap}.settings-page{padding:var(--sp-6) var(--sp-6) 0}.toml{position:static;margin-inline:calc(-1 * var(--sp-6))}.undo-toast{left:var(--sp-6);right:var(--sp-6)}.path{display:none}.changes li{grid-template-columns:minmax(0,1fr) auto}.val{grid-column:1/-1;grid-row:2;white-space:normal}:global(.settings-page .control-header .aside){flex-basis:100%}}
</style>
