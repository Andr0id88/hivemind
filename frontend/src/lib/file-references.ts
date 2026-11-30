export interface FileReference { path:string; line:number }

/** Only explicit local file:line references, never URL hosts or bare numbers. */
export function fileReferences(text:string): FileReference[] {
  const refs = new Map<string,FileReference>();
  const add = (path:string,line:string) => {
    const n = Number(line);
    if (n > 0 && n <= 100000000 && !/^[a-z]+:\/\//i.test(path)) refs.set(`${path}:${n}`,{path,line:n});
  };
  text = text.replace(/\]\(([^)\n]+):([0-9]+)\)/g, (_match,path,line) => { add(path,line); return ' '; });
  for (const match of text.matchAll(/(?:^|[\s`("\[])(\/?(?:\.{1,2}\/)?(?:[\p{L}\p{N}_@+.-]+\/)*[\p{L}\p{N}_@+.-]+):([0-9]+)/gu)) {
    const path = match[1];
    if (path.includes('/') || path.includes('.') || /^(?:Dockerfile|Containerfile|Makefile|README|LICENSE|AGENTS|Justfile|Procfile)$/i.test(path)) add(path,match[2]);
  }
  return [...refs.values()].slice(0,100);
}
