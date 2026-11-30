import {test} from 'node:test';
import assert from 'node:assert/strict';
import {terminalLines, terminalExcerpt, terminalOutputEnd, snapshotQueue} from '../src/lib/terminal-thumbnail.ts';

test('terminal thumbnail treats output as text and only recognizes bounded SGR colors',()=>{
 const lines=terminalLines('\x1b[32mready\x1b[0m <script>alert(1)</script>\n\x1b]52;c;c2VjcmV0\x07safe\x1b]8;;https://secret\x1b\\link\x1b]8;;\x1b\\\x1b[2J');
 assert.equal(lines.flat().map(s=>s.text).join(''),'ready <script>alert(1)</script>safelink');
 assert.equal(lines[0][0].color,'var(--ansi-2)');
 assert.equal(lines[0][1].color,'');
 assert.equal(terminalLines('\x1b[38;2;255;100;0mred')[0][0].color,'rgb(255 100 0)');
});
test('thumbnail parser bounds work and preserves the visible pane rows',()=>{
 const lines=terminalLines(Array.from({length:100},(_,i)=>`line ${i}`).join('\n'));
 assert.equal(lines.length,100);assert.equal(lines[0][0].text,'line 0');assert.equal(lines.at(-1)?.[0].text,'line 99');
 assert.equal(terminalLines(Array.from({length:900},()=> 'row').join('\n')).length,500);
 assert.ok(terminalLines('x'.repeat(200000)).flat().reduce((n,s)=>n+s.text.length,0)<=2000);
});
test('snapshot scheduler caps concurrency and skips hidden queued work',async()=>{
 const queue=snapshotQueue(2);let active=0,max=0;const finish:Array<()=>void>=[];
 const work=()=>new Promise<number>(resolve=>{active++;max=Math.max(max,active);finish.push(()=>{active--;resolve(1);});});
 const a=queue(work,()=>true),b=queue(work,()=>true);let visible=true;const c=queue(work,()=>visible);visible=false;
 assert.equal(active,2);finish.shift()!();finish.shift()!();assert.equal(await a,1);assert.equal(await b,1);assert.equal(await c,undefined);assert.equal(max,2);assert.equal(active,0);
});

test('readable excerpt trims blank pane margins without dropping content or internal gaps',()=>{
 const pane=terminalLines('first\n\n  indented\n\x1b[32mready\x1b[0m\n   \n\n');
 const before=JSON.stringify(pane),excerpt=terminalExcerpt(pane);
 assert.equal(excerpt.length,4);
 assert.equal(excerpt[2][0].text,'  indented');
 assert.equal(excerpt[3][0].text,'ready');
 assert.equal(excerpt[3][0].color,'var(--ansi-2)');
 assert.equal(JSON.stringify(pane),before,'whole-pane rows are not mutated');
 assert.equal(terminalExcerpt(terminalLines('\n  \n')).length,1);
});

test('Claude preview follows output above the composer and a tall custom statusline',()=>{
 const output=Array.from({length:60},(_,i)=>`conversation output ${i}`);
 const source=[...output,'','─'.repeat(80),'❯ ','─'.repeat(80),...Array.from({length:18},(_,i)=>`custom status ${i}`)].join('\n');
 const lines=terminalLines(source);
 assert.equal(terminalOutputEnd(lines,'claude'),60);
 assert.equal(terminalOutputEnd(lines,'codex'),lines.length,'other providers keep their normal viewport');
 assert.equal(lines.at(-1)?.[0].text,'custom status 17','statusline remains available to scroll and Whole pane');
 assert.equal(terminalOutputEnd(terminalLines('output\n❯ quoted prompt\nstill output'),'claude'),3,'a historical prompt alone is not a footer');
 assert.equal(terminalOutputEnd(terminalLines('─'.repeat(40)+'\n❯ first prompt\n'+'─'.repeat(40)+'\nstatus'),'claude'),4,'no output yet keeps the prompt visible');
});
