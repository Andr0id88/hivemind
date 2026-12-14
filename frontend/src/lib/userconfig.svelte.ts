// Cache the first successful keyboard configuration for the window. A
// failed request must reach the retry control and leave the next read free.
import { service } from "./api/rpc";

export interface UserConfig { path: string; error?: string; keys: Record<string, string[]> }

let once: Promise<UserConfig> | null = null;
export function userConfig(): Promise<UserConfig> {
  once ??= service("UserConfigService")<UserConfig>("Get").catch(error => {
    once = null;
    throw error;
  });
  return once;
}
