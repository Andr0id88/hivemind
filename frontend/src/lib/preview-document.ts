// Search only text nodes in the already-sanitized document. Never turn a query
// or a heading into HTML, and preserve links and the document's own anchors.
export interface DocumentHeading { label: string; level: number; node: HTMLElement }
export function documentHeadings(root: HTMLElement): DocumentHeading[] {
  return Array.from(root.querySelectorAll<HTMLElement>('h1,h2,h3,h4,h5,h6')).slice(0, 200)
    .map(node => ({ label: node.textContent?.trim() || 'Untitled section', level: Number(node.tagName[1]), node }));
}
export function clearDocumentMatches(root: HTMLElement) {
  for (const mark of root.querySelectorAll('mark[data-preview-match]')) mark.replaceWith(document.createTextNode(mark.textContent ?? ''));
  root.normalize();
}
export function findDocumentMatches(root: HTMLElement, query: string, limit = 500): { marks: HTMLElement[]; limited: boolean } {
  clearDocumentMatches(root);
  const marks: HTMLElement[] = [];
  if (!query) return { marks, limited: false };
  const escaped = query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const pattern = new RegExp(escaped, 'giu');
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const nodes: {node:Text;start:number;end:number}[]=[];
  const chunks:string[]=[];
  let length=0,previousBlock:Element|null=null;
  while (walker.nextNode()) {
    const node = walker.currentNode as Text;
    if (node.parentElement?.closest('script,style,[aria-hidden="true"]')) continue;
    const block=node.parentElement?.closest('p,li,h1,h2,h3,h4,h5,h6,pre,td,th,blockquote,dt,dd')??null;
    if(nodes.length&&block!==previousBlock){chunks.push('\n');length++;}
    nodes.push({node,start:length,end:length+node.data.length});chunks.push(node.data);length+=node.data.length;previousBlock=block;
  }
  const text=chunks.join('');
  const pieces=new Map<Text,{start:number;end:number;group:number}[]>();
  let match:RegExpExecArray|null,segment=0,count=0,limited=false;
  while((match=pattern.exec(text))){
    if(count>=limit){limited=true;break;}
    const start=match.index,end=start+match[0].length;
    while(segment<nodes.length&&nodes[segment].end<=start)segment++;
    let added=false;
    for(let at=segment;at<nodes.length&&nodes[at].start<end;at++){
      const entry=nodes[at],ranges=pieces.get(entry.node)??[];
      if(Math.min(end,entry.end)<=Math.max(start,entry.start))continue;
      added=true;
      ranges.push({start:Math.max(start,entry.start)-entry.start,end:Math.min(end,entry.end)-entry.start,group:count});pieces.set(entry.node,ranges);
    }
    if(added)count++;
  }
  for(const [node,ranges] of pieces){
    const fragment=document.createDocumentFragment();let last=0;
    for(const range of ranges){
      fragment.append(document.createTextNode(node.data.slice(last,range.start)));
      const mark=document.createElement('mark');mark.dataset.previewMatch='';mark.dataset.previewGroup=String(range.group);mark.textContent=node.data.slice(range.start,range.end);fragment.append(mark);
      if(!marks[range.group])marks[range.group]=mark;
      last=range.end;
    }
    fragment.append(document.createTextNode(node.data.slice(last)));node.replaceWith(fragment);
  }
  return { marks, limited };
}
