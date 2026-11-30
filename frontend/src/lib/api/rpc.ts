// Every backend call goes through here. Services are called by name, not
// through generated bindings: see internal/services.
import { Call } from "@wailsio/runtime";

const ROOT = "github.com/Andr0id88/hivemind/internal/services.";

/** A caller for one Go service: `svc("HiveService")("List", 50)`. */
export function service(name: string) {
  return <T>(method: string, ...args: unknown[]): Promise<T> => Call.ByName(ROOT + name + "." + method, ...args) as Promise<T>;
}

/** The one way a failed call is turned into text for the window. */
export function errText(e: unknown): string {
  const m = e instanceof Error ? e.message
    : typeof e === "object" && e !== null && "message" in e ? String((e as { message: unknown }).message)
    : String(e);
  return m.replace(/^Error:\s*/, "");
}
