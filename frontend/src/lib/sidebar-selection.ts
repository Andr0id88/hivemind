interface SelectionOptions { scale:number;atmosphere:string;effect:string }
const duration=1400;

// Selection feedback belongs to the control, not to optional artwork. This
// also works in the icon rail, short windows and the Settings utility row.
export function sidebarSelection(node:HTMLElement,initial:SelectionOptions) {
  let options=initial,selected:HTMLElement|null=null,canvas:HTMLCanvasElement|null=null;
  let frame=0,timer:ReturnType<typeof setTimeout>|undefined,inView=false;
  const selector='.views [aria-current="page"],.rviews [aria-current="page"],.sidebar-utilities [aria-current="page"]';
  const enabled=()=>inView&&!document.hidden&&options.atmosphere==='live'&&options.effect==='matrix'&&document.documentElement.dataset.motion!=='reduce';
  function stop(){cancelAnimationFrame(frame);clearTimeout(timer);frame=0;timer=undefined;canvas?.remove();canvas=null;}
  function play(target:HTMLElement){
    stop();if(!enabled())return;
    const rect=node.getBoundingClientRect(),row=target.getBoundingClientRect(),scale=options.scale,dpr=Math.min(devicePixelRatio||1,2);
    const width=node.clientWidth,height=node.clientHeight,originX=rect.left+node.clientLeft,originY=rect.top+node.clientTop;
    if(!width||!height)return;
    const layer=document.createElement('canvas');canvas=layer;layer.className='sidebar-matrix';layer.setAttribute('aria-hidden','true');
    // The field belongs to the sidebar, not the selected button. No row-shaped
    // clipping, background, or border: staggered trails can spill into its air.
    layer.style.cssText=`position:absolute;left:0;top:${node.scrollTop}px;width:${width}px;height:${height}px;pointer-events:none;z-index:3`;
    layer.width=Math.ceil(width*dpr);layer.height=Math.ceil(height*dpr);node.append(layer);
    const ctx=layer.getContext('2d')!,colour=getComputedStyle(target).getPropertyValue('--sidebar-icon-light').trim();
    const protectedBoxes=[...node.querySelectorAll('.icon,.nm,.key')].map(el=>{const r=el.getBoundingClientRect();return{x:r.left-originX,y:r.top-originY,w:r.width,h:r.height};});
    const columns=Math.max(3,Math.floor(row.width/(16*scale))),start=performance.now();
    function draw(now:number){
      frame=0;const elapsed=(now-start)/duration;
      if(!enabled()||elapsed>=1||!target.isConnected){stop();return;}
      ctx.setTransform(dpr,0,0,dpr,0,0);ctx.clearRect(0,0,width,height);
      ctx.fillStyle=colour;
      for(let col=0;col<columns;col++){
        const seed=((col*37+11)%101)/101,age=elapsed-seed*.16;
        if(age<0)continue;
        const envelope=Math.min(1,age/.1)*Math.min(1,(1-elapsed)/.3);
        const size=(col%3===0?11:10)*scale;
        ctx.font=`${size}px monospace`;
        const x=row.left-originX+(col+.5)*row.width/columns+Math.sin(age*3+col)*4*scale;
        const y=row.top-originY-20*scale-seed*25*scale+age*(row.height+100*scale);
        for(let tail=0;tail<3+col%3;tail++){
          const gy=y-tail*12*scale;
          // Soft attenuation keeps existing labels/icons readable without
          // cutting rectangular holes out of the falling trails.
          let quiet=1;
          for(const box of protectedBoxes){
            const dx=Math.max(box.x-(x+size/2),0,x+size/2-(box.x+box.w));
            const dy=Math.max(box.y-(gy-size/2),0,gy-size/2-(box.y+box.h));
            quiet=Math.min(quiet,.08+.92*Math.min(1,Math.hypot(dx,dy)/(9*scale)));
          }
          ctx.globalAlpha=envelope*(tail===0?.78:.38*Math.exp(-tail*.5))*quiet;
          ctx.fillText('01:10'[ (col*3+tail+Math.floor(age*4))%5 ],x,gy);
        }
      }
      ctx.globalAlpha=1;timer=setTimeout(()=>{timer=undefined;frame=requestAnimationFrame(draw);},1000/30);
    }
    frame=requestAnimationFrame(draw);
  }
  function selection(){const next=node.querySelector<HTMLElement>(selector);if(next===selected)return;const previous=selected;selected=next;if(previous&&next)play(next);else if(!next)stop();}
  function clicked(event:MouseEvent){const target=(event.target as Element)?.closest<HTMLElement>('.views button[aria-label="Browse previews"],.rviews button[aria-label="Browse previews"]');if(target)play(target);}
  const changes=new MutationObserver(selection);changes.observe(node,{subtree:true,childList:true,attributes:true,attributeFilter:['aria-current']});
  const appearance=new MutationObserver(()=>{if(!enabled())stop();});appearance.observe(document.documentElement,{attributes:true,attributeFilter:['data-motion','data-theme']});
  const intersection=new IntersectionObserver(entries=>{inView=entries.some(e=>e.isIntersecting);if(!inView)stop();});intersection.observe(node);
  const resize=new ResizeObserver(()=>{if(canvas)stop();});resize.observe(node);
  const visibility=()=>{if(document.hidden)stop();};document.addEventListener('visibilitychange',visibility);node.addEventListener('click',clicked);node.addEventListener('scroll',stop,{passive:true});selection();
  return{
    update(next:SelectionOptions){const demonstrate=next.effect==='matrix'&&options.effect!=='matrix';options=next;if(!enabled())stop();else if(demonstrate&&selected)play(selected);},
    destroy(){stop();changes.disconnect();appearance.disconnect();intersection.disconnect();resize.disconnect();document.removeEventListener('visibilitychange',visibility);node.removeEventListener('click',clicked);node.removeEventListener('scroll',stop);},
  };
}
