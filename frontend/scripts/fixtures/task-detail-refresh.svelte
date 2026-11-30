<script lang="ts">
 import TaskDetail from '../../src/lib/TaskDetail.svelte';import type{Task}from'../../src/lib/api/tasks';
 let revision=$state(0),task=$state<Task>({id:'fixture-task',agent:'codex',model:'fixture-model',prompt:'Implement fixture issue',title:'Fixture task',repo:'/fixture/repo',worktree:'/fixture/worktree',branch:'hive/fixture',base:'main',baseCommit:'base',state:'open',created:'2026-11-04',live:'stopped',activity:'',why:'',issueUrl:'https://github.com/fixture/repo/issues/7'});
 // Parent refresh after checkpoint restore/checks has this same shape: same
 // identity, new status object. No agent or file changes occur in this fixture.
 function refresh(){task={...task,activity:'Refresh '+(++revision)};}
</script>
<main><button onclick={refresh}>Fixture same task refresh</button><TaskDetail {task} now={Date.now()} onchanged={refresh} onnote={()=>{}}/></main>
