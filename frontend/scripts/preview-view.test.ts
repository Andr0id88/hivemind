import { test } from 'node:test';
import assert from 'node:assert/strict';
import { camera, cameraAtScroll, fittedCamera, incrementalZoom, metrics, scrollFor } from '../src/lib/preview-view.ts';

test('Fit contains both image dimensions, while actual size uses CSS pixels',()=>{
 const image={width:1920,height:1080},viewport={width:800,height:600};
 const fit=metrics(image,viewport,fittedCamera());
 assert.equal(fit.width,800);assert.equal(fit.height,450);
 const actual=metrics(image,viewport,{zoom:1,x:.5,y:.5});
 assert.equal(actual.width,1920);assert.equal(actual.height,1080);
});
test('an enlarged image center survives persistence and window resizing',()=>{
 const image={width:1600,height:1000},first={width:800,height:500},larger={width:1200,height:700};
 const view={zoom:2,x:.6,y:.4};
 const scroll=scrollFor(view,image,first);
 assert.deepEqual(cameraAtScroll(view,image,first,scroll.x,scroll.y),view);
 const resized=scrollFor(view,image,larger);
 assert.deepEqual(cameraAtScroll(view,image,larger,resized.x,resized.y),view);
});
test('linked cameras use image-relative centers with different image sizes',()=>{
 const view={zoom:2,x:.75,y:.6},viewport={width:400,height:300};
 for(const image of [{width:1000,height:800},{width:2000,height:1600}]){
  const scroll=scrollFor(view,image,viewport);
  assert.deepEqual(cameraAtScroll(view,image,viewport,scroll.x,scroll.y),view);
 }
});
test('invalid camera bounds cannot create negative or unbounded layouts',()=>{
 assert.deepEqual(camera({zoom:Infinity,x:-9,y:99}),{zoom:.05,x:0,y:1});
 assert.equal(camera({zoom:100,x:.5,y:.5}).zoom,32);
 assert.deepEqual(scrollFor({zoom:1,x:0,y:0},{width:20,height:20},{width:500,height:400}),{x:0,y:0});
});

test('zoom direction remains correct when Fit lies outside stored zoom bounds',()=>{
 assert.equal(incrementalZoom(.04,-1),null,'minus must not magnify a fitted large image');
 assert.equal(incrementalZoom(50,1),null,'plus must not shrink a fitted tiny image');
 assert.equal(incrementalZoom(.04,1),.05);
 assert.equal(incrementalZoom(50,-1),32);
 assert.equal(incrementalZoom(1,-1),.8);
});
