// A browser may cache a failed module fetch for the lifetime of the page.
// Retry the view's own hashed asset without reloading terminals or drafts.
// Only accept a sibling of this bundle that Vite preloaded for that view.
function preloadedView(name: string): string | undefined {
  const prefix = import.meta.url.slice(0, import.meta.url.lastIndexOf("/") + 1) + name + "-";
  for (const link of document.querySelectorAll<HTMLLinkElement>('link[rel="modulepreload"]')) {
    if (link.href.startsWith(prefix) && /^[A-Za-z0-9_-]+\.js$/.test(link.href.slice(prefix.length))) {
      return link.href;
    }
  }
}

export function viewLoader<T>(name: string, load: () => Promise<T>): () => T | Promise<T> {
  // Share the import while it is running. Give later mounts the module
  // directly so each visit avoids another asynchronous Svelte await block.
  let cached: T | Promise<T> | undefined;
  let failures = 0;
  return () => {
    if (cached !== undefined) return cached;
    const asset = failures && preloadedView(name);
    const request: Promise<T> = asset ? import(/* @vite-ignore */ asset + "?retry=" + failures) : load();
    cached = request.then(
      (view) => {
        cached = view;
        return view;
      },
      (error) => {
        cached = undefined;
        failures++;
        throw error;
      },
    );
    return cached;
  };
}
