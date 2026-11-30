import test from 'node:test';
import assert from 'node:assert/strict';
import { promptCommands } from '../src/lib/prompt-commands.ts';
import type { PromptView } from '../src/lib/api/prompts.ts';

test('named prompt commands open review without pasting or launching', () => {
  const selected: string[] = [];
  const prompts = [{ id:'review', name:'Review changes', broken:'' }, { id:'broken', name:'Broken', broken:'invalid metadata' }] as PromptView[];
  const commands = promptCommands(prompts, id => selected.push(id));
  assert.equal(commands.length, 1);
  assert.equal(commands[0].title, 'Saved prompt: Review changes');
  assert.deepEqual(selected, []);
  commands[0].run({list:null});
  assert.deepEqual(selected, ['review']);
});
