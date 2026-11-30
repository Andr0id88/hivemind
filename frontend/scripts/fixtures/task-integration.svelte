<script lang="ts">
 import {untrack} from 'svelte';
 import TaskDetail from '../../src/lib/TaskDetail.svelte';
 import type {Task} from '../../src/lib/api/tasks';
 let {initialTask}:{initialTask:Task}=$props();
 let task=$state(untrack(()=>initialTask));
</script>
<main tabindex="-1"><button onclick={()=>task={...task,id:'second',title:'Second fixture task'}}>Open another fixture task</button><TaskDetail {task} now={Date.now()} onchanged={()=>{}} onnote={()=>{}}/></main>
