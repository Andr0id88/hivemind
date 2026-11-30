/** WebKitGTK's media player cannot load from the desktop app's wails://
 *  scheme (GStreamer reports a format error), though images and fetch() can.
 *  Reading the file once and handing the player a blob: URL plays everywhere.
 *  The URL is kept for the app's lifetime; failures are not cached. */
const cache = new Map<string, Promise<string>>();

export function blobUrl(url: string, fetcher: (url: string) => Promise<Response> = (u) => fetch(u)): Promise<string> {
  let found = cache.get(url);
  if (!found) {
    found = fetcher(url).then(async (response) => {
      if (!response.ok) throw new Error(`Could not read ${url}: ${response.status}`);
      return URL.createObjectURL(await response.blob());
    });
    found.catch(() => cache.delete(url));
    cache.set(url, found);
  }
  return found;
}
