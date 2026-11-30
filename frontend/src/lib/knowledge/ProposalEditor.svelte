<script lang="ts">
  import Select from '../ui/Select.svelte';
  import { onMount, tick } from "svelte";
  import { startProposal, getProposal, cancelProposal, forgetProposal, reviewProposal, applyProposal } from "../api/proposals";
  import { routeNow, type Candidate } from "../api/hive";
  import { modelChoices } from "../api/models";
  import { drafts, openDocument, type Document, type Inventory } from "../api/knowledge";
  import { errText } from "../api/rpc";
  import { type ProposalDraft, proposalDrafts } from "../proposal-state.svelte";
  import { agentName } from "../agents";
  import Button from "../ui/Button.svelte";
  import Notice from "../ui/Notice.svelte";
  import ReadableText from "../ui/ReadableText.svelte";

  let { scope, state: s, inventory, onapplied, onclose }: {
    scope: string; state: ProposalDraft; inventory: Inventory;
    onapplied: (doc: Document) => Promise<void>; onclose: () => void;
  } = $props();
  let candidates = $state<Candidate[]>([]), models = $state<string[]>([]);
  let modelError = $state(""), loadingModels = $state(false), read = $state(false), discard = $state(false), baseNotice = $state("");
  let briefInput = $state<HTMLTextAreaElement>();
  let reviewHeading = $state<HTMLHeadingElement>();
  let region = $state<HTMLElement>();
  let modelGeneration = 0, polling = false;
  const running = $derived(s.job?.status === "running");
  const canImprove = $derived(s.selected?.kind === "skills" && !s.selected.readOnly && s.selected.path.endsWith("/SKILL.md"));
  const available = $derived(candidates.some(c => c.agent === s.agent && c.tierName !== "unavailable"));
  const exactReview = $derived(s.review?.text === s.text && !!s.review?.token);
  const destination = $derived(s.job?.base.path ?? (s.operation === "instructions" ? inventory.source.source : s.operation === "improve" ? s.selected?.path : `${scope === "global" ? "~" : scope}/.agents/skills/${s.name || "<name>"}/SKILL.md`));

  async function loadModels() {
    const mine = ++modelGeneration; loadingModels = true; modelError = ""; models = [];
    if (!s.agent) { loadingModels = false; return; }
    try {
      const result = await modelChoices(s.agent, "");
      if (mine !== modelGeneration) return;
      models = [...new Set([result.current.model, ...(result.models ?? []).map(m => m.name)].filter(Boolean))];
      if (!s.model) s.model = models[0] ?? "";
    } catch (e) { if (mine === modelGeneration) modelError = errText(e); }
    finally { if (mine === modelGeneration) loadingModels = false; }
  }
  async function act(fn: () => Promise<void>) {
    if (s.busy) return;
    s.busy = true; s.error = "";
    try { await fn(); } catch (e) { s.error = errText(e); } finally { s.busy = false; }
  }
  async function generate() {
    if (running) return;
    await act(async () => {
      const old = s.job;
      const path = s.operation === "instructions" ? inventory.source.source : s.operation === "improve" ? s.selected!.path : "";
      const savedDraft = drafts.get(`${scope}\0${path}`);
      const base = s.job ? s.base ?? undefined : (baseNotice && s.base?.path === path ? s.base : savedDraft?.doc ?? (s.base?.path === path ? s.base : undefined));
      const draft = s.job ? s.text : savedDraft?.text ?? (s.base?.path === path ? s.initial : undefined);
      const job = await startProposal({ scope, kind: s.operation === "instructions" ? "instructions" : "skill", path, name: s.name, brief: s.brief, agent: s.agent, model: s.model, base, draft });
      // A rejected start never replaces the current job, edited text or review.
      baseNotice = ""; s.job = job; s.base = job.base; s.review = null; s.candidate = null;
      if (!old) s.text = job.text;
      s.submitted = s.text;
      if (old) await forgetProposal(old.id).catch(() => {});
    });
  }
  async function refreshBase() {
    await act(async () => {
      s.base = await openDocument(scope, destination!);
      s.review = null;
      baseNotice = "Current revision loaded. Your proposal text is preserved. Generate again to combine it with the current context, then review the new diff.";
    });
  }
  async function poll() {
    if (!s.job || s.job.status !== "running" || polling) return;
    const id = s.job.id; polling = true;
    try {
      const result = await getProposal(id);
      if (s.job?.id !== id || s.job.status !== "running") return;
      s.job = result;
      if (result.status === "ready") {
        if (s.text === s.submitted) s.text = result.text;
        else s.candidate = result.text;
        s.review = null;
      }
      s.error = result.error ?? "";
    } catch (e) { s.error = `${errText(e)} Polling will retry; your draft is preserved.`; }
    finally { polling = false; }
  }
  async function review() {
    if (!s.job || running) return;
    await act(async () => {
      s.review = await reviewProposal(s.job!.id, s.text);
      await tick(); reviewHeading?.focus();
    });
  }
  async function apply() {
    if (!s.job || !exactReview) return;
    await act(async () => {
      const d = await applyProposal(s.job!.id, s.review!.token);
      s.job = { ...s.job!, status: "applied" }; s.review = null;
      await onapplied(d);
    });
  }
  function shortcut(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
      e.preventDefault(); e.stopPropagation(); if (!s.busy) void review();
    }
  }
  onMount(() => {
    void routeNow().then(r => { candidates = r.candidates ?? []; }).catch(e => { s.error = errText(e); });
    void loadModels(); briefInput?.focus(); void poll();
    const timer = setInterval(() => void poll(), 1000);
    const element = region; element?.addEventListener("keydown", shortcut);
    return () => { modelGeneration++; clearInterval(timer); element?.removeEventListener("keydown", shortcut); };
  });
