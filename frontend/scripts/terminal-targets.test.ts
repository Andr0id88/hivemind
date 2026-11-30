import { test } from 'node:test';
import assert from 'node:assert/strict';
import { terminalTargets, currentTarget, orderedTargets } from '../src/lib/terminal-targets.ts';
import type { Tab, PaneInfo } from '../src/lib/terminals.svelte.ts';
const tab=(id:string,kind='codex',status:Tab['status']='running'):Tab=>({id,kind,status,title:id,dir:'/repo',error:''});
const pane=(id:string):PaneInfo=>({id,window:0,index:0,windowName:'workspace',active:true,windowActive:true,dir:'/repo',command:'codex',agent:'codex',session:''});

test('zero and one standalone terminal need no choice',()=>{
 assert.deepEqual(terminalTargets([],[]),[]);
 assert.deepEqual(terminalTargets([tab('one')],[]).map(t=>t.key),['tab/one']);
});
test('one workspace tab with several agents still needs a pane picker',()=>{
 assert.deepEqual(terminalTargets([tab('workspace','workspace')],[pane('%1'),pane('%2')]).map(t=>t.key),['pane/%1','pane/%2']);
 assert.equal(terminalTargets([tab('workspace','workspace')],[pane('%1')]).length,1);
});
test('mixed terminals preserve standalone and ended workspace output without duplicating the live workspace',()=>{
 const tabs=[tab('live','workspace'),tab('shell','shell'),tab('ended','workspace','ended')];
 assert.deepEqual(terminalTargets(tabs,[pane('%1')]).map(t=>t.key),['pane/%1','tab/shell','tab/ended']);
});
test('unavailable panes fall back to the tab, and stale panes cannot become destinations',()=>{
 assert.deepEqual(terminalTargets([tab('live','workspace')],[]).map(t=>t.key),['tab/live']);
 assert.deepEqual(terminalTargets([tab('ended','workspace','ended')],[pane('%1')]).map(t=>t.key),['tab/ended']);
 assert.deepEqual(terminalTargets([],[pane('%1')]),[]);
});

test('a background workspace pane is not current when a standalone terminal is active', () => {
 const tabs=[tab('workspace','workspace'),tab('shell','shell')];
 const targets=terminalTargets(tabs,[pane('%1')]);
 assert.equal(currentTarget(targets[0],'shell',tabs),false);
 assert.equal(currentTarget(targets[1],'shell',tabs),true);
 assert.equal(orderedTargets(targets,'shell',tabs,['pane/%1'])[0].key,'tab/shell');
});
test('current pane leads, then visited panes, then unvisited ones in stable order', () => {
 const tabs=[tab('workspace','workspace')];
 const panes=[{...pane('%1'),active:false},{...pane('%2'),active:false},pane('%3'),{...pane('%4'),active:false}];
 const targets=terminalTargets(tabs,panes);
 assert.deepEqual(orderedTargets(targets,'workspace',tabs,['gone','pane/%2','pane/%3']).map(t=>t.key),['pane/%3','pane/%2','pane/%1','pane/%4']);
 assert.deepEqual(targets.map(t=>t.key),['pane/%1','pane/%2','pane/%3','pane/%4']);
});
