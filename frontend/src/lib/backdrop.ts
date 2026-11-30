// Which backdrop the terminal shows for the Background setting: the user's
// image only once there is one.
export type Backdrop = "live" | "picture" | "image" | "none";

export function backdropOf(background: string, imageSrc: string): Backdrop {
  if (background === "picture" || background === "none") return background;
  if (background === "image") return imageSrc ? "image" : "none";
  return "live";
}
