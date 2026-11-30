import assert from 'node:assert/strict';
import { orderRecoveredTabs } from '../src/lib/recovery-order.ts';

const restored = [{id:'new-workspace',savedTab:'workspace'}, {id:'new-codex',savedTab:'old-codex'}, {id:'new-shell',savedTab:'old-shell'}];
const got = orderRecoveredTabs(restored, restored, {tabs:['old-shell','workspace','old-codex'],active:'old-codex'}, '');
assert.deepEqual(got.tabs.map(t=>t.id), ['new-shell','new-workspace','new-codex']);
assert.equal(got.active, 'new-codex');
const partial = orderRecoveredTabs([{id:'existing'},restored[1]], [restored[1]], {tabs:['unavailable','old-codex'],active:'unavailable'}, 'existing');
assert.deepEqual(partial.tabs.map(t=>t.id), ['new-codex','existing']);
assert.equal(partial.active,'new-codex');
assert.equal(orderRecoveredTabs([{id:'existing'}], [], {tabs:null,active:''}, 'existing').active, 'existing');
assert.deepEqual(restored.map(t=>t.id), ['new-workspace','new-codex','new-shell']); // no in-place reorder
