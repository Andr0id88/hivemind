import {test} from 'node:test';
import assert from 'node:assert/strict';
import {agentReset} from '../src/lib/agent-reset.ts';
import type {Window} from '../src/lib/api/overview.ts';
const now=Date.parse('2026-11-04T12:00:00Z');
const window=(changes:Partial<Window>={}):Window=>({name:'5h',label:'5h',state:'live',usedPct:75,observedAt:'2026-11-04T12:00:00Z',resetsAt:'2026-11-04T14:10:00Z',pace:0,unlimited:false,used:0,limit:0,forecast:{enough:false,perHour:0},...changes});
test('a supplied reset has both a countdown and a full local date/time, including weekly windows',()=>{
 for(const iso of ['2026-11-04T14:10:00Z','2026-11-11T14:10:00Z']){
  const result=agentReset(window({resetsAt:iso}),now);
  assert.equal(result.iso,iso);assert.match(result.text,/^Resets in/);
  assert.match(result.at,/\d{2}:\d{2}/,'weekly resets retain the actual clock time');
 }
 assert.equal(agentReset(window(),now).text,'Resets in 2h 10m');
});
test('stale and unknown usage keep their reported future reset without claiming fresh quota',()=>{
 for(const state of ['stale','unknown','reset'] as const)assert.equal(agentReset(window({state}),now).text,'Reported reset in 2h 10m');
 assert.equal(agentReset(window(),now,true).text,'Reported reset in 2h 10m');
});
test('passed, missing and invalid resets never roll forward or invent a countdown',()=>{
 for(const iso of [undefined,'not-a-date'])assert.deepEqual(agentReset(window({resetsAt:iso}),now),{text:'Reset time unavailable',at:'',iso:''});
 const past=agentReset(window({resetsAt:'2026-11-04T11:00:00Z'}),now);
 assert.equal(past.text,'Reported reset passed');assert.equal(past.iso,'2026-11-04T11:00:00Z');
 assert.equal(agentReset(window({resetsAt:'2026-11-04T12:00:20Z'}),now).text,'Resets in <1m');
});
test('unlimited providers identify a count reset rather than a usage cap',()=>{
 assert.equal(agentReset(window({unlimited:true}),now).text,'Counts reset in 2h 10m');
 assert.equal(agentReset(window({unlimited:true,state:'stale'}),now).text,'Reported count reset in 2h 10m');
 assert.equal(agentReset(window({unlimited:true,resetsAt:'2026-11-01T00:00:00Z'}),now).text,'Reported count reset passed');
});
