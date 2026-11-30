// The glass artwork stays still. A cached luminance mask lets signals
// illuminate its existing filaments without adding lines over navigation.
type Point = readonly [number, number];
export interface NeuralOptions { src:string;companion:boolean;width:number;height:number;scale:number;animated:boolean;tint?:string }
const images=new Map<string,Promise<HTMLImageElement|null>>();
// Artwork coordinates are shared with the connecting wire. Its endpoints must
// follow the actual leaf stem at every width and UI scale, not a CSS estimate.
export function neuralLeafLayout(width:number,height:number,scale:number,companion=false){
 const crop={x:25,y:0,w:1047,h:1448,rim:32};
 const rim=4*scale,k=Math.max(0,Math.min((width-rim)/(crop.w-(crop.rim-crop.x)),height/crop.h));
 return{crop,k,x:rim-(crop.rim-crop.x)*k,y:companion?0:height-crop.h*k,stemX:rim,stemY:companion?28*k:height-28*k};
}
function load(src:string) {
  let promise=images.get(src);
  if(!promise) {
    promise=new Promise<HTMLImageElement|null>(resolve=>{const image=new Image();image.onload=()=>resolve(image);image.onerror=()=>resolve(null);image.src=src;});
    images.set(src,promise);
  }
  return promise;
}
// Both leaves use the same image. These paths follow its actual branch junctions.
const upper:Point[][]=[
  [[32,1420],[150,1130],[300,850],[418,725],[570,633],[740,565],[856,445],[920,300]],
  [[32,1420],[170,1195],[315,1050],[453,1023],[560,1020],[693,950]],
];
// Bright junctions in the source raster, in source coordinates.
const junctions:Point[]=[[386,464],[429,574],[418,725],[570,633],[740,565],[856,445],[510,393],[681,395],[799,368],[920,302],[558,1021],[340,1138],[623,728],[845,846],[294,857]];
function sampler(points:Point[]) {
  const lengths=points.slice(1).map((p,i)=>Math.hypot(p[0]-points[i][0],p[1]-points[i][1]));
  const total=lengths.reduce((a,b)=>a+b,0);
  return(fraction:number):Point=>{
    let remaining=total*Math.max(0,Math.min(1,fraction));
    for(let i=0;i<lengths.length;i++) {
      if(remaining<=lengths[i]) {const t=remaining/lengths[i];return[points[i][0]+(points[i+1][0]-points[i][0])*t,points[i][1]+(points[i+1][1]-points[i][1])*t];}
      remaining-=lengths[i];
    }
    return points.at(-1)!;
  };
}
export function neuralFrame(time:number,companion:boolean) {
  const cycle=20000,position=((time%cycle)+cycle)%cycle/cycle;
  // Upper filaments carry the signal into the rim; the mirrored lower leaf
  // carries it outward. All surfaces use the document clock, even on resume.
  const travel=companion?(position>=.52&&position<.92?(position-.52)/.4:null):(position<.4?1-position/.4:null);
  const rim=position>=.4&&position<.52?(position-.4)/.12:null;
  return{path:Math.floor(time/cycle)%2,travel,rim,direction:companion?1:-1,breath:.018+.012*Math.sin(time/2400)};
}
export function neuralScene(node:HTMLElement,initial:NeuralOptions) {
  let options=initial,alive=true,inView=false,image:HTMLImageElement|null=null;
  let frame=0,timer:ReturnType<typeof setTimeout>|undefined;
  const base=document.createElement('canvas'),light=document.createElement('canvas'),mask=document.createElement('canvas');
  base.className='neural-base';light.className='neural-light';node.append(base,light);
  const B=base.getContext('2d')!,L=light.getContext('2d')!;
  let paths:((fraction:number)=>Point)[]=[],dots:Point[]=[],dpr=1,colour='';
  const reduced=()=>document.documentElement.dataset.motion==='reduce';
  const moving=()=>alive&&!!image&&paths.length>0&&inView&&!document.hidden&&options.animated&&!reduced();
  function cancel(){if(frame)cancelAnimationFrame(frame);clearTimeout(timer);frame=0;timer=undefined;}
  function clear(){L.setTransform(1,0,0,1,0,0);L.clearRect(0,0,light.width,light.height);}
  function draw(now:number) {
    frame=0;if(!moving())return;clear();
    const state=neuralFrame(now,options.companion);
    L.globalCompositeOperation='source-over';L.globalAlpha=state.breath;L.drawImage(mask,0,0);
    if(state.travel!==null) {
      L.save();L.scale(dpr,dpr);L.globalAlpha=1;
      for(let tail=0;tail<5;tail++) {
        const t=state.travel-tail*.009*state.direction;if(t<0||t>1)continue;
        const[x,y]=paths[state.path](t),radius=(tail===0?11:7)*options.scale;
        const glow=L.createRadialGradient(x,y,0,x,y,radius);glow.addColorStop(0,colour);glow.addColorStop(1,'transparent');
        L.globalAlpha=(1-tail/5)*.6;L.fillStyle=glow;L.fillRect(x-radius,y-radius,radius*2,radius*2);
      }
      L.restore();
    }
    L.save();L.scale(dpr,dpr);
    for(let i=0;i<dots.length;i++){
      const phase=((now+(options.companion?5400:0)+i*1777)%13500)/13500;
      if(phase>.2)continue;
      const[x,y]=dots[i],radius=5*options.scale,power=Math.sin(phase/.2*Math.PI)**2;
      const halo=L.createRadialGradient(x,y,0,x,y,radius);halo.addColorStop(0,colour);halo.addColorStop(1,'transparent');
      L.globalAlpha=power*.65;L.fillStyle=halo;L.fillRect(x-radius,y-radius,radius*2,radius*2);
    }
    L.restore();L.globalCompositeOperation='destination-in';L.globalAlpha=1;L.drawImage(mask,0,0);
    L.globalCompositeOperation='source-over';L.globalAlpha=1;
    timer=setTimeout(()=>{timer=undefined;if(moving())frame=requestAnimationFrame(draw);},1000/12);
  }
  function wake(){cancel();clear();if(moving())frame=requestAnimationFrame(draw);}
  function prepare() {
    cancel();
    if(!image||options.width<=0||options.height<=0){paths=[];clear();return;}
    dpr=Math.min(devicePixelRatio||1,2);
    colour=getComputedStyle(node).getPropertyValue('--sidebar-icon-light').trim();
    const w=Math.max(1,Math.ceil(options.width*dpr)),h=Math.max(1,Math.ceil(options.height*dpr));
    for(const canvas of[base,light,mask]){canvas.width=w;canvas.height=h;}
    const {crop,k,x,y}=neuralLeafLayout(options.width,options.height,options.scale,options.companion);
    B.setTransform(dpr,0,0,options.companion?-dpr:dpr,0,options.companion?crop.h*k*dpr:0);B.drawImage(image,crop.x,crop.y,crop.w,crop.h,x,y,crop.w*k,crop.h*k);
    const pixels=B.getImageData(0,0,w,h),glow=mask.getContext('2d')!.createImageData(w,h);
    for(let i=0;i<pixels.data.length;i+=4) {
      const peak=Math.max(pixels.data[i],pixels.data[i+1],pixels.data[i+2]);
      for(let c=0;c<3;c++){glow.data[i+c]=pixels.data[i+c];pixels.data[i+c]*=.8;}
      glow.data[i+3]=pixels.data[i+3]*Math.max(0,Math.min(1,(peak-35)/170));
    }
    B.putImageData(pixels,0,0);mask.getContext('2d')!.putImageData(glow,0,0);
    const project=([px,py]:Point):Point=>[x+(px-crop.x)*k,options.companion?(crop.h-py+crop.y)*k:y+(py-crop.y)*k];
    paths=upper.map(path=>sampler(path.map(project)));dots=junctions.map(project);
    node.dataset.ready='true';wake();
  }
  const intersection=new IntersectionObserver(entries=>{inView=entries.some(e=>e.isIntersecting);wake();});intersection.observe(node);
  const mutation=new MutationObserver(()=>{colour=getComputedStyle(node).getPropertyValue('--sidebar-icon-light').trim();wake();});
  mutation.observe(document.documentElement,{attributes:true,attributeFilter:['data-motion','data-theme']});
  document.addEventListener('visibilitychange',wake);
  let request=0;
  function source(){cancel();clear();image=null;B.clearRect(0,0,base.width,base.height);const current=++request;node.dataset.ready='false';void load(options.src).then(loaded=>{if(!alive||current!==request)return;image=loaded;if(image)prepare();else node.dataset.ready='unavailable';});}
  source();
  return{
    update(next:NeuralOptions){const changed=next.src!==options.src,resized=next.width!==options.width||next.height!==options.height||next.scale!==options.scale||next.companion!==options.companion||next.tint!==options.tint;options=next;if(changed)source();else if(resized)prepare();else wake();},
    destroy(){alive=false;cancel();clear();intersection.disconnect();mutation.disconnect();document.removeEventListener('visibilitychange',wake);base.remove();light.remove();mask.width=mask.height=0;},
  };
}

