import {test} from 'node:test';
import assert from 'node:assert/strict';
import {selectPrompt,replaceSelection,undoWording} from '../src/lib/prompt-improvement.ts';

test('apply replaces only the explicitly selected passage and leaves the whole draft available for undo',()=>{
 const source='Keep before. Review {{area=parser}}. Keep after.';
 const selection=selectPrompt(source,13,36);
 assert.equal(selection.text,'Review {{area=parser}}.');
 const after=replaceSelection(source,selection,'Carefully review {{area=parser}}.');
 assert.equal(after,'Keep before. Carefully review {{area=parser}}. Keep after.');
 assert.equal(undoWording(after,{before:source,after}),source);
});
test('changed source and newer edits refuse stale apply or undo',()=>{
 const original='Review this.';const selected=selectPrompt(original,0,original.length);
 assert.throws(()=>replaceSelection('Review this. Keep the new restriction.',selected,'Check this.'),/original draft changed/);
 assert.throws(()=>undoWording('newer text',{before:original,after:'Check this.'}),/protect your newer edits/);
});
test('selection cannot split placeholder defaults, escaped expressions, or surrogate characters',()=>{
 for(const token of ['{{area=parser}}','\\{{literal}}','${{ expression }}']){
  const source='Before '+token+' after',a=7,b=a+token.length;
  assert.equal(selectPrompt(source,a,b).text,token);
  for(let i=a+1;i<b;i++){
   assert.throws(()=>selectPrompt(source,i,b),/whole placeholder/);
   assert.throws(()=>selectPrompt(source,a,i),/whole placeholder/);
  }
 }
 assert.throws(()=>selectPrompt('A😀B',1,2),/whole character/);
 assert.throws(()=>selectPrompt('A😀B',2,3),/whole character/);
 assert.equal(selectPrompt('A😀B',1,3).text,'😀');
});
test('empty, invalid and whitespace selections are rejected',()=>{
 for(const [start,end] of [[0,0],[-1,2],[0,99],[1,3]])assert.throws(()=>selectPrompt('a  b',start,end),/Select the prompt text/);
});


test('replacement cannot change untouched template syntax across a selection boundary',()=>{
 const source='Explain {{name}}';const selected=selectPrompt(source,0,8);
 for(const text of ['Explain $','Explain \\','Explain {{'])assert.throws(()=>replaceSelection(source,selected,text),/template syntax at the selection boundary/);
 assert.equal(replaceSelection(source,selected,'Describe '),'Describe {{name}}');
 const adjacent='Explain $suffix';const suffix=selectPrompt(adjacent,9,adjacent.length);
 assert.throws(()=>replaceSelection(adjacent,suffix,'{{name}}'),/template syntax at the selection boundary/);
});
