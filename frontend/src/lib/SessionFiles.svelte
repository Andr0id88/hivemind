<script lang="ts">
  import ReadFailure from "./ui/ReadFailure.svelte";
  // The files a session wrote, by repository: what is left of each change,
  // and the other sessions that wrote the same file.
  import { agentName } from "./agents";
  import { fileWriters, sessionFileDiff, type ChangedRepo, type FileDiff, type Writer } from "./api/overview";
  import { errText } from "./api/rpc";
  import { asOf, plural, tail } from "./format";
  import { nav } from "./nav.svelte";
  import Diff from "./ui/Diff.svelte";
  import Dot from "./ui/Dot.svelte";
  import Placeholder from "./ui/Placeholder.svelte";
  import OpenFile from "./OpenFile.svelte";

  let { agent, id, now, repos }: { agent: string; id: string; now: number; repos: ChangedRepo[] } = $props();

  let open = $state("");
  let diff = $state<FileDiff | null>(null);
  let writers = $state<Writer[]>([]);
  let error = $state("");
  let retry = $state(0);

  // A scan can replace the whole list. Only reload the diff if this file changed.
  const revision = $derived.by(() => {
    if (!open) return null;
    for (const repo of repos) {
      const file = repo.files?.find(f => f.abs === open);
      if (file) return [file.last, file.writes, file.exists].join("/");
    }
    return null;
  });

  $effect(() => {
    const path = open;
    if (!path) return;
    if (revision === null) { open = ""; return; }
    void retry;
    const [a, i] = [agent, id];
    let stale = false;
    diff = null; writers = []; error = "";
    Promise.all([sessionFileDiff(a, i, path), fileWriters(path)]).then(
      ([d, w]) => {
        if (stale) return;
        diff = d;
        writers = (w ?? []).filter(x => !(x.agent === a && x.session === i));
      },
      e => { if (!stale) error = errText(e); },
    );
    return () => { stale = true; };
  });
</script>

{#if !repos.length}
  <Placeholder>This session wrote no files that Hivemind saw (Write, Edit, apply_patch and the like).</Placeholder>
{:else}
  <p class="sub">Select a file to see its changes and who else edited it. Copilot may include unsuccessful writes.</p>
  {#each repos as r (r.root)}
    <section>
      <h4 title={r.root}>{r.root ? tail(r.root, 70) : "Outside any git repository"} <span class="n">{plural(r.files?.length ?? 0, "file")}</span></h4>
      <ul data-list aria-label="Files">
        {#each r.files ?? [] as f (f.abs)}
          <li class="file" class:on={open === f.abs}>
            <button data-item onclick={() => (open = open === f.abs ? "" : f.abs)} aria-expanded={open === f.abs}>
              <span class="p mono" class:gone={!f.exists} title={f.abs}>{f.path}</span>
              <span class="m">{(f.tools ?? []).join(", ")} · {plural(f.writes, "write")} · {asOf(f.last, now)}{f.exists ? "" : " · deleted since"}</span>
            </button>
            {#if f.exists}<OpenFile path={f.abs} dir={r.root} />{/if}
            {#if open === f.abs}
              <div class="detail">
                {#if error}
                  <ReadFailure what="file change" {error} retry={() => { retry++; }} />
                {:else if diff === null}
                  <Placeholder>Reading the change…</Placeholder>
                {:else if diff.kind === "none"}
                  <p class="sub">{diff.note || "Nothing to show."}</p>
                {:else}
                  <p class="sub">{diff.kind === "working" ? "Not committed yet: the change as it is in the working tree." : "Committed: the commits that touched it while the session ran."}</p>
                  <Diff patch={diff.text} max={480} />
                  {#if diff.truncated}<p class="sub">Longer than shown.</p>{/if}
                {/if}
                {#if writers.length}
                  <div class="lbl">Also written by</div>
                  <ul class="w">
                    {#each writers as w (w.agent + w.session)}
                      <li><button class="link" onclick={() => { nav.session = { agent: w.agent, id: w.session }; nav.sessionTab = "files"; }}>
                        <Dot agent={w.agent} /> {agentName(w.agent)} · {w.title || "(untitled)"}</button>
                        <span class="m">{plural(w.writes, "write")} · {asOf(w.last, now)}</span></li>
                    {/each}
                  </ul>
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    </section>
  {/each}
{/if}

<style>
  .sub { color: var(--text-faint); font-size: var(--fs-xs); margin: var(--sp-5) 0 var(--sp-3); }
  section { margin-top: var(--sp-6); }
  h4 { margin: 0 0 var(--sp-3); font-size: var(--fs-sm); color: var(--text-dim); font-weight: 600; overflow-wrap: anywhere; }
  .n { color: var(--text-faint); font-weight: 400; margin-left: var(--sp-3); }
  ul { list-style: none; margin: 0; padding: 0; }
  .file { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-4); padding-block: var(--sp-2); }
  li > .detail, li > :global(.file-error) { flex-basis: 100%; min-width: 0; }
  li button[data-item] { all: unset; box-sizing: border-box; flex: 0 1 auto; min-width: 0; max-width: 100%; cursor: pointer; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-5);
    align-items: baseline; padding: var(--sp-3) var(--sp-4); border-radius: var(--r-md); }
  li button[data-item]:hover { background: var(--bg-hover); }
  li button[data-item]:focus-visible { outline: 2px solid var(--accent); }
  li.on > button[data-item] { background: var(--bg-active); }
  .p { color: var(--text); overflow-wrap: anywhere; min-width: 0; }
  .p.gone { color: var(--text-faint); text-decoration: line-through; }
  .m { color: var(--text-faint); font-size: var(--fs-xs); }
  .detail { padding: var(--sp-4) var(--sp-4) var(--sp-5); }
  .detail :global(.read-failure) { max-width: 72ch; }
  .detail > .sub { margin-top: 0; }
  .lbl { color: var(--text-faint); font-size: var(--fs-xs); margin-top: var(--sp-5); }
  .w { display: flex; flex-direction: column; gap: var(--sp-2); margin-top: var(--sp-2); }
  .w li { display: flex; gap: var(--sp-4); align-items: baseline; flex-wrap: wrap; }
  .link { all: unset; cursor: pointer; color: var(--accent); display: inline-flex; gap: var(--sp-2); align-items: center; }
  .link:focus-visible { outline: 2px solid var(--accent); }
</style>
