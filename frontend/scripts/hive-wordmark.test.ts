import { test } from 'node:test';
import assert from 'node:assert/strict';
import { matrixColumn, wordmarkFrame } from '../src/lib/hive/wordmark.ts';

test('both wordmark effects fully disappear between nine-second cycles', () => {
  for (const time of [0, 7000, 7800, 8999, 9000, 16000, 17800]) {
    const frame=wordmarkFrame(time,true);
    assert.equal(frame.surge,0,'pulse has no permanent base light');
    assert.ok(frame.seconds<1 || frame.fade===0,'Matrix field and charged letters are dark');
  }
  assert.equal(wordmarkFrame(3400,true).surge,1);
  assert.equal(wordmarkFrame(3400,true).fade,1);
});

test('Still and reduced motion have one representative phase, independent of clock', () => {
  const still=wordmarkFrame(0,false);
  for (const time of [700,8999,999999]) assert.deepEqual(wordmarkFrame(time,false),still);
  assert.ok(still.surge>0);
});

test('Matrix heads fall through the lettering before each column fully resolves', () => {
  for (let column=0;column<25;column++) {
    const earlier=matrixColumn(1.7,column),later=matrixColumn(2.1,column);
    assert.ok(earlier.active);
    assert.ok(later.head>earlier.head,'heads descend rather than blink in place');
    assert.equal(earlier.charge,0,'letters remain dark before rain arrives');
    let resolved=false;
    for (let seconds=1;seconds<4;seconds+=.01) {
      const frame=matrixColumn(seconds,column);
      if (frame.charge>=.99) {
        assert.ok(frame.head>-94,'head has crossed the top of the wordmark');
        resolved=true; break;
      }
    }
    assert.ok(resolved);
  }
});
