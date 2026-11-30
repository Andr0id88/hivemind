import {mount} from 'svelte';
import Fixture from './sidebar-concepts.svelte';
import '../../src/styles/tokens.css';
import '../../src/app.css';
mount(Fixture,{target:document.getElementById('app')!});
