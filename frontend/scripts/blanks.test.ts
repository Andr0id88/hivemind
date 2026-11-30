import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {blanks, fill} from '../src/lib/blanks.ts';

// The Go package reads the same table: the form's preview, what is launched
// and `hive prompts fill` agree.
const cases = JSON.parse(readFileSync(new URL('../../internal/prompts/testdata/blanks.json', import.meta.url), 'utf8'));
test('blank grammar matches the Go table', () => {
 for (const c of cases) {
  assert.deepEqual(blanks(c.text), c.blanks, c.text);
  assert.deepEqual(fill(c.text, c.values), {out: c.out, empty: c.empty}, c.text);
 }
});
