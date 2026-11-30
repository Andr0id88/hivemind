import {test} from 'node:test';
import assert from 'node:assert/strict';
import {neuralFrame,neuralLeafLayout} from '../src/lib/sidebar-neural.ts';

test('one signal connects the upper leaf, rim and mirrored lower leaf in order',()=>{
  let phase='',previousUpper=Infinity,previousLower=-Infinity,previousRim=-Infinity;
  const seen:string[]=[];
  for(let time=0;time<20000;time+=100){
    const upper=neuralFrame(time,false),lower=neuralFrame(time,true);
    const active=[upper.travel!==null?'upper':'',upper.rim!==null?'rim':'',lower.travel!==null?'lower':''].filter(Boolean);
    assert.ok(active.length<=1,'only one traveling signal, keeping navigation calm');
    const next=active[0]??'rest';if(next!==phase){seen.push(next);phase=next;}
    if(upper.travel!==null){assert.ok(upper.travel<=previousUpper);previousUpper=upper.travel;}
    if(lower.travel!==null){assert.ok(lower.travel>=previousLower);previousLower=lower.travel;}
    if(upper.rim!==null){assert.ok(upper.rim>=previousRim);previousRim=upper.rim;assert.equal(upper.rim,lower.rim);}
    assert.equal(upper.path,lower.path,'both leaves follow the same branch each cycle');
  }
  assert.deepEqual(seen,['upper','rim','lower','rest']);
});

import {neuralWirePulse} from '../src/lib/sidebar-neural.ts';
test('navigation light reaches the chosen row promptly and rapid changes can continue from its visible position',()=>{
 const first=neuralWirePulse(40,300,120);
 assert.ok(first.y>40&&first.y<300);
 const retarget=neuralWirePulse(first.y,80,0);
 assert.equal(retarget.y,first.y,'a new target starts from the visible light, without jumping');
 assert.deepEqual(neuralWirePulse(first.y,80,380),{y:80,alpha:0,done:true});
 assert.equal(neuralWirePulse(300,40,10000).y,40,'completed pulses stay at their destination');
});

test('wire endpoints share the exact leaf stem geometry across sidebar sizes',()=>{
 for(const scale of [.8,1,1.6])for(const width of [160,180,230,320])for(const height of [64*scale,180,600]){
  const upper=neuralLeafLayout(width,height,scale),lower=neuralLeafLayout(width,height,scale,true);
  assert.equal(upper.stemX,upper.x+(32-upper.crop.x)*upper.k);
  assert.equal(upper.stemX,lower.stemX);
  assert.ok(Math.abs(upper.stemY+lower.stemY-height)<1e-9);
  assert.ok(Math.abs(upper.stemY-(upper.y+1420*upper.k))<1e-9);
 }
});
