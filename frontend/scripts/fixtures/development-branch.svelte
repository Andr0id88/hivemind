<script lang="ts">
 import DevelopmentSettings from '../../src/lib/DevelopmentSettings.svelte';
 import Rebuild from '../../src/lib/Rebuild.svelte';
 import {nav} from '../../src/lib/nav.svelte';
 import {dictation} from '../../src/lib/dictation.svelte';
 dictation.text='Retained fixture transcript';
 nav.view='settings';
</script>
<main tabindex="-1" style="max-width:800px;margin:auto;padding:20px"><h1>Development</h1><button onclick={()=>nav.rebuild=true}>Rebuild current checkout</button><DevelopmentSettings/></main>
<Rebuild/>
