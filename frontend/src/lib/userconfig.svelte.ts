// ~/.config/hivemind/config.toml as the backend read it: fetched once per
// window, shared by the keys and the terminals.
import { service } from "./api/rpc";

export interface TerminalSettings { fontFamily: string; fontSize: number; scrollback: number; copyOnSelect: boolean }
export interface UserConfig { path: string; error?: string; keys: Record<string, string[]> }

export const TERMINAL_DEFAULTS: TerminalSettings = {
  fontFamily: '"Hack Nerd Font", "Hack Nerd Font Mono", "Hack", "JetBrains Mono", "DejaVu Sans Mono", monospace', fontSize: 12, scrollback: 10000, copyOnSelect: true,
};

let once: Promise<UserConfig> | null = null;
export function userConfig(): Promise<UserConfig> {
  once ??= service("UserConfigService")<UserConfig>("Get").catch(() => ({ path: "", keys: {} }));
  return once;
}
