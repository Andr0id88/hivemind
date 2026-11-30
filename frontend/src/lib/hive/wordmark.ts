// Light beneath the hub's original threads. Raster analysis and projection
// happen once; the existing renderer clock only stamps cached small surfaces.
import { HUB_CROP, type Fit, type Pt } from './layout.ts';

export type WordmarkStyle = 'pulse' | 'matrix' | 'current';
export const wordmarkStyle = (value: string): WordmarkStyle => value === 'matrix' || value === 'current' ? value : 'pulse';
export const GLASS_FACE: Pt[] = [[0,-146],[100,-103],[103,-43],[0,6],[-104,-43],[-102,-103]];
const WIDTH = 760, HEIGHT = 590;
const smooth = (a: number, b: number, value: number) => {
  const t = Math.max(0, Math.min(1, (value-a)/(b-a)));
  return t*t*(3-2*t);
};

// Still, reduced motion and idle heartbeat-off share a representative frame.
// Moving cycles have a genuinely dark interval, not a permanent surface label.
export function wordmarkFrame(now: number, moving: boolean) {
  const time = moving ? now : 3400, seconds = ((time % 9000)+9000)%9000/1000;
  return { time, seconds, surge: smooth(1,3.1,seconds)*(1-smooth(4.35,6.8,seconds)), fade: 1-smooth(5.2,7,seconds) };
}
export function matrixColumn(seconds: number, column: number) {
  const offset = (column*7%11)*.055, age = seconds-1-offset;
  return { active: age >= 0, x: -91+column*7.6, head: -151+age*48, charge: smooth(2.15+offset,2.65+offset,seconds) };
}
function surface() {
  const canvas = document.createElement('canvas');
  canvas.width = WIDTH; canvas.height = HEIGHT;
  return canvas;
}
function clipFace(C: CanvasRenderingContext2D) {
  C.beginPath();
  GLASS_FACE.forEach(([x,y],i) => i ? C.lineTo(x,y) : C.moveTo(x,y));
  C.closePath(); C.clip();
}

// A local contrast mask separates raised thread ridges from broad glass
// reflections. Keep the original surface intact: only emitted light is cut.
// Source assets are immutable, so theme/settings changes reuse this cache.
const threadMasks = new WeakMap<HTMLImageElement, HTMLCanvasElement>();
function threadMask(hub: HTMLImageElement) {
  const cached = threadMasks.get(hub);
  if (cached) return cached;
  const source = surface(), S = source.getContext('2d')!;
  S.drawImage(hub,...HUB_CROP,0,0,WIDTH,HEIGHT);
  const pixels = S.getImageData(0,0,WIDTH,HEIGHT).data;
  const luminance = new Float32Array(WIDTH*HEIGHT), sum = new Float64Array((WIDTH+1)*(HEIGHT+1));
  for (let y=0;y<HEIGHT;y++) {
    let row=0;
    for (let x=0;x<WIDTH;x++) {
      const i=y*WIDTH+x,j=i*4;
      luminance[i]=Math.max(pixels[j],pixels[j+1],pixels[j+2]); row+=luminance[i];
      sum[(y+1)*(WIDTH+1)+x+1]=sum[y*(WIDTH+1)+x+1]+row;
    }
  }
  const ridge = new Float32Array(WIDTH*HEIGHT);
  for (let y=1;y<HEIGHT-1;y++) for (let x=1;x<WIDTH-1;x++) {
    const xx=x/2-190,yy=y/2-170;
    if (Math.abs(xx)>104 || yy < -146+Math.abs(xx)*.42 || yy > 6-Math.abs(xx)*.46) continue;
    const x0=Math.max(0,x-3),x1=Math.min(WIDTH,x+4),y0=Math.max(0,y-3),y1=Math.min(HEIGHT,y+4);
    const mean=(sum[y1*(WIDTH+1)+x1]-sum[y0*(WIDTH+1)+x1]-sum[y1*(WIDTH+1)+x0]+sum[y0*(WIDTH+1)+x0])/((x1-x0)*(y1-y0));
    ridge[y*WIDTH+x]=smooth(38,105,luminance[y*WIDTH+x])*smooth(4,23,luminance[y*WIDTH+x]-mean);
  }
  const mask=surface(),M=mask.getContext('2d')!,data=M.createImageData(WIDTH,HEIGHT);
  for (let y=1;y<HEIGHT-1;y++) for (let x=1;x<WIDTH-1;x++) {
    const i=y*WIDTH+x,j=i*4;
    let alpha=ridge[i];
    for (let dy=-1;dy<=1;dy++) for (let dx=-1;dx<=1;dx++) alpha=Math.max(alpha,ridge[(y+dy)*WIDTH+x+dx]*.78);
    data.data[j]=data.data[j+1]=data.data[j+2]=255;
    // Two layers of transmission match the foreground-thread pass,
    // without repainting opaque thread pixels on the separate light canvas.
    data.data[j+3]=255*(1-(1-alpha)*(1-alpha));
  }
  M.putImageData(data,0,0); threadMasks.set(hub,mask);
  return mask;
}
interface Colours { etch:string; led:string; rainHead:string }
export class GlassWordmark {
  private word=surface();
  private mint=surface();
  private rain=surface();
  private lightField=surface();
  private glyphs=document.createElement('canvas');
  private mask: HTMLCanvasElement;

