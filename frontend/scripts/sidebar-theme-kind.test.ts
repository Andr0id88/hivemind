import assert from 'node:assert/strict';
import { test } from 'node:test';
import { MATERIAL_THEMES, SCENE_THEMES, sidebarMaterial, sidebarScene, sidebarTheme } from '../src/lib/sidebar-theme-kind.ts';

test('scene themes use plain sidebar styling with full-height art', () => {
  assert.deepEqual([...SCENE_THEMES], ['wall', 'living', 'iris', 'vault', 'tidal', 'scale']);
  for (const theme of SCENE_THEMES) {
    assert.equal(sidebarScene(theme), true, theme);
    assert.equal(sidebarMaterial(theme), false, theme);
  }
});

test('Glass Leaves is neither a scene nor a material theme', () => {
  assert.equal(sidebarScene('leaves'), false);
  assert.equal(sidebarMaterial('leaves'), false);
});

test('every other theme keeps its material framing', () => {
  assert.deepEqual([...MATERIAL_THEMES], ['orion', 'industrial', 'aurora', 'circuit']);
  for (const theme of MATERIAL_THEMES) {
    assert.equal(sidebarMaterial(theme), true, theme);
    assert.equal(sidebarScene(theme), false, theme);
  }
});

test('known themes draw as themselves', () => {
  for (const theme of ['leaves', ...MATERIAL_THEMES, ...SCENE_THEMES]) assert.equal(sidebarTheme(theme), theme);
});

test('removed or unknown themes draw the default', () => {
  for (const theme of ['core', 'motion', 'spine', 'prism', 'unknown', '']) {
    assert.equal(sidebarTheme(theme), 'leaves', theme);
    assert.equal(sidebarMaterial(theme), false, theme);
    assert.equal(sidebarScene(theme), false, theme);
  }
});
