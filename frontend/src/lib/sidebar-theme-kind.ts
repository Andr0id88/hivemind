// Sidebar themes come in three kinds. Glass Leaves draws its own leaves and
// neural wire. Scene themes put one full-height picture behind the plain
// Glass Leaves styling. Material themes add their own frames, selection and
// artwork, keyed in CSS by data-sidebar-material.
export const DEFAULT_THEME = 'leaves';

export const LIVING_THEMES: readonly string[] = ['living', 'iris', 'vault', 'tidal', 'scale'];

export const SCENE_THEMES: readonly string[] = ['wall', ...LIVING_THEMES];

export const MATERIAL_THEMES: readonly string[] = ['orion', 'industrial', 'aurora', 'circuit'];

export function sidebarScene(theme: string): boolean {
  return SCENE_THEMES.includes(theme);
}

export function sidebarMaterial(theme: string): boolean {
  return MATERIAL_THEMES.includes(theme);
}

/** The theme to draw. A value this build does not know, such as a removed
 * theme still in the window's cached settings, draws the default. */
export function sidebarTheme(theme: string): string {
  return theme === DEFAULT_THEME || sidebarScene(theme) || sidebarMaterial(theme) ? theme : DEFAULT_THEME;
}
