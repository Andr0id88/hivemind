import picture from "../assets/terminal-agent-hive.png";
import { service, errText } from "./api/rpc";
import { settings } from "./settings.svelte";

const S = service("SettingsService");

/** The Agent Hive illustration: Background "picture". */
export const PICTURE = picture;

// The user's own image (Background "image"): "" while there is none.
class TerminalWallpaper {
  src = $state("");
  error = $state("");
  private current: string | undefined;
  private request = 0;

  constructor() {
    settings.onChange(() => void this.refresh());
    void settings.ready.then(() => this.refresh());
  }

  async refresh() {
    const name = settings.get("terminal.wallpaper_image", "");
    if (name === this.current) return;
    this.current = name;
    const request = ++this.request;
    this.src = "";
    this.error = "";
    if (!name) return;
    try {
      const src = await S<string>("Wallpaper");
      if (request === this.request) this.src = src;
    } catch (e) {
      if (request === this.request) this.error = errText(e);
    }
  }

  failed() {
    this.src = "";
    this.error = "Your image could not be displayed.";
  }

  async choose(file: File) {
    if (file.size > 20 * 1024 * 1024) throw new Error("Choose an image up to 20 MiB.");
    // Decode before replacing the current image, including WebP uploads.
    const url = URL.createObjectURL(file);
    try {
      const img = new Image();
      img.src = url;
      await img.decode();
    } catch { throw new Error("This image is damaged or unreadable."); }
    finally { URL.revokeObjectURL(url); }
    const data = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result).split(",")[1]);
      reader.onerror = () => reject(new Error("Could not read this image."));
      reader.readAsDataURL(file);
    });
    await S("SaveWallpaper", data);
    await settings.load();
    // Choosing an image is choosing to see it.
    await settings.set("terminal.background", "image");
  }
}

export const terminalWallpaper = new TerminalWallpaper();
