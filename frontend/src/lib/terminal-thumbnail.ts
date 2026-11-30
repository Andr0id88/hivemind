export interface TerminalSpan {text:string;color:string;bold:boolean}
const basic=(n:number)=>`var(--ansi-${n})`;
function color256(n:number){if(n<16)return basic(n);if(n>=232){const g=8+(n-232)*10;return `rgb(${g} ${g} ${g})`;}const v=n-16;const step=(v:number)=>v===0?0:55+v*40;return `rgb(${step(Math.floor(v/36))} ${step(Math.floor(v/6)%6)} ${step(v%6)})`;}
/** Text nodes only: ignore OSC, DCS, non-SGR controls and hyperlinks. No HTML,
 * terminal interpreter, clipboard handlers, GPU context or input connection. */
export function terminalLines(source:string,maxRows=500):TerminalSpan[][]{
 const input=source.slice(0,128*1024),lines:TerminalSpan[][]=[[]];let color='',bold=false,count=0;
 function append(text:string){const row=lines[lines.length-1];const tail=row.at(-1);if(tail&&tail.color===color&&tail.bold===bold)tail.text+=text;else if(count<4096){row.push({text,color,bold});count++;}else if(tail)tail.text+=text;else row.push({text,color:'',bold:false});}
 for(let i=0,col=0;i<input.length;i++){
  const c=input[i];
  if(c==='\x1b'){
   const next=input[++i];
   if(next===']'||next==='P'||next==='_'||next==='^'){while(i+1<input.length){i++;if(input[i]==='\x07')break;if(input[i]==='\x1b'&&input[i+1]==='\\'){i++;break;}}continue;}
   if(next==='['){let body='';while(i+1<input.length){const end=input[++i];if(end>='@'&&end<='~'){if(end==='m'&&/^[0-9;]*$/.test(body)){const codes=body.split(';').map(Number);for(let j=0;j<codes.length;j++){const n=codes[j];if(n===0){color='';bold=false;}else if(n===1)bold=true;else if(n===22)bold=false;else if(n===39)color='';else if(n>=30&&n<=37)color=basic(n-30);else if(n>=90&&n<=97)color=basic(n-90+8);else if(n===38&&codes[j+1]===5&&codes[j+2]>=0&&codes[j+2]<=255){color=color256(codes[j+2]);j+=2;}else if(n===38&&codes[j+1]===2&&codes.slice(j+2,j+5).length===3&&codes.slice(j+2,j+5).every(v=>v>=0&&v<=255)){color=`rgb(${codes.slice(j+2,j+5).join(' ')})`;j+=4;}}}break;}body+=end;if(body.length>128)break;}continue;}
   continue;
  }
  if(c==='\n'){if(lines.length>=Math.max(1,Math.min(500,maxRows)))break;lines.push([]);col=0;continue;}
  if(c==='\t'){const spaces=8-col%8;if(col+spaces<=2000)append(' '.repeat(spaces));col+=spaces;continue;}
  if(c<' '||c==='\x7f'||(c>='\x80'&&c<='\x9f'))continue;
  if(col++<2000)append(c);
 }
 // capture-pane terminates every screen with a newline; do not discard its last row.
 if(lines.length>1&&lines.at(-1)?.length===0)lines.pop();
 return lines.slice(0,Math.max(1,Math.min(500,maxRows)));
}

/** Readable captures discard only empty trailing screen rows, never indentation
 * or blank lines between commands. Keep the bounded full pane for orientation. */
export function terminalExcerpt(lines:TerminalSpan[][]):TerminalSpan[][]{
 let end=lines.length;
 while(end>1&&lines[end-1].every(span=>!span.text.trim()))end--;
 return lines.slice(0,end);
}

/** Claude's composer is bracketed by full-width rules. Follow the output above
 * it, rather than a potentially tall user-supplied statusline below it. This is
 * only a scroll anchor: retain every captured row for inspection. */
export function terminalOutputEnd(lines:TerminalSpan[][],agent:string):number{
 if(agent!=='claude')return lines.length;
 const text=lines.map(row=>row.map(span=>span.text).join(''));
 const rule=(line:string)=>/^\s*[─━]{12,}\s*$/.test(line);
 for(let end=text.length-1;end>1;end--){
  if(!rule(text[end]))continue;
  for(let start=end-1;start>=Math.max(0,end-24);start--){
   if(!rule(text[start]))continue;
   if(!text.slice(start+1,end).some(line=>/^\s*❯(?:\s|$)/.test(line)))break;
   let output=start;while(output>0&&!text[output-1].trim())output--;
   return output||lines.length;
  }
 }
 return lines.length;
}

/** One bounded queue shared by all visible thumbnails, including nav peeks. */
export function snapshotQueue(limit=2){
 let active=0;const pending:Array<()=>void>=[];
 const drain=()=>{while(active<limit&&pending.length)pending.shift()!();};
 return function request<T>(work:()=>Promise<T>,alive:()=>boolean):Promise<T|undefined>{return new Promise((resolve,reject)=>{
  if(pending.length>=32){reject(new Error('Terminal previews are busy; retry shortly'));return;}
  pending.push(()=>{if(!alive()){resolve(undefined);return;}active++;work().then(resolve,reject).finally(()=>{active--;drain();});});drain();
 });};
}
export const requestSnapshot=snapshotQueue();
