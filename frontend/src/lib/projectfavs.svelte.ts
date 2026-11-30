// The starred project folders, shared by New terminal and Choose project.
import { projectFavourites, toggleProjectFavourite } from "./api/overview";

export const projectFavs = $state({ dirs: [] as string[] });

export async function loadProjectFavs(): Promise<void> {
  projectFavs.dirs = await projectFavourites();
}

/** Stars dir, or unstars it when it is starred; the folder as resolved
 *  ("~/x" is the full path). */
export async function toggleProjectFav(dir: string): Promise<string> {
  const r = await toggleProjectFavourite(dir);
  await loadProjectFavs();
  return r.dir;
}
