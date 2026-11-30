<script lang="ts">
 import Dialog from '../../src/lib/ui/Dialog.svelte';
 import PreviewDoc from '../../src/lib/PreviewDoc.svelte';
 import type {ItemView} from '../../src/lib/preview-view';
 let closed=$state(0);
 let reader:PreviewDoc|undefined=$state(),serial=$state(0),embedded=$state(false);
 let view:ItemView=$state({scrollTop:400,readingScale:1.2});
 const html='<h1 id="title">Preview reader</h1><p>Literal [x].* &lt;img src=x onerror=attack()&gt; &amp; mixed Unicode İ Σσ.</p><p>Find <strong>across emphasis</strong> safely.</p><p><a href="#last">Jump to final section</a> <a href="javascript:attack()">Blocked destination</a></p>'+Array.from({length:35},(_,i)=>`<h2 id="section-${i}">Section ${i+1}</h2><p>Review evidence for section ${i+1}. Keep the reading position and inspect the result.</p><pre>code line ${i+1}\nnever execute this content</pre>`).join('')+'<h2 id="last">Final section</h2><p>End of the document.</p>';
</script>
<Dialog title="Document review" onclose={()=>closed++} onkey={e=>reader?.key(e)??false} wide centered height="92dvh"><main>{#key serial}<PreviewDoc bind:this={reader} {html} enhanced={!embedded} initialView={view} onviewchange={v=>view=v}/>{/key}</main>
<footer><button onclick={()=>serial++}>Reopen reader</button><button onclick={()=>{embedded=!embedded;serial++;}}>Toggle embedded reader</button><output aria-label="Saved reader position">{JSON.stringify(view)}</output><span data-dialog-close-count>{closed}</span></footer></Dialog>
<style>main{flex:1;min-height:0;display:flex;flex-direction:column;padding:var(--sp-6);min-width:0}footer{min-height:60px;flex-shrink:0;display:flex;gap:var(--sp-3);overflow:auto;align-items:center;font-size:var(--fs-xs)}footer output{max-width:35%;overflow-wrap:anywhere}</style>
