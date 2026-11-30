<script lang="ts">
 import IssueBoard from '../../src/lib/IssueBoard.svelte';
 import TaskWorkflow from '../../src/lib/TaskWorkflow.svelte';
 import type {Task} from '../../src/lib/api/tasks';
 import {listTasks} from '../../src/lib/api/tasks';
 import type {IssueProject,Issue} from '../../src/lib/api/issues';
 const project:IssueProject={dir:'/fixture/repo',name:'fixture/repo',branch:'main',issues:[],limited:false};
 const rows=[7,8].map(n=>({project,issue:{number:n,revision:'revision-'+n,title:'Issue '+n,body:'Fixture issue body',url:'https://github.com/fixture/repo/issues/'+n,state:'open',labels:[],assignees:[],updatedAt:'2026-11-04'} as Issue}));
 let terminalRequests=$state(0),task=$state<Task>({id:'task-7',title:'Issue 7',prompt:'Original reviewed prompt',agent:'codex',model:'fixture-model',codexPermission:'ask',permissionRevision:'policy-1',repo:'/fixture/repo',worktree:'/fixture/worktree',base:'main',branch:'task/7',baseCommit:'original-base',created:'2026-11-04',state:'open',live:'stopped',why:'',activity:'',issueUrl:'https://github.com/fixture/repo/issues/7',workflow:[]});
 async function refresh(){const fresh=await listTasks();if(fresh?.length)task=fresh[0];}
</script>
<main><IssueBoard tasks={[]} now={Date.now()} onchanged={()=>{}} ontask={()=>{}}/><TaskWorkflow {task} onchanged={refresh} onterminal={()=>terminalRequests++}/><output aria-label="Terminal requests">{terminalRequests}</output></main>
