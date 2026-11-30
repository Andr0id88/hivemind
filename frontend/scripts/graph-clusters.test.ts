import { test } from 'node:test';
import assert from 'node:assert/strict';
import { clusters, placeLabel } from '../src/lib/graph/clusters.ts';
import { graphKey, Sim, Walk, fit, zoomAt, type Graph } from '../src/lib/graph/model.ts';
const vault = (count: number): Graph => ({nodes:Array.from({length:count},(_,f)=>Array.from({length:f%19+2},(_,i)=>({path:`folder${f}/${i}`,folder:`folder${f}`,name:`note${i}`,title:`Note ${i}`,type:'project',index:i===0,problems:[]}))).flat(),edges:[],broken:[]});
test('folder islands reserve the centre and never overlap, including multiple rings',()=>{
 for(const count of [0,1,2,5,25,60]){
  const g=vault(count),cs=clusters(g);assert.equal(cs.length,count);
  for(let i=0;i<cs.length;i++){
   const c=cs[i];assert.ok(Math.hypot(c.x,c.y)-c.radius>=200);
   assert.ok(g.nodes[c.hub].index);
   for(let j=i+1;j<cs.length;j++)assert.ok(Math.hypot(c.x-cs[j].x,c.y-cs[j].y)>c.radius+cs[j].radius);
  }
  assert.deepEqual(cs.flatMap(c=>c.nodes).sort((a,b)=>a-b),g.nodes.map((_,i)=>i));
 }
});
test('a folder without an index never invents a note or a graph link',()=>{
 const g=vault(1);g.nodes.forEach(n=>n.index=false);assert.equal(clusters(g)[0].hub,-1);
 const s=new Sim(g);for(let j=0;j<900&&!s.settled();j++)s.step();assert.equal(g.edges.length,0);assert.equal(s.pos.length,g.nodes.length*2);
});
test('scoped link walking cannot follow hidden nodes or disabled index edges',()=>{
 const g=vault(2);g.edges=[{from:g.nodes[0].path,to:g.nodes[1].path,kind:'index'},{from:g.nodes[0].path,to:g.nodes[2].path,kind:'link'}];
 const w=new Walk(g);w.select(0);w.scope(new Set([0,1]),true);assert.equal(w.list().length,1);assert.equal(w.follow(),true);assert.equal(w.selected,1);
 assert.equal(w.back(),true);w.scope(new Set([0,1]),false);assert.equal(w.list().length,0);assert.equal(w.follow(),false);
 w.scope(new Set([0,1,2]),false);assert.equal(w.follow(),true);assert.equal(w.selected,2);
});
test('small viewports and repeated zooms retain a positive, bounded camera',()=>{
 const cam=fit({x0:0,y0:0,x1:0,y1:0},40,40,80);assert.ok(cam.k>0);
 assert.ok(zoomAt(cam,1e9,20,20).k<=12);assert.ok(zoomAt(cam,1e-9,20,20).k>=.025);
});
test('title-only edits invalidate graph labels on refresh',()=>{
 const g=vault(1),before=graphKey(g);g.nodes[0].title='Renamed index';assert.notEqual(graphKey(g),before);
});

test('a large indexed folder keeps its spread instead of collapsing into a hub',()=>{
 const g=vault(1);g.nodes=Array.from({length:128},(_,i)=>({...g.nodes[0],path:`vault/${i}`,name:`n${i}`,index:i===0}));
 g.edges=g.nodes.slice(1).map(n=>({from:g.nodes[0].path,to:n.path,kind:'index'}));
 const s=new Sim(g),c=s.clusters[0];for(let i=0;i<1000&&!s.settled();i++)s.step();
 const distances=c.nodes.slice(1).map(i=>Math.hypot(s.pos[i*2]-c.x,s.pos[i*2+1]-c.y));
 assert.ok(Math.max(...distances)>c.radius*.8);
 assert.ok(distances.reduce((a,b)=>a+b,0)/distances.length>c.radius*.5);
 assert.ok(Math.hypot(s.pos[0]-c.x,s.pos[1]-c.y)<10);
});

test('a folder label blocked by the core moves below its island instead of vanishing',()=>{
 const core={x:-90,y:-65,w:180,h:170};
 // Island straight below the hub: its usual label spot sits inside the core box.
 const above={x:-40,y:90,w:80,h:19},below={x:-40,y:400,w:80,h:19};
 assert.deepEqual(placeLabel([core],[above,below]),below);
 assert.deepEqual(placeLabel([],[above,below]),above);
 assert.equal(placeLabel([core,below],[above,below]),null);
});