interface WireOptions { scale:number;atmosphere:string;tint?:string }
interface WireGeometry { width:number;height:number;x:number;top:number;bottom:number;junction:number|null }
interface WirePulse { from:number;to:number;start:number;last:number }
const pulseDuration=380;

// The wire follows the same document clock as both leaves. The short navigation
// pulse is independent of that quiet background rhythm and never delays routing.
export function neuralWirePulse(from:number,to:number,elapsed:number) {
  const progress=Math.max(0,Math.min(1,elapsed/pulseDuration));
  return {y:from+(to-from)*(1-(1-progress)**3),alpha:1-progress**3,done:progress===1};
}

export function neuralWire(node:HTMLElement,initial:WireOptions) {
  let options=initial,alive=true,inView=false,geometry:WireGeometry|null=null;
  let frame=0,timer:ReturnType<typeof setTimeout>|undefined,pulse:WirePulse|null=null,junctionAt=-Infinity,lastAmbient:number|null=null;
  let selected:HTMLElement|null=null,dpr=1,colour='',border='';
  const base=document.createElement('canvas'),light=document.createElement('canvas');
  base.className='neural-wire-base';light.className='neural-wire-light';
  for(const canvas of[base,light]){canvas.setAttribute('aria-hidden','true');canvas.style.cssText='position:absolute;inset:0;pointer-events:none;z-index:2';node.append(canvas);}
  const B=base.getContext('2d')!,L=light.getContext('2d')!;
  const animations=new Set<Animation>();
  const reduced=()=>document.documentElement.dataset.motion==='reduce';
  const moving=()=>alive&&!!geometry&&inView&&!document.hidden&&options.atmosphere==='live'&&!reduced();
  function cancel(){if(frame)cancelAnimationFrame(frame);clearTimeout(timer);frame=0;timer=undefined;}
  function clear(){L.setTransform(1,0,0,1,0,0);L.clearRect(0,0,light.width,light.height);L.setTransform(dpr,0,0,dpr,0,0);}
  function stopPulse(){pulse=null;junctionAt=-Infinity;lastAmbient=null;for(const animation of animations)animation.cancel();animations.clear();}
  function line(ctx:CanvasRenderingContext2D,x:number,top:number,bottom:number,width:number,paint:string|CanvasGradient){ctx.beginPath();ctx.moveTo(x,top);ctx.lineTo(x,bottom);ctx.lineWidth=width;ctx.strokeStyle=paint;ctx.stroke();}
  function glow(x:number,y:number,radius:number,alpha:number){const paint=L.createRadialGradient(x,y,0,x,y,radius);paint.addColorStop(0,colour);paint.addColorStop(1,'transparent');L.globalAlpha=alpha;L.fillStyle=paint;L.fillRect(x-radius,y-radius,radius*2,radius*2);L.globalAlpha=1;}
  function spark(y:number,power:number){if(!geometry||power<=0)return;const{x}=geometry,scale=options.scale;glow(x,y,9*scale,power*.35);L.globalAlpha=power*.85;L.strokeStyle=colour;L.lineWidth=.7*scale;L.lineCap='round';for(const[dx,dy]of[[10,-4],[13,2],[5,-7]]){L.beginPath();L.moveTo(x+scale,y);L.lineTo(x+dx*.45*scale,y+dy*.3*scale);L.lineTo(x+dx*scale,y+dy*scale);L.stroke();}L.globalAlpha=1;glow(x+scale,y,2*scale,power);}
  function crossing(from:number,to:number,now:number){if(geometry?.junction!==null&&geometry?.junction!==undefined&&from!==to&&(from-geometry.junction)*(to-geometry.junction)<=0)junctionAt=now;}
  function signal(y:number,alpha:number,direction=1){if(!geometry)return;const{x}=geometry,scale=options.scale,tail=y-22*scale*direction,head=y+2*scale*direction;const paint=L.createLinearGradient(0,tail,0,head);paint.addColorStop(0,'transparent');paint.addColorStop(1,colour);L.globalAlpha=alpha*.8;line(L,x,tail,head,scale,paint);L.globalAlpha=1;glow(x,y,4*scale,alpha*.6);}
  function draw(now:number){
    frame=0;if(!moving()||!geometry)return;clear();
    const state=neuralFrame(now,false);
    L.save();L.beginPath();L.rect(0,geometry.top,geometry.width,geometry.bottom-geometry.top);L.clip();
    if(state.rim!==null){const y=geometry.top+(geometry.bottom-geometry.top)*state.rim;crossing(lastAmbient??geometry.top,y,now);signal(y,.9);lastAmbient=y;}else lastAmbient=null;
    if(pulse){const next=neuralWirePulse(pulse.from,pulse.to,now-pulse.start);crossing(pulse.last,next.y,now);pulse.last=next.y;signal(next.y,next.alpha,Math.sign(pulse.to-pulse.from)||1);if(next.done)pulse=null;}
    if(geometry.junction!==null)spark(geometry.junction,Math.max(0,1-(now-junctionAt)/260)**2);
    L.restore();timer=setTimeout(()=>{timer=undefined;if(moving())frame=requestAnimationFrame(draw);},1000/(pulse||now-junctionAt<260?30:12));
  }
  function wake(){cancel();clear();if(moving())frame=requestAnimationFrame(draw);else stopPulse();}
  function prepare(){
    cancel();const rect=node.getBoundingClientRect(),slots=[...node.querySelectorAll<HTMLElement>('.figure-slot')];
    const visible=slots.length===2&&slots.every(slot=>slot.querySelector('.figure-space[data-visible="true"] .neural-scene[data-ready="true"]'));
    dpr=Math.min(devicePixelRatio||1,2);const width=Math.max(1,Math.ceil(rect.width*dpr)),height=Math.max(1,Math.ceil(rect.height*dpr));
    if(options.atmosphere==='off'||!visible){geometry=null;for(const canvas of[base,light]){canvas.remove();canvas.width=canvas.height=1;}node.dataset.neuralWire='hidden';wake();return;}
    for(const canvas of[base,light]){if(!canvas.isConnected)node.append(canvas);canvas.width=width;canvas.height=height;canvas.style.width=`${rect.width}px`;canvas.style.height=`${rect.height}px`;}
    B.setTransform(dpr,0,0,dpr,0,0);L.setTransform(dpr,0,0,dpr,0,0);geometry=null;
    const top=slots[0].getBoundingClientRect(),bottom=slots[1].getBoundingClientRect(),divider=node.querySelector('.view-divider')?.getBoundingClientRect();
    const upper=neuralLeafLayout(top.width,top.height,options.scale),lower=neuralLeafLayout(bottom.width,bottom.height,options.scale,true);
    geometry={width:rect.width,height:rect.height,x:top.left-rect.left+upper.stemX,top:top.top-rect.top+upper.stemY,bottom:bottom.top-rect.top+lower.stemY,junction:divider?divider.top-rect.top:null};
    const css=getComputedStyle(node);colour=css.getPropertyValue('--sidebar-icon-light').trim();border=css.getPropertyValue('--sidebar-icon-border').trim();
    const{x,top:y1,bottom:y2,junction}=geometry,scale=options.scale;B.lineCap='round';
    // A rounded jacket, shaded across its width, with an inset conductor.
    // Each end narrows into the existing stem instead of stopping at the slot.
    const join=10*scale,radius=1.65*scale;
    const jacket=B.createLinearGradient(x-radius,0,x+radius,0);
    jacket.addColorStop(0,border);jacket.addColorStop(.25,colour);jacket.addColorStop(.45,border);jacket.addColorStop(1,border);
    B.beginPath();B.moveTo(x+.5*scale,y1-join);
    B.bezierCurveTo(x-radius,y1-join*.4,x-radius,y1,x-radius,y1+join);
    B.lineTo(x-radius,y2-join);B.bezierCurveTo(x-radius,y2,x-radius,y2+join*.4,x+.5*scale,y2+join);
    B.bezierCurveTo(x+radius,y2+join*.4,x+radius,y2,x+radius,y2-join);
    B.lineTo(x+radius,y1+join);B.bezierCurveTo(x+radius,y1,x+radius,y1-join*.4,x+.5*scale,y1-join);
    B.closePath();B.globalAlpha=.85;B.fillStyle=jacket;B.fill();
    const conductor=B.createLinearGradient(0,y1-join,0,y2+join);
    conductor.addColorStop(0,'transparent');conductor.addColorStop(.04,colour);conductor.addColorStop(.96,colour);conductor.addColorStop(1,'transparent');
    B.globalAlpha=.7;line(B,x+.25*scale,y1-join,y2+join,.65*scale,conductor);B.globalAlpha=1;
    if(junction!==null){B.globalAlpha=.7;B.fillStyle=colour;B.beginPath();B.arc(x,junction,1.1*scale,0,Math.PI*2);B.fill();B.globalAlpha=1;}
    node.dataset.wireTop=String(y1);node.dataset.wireBottom=String(y2);node.dataset.wireX=String(x);
    node.dataset.neuralWire='ready';wake();
  }
  function activate(target:HTMLElement){
    if(!geometry||!moving())return;
    const rect=node.getBoundingClientRect(),to=target.getBoundingClientRect(),from=selected?.getBoundingClientRect();
    const previous=pulse?neuralWirePulse(pulse.from,pulse.to,performance.now()-pulse.start).y:from?from.top+from.height/2-rect.top:geometry.top;
    pulse={from:previous,to:to.top+to.height/2-rect.top,start:performance.now(),last:previous};
    const icon=target.querySelector<HTMLElement>('.icon');
    if(icon){const animation=icon.animate([{filter:'drop-shadow(0 0 0 transparent)'},{filter:`drop-shadow(0 0 ${3*options.scale}px ${colour})`,offset:.35},{filter:'drop-shadow(0 0 0 transparent)'}],{duration:220});animations.add(animation);animation.onfinish=()=>animations.delete(animation);}
    wake();
  }
  function selection(){const next=node.querySelector<HTMLElement>('.views [aria-current="page"]');if(next===selected)return;if(selected&&next)activate(next);selected=next;}
  function clicked(event:MouseEvent){const target=(event.target as Element)?.closest<HTMLElement>('.views button[aria-label="Browse previews"]');if(target)activate(target);}
  const resize=new ResizeObserver(prepare);resize.observe(node);for(const el of node.querySelectorAll('.figure-slot,.views'))resize.observe(el);
  const structure=new MutationObserver(records=>{
    // Row-local feedback must not rebuild the cached artwork on insertion/removal.
    const structural=records.some(r=>r.type==='childList'?[...r.addedNodes,...r.removedNodes].some(n=>!(n instanceof Element&&n.classList.contains('sidebar-matrix'))):r.attributeName!=='aria-current');
    if(structural)prepare();selection();
  });
  structure.observe(node,{subtree:true,childList:true,attributes:true,attributeFilter:['data-visible','data-ready','aria-current']});
  let lastReduced=reduced(),lastTheme=document.documentElement.dataset.theme;
  const theme=new MutationObserver(()=>{const nextReduced=reduced(),nextTheme=document.documentElement.dataset.theme;if(nextReduced===lastReduced&&nextTheme===lastTheme)return;lastReduced=nextReduced;lastTheme=nextTheme;if(nextReduced)stopPulse();prepare();});theme.observe(document.documentElement,{attributes:true,attributeFilter:['data-motion','data-theme']});
  const intersection=new IntersectionObserver(entries=>{inView=entries.some(e=>e.isIntersecting);wake();});intersection.observe(node);
  node.addEventListener('click',clicked);document.addEventListener('visibilitychange',wake);prepare();selection();
  return{update(next:WireOptions){if(next.scale===options.scale&&next.atmosphere===options.atmosphere&&next.tint===options.tint)return;options=next;stopPulse();prepare();},destroy(){alive=false;cancel();stopPulse();resize.disconnect();structure.disconnect();theme.disconnect();intersection.disconnect();node.removeEventListener('click',clicked);document.removeEventListener('visibilitychange',wake);base.remove();light.remove();delete node.dataset.neuralWire;delete node.dataset.wireTop;delete node.dataset.wireBottom;delete node.dataset.wireX;}};
}
