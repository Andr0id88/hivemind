// Synthetic busy-workspace comparison, run in the real GTK/WebKit engine.
window.startMotionBenchmark=async(mode)=>{
 await window.motionFixture.motion(mode==='off'?'off':'calm');
 document.documentElement.dataset.motion=mode==='reduce'?'reduce':'full';
 window.motionFixture.busy(true);
 const frames=[],input=[],start=performance.now();let last=start,finished=false,raf;
 const frame=t=>{frames.push(t-last);last=t;if(!finished)raf=requestAnimationFrame(frame);};raf=requestAnimationFrame(frame);
 const channel=new MessageChannel();let sent=0;channel.port1.onmessage=()=>input.push(performance.now()-sent);
 const inputTimer=setInterval(()=>{sent=performance.now();channel.port2.postMessage(1);},60);
 const actionTimer=setInterval(()=>{window.motionFixture.run();document.querySelector('summary')?.click();},2500);
 const summary=a=>{a.sort((a,b)=>a-b);return{count:a.length,p50:a[Math.floor(a.length*.5)]||0,p95:a[Math.floor(a.length*.95)]||0,max:a.at(-1)||0};};
 await new Promise(r=>setTimeout(r,8000));finished=true;cancelAnimationFrame(raf);clearInterval(inputTimer);clearInterval(actionTimer);channel.port1.close();channel.port2.close();window.motionFixture.busy(false);window.motionFixture.reset();await new Promise(r=>setTimeout(r,50));
 window.motionResult={mode,elapsed:performance.now()-start,frames:summary(frames),input:summary(input),longFrames:frames.filter(x=>x>50).length,remainingAnimations:document.getAnimations().filter(a=>a.id.startsWith('hivemind-feedback-')).length};
};
