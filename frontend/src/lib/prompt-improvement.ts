export interface PromptSelection{source:string;start:number;end:number;text:string}
const tokens=/(\\|\$)?\{\{([^{}]*)\}\}/g;
export function selectPrompt(source:string,start:number,end:number):PromptSelection{
 if(start<0||end>source.length||start>=end||!source.slice(start,end).trim())throw new Error('Select the prompt text to improve first.');
 for(const m of source.matchAll(tokens)){const a=m.index!,b=a+m[0].length;if((start>a&&start<b)||(end>a&&end<b))throw new Error('Select the whole placeholder or expression, including its braces and prefix.');}
 for(const at of [start,end])if(at>0&&at<source.length&&/[\uD800-\uDBFF]/.test(source[at-1])&&/[\uDC00-\uDFFF]/.test(source[at]))throw new Error('Select the whole character at the selection boundary.');
 return {source,start,end,text:source.slice(start,end)};
}
function templateTokens(text:string):string[]{
 const found=[...text.matchAll(tokens)].map(m=>m[0]);
 const rest=text.replace(tokens,'');
 for(const delimiter of ['{{','}}']){let at=0;while((at=rest.indexOf(delimiter,at))!==-1){found.push(delimiter);at+=delimiter.length;}}
 return found.sort();
}
export function replaceSelection(current:string,selection:PromptSelection,text:string):string{
 if(current!==selection.source)throw new Error('The original draft changed. Select its current text and review a fresh comparison.');
 const after=current.slice(0,selection.start)+text+current.slice(selection.end);
 // The replacement can change an adjacent placeholder's prefix even when the
 // selected text contains no placeholders. Validate the composed draft locally.
 if(JSON.stringify(templateTokens(current))!==JSON.stringify(templateTokens(after)))throw new Error('The replacement changes template syntax at the selection boundary. Keep adjacent placeholders and their prefixes unchanged.');
 return after;
}
export function undoWording(current:string,change:{before:string;after:string}):string{
 if(current!==change.after)throw new Error('The draft changed after applying. Undo is held to protect your newer edits; the original remains visible.');
 return change.before;
}
