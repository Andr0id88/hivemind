// Matrix vault: real links, structural folder spokes, and cached terminal art.
import { toScreen, type Cam, type Graph } from "./model";
import { overlaps, placeLabel, type Cluster, type LabelBox } from "./clusters";
import { rgba, typeColor, type GraphStyle, type RGB } from "./style";
import type { MatrixArt } from "./art";

export interface DrawState {
  g: Graph; edges: { a: number; b: number; kind: string }[];
  pos: Float64Array; cam: Cam; zoom: number; w: number; h: number; dpr: number;
  shown: Set<number>; shownEdges: number[]; deg: Int32Array; clusters: Cluster[];
  problem: Uint8Array; selected: number; hover: number; cursor: number; problemsOnly: boolean;
  reduced: boolean; delta: number; emphasis: Float32Array; core: boolean; coreLabel?: boolean; art: MatrixArt | null;
}
type Point = [number, number];
export const nodeScale = (zoom: number) => Math.min(1.8, Math.max(.7, Math.sqrt(zoom)));
export const noteRadius = (index: boolean, degree: number, zoom: number) => (index ? 23 : Math.min(8, 3.4 + Math.sqrt(degree) * .3)) * nodeScale(zoom);
export const coreRadius = (zoom: number) => 72 * Math.min(1.45, nodeScale(zoom));
function hex(C: CanvasRenderingContext2D, x: number, y: number, r: number) {
  C.beginPath(); for (let j = 0; j < 6; j++) { const a = j * Math.PI / 3 + Math.PI / 6; C.lineTo(x + Math.cos(a) * r, y + Math.sin(a) * r); } C.closePath();
}
function glow(C: CanvasRenderingContext2D, x: number, y: number, r: number, colour: RGB, alpha: number) {
  const g = C.createRadialGradient(x, y, 0, x, y, Math.max(1, r)); g.addColorStop(0, rgba(colour, alpha)); g.addColorStop(1, rgba(colour, 0));
  C.fillStyle = g; C.fillRect(x - r, y - r, r * 2, r * 2);
}
const midpoint = (a: Point, b: Point): Point => [(a[0] + b[0]) / 2 + (b[1] - a[1]) * .09, (a[1] + b[1]) / 2 - (b[0] - a[0]) * .09];
function filament(C: CanvasRenderingContext2D, a: Point, b: Point) {
  const m = midpoint(a, b); C.beginPath(); C.moveTo(...a); C.quadraticCurveTo(...m, ...b); C.stroke();
}
function signal(C: CanvasRenderingContext2D, a: Point, b: Point, t: number, colour: RGB, alpha: number) {
  const m = midpoint(a,b), u = 1 - t;
  const x = u * u * a[0] + 2 * u * t * m[0] + t * t * b[0], y = u * u * a[1] + 2 * u * t * m[1] + t * t * b[1];
  const light = Math.sin(t * Math.PI) * alpha;
  glow(C, x, y, 7, colour, light * .45); C.fillStyle = rgba(colour, light); C.beginPath(); C.arc(x,y,1.25,0,Math.PI*2); C.fill();
}