  constructor(image: HTMLImageElement, hub: HTMLImageElement, colours: Colours) {
    this.mask=threadMask(hub);
    const glyph=surface(),G=glyph.getContext('2d')!;
    G.setTransform(2,0,0,2,380,340);
    // The existing bespoke letter outlines, projected into the glass plane.
    for (let row=0;row<128;row++) {
      const v=row/128,left=-91-3*v,right=89+4*v;
      G.drawImage(image,0,18+row*.25,256,.25,left,-94+32*v,right-left,.28);
    }
    G.setTransform(1,0,0,1,0,0); G.globalCompositeOperation='source-in';
    G.fillStyle=colours.etch; G.fillRect(0,0,WIDTH,HEIGHT);
    const E=this.word.getContext('2d')!;
    E.shadowColor=colours.led; E.shadowBlur=7; E.drawImage(glyph,0,0);
    E.shadowBlur=0; E.globalAlpha=.70; E.drawImage(glyph,0,0); E.globalAlpha=1;
    E.globalCompositeOperation='destination-out'; E.drawImage(this.mask,0,0);
    const T=this.mint.getContext('2d')!;
    T.drawImage(this.word,0,0); T.globalCompositeOperation='source-in';
    T.fillStyle=colours.rainHead; T.fillRect(0,0,WIDTH,HEIGHT);
    // Shape digits once. The moving field only copies atlas glyphs.
    this.glyphs.width=64; this.glyphs.height=32;
    const A=this.glyphs.getContext('2d')!;
    A.scale(4,4); A.font='5.1px monospace'; A.textAlign='center'; A.textBaseline='alphabetic';
    A.fillStyle=colours.rainHead; A.fillText('0',4,6); A.fillText('1',12,6);
  }

  light(C: CanvasRenderingContext2D,f:Fit,style:WordmarkStyle,now:number,moving:boolean) {
    if (style==='current') return;
    const {time,seconds,surge,fade}=wordmarkFrame(now,moving);
    if (style==='pulse' ? surge===0 : seconds<1 || fade===0) return;
    const field=this.lightField.getContext('2d')!;
    field.setTransform(1,0,0,1,0,0); field.clearRect(0,0,WIDTH,HEIGHT);
    field.globalCompositeOperation='source-over'; field.globalAlpha=1;
    if (style==='pulse') {
      field.globalAlpha=surge; field.drawImage(this.word,0,0); field.globalAlpha=1;
    } else {
      const R=this.rain.getContext('2d')!;
      R.setTransform(1,0,0,1,0,0); R.clearRect(0,0,WIDTH,HEIGHT);
      R.save(); R.setTransform(2,0,0,2,380,340); clipFace(R);
      for (let col=0;col<25;col++) {
        const column=matrixColumn(seconds,col);
        if (!column.active) continue;
        for (let tail=0;tail<6;tail++) {
          const y=column.head-tail*7;
          if (y+2 < -146 || y-6 > 6) continue;
          R.globalAlpha=(tail===0?.70:.23)*(1-tail/6)*fade;
          const digit=(col+tail+Math.floor(time/230))%3 ? 0 : 32;
          R.drawImage(this.glyphs,digit,0,32,32,column.x-4,y-6,8,8);
        }
        const charge=column.charge*fade;
        if (charge===0) continue;
        field.save(); field.beginPath(); field.rect((col*7.6-95+190)*2,0,16,HEIGHT); field.clip();
        field.globalAlpha=charge*(.72+.18*Math.sin(time*.006+col*2.1)); field.drawImage(this.mint,0,0); field.restore();
      }
      R.restore(); R.globalCompositeOperation='destination-out'; R.globalAlpha=1;
      R.drawImage(this.mask,0,0); R.globalCompositeOperation='source-over';
      field.globalCompositeOperation='screen'; field.drawImage(this.rain,0,0);
    }
    C.save(); C.translate(f.cx,f.cy); C.scale(f.k,f.k); clipFace(C);
    C.globalCompositeOperation='screen'; C.globalAlpha=1;
    C.drawImage(this.lightField,-190,-170,380,295); C.restore();
  }
}