</script>

<!-- Keyboard saving within this region reviews the proposal; applying is always explicit. -->
<section class="proposal" aria-label="AI proposal" bind:this={region}>
  <header><div><span class="eyebrow">AI-assisted proposal</span><h2>Draft, review, then apply</h2><p>{scope === "global" ? "Personal · all projects. Keep repository facts in project instructions." : `Project · ${scope}`}</p></div><Button onclick={onclose}>Hide proposal</Button></header>
  <form onsubmit={e => { e.preventDefault(); void generate(); }}>
    <div class="fields">
      <label>Propose<Select aria-label="Propose" bind:value={s.operation} disabled={!!s.job || s.busy} options={[{value: "instructions", label: "Shared instructions"}, {value: "new", label: "New skill"}, ...(canImprove ? [{value: "improve", label: "Improve " + String(s.selected?.name ?? '')}] : [])]} /></label>
      {#if s.operation === "new"}<label>Skill name<input bind:value={s.name} pattern={"[a-z0-9][a-z0-9-]{0,63}"} required disabled={!!s.job || s.busy} placeholder="review-changes" /></label>{/if}
      <label>Connected agent<Select aria-label="Connected agent" value={s.agent} disabled={running || s.busy} required onchange={e => { s.agent = e; s.model = ""; void loadModels(); }} options={[{value: "", label: "Choose an agent…"}, ...(candidates).map(c => ({value: c.agent, disabled: c.tierName === "unavailable", label: String(c.name ?? '') + " · " + String(c.note || c.tierName)}))]} /></label>
      <label>Model<input aria-label="Model" bind:value={s.model} list="proposal-models" required disabled={running || s.busy || loadingModels} placeholder="Choose or enter a model" /><datalist id="proposal-models">{#each models as model}<option value={model}></option>{/each}</datalist></label>
    </div>
    {#if modelError}<Notice>{modelError} Enter the model supported by your connected CLI.</Notice>{/if}
    <label>What should change?<textarea bind:this={briefInput!} bind:value={s.brief} rows="3" required maxlength="16000" disabled={running || s.busy} placeholder="Describe the workflow or rules you want, and what to improve."></textarea></label>
    <p class="destination"><strong>Destination</strong> {destination}</p>
    <p class="muted">Generate uses your selected agent’s quota through its local CLI. Context includes instructions and skill definitions in this scope{scope === "global" ? "; no repository context" : ", plus the project README, manifests and global shared defaults"}. No files change during generation.</p>
    <div class="actions"><Button type="submit" variant="primary" disabled={running || s.busy || !available || !s.model || !s.brief.trim() || s.job?.status === "applied"}>{s.busy && !s.job ? "Starting…" : s.job ? "Generate again" : "Generate proposal"}</Button>{#if running}<Button onclick={() => act(async () => { await cancelProposal(s.job!.id); s.job = { ...s.job!, status: "cancelled" }; })} disabled={s.busy}>Cancel generation</Button>{/if}</div>
  </form>
  {#if s.error}<Notice>{s.error} Existing files and your edited draft are preserved.</Notice>{#if !running && s.operation !== "new"}<p>After an external edit, keep your proposal text and explicitly load the current revision before generating again.</p><Button onclick={refreshBase} disabled={s.busy}>Use current file as new base</Button>{/if}{/if}
  {#if baseNotice}<p role="status">{baseNotice}</p>{/if}
  {#if s.job}
    <p role="status" class="status">{agentName(s.job.agent)} · {s.job.model} · {running ? "Generating… You can keep editing below." : s.job.status === "ready" ? "Ready for editing and review" : s.job.status === "cancelled" ? "Generation cancelled. Your draft is preserved." : s.job.status === "applied" ? "Applied with revision checks and backup protection." : "Generation failed. Your draft is preserved."}</p>
    <details><summary>Affected files, agents and generation context</summary><strong>Writes and sharing</strong><ul>{#each s.job.affected ?? [] as path}<li>{path}</li>{/each}</ul><p>Agents: {(s.job.agents ?? []).map(agentName).join(", ") || "None linked yet"}</p><strong>Context files</strong><ul>{#each s.job.context ?? [] as path}<li>{path}</li>{/each}</ul></details>
    {#if s.job.notes?.length}<div class="notes"><strong>Consolidation and compatibility review</strong><ul>{#each s.job.notes as note}<li>{note}</li>{/each}</ul></div>{/if}
    {#if s.candidate !== null}<div class="notes"><p>A generated version is ready. You edited the draft during generation; your edits are still below.</p><details><summary>Read generated version</summary><ReadableText text={s.candidate} /></details><Button onclick={() => { s.text = s.candidate!; s.candidate = null; s.review = null; }}>Use generated version instead</Button></div>{/if}
    <div class="actions"><h3>Editable draft</h3><Button aria-pressed={read} onclick={() => read = !read}>{read ? "Edit text" : "Read proposed text"}</Button></div>
    {#if read}<ReadableText text={s.text} />{:else}<textarea aria-label="Proposal draft" class="draft" value={s.text} oninput={e => { s.text = e.currentTarget.value; s.review = null; }} spellcheck="false" disabled={s.busy || s.job.status === "applied"}></textarea>{/if}
    <div class="actions"><Button onclick={review} disabled={running || s.busy || !s.text.trim() || s.job.status === "applied"}>Review diff</Button><span class="muted">Ctrl / ⌘ S reviews this draft. Apply is a separate action.</span></div>
    {#if s.review}
      <section class="review" aria-label="Proposal diff"><h3 tabindex="-1" bind:this={reviewHeading!}>Review before applying</h3>
        {#each s.review.errors ?? [] as error}<Notice>{error}</Notice>{/each}
        <ul>{#each s.review.warnings ?? [] as warning}<li>{warning}</li>{/each}</ul>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (The scrollable diff must be keyboard accessible.) -->
        <pre class="diff" tabindex="0" aria-label="Changes from saved file">{#each s.review.diff.lines ?? [] as line}<span class:add={line.op === "+"} class:remove={line.op === "-"}>{line.op === "=" ? " " : line.op} {line.text}{"\n"}</span>{/each}</pre>
        <div class="actions"><span>{s.review.diff.removed} removed · {s.review.diff.added} added</span><Button variant="primary" onclick={apply} disabled={!exactReview || s.busy || s.review.diff.tooLong || s.review.diff.same || !!s.review.errors?.length}>Apply reviewed proposal</Button></div>
      </section>
    {/if}
  {/if}
  <footer><span>Drafts stay in this window when hidden or when changing views.</span><Button disabled={running || s.busy} onclick={() => discard = true}>Discard proposal</Button></footer>
  {#if discard}<div class="notes" role="alert"><p>Discard the request and unsaved proposal? The file editor’s draft is kept.</p><div class="actions"><Button onclick={() => act(async () => { if (s.job) await forgetProposal(s.job.id); proposalDrafts.delete(scope); onclose(); })}>Discard proposal permanently</Button><Button onclick={() => discard = false}>Keep proposal</Button></div></div>{/if}
</section>

<style>
  .proposal { min-width: 0; border: 1px solid var(--border); border-radius: var(--r-lg); padding: var(--sp-8); background: var(--surface-panel); display: flex; flex-direction: column; gap: var(--sp-6); overflow-wrap: anywhere; font-size: var(--fs-sm); line-height: 1.6; }
  header, footer, .actions { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--sp-4); }
  header { align-items: flex-start; }
  header > div { min-width: 0; }
  h2 { font-size: var(--fs-xl); margin: var(--sp-2) 0; }
  h3 { font-size: var(--fs-lg); margin: var(--sp-3) 0; }
  p { margin: var(--sp-3) 0; }
  form, label { display: flex; flex-direction: column; gap: var(--sp-3); min-width: 0; }
  form { gap: var(--sp-5); }
  .fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr)); gap: var(--sp-5); }
  input, textarea { width: 100%; min-width: 0; font: inherit; color: var(--text); background: var(--bg-input); border: 1px solid var(--border); border-radius: var(--r-md); padding: var(--sp-4); }
  input, .fields :global(.select-trigger) { min-height: 44px; }
  textarea { resize: vertical; line-height: 1.7; }
  .draft { min-height: 340px; font-family: var(--mono); }
  .eyebrow { font-size: var(--fs-xs); color: var(--accent); }
  .muted, header p, footer { color: var(--text-dim); }
  footer { border-top: 1px solid var(--border-soft); padding-top: var(--sp-5); }
  .destination, details li { font-family: var(--mono); font-size: var(--fs-xs); }
  details, .notes, .review { background: var(--bg-panel); border: 1px solid var(--border-soft); border-radius: var(--r-md); padding: var(--sp-5); }
  summary { cursor: pointer; }
  ul { padding-left: var(--sp-8); margin: var(--sp-4) 0; }
  li + li { margin-top: var(--sp-3); }
  .diff { overflow: auto; max-height: 440px; padding: var(--sp-5); background: var(--bg-input); font: var(--fs-sm)/1.7 var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; }
  .add { color: var(--ok); background: var(--ok-soft); }
  .remove { color: var(--error); background: var(--error-soft); }
  :focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  @container knowledge (max-width: 50em) { .proposal { padding: var(--sp-5); } .proposal :global(button) { min-height: 44px; } }
</style>