/** Timestamp is an animation clock, paused under reduced motion and while hidden. */
export function drawGraph(C: CanvasRenderingContext2D, s: DrawState, st: GraphStyle, time: number): boolean {
  const col = st.colors, scale = nodeScale(s.zoom), coreScale = Math.min(1.45, scale);
  C.setTransform(s.dpr,0,0,s.dpr,0,0); C.globalAlpha = 1; C.globalCompositeOperation = "source-over";
  C.fillStyle = rgba(col.bg,1); C.fillRect(0,0,s.w,s.h);
  const origin = toScreen(s.cam,0,0), points = new Map<number,Point>();
  for (const i of s.shown) points.set(i,toScreen(s.cam,s.pos[i*2],s.pos[i*2+1]));
  // Keyboard selection owns emphasis; incidental pointer movement cannot steal it.
  const focus = s.selected >= 0 ? s.selected : s.hover, lit = new Set<number>();
  if (focus >= 0) { lit.add(focus); for (const k of s.shownEdges) { const e = s.edges[k]; if(e.a===focus)lit.add(e.b); if(e.b===focus)lit.add(e.a); } }
  let fading = false;
  const ease = s.reduced ? 1 : 1 - Math.exp(-s.delta / 110);
  for (const i of s.shown) {
    const on = (focus < 0 || lit.has(i)) && (!s.problemsOnly || s.problem[i] || s.deg[i]===0);
    const target = on ? 1 : .18; s.emphasis[i] += (target - s.emphasis[i]) * ease;
    if (Math.abs(target - s.emphasis[i]) > .005) fading = true;
  }
  // Tiny registration dots, no drifting background or moving note coordinates.
  C.fillStyle = rgba(col.accent,.055);
  for(let x=22;x<s.w;x+=38)for(let y=22;y<s.h;y+=38){C.beginPath();C.arc(x,y,.65,0,Math.PI*2);C.fill();}
  const groups = s.clusters.filter(c=>c.nodes.some(i=>s.shown.has(i)));
  const hubCluster = new Map(groups.filter(c=>c.hub>=0).map(c=>[c.hub,c]));
  for (const group of groups) {
    const p=toScreen(s.cam,group.x,group.y),mine=focus<0||group.nodes.includes(focus);
    glow(C,...p,Math.max(42,group.radius*s.cam.k*1.25),col.accent,mine?.035:.012);
    // Dashed structure is purely visual; it never enters the link walker.
    if (s.core) {
      const end = points.get(group.hub) ?? p, dx=end[0]-origin[0],dy=end[1]-origin[1],d=Math.hypot(dx,dy)||1;
      const r=coreRadius(s.zoom)+8, a:Point=[origin[0]+dx/d*r,origin[1]+dy/d*r];
      if(d>r+15){C.strokeStyle=rgba(col.accent,mine?.19:.04);C.lineWidth=.7;C.setLineDash([2,7]);filament(C,a,end);C.setLineDash([]);
        if(!s.reduced&&mine)signal(C,a,end,(time/5000+group.x*.001+10)%1,col.accent,.7);}
    }
  }
  for (const k of s.shownEdges) {
    const e=s.edges[k],a=points.get(e.a)!,b=points.get(e.b)!,mine=focus>=0&&(e.a===focus||e.b===focus);
    const alpha=focus<0?(e.kind==="index"?.12:.18):mine?.6:.025;
    const healthy=s.problemsOnly&&!s.problem[e.a]&&!s.problem[e.b];
    C.strokeStyle=rgba(col.accent,healthy?alpha*.25:alpha);C.lineWidth=mine?1.3:.7;filament(C,a,b);
    if(!s.reduced&&(mine||k%11===0))signal(C,a,b,(time/6000+k*.137)%1,col.accent,healthy?.08:mine?.9:focus<0?.5:.03);
  }
  s.art?.colour(col.accent);
  const boxes:LabelBox[]=[];
  if(s.core&&s.g.nodes.length){
    const [x,y]=origin,alpha=focus<0?1:.6;
    glow(C,x,y-10*coreScale,115*coreScale,col.accent,.07*alpha);
    C.strokeStyle=rgba(col.accent,.1*alpha);C.lineWidth=.6;
    for(let j=0;j<2;j++){C.beginPath();C.ellipse(x,y+8*coreScale,(86+j*9)*coreScale,(54+j*6)*coreScale,0,0,Math.PI*2);C.stroke();}
    if(s.art)s.art.drawHub(C,x,y,coreScale,alpha,time);
    else{hex(C,x,y,40*coreScale);C.fillStyle=rgba(col.accent,.1);C.fill();C.strokeStyle=rgba(col.accent,.6);C.stroke();}
    if (s.coreLabel !== false) {
    C.textAlign="center";C.font="500 11px system-ui";C.fillStyle=rgba(col.text,alpha);C.fillText("H I V E M I N D",x,y+79*coreScale);
    C.font="10px system-ui";C.fillStyle=rgba(col.faint,alpha);C.fillText("Shared knowledge",x,y+95*coreScale);
    }
    boxes.push({x:x-90*coreScale,y:y-65*coreScale,w:180*coreScale,h:170*coreScale});
  }
  // Modules are indexes only. Unindexed notes retain their actual type and links.
  for(const [i,[x,y]] of points){
    const n=s.g.nodes[i],r=noteRadius(n.index,s.deg[i],s.zoom),alpha=s.emphasis[i],colour=typeColor(st,n.type);
    if(x < -70 || x > s.w+70 || y < -70 || y > s.h+70)continue;
    if(n.index&&s.art){glow(C,x,y,32*scale,col.accent,alpha*.06);s.art.drawWorker(C,x,y,scale,alpha,time,hubCluster.get(i)?.nodes.length??s.deg[i],i);}
    else{hex(C,x,y,n.index?12*scale:r);C.fillStyle=rgba(col.accent,.07*alpha);C.fill();C.strokeStyle=rgba(n.index?col.accent:colour,.75*alpha);C.lineWidth=.8;
      if(!n.index&&s.deg[i]===0)C.setLineDash([2,2]);C.stroke();C.setLineDash([]);
      C.fillStyle=rgba(colour,alpha);C.beginPath();C.arc(x,y,1.4*scale,0,Math.PI*2);C.fill();}
    if(s.problem[i]){
      if(s.problemsOnly||i===s.selected||i===s.hover){hex(C,x,y,r+3);C.strokeStyle=rgba(col.error,.8*alpha);C.lineWidth=1;C.stroke();}
      else{C.fillStyle=rgba(col.error,.75*alpha);C.beginPath();C.arc(x+r*.7,y-r*.7,1.4,0,Math.PI*2);C.fill();}
    }
    if(i===s.selected||i===s.cursor||i===s.hover){hex(C,x,y,r+5);C.strokeStyle=rgba(i===s.selected?col.text:col.accent,.9);C.lineWidth=1.2;C.setLineDash(i===s.cursor&&i!==s.selected?[2,3]:[]);C.stroke();C.setLineDash([]);}
  }
  // Large vaults need label collision avoidance at every zoom, including hubs.
  C.textAlign="center";
  const label=(text:string,x:number,y:number,strong:boolean,font:string,colour:RGB)=>{
    C.font=font;const width=C.measureText(text).width+10,b={x:x-width/2,y:y-13,w:width,h:19};
    if(!strong&&boxes.some(a=>overlaps(a,b)))return;
    boxes.push(b);C.fillStyle=rgba(col.bg,.88);C.fillRect(b.x,b.y,b.w,b.h);C.fillStyle=rgba(colour,strong?1:.8);C.fillText(text,x,y);
  };
  // Priority: selected and keyboard candidate, hovered, folder names, neighbours.
  for(const i of new Set([s.selected,s.cursor,s.hover])){
    const p=points.get(i);if(!p)continue;label(s.g.nodes[i].title,...[p[0],p[1]-noteRadius(s.g.nodes[i].index,s.deg[i],s.zoom)-12] as Point,true,"12px system-ui",col.text);
  }
  // Folder names go above their island; one blocked there (right under the
  // core) goes below it instead of silently disappearing.
  for(const group of groups){
    const name=group.folder==="."?"Vault":group.folder.split("/").pop()!;
    const count=group.nodes.filter(i=>s.shown.has(i)).length,text=`${name} · ${count}`;
    C.font="500 12px system-ui";const width=C.measureText(text).width+10;
    const spots=[group.y-group.radius-24,group.y+group.radius+34].map(y=>toScreen(s.cam,group.x,y))
      .filter(p=>p[0]>=0&&p[0]<=s.w&&p[1]>=10&&p[1]<=s.h).map(([x,y])=>({x:x-width/2,y:y-13,w:width,h:19}));
    const b=placeLabel(boxes,spots);if(!b)continue;
    label(text,b.x+width/2,b.y+13,true,"500 12px system-ui",col.text);
  }
  for(const [i,p] of points){
    if(i===s.selected||i===s.cursor||i===s.hover)continue;
    if(!lit.has(i)&&!(s.g.nodes[i].index&&s.zoom>1.5)&&s.zoom<st.labelZoom)continue;
    if(p[0]<0||p[0]>s.w||p[1]<10||p[1]>s.h)continue;
    label(s.g.nodes[i].index?"MEMORY":s.g.nodes[i].name,p[0],p[1]-noteRadius(s.g.nodes[i].index,s.deg[i],s.zoom)-10,false,"11px system-ui",col.faint);
  }
  return fading||!s.reduced;
}
