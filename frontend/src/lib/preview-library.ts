import type { PreviewItem } from './previews.svelte';

export function previewItemLabel(item: PreviewItem) {
  if (item.kind === 'image') return 'Image';
  return item.mime === 'text/markdown' ? 'Markdown' : 'Text';
}

// Rows have equal track counts apart from the last. Down from a longer
// row lands on the closest occupied track in that last row.
export function previewGridIndex(key: string, index: number, count: number, columns: number): number | undefined {
  const column = index % columns;
  switch (key) {
    case 'ArrowLeft': return column === 0 ? index : index - 1;
    case 'ArrowRight': return column === columns - 1 ? index : Math.min(index + 1, count - 1);
    case 'ArrowUp': return index < columns ? index : index - columns;
    case 'ArrowDown': return index - column + columns >= count ? index : Math.min(index + columns, count - 1);
    case 'Home': return 0;
    case 'End': return count - 1;
  }
}
