<script lang="ts">
  import Rebuild from "../../src/lib/Rebuild.svelte";
  import Dictation from "../../src/lib/Dictation.svelte";
  import { nav } from "../../src/lib/nav.svelte";
  import { dictation } from "../../src/lib/dictation.svelte";
  import { drafts } from "../../src/lib/api/knowledge";
  import { proposalDrafts, ProposalDraft } from "../../src/lib/proposal-state.svelte";
  dictation.text = "Retained fixture transcript";
  dictation.target = {kind:"terminal",pane:"%fixture",tab:"fixture",label:"Fixture terminal"};
  Object.assign(window,{rebuildVoiceFixture:{nav,dictation,drafts,proposalDrafts,ProposalDraft}});
</script>
<button onclick={() => (nav.rebuild = true)}>Rebuild &amp; reload</button>
<Rebuild />
<Dictation />
