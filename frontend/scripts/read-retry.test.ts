import {test} from 'node:test';
import assert from 'node:assert/strict';
import {ReadRetries} from '../src/lib/read-retry.ts';

test('retry key covers visible failed reads, deduplicates pending attempts, and unregisters cleanly',async()=>{
 let action:(()=>Promise<void>)|undefined;
 const retries=new ReadRetries(run=>{action=run;return()=>{action=undefined;}});
 let release!:()=>void,callsA=0,callsB=0;
 const waiting=new Promise<void>(r=>release=r);
 const offA=retries.add(async()=>{callsA++;await waiting;});
 const offB=retries.add(async()=>{callsB++;throw Error('still offline');});
 const first=action!(),second=action!();assert.equal(first,second);
 await Promise.resolve();assert.equal(callsA,1);assert.equal(callsB,1);
 release();await first;offA();await action!();assert.equal(callsA,1);assert.equal(callsB,2);
 offB();assert.equal(action,undefined);
});
