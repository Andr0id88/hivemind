<script lang="ts">
  import { restartBlockers } from "./restart-blockers.svelte";
  import Button from "./ui/Button.svelte";
  let { onvoice, onknowledge, onapprovals, onprompt, heading = "Before restarting" }: {
    onvoice: () => void; onknowledge: () => void; onapprovals: () => void; onprompt: () => void; heading?: string;
  } = $props();
  const blockers = $derived(restartBlockers());
</script>

{#if blockers.prompt || blockers.approvals || blockers.knowledge || blockers.proposals || blockers.transcript || blockers.voiceOpen}
  <section aria-label={heading}>
    <h4>{heading}</h4>
    <p>Your work is kept. Restarting waits until you resolve these items.</p>
    {#if blockers.prompt}<div class="item"><p>A prompt editor is open. Finish or cancel wording generation, then save or close the prompt draft before restarting.</p><Button onclick={onprompt}>Review prompt draft</Button></div>{/if}
    {#if blockers.approvals}<div class="item"><p>Apply or discard {blockers.approvals} retained approval draft{blockers.approvals===1?"":"s"}.</p><Button onclick={onapprovals}>Review approval drafts</Button></div>{/if}
    {#if blockers.transcript}
      <div class="item"><p>A voice transcript is still retained. Insert it or explicitly discard it in Voice typing. Copying or closing keeps it.</p><Button data-rebuild-review="voice" onclick={onvoice}>Review voice transcript</Button></div>
    {:else if blockers.voiceOpen}
      <div class="item"><p>Voice typing is open. Finish or close it before restarting so recording or transcription is not interrupted.</p><Button data-rebuild-review="voice" onclick={onvoice}>Review voice typing</Button></div>
    {/if}
    {#if blockers.knowledge || blockers.proposals}
      <div class="item"><p>{#if blockers.knowledge}Save or discard {blockers.knowledge} Library draft{blockers.knowledge === 1 ? "" : "s"}. {/if}{#if blockers.proposals}Apply or discard your Library proposals.{/if}</p><Button onclick={onknowledge}>Review Library drafts</Button></div>
    {/if}
  </section>
{/if}

<style>
  section { display:grid;gap:var(--sp-5);border:1px solid var(--border);border-inline-start:3px solid var(--warn);border-radius:var(--r-md);background:var(--surface-panel);padding:var(--sp-7);min-width:0; }
  h4 { margin:0;font-size:var(--fs-md);font-weight:550;color:var(--text); }
  p { margin:0;color:var(--text-dim);font-size:var(--fs-sm);line-height:1.6;overflow-wrap:anywhere; }
  .item { display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-5); }
  .item p { flex:1 1 calc(230px * var(--ui-scale));min-width:0; }
  .item :global(.btn) { max-width:100%; }
</style>
